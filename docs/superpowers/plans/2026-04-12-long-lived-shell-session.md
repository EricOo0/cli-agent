# Long-Lived Shell Session Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Replace the stateless shell execution model with a long-lived PTY-backed shell session per chat session, plus `shell_status`, `shell_interrupt`, and `shell_reset`.

**Architecture:** Add a dedicated `internal/shellsession` subsystem that owns one PTY shell per chat session, serializes operations per session, tracks shell state, and exposes a small command/state interface. The existing `shell` tool becomes the long-lived shell entrypoint, while new tools `shell_status`, `shell_interrupt`, and `shell_reset` control and observe the session. Chat bootstrap owns the shell-session manager and passes it into the tools layer.

**Tech Stack:** Go, Cobra CLI, Eino tools, PTY-backed shell process management, existing runtime session IDs, existing tool event and inspect infrastructure.

---

## Scope And Constraints

- Do not use `go build` or `go test` unless the user explicitly asks.
- Use `gofmt`, `go vet`, and `go run` for verification.
- First version supports one foreground command at a time per chat session.
- First version preserves shell state across commands but does not promise rich support for interactive programs such as `vim`, `less`, or Python REPLs.
- Default shell startup is `bash --noprofile --norc`; if unavailable, fall back to `sh`.
- Default timing constants:
  - `shell.wait_ms = 1500`
  - `shell_status.wait_ms = 1000`
  - interrupt recovery wait = `1000ms`
  - stuck threshold = `idle_ms >= 5000`
- `shell_status` must not create a shell session.
- `shell_reset` must perform hard recovery by tearing down the shell session process group, not only the parent shell process.
- Do not stage or revert the existing unrelated `.gitignore` change or unrelated untracked local content.

## File Structure

- Create `internal/shellsession/state.go`
  - Shell state enum and snapshot/result types.
- Create `internal/shellsession/session.go`
  - One PTY-backed shell session object and in-memory state.
- Create `internal/shellsession/runner.go`
  - Command wrapping, sentinel generation, PTY read loop, and command result detection.
- Create `internal/shellsession/manager.go`
  - Per-chat-session shell session registry, get/create/status/interrupt/reset/cleanup.
- Modify `internal/tools/shell_tool.go`
  - Replace stateless `sh -c` execution with long-lived shell execution.
- Create `internal/tools/shell_status_tool.go`
  - Read-only status tool.
- Create `internal/tools/shell_interrupt_tool.go`
  - Interrupt tool.
- Create `internal/tools/shell_reset_tool.go`
  - Reset tool.
- Modify `internal/tools/registry.go`
  - Add new shell control tools to default permissions.
- Modify `internal/app/bootstrap.go`
  - Create shell-session manager and register all shell-related tools with chat bootstrap only.
- Modify `internal/tools/context.go`
  - If needed, extend execution context or tool event payloads for shell session metadata.
- Modify `README.md`
  - Document long-lived shell semantics and shell control tools.

Optional but recommended if inspect integration is lightweight enough:

- Modify `internal/cli/inspect.go`
  - Add shell session state summary if it can be surfaced cleanly from existing observability data.

---

### Task 1: Add Shell Session State Model

**Files:**
- Create: `internal/shellsession/state.go`

- [ ] **Step 1: Define shell states**

Create `internal/shellsession/state.go`:

```go
package shellsession

type ShellState string

const (
	ShellStateNoSession ShellState = "no_session"
	ShellStateIdle      ShellState = "idle"
	ShellStateRunning   ShellState = "running"
	ShellStateBroken    ShellState = "broken"
)
```

- [ ] **Step 2: Define snapshots and results**

Add:

```go
type ShellSnapshot struct {
	Status         ShellState `json:"status"`
	Exists         bool       `json:"exists"`
	SessionShellID string     `json:"session_shell_id"`
	Cwd            string     `json:"cwd"`
	CurrentCommand string     `json:"current_command"`
	ElapsedMS      int64      `json:"elapsed_ms"`
	IdleMS         int64      `json:"idle_ms"`
	LastExitCode   string     `json:"last_exit_code"`
	RecentOutput   string     `json:"recent_output"`
	StatusMessage  string     `json:"status_message"`
}

type ShellResult struct {
	Snapshot ShellSnapshot `json:"snapshot"`
	Output   string        `json:"output"`
	CleanupStatus string   `json:"cleanup_status,omitempty"`
}
```

`ShellSnapshot` must be able to represent the exact `no_session` contract from the spec.

- [ ] **Step 3: Add no-session helper**

Add:

```go
func NoSessionSnapshot() ShellSnapshot {
	return ShellSnapshot{
		Status:        ShellStateNoSession,
		Exists:        false,
		StatusMessage: "no shell session exists for this chat session",
	}
}
```

- [ ] **Step 4: Format and inspect**

Run:

```bash
gofmt -w internal/shellsession/state.go
sed -n '1,220p' internal/shellsession/state.go
```

- [ ] **Step 5: Commit**

```bash
git add internal/shellsession/state.go
git commit -m "feat: add shell session state model"
```

---

### Task 2: Add PTY Shell Session Object

**Files:**
- Create: `internal/shellsession/session.go`

- [ ] **Step 1: Define session struct**

Create `internal/shellsession/session.go`:

```go
package shellsession

import (
	"os"
	"os/exec"
	"sync"
	"time"
)

type RunningCommand struct {
	Token       string
	Command     string
	StartedAt   time.Time
	LastOutputAt time.Time
}

type ShellSession struct {
	ID         string
	ChatSessionID string
	Cmd        *exec.Cmd
	PTY        *os.File
	Workspace  string
	BaseEnv    []string

	mu         sync.Mutex
	state      ShellState
	current    *RunningCommand
	lastExit   string
	recentOut  string
	brokenReason string
}
```

The mutex is mandatory; all session operations must be serialized per chat session.

- [ ] **Step 2: Add basic snapshot helper**

Add:

```go
func (s *ShellSession) Snapshot(now time.Time) ShellSnapshot
```

Required behavior:

- If `s == nil`, return `NoSessionSnapshot()`
- If `state == running`, populate `CurrentCommand`, `ElapsedMS`, `IdleMS`
- `Exists=true` for real sessions
- `RecentOutput` uses the bounded recent output buffer/string

- [ ] **Step 3: Add startup shell selection helper**

Add:

```go
func pickShellCommand() (name string, args []string)
```

Behavior:

- Prefer `bash --noprofile --norc` if `bash` is found on PATH.
- Fallback to `sh`.

- [ ] **Step 4: Format and inspect**

Run:

```bash
gofmt -w internal/shellsession/session.go
sed -n '1,260p' internal/shellsession/session.go
```

- [ ] **Step 5: Commit**

```bash
git add internal/shellsession/session.go
git commit -m "feat: add shell session object"
```

---

### Task 3: Add PTY Runner And Sentinel Handling

**Files:**
- Create: `internal/shellsession/runner.go`

- [ ] **Step 1: Define sentinel helpers**

Create `internal/shellsession/runner.go`.

Add:

```go
func newCommandToken() string
func wrapCommand(command string, token string) string
func parseSentinelLine(line string, token string) (exitCode string, ok bool)
```

Requirements:

- Token must be unique and hard to collide with accidental command output.
- Wrapped command must emit:

```text
__CLI_AGENT_DONE__:<token>:<exit-code>
```

- Parser must validate both token and exit-code shape before accepting the line.

- [ ] **Step 2: Define start/wait runner**

Add:

```go
func (s *ShellSession) Run(command string, wait time.Duration) ShellResult
```

Behavior:

- If session state is `broken`, return a result instructing `shell_reset`.
- If session state is `running`, return a result instructing `shell_status` / `shell_interrupt` / `shell_reset`.
- Mark session `running`.
- Write wrapped command to PTY.
- Wait up to `wait` for sentinel detection.
- If sentinel detected:
  - mark `idle`
  - store exit code
  - return completed snapshot and recent output
- If not yet detected:
  - keep `running`
  - return running snapshot
- On PTY write/read ambiguity or sentinel failure:
  - mark `broken`
  - return snapshot recommending `shell_reset`

- [ ] **Step 3: Handle UTF-8-safe bounded recent output**

Add helper to keep recent PTY output bounded and UTF-8-safe.

Required:

- preserve only a rolling excerpt, not full stream
- snapshot output must remain valid UTF-8

- [ ] **Step 4: Format and inspect**

Run:

```bash
gofmt -w internal/shellsession/runner.go
sed -n '1,320p' internal/shellsession/runner.go
```

- [ ] **Step 5: Commit**

```bash
git add internal/shellsession/runner.go
git commit -m "feat: add shell session runner"
```

---

### Task 4: Add Session Manager

**Files:**
- Create: `internal/shellsession/manager.go`

- [ ] **Step 1: Define manager**

Create `internal/shellsession/manager.go`:

```go
package shellsession

import (
	"sync"
	"time"
)

type Manager struct {
	workspaceRoot string
	baseEnv       []string

	mu       sync.Mutex
	sessions map[string]*ShellSession
}
```

- [ ] **Step 2: Add constructor**

Add:

```go
func NewManager(workspaceRoot string, baseEnv []string) *Manager
```

- [ ] **Step 3: Add lookup/create/status/reset/interrupt**

Add:

```go
func (m *Manager) GetOrCreate(chatSessionID string) (*ShellSession, error)
func (m *Manager) Status(chatSessionID string, wait time.Duration) ShellSnapshot
func (m *Manager) Run(chatSessionID string, command string, wait time.Duration) ShellResult
func (m *Manager) Interrupt(chatSessionID string) ShellResult
func (m *Manager) Reset(chatSessionID string) ShellResult
func (m *Manager) Close(chatSessionID string) error
func (m *Manager) CloseAll() error
```

Required behavior:

- `Status` does not create a session. It returns `NoSessionSnapshot()` if missing.
- `Run` lazily creates a session.
- `Reset` creates a fresh idle session even if none existed.
- `Interrupt` on missing session returns `no running command`.
- `Reset` must tear down the shell session process group, not only the parent process.

- [ ] **Step 4: Define hard-reset teardown helper**

Add a helper that clearly kills the session process group and reports partial cleanup when needed.

Even if first version cannot perfectly enumerate every descendant, the contract must be “process-group teardown” and the code should reflect that best-effort behavior.

- [ ] **Step 5: Format and inspect**

Run:

```bash
gofmt -w internal/shellsession/manager.go
sed -n '1,320p' internal/shellsession/manager.go
```

- [ ] **Step 6: Commit**

```bash
git add internal/shellsession/manager.go
git commit -m "feat: add shell session manager"
```

---

### Task 5: Replace Stateless Shell Tool

**Files:**
- Modify: `internal/tools/shell_tool.go`

- [ ] **Step 1: Change shell input and output shape**

Update input:

```go
type shellInput struct {
	Command string `json:"command" jsonschema:"description=要执行的完整 shell 命令"`
	WaitMS  int    `json:"wait_ms,omitempty" jsonschema:"description=等待命令完成的毫秒数,default=1500"`
}
```

Remove `Workdir`; cwd is now owned by the shell session itself.

Update output to surface shell state:

```go
type shellOutput struct {
	OK             bool   `json:"ok"`
	Command        string `json:"command"`
	Status         string `json:"status"`
	Exists         bool   `json:"exists"`
	SessionShellID string `json:"session_shell_id"`
	Cwd            string `json:"cwd"`
	CurrentCommand string `json:"current_command"`
	ElapsedMS      int64  `json:"elapsed_ms"`
	IdleMS         int64  `json:"idle_ms"`
	LastExitCode   string `json:"last_exit_code"`
	RecentOutput   string `json:"recent_output"`
	StatusMessage  string `json:"status_message"`
	CleanupStatus  string `json:"cleanup_status,omitempty"`
	ArtifactPath   string `json:"artifact_path"`
}
```

- [ ] **Step 2: Inject shell session manager dependency**

Change constructor signature:

```go
func NewShellTool(manager *shellsession.Manager) (einotool.InvokableTool, error)
```

- [ ] **Step 3: Implement long-lived behavior**

Inside tool run:

- read `ExecutionContext.SessionID`
- call `manager.Run(sessionID, input.Command, waitDuration)`
- map `ShellResult` to `shellOutput`

Default `WaitMS` to `1500`.

- [ ] **Step 4: Format and inspect**

Run:

```bash
gofmt -w internal/tools/shell_tool.go
sed -n '1,240p' internal/tools/shell_tool.go
```

- [ ] **Step 5: Commit**

```bash
git add internal/tools/shell_tool.go
git commit -m "refactor: make shell tool session-based"
```

---

### Task 6: Add shell_status / shell_interrupt / shell_reset Tools

**Files:**
- Create: `internal/tools/shell_status_tool.go`
- Create: `internal/tools/shell_interrupt_tool.go`
- Create: `internal/tools/shell_reset_tool.go`
- Modify: `internal/tools/registry.go`

- [ ] **Step 1: Add `shell_status` tool**

Create `internal/tools/shell_status_tool.go`.

Input:

```go
type shellStatusInput struct {
	WaitMS int `json:"wait_ms,omitempty" jsonschema:"description=等待状态变化的毫秒数,default=1000"`
}
```

Behavior:

- read `ExecutionContext.SessionID`
- call `manager.Status(sessionID, waitDuration)`
- return structured snapshot

Default `WaitMS` to `1000`.

- [ ] **Step 2: Add `shell_interrupt` tool**

Create `internal/tools/shell_interrupt_tool.go`.

Behavior:

- call `manager.Interrupt(sessionID)`
- return structured result

- [ ] **Step 3: Add `shell_reset` tool**

Create `internal/tools/shell_reset_tool.go`.

Behavior:

- call `manager.Reset(sessionID)`
- return structured result

- [ ] **Step 4: Update default permissions**

Modify `internal/tools/registry.go`:

- `shell` remains `PermissionConfirm`
- `shell_status` should be `PermissionAuto`
- `shell_interrupt` should be `PermissionConfirm`
- `shell_reset` should be `PermissionConfirm`

Rationale:

- status is read-only
- interrupt/reset are destructive to current shell execution context

- [ ] **Step 5: Format and inspect**

Run:

```bash
gofmt -w internal/tools/shell_status_tool.go internal/tools/shell_interrupt_tool.go internal/tools/shell_reset_tool.go internal/tools/registry.go
sed -n '1,80p' internal/tools/registry.go
```

- [ ] **Step 6: Commit**

```bash
git add internal/tools/shell_status_tool.go internal/tools/shell_interrupt_tool.go internal/tools/shell_reset_tool.go internal/tools/registry.go
git commit -m "feat: add shell session control tools"
```

---

### Task 7: Wire Chat Bootstrap To Shell Manager

**Files:**
- Modify: `internal/app/bootstrap.go`

- [ ] **Step 1: Create shell manager in chat bootstrap**

Inside `BootstrapChatApp`, after `bootstrapLocalApp` succeeds:

```go
shellManager := shellsession.NewManager(deps.workspaceRoot, os.Environ())
```

- [ ] **Step 2: Add best-effort cleanup hook**

In the chat bootstrap path or the CLI chat command path, ensure `shellManager.CloseAll()` is called on normal chat shutdown and best-effort on process exit for the chat command lifecycle.

The implementation may use `defer` at the appropriate boundary, but the plan must explicitly wire cleanup, not just provide the API.

- [ ] **Step 3: Use session-based shell tool constructor**

Replace:

```go
shellTool, err := tools.NewShellTool(deps.workspaceRoot)
```

with:

```go
shellTool, err := tools.NewShellTool(shellManager)
```

- [ ] **Step 4: Construct new shell control tools**

Add:

```go
shellStatusTool, err := tools.NewShellStatusTool(shellManager)
shellInterruptTool, err := tools.NewShellInterruptTool(shellManager)
shellResetTool, err := tools.NewShellResetTool(shellManager)
```

Wrap errors clearly.

- [ ] **Step 5: Register tools**

Add them to `tools.NewRegistry(...)` after `shellTool`.

- [ ] **Step 6: Format and inspect**

Run:

```bash
gofmt -w internal/app/bootstrap.go
sed -n '40,150p' internal/app/bootstrap.go
```

- [ ] **Step 7: Commit**

```bash
git add internal/app/bootstrap.go
git commit -m "feat: wire shell session manager into chat"
```

---

### Task 8: Manual Shell Session Smoke Checks

**Files:**
- No persistent file changes expected

- [ ] **Step 1: Verify state retention**

Start chat:

```bash
AGENT_PROVIDER=openai-compatible AGENT_BASE_URL=http://127.0.0.1:1/v1 AGENT_API_KEY=dummy AGENT_MODEL=dummy AGENT_DB_PATH=/tmp/cli-agent-shell-smoke.db go run ./cmd/agent chat --agent tech
```

At the prompt, issue:

```text
pwd
cd internal
pwd
```

Expected:

- second `pwd` reflects changed cwd

- [ ] **Step 2: Verify environment retention**

Run:

```text
export FOO=bar
echo $FOO
```

Expected:

- second command prints `bar`

- [ ] **Step 3: Verify long-running command**

Run:

```text
sleep 5
```

Expected:

- `shell` returns `running` after short wait instead of hanging forever
- `shell_status(wait_ms=1000)` shows running progress

- [ ] **Step 4: Verify interrupt**

Run:

```text
sleep 30
shell_interrupt
pwd
```

Expected:

- interrupt attempts Ctrl+C
- shell remains usable
- `pwd` still works after interrupt

- [ ] **Step 5: Verify reset discards state**

Run:

```text
export FOO=bar
shell_reset
echo $FOO
pwd
```

Expected:

- variable is gone after reset
- cwd reset to workspace root

- [ ] **Step 6: Verify no-session status**

Create a new chat session and call `shell_status` before `shell`.

Expected:

- returns `status=no_session`
- does not create a shell session implicitly

- [ ] **Step 7: Record any bugs instead of patching ad hoc**

If any smoke check fails, stop and report the failing command and state snapshot before proceeding.

---

### Task 9: Update README

**Files:**
- Modify: `README.md`

- [ ] **Step 1: Document long-lived shell behavior**

Add short documentation that shell state is preserved within a chat session.

- [ ] **Step 2: Document new shell control tools**

Document:

```text
shell
shell_status
shell_interrupt
shell_reset
```

Explain:

- same chat session preserves cwd/env
- `shell_status` checks progress
- `shell_interrupt` tries to stop current command
- `shell_reset` discards shell state

- [ ] **Step 3: Verify README keywords**

Run:

```bash
rg -n "shell_status|shell_interrupt|shell_reset|long-lived|chat session" README.md
```

- [ ] **Step 4: Commit**

```bash
git add README.md
git commit -m "docs: document long-lived shell sessions"
```

---

### Task 10: Final Verification And Handoff

**Files:**
- Inspect all changed implementation files

- [ ] **Step 1: Format all changed files**

Run:

```bash
gofmt -w internal/shellsession/*.go internal/tools/*.go internal/app/bootstrap.go internal/cli/chat.go
```

Then manually inspect README formatting rather than passing it to `gofmt`.

- [ ] **Step 2: Static verification**

Run:

```bash
go vet ./...
```

Expected: exits 0.

- [ ] **Step 3: Check repo status**

Run:

```bash
git status --short
git log --oneline -15
```

Expected:

- only unrelated pre-existing local changes such as `.gitignore` or local tooling directories may remain
- all long-lived shell implementation commits are visible

- [ ] **Step 4: Summarize**

Report:

- which files were added/modified
- smoke checks run and results
- any residual risks around interactive commands
- any unrelated local files still present
