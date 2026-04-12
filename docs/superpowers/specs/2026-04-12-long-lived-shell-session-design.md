# Long-Lived Shell Session Design

## Goal

Add a long-lived shell session to `cli-agent` so each chat session can preserve terminal state across commands.

First version goals:

- Bind one shell session to one chat session.
- Preserve shell state across commands, including `cd`, `export`, `source`, aliases, and shell-defined variables.
- Expose a minimal control surface:
  - `shell`
  - `shell_status`
  - `shell_interrupt`
  - `shell_reset`
- Allow long-running commands without blocking the model forever.
- Prefer interrupting the current command over resetting the entire shell session.

## Non-Goals

- No multi-command parallel execution inside one shell session.
- No persisted shell-session recovery across process restarts.
- No attempt to fully support interactive programs such as `vim`, `less`, or a Python REPL as first-class workflows.
- No shell history persistence.
- No shell-session sharing across chat sessions.
- No changes to non-chat commands such as `status`, `inspect`, `export`, or `agent skills`.

## User-Facing Semantics

Each chat session gets its own shell session:

```text
chat session A -> shell session A
chat session B -> shell session B
```

State preserved inside one chat session:

- current working directory
- exported environment variables
- sourced shell state
- aliases
- shell functions
- temporary shell variables

State is not shared across chat sessions.

## Tools

### `shell`

Purpose: execute a command in the current chat session's long-lived shell.

Input shape:

```json
{
  "command": "pnpm install",
  "wait_ms": 1500
}
```

Behavior:

- If no shell session exists for this chat session, create one.
- If shell state is `idle`, send the command into the shell.
- Wait up to `wait_ms` for completion.
- If the command finishes within the wait window, return exit code and output summary.
- If the command is still running, return `status=running` plus recent output summary.
- If the shell is already `running` another command, reject the new command and instruct the model to use `shell_status`, `shell_interrupt`, or `shell_reset`.

### `shell_status`

Purpose: inspect the current shell session state.

Input shape:

```json
{
  "wait_ms": 1000
}
```

Behavior:

- If no shell session exists, return a no-session snapshot without creating one.
- If `wait_ms > 0`, wait up to that duration for new output or a state transition before returning.
- Return the current shell state snapshot.

### `shell_interrupt`

Purpose: cancel the current running command while preserving the shell session if possible.

Behavior:

- If shell is `running`, send Ctrl+C to the PTY foreground command.
- Wait a short recovery window.
- If shell becomes `idle`, report success.
- If shell remains `running`, report that the interrupt did not complete and suggest `shell_status` or `shell_reset`.
- If shell becomes unusable, mark it `broken`.
- If there is no running command, return `no running command`.

### `shell_reset`

Purpose: discard the current shell session and create a fresh one.

Behavior:

- Kill the current shell process if it exists.
- Create a new clean shell session.
- Reset cwd to workspace root.
- Reset environment to the initial process environment snapshot.
- Return new state `idle`.

## State Model

Externally visible shell state is intentionally small:

```text
no_session
idle
running
broken
```

### `no_session`

- No shell session exists yet for the chat session.
- This is distinct from `idle`.
- `shell_status` may return `no_session`.
- `shell` creates a session when needed.
- `shell_reset` creates a fresh `idle` session.

### `idle`

- No foreground command is running.
- The shell session is healthy.
- New `shell` commands are allowed.

### `running`

- A foreground command is still in progress.
- The shell session is healthy, but currently busy.
- The model should usually call `shell_status(wait_ms=...)` next, not interrupt immediately.

### `broken`

- The shell session is no longer reliable.
- The model should call `shell_reset`.

## State Snapshot Contract

`shell_status` and partial `shell` results should include:

```text
status
exists
session_shell_id
cwd
current_command
elapsed_ms
idle_ms
last_exit_code
recent_output
status_message
```

Interpretation:

- `exists=false` means `status=no_session`
- `elapsed_ms`: how long the current command has been running
- `idle_ms`: how long since new output was last seen
- `recent_output`: recent stdout/stderr excerpt, not full stream
- `status_message`: short human-readable interpretation such as `command still producing output` or `no output seen recently`

`no_session` snapshot contract:

```text
status=no_session
exists=false
session_shell_id=""
cwd=""
current_command=""
elapsed_ms=0
idle_ms=0
last_exit_code=""
recent_output=""
status_message="no shell session exists for this chat session"
```

## Recommended Model Decision Policy

This policy should be reflected in tool descriptions or shell prompt guidance:

```text
If shell is running, inspect it with shell_status first.
If a command appears stuck or has been idle too long, prefer shell_interrupt.
Use shell_reset only if interrupt cannot recover the shell or the shell is broken.
```

The key rule is:

```text
running -> status
stuck   -> interrupt
broken  -> reset
```

Not:

```text
running -> interrupt
```

## Default Progress Policy

To avoid ambiguous looping behavior, first version defines a default policy:

- If `status=running` and `idle_ms < 5000`, prefer `shell_status(wait_ms=1000)` again.
- If `status=running` and `idle_ms >= 5000`, treat the command as potentially stuck and prefer `shell_interrupt`.
- If one `shell_interrupt` attempt does not recover the session and the shell remains `running` or becomes `broken`, prefer `shell_reset`.

This is a default behavioral guideline for tool descriptions and prompt guidance, so the model and runtime semantics remain aligned.

## Internal Architecture

Add a dedicated shell-session subsystem:

```text
internal/shellsession/
  manager.go
  session.go
  runner.go
  state.go
```

### `manager.go`

Responsibilities:

- Keep shell sessions keyed by chat `sessionID`
- Create shell sessions lazily
- Return shell snapshots
- Reset sessions
- Interrupt sessions
- Close sessions on agent shutdown if needed

Core operations:

```go
GetOrCreate(sessionID string) (*ShellSession, error)
Status(sessionID string) ShellSnapshot
RunCommand(sessionID string, command string, wait time.Duration) ShellResult
Interrupt(sessionID string) ShellResult
Reset(sessionID string) ShellResult
```

### `session.go`

Responsibilities:

- Wrap one PTY-backed shell process
- Hold mutable shell execution state
- Hold recent output ring buffer

Suggested fields:

```go
type ShellSession struct {
    ID          string
    SessionID   string
    Cmd         *exec.Cmd
    PTY         *os.File
    Workspace   string
    BaseEnv     []string
    State       ShellState
    Current     *RunningCommand
    RecentOut   *RingBuffer
}
```

Each shell session must also have per-session synchronization so operations are serialized. A simple per-session mutex is acceptable for first version. `shell`, `shell_status`, `shell_interrupt`, and `shell_reset` must not observe or mutate partially transitioned state.

### `runner.go`

Responsibilities:

- Wrap user commands with a sentinel
- Send commands into the PTY
- Detect command completion and exit code
- Update session state

### `state.go`

Responsibilities:

- Define `idle/running/broken`
- Define `ShellSnapshot`
- Define `ShellResult`

## PTY Strategy

First version should use a PTY-backed shell rather than plain `exec.Command("sh", "-c", ...)`.

Reason:

- shell session state must persist naturally
- `cd` / `export` / `source` must affect later commands
- Ctrl+C needs to behave like terminal interrupt

Shell startup recommendation:

```text
bash --noprofile --norc
```

Fallback is acceptable if `bash` is unavailable, but first version should explicitly avoid user rc/profile scripts to reduce nondeterministic prompt/plugin behavior.

Initial shell state:

- cwd = workspace root
- env = inherited process environment snapshot
- shell must own a controlling PTY/terminal before accepting commands
- the manager must detect shell readiness after startup/reset before marking the session `idle`
- the shell process must be the session leader for its PTY-backed process group
- the current shell session must be treated as one foreground process-group domain for first version
- Ctrl+C is sent to that foreground process group, not to an arbitrary child PID

## Command Boundary Detection

Each command must be wrapped with a sentinel so the manager can detect completion and exit code.

Pattern:

```sh
<user command>
printf '\n__CLI_AGENT_DONE__:<token>:%s\n' "$?"
```

The subsystem watches PTY output until it sees:

```text
__CLI_AGENT_DONE__:<token>:<exit-code>
```

This is required to:

- separate output belonging to one command
- know when the command finished
- capture exit code reliably

Sentinel requirements:

- Generate a unique unpredictable token for every command execution.
- Use token matching plus exit-code shape validation before accepting a sentinel.
- Treat any ambiguous or malformed sentinel match as a sentinel failure.
- On sentinel failure, mark the shell `broken` and recommend `shell_reset` rather than guessing command completion.

## Execution Semantics

### `shell`

Execution model:

1. If shell session is missing, create it.
2. If shell session is `broken`, reject the command and instruct the model to call `shell_reset`.
2. If shell session is `running`, reject the new command.
3. Start command and mark shell `running`.
4. Wait up to `wait_ms`.
5. If completion sentinel appears:
   - mark shell `idle`
   - store last exit code
   - return completed result
6. If not completed:
   - keep shell `running`
   - return running snapshot with recent output

### `shell_status`

Execution model:

1. If shell session is missing, return a no-session snapshot and do not create a shell.
2. Optionally wait `wait_ms` for additional output or a state transition.
3. Return current snapshot.

### `shell_interrupt`

Execution model:

1. If shell is not `running`, return `no running command`.
2. Send Ctrl+C to the PTY.
3. Wait briefly.
4. If completion or idle state observed, return success.
5. If still running, return running snapshot with a message that interrupt may not have completed.
6. If session loses PTY/process integrity, mark `broken`.

### `shell_reset`

Execution model:

1. Tear down the current shell session process group if it exists.
2. Create a new shell session.
3. Return an `idle` snapshot.

Hard recovery requirement:

- Reset must terminate the shell session's process group, not only the direct shell process.
- If process-group teardown is incomplete or cannot be confirmed, the new session must still be created, but the result should report partial cleanup so the system can surface that state.

## Concurrency Rules

First version supports only one foreground command at a time per shell session.

Rules:

- No second `shell` command while status is `running`
- `shell_status` is always allowed
- `shell_interrupt` is allowed only when `running`
- `shell_reset` is always allowed

If `shell` is called while already `running`, return a structured failure like:

```text
shell is already running a command
use shell_status, shell_interrupt, or shell_reset first
```

## Error Handling

### Session creation

- If a shell session cannot be created, return a tool error and mark the session `broken`.

### PTY failure

- Any PTY read/write failure marks the shell `broken`.

### Sentinel failure

- If command completion cannot be determined reliably, mark shell `broken`.

### Interrupt failure

- Do not silently reset.
- Return a result that says interrupt did not recover the shell and suggest `shell_reset`.

### No session

- `shell_status`: return `status=no_session`, `exists=false`, without creating a shell
- `shell_reset`: create and return `idle`
- `shell_interrupt`: return `no running command`

## Output Handling

The subsystem should continue the current pattern of bounded output:

- keep a recent output buffer
- truncate returned stdout/stderr excerpts
- avoid returning unbounded terminal streams

`recent_output` is a rolling excerpt, not a full transcript.

If full terminal logs are later needed, that should be a future artifact/logging feature, not part of first version.

## Observability

Even if shell session internals are not persisted as recoverable state, command-level events should still be observable.

Recommended recorded fields:

- shell session id
- chat session id
- command request id
- current command text
- status transitions
- exit code
- elapsed time
- whether interrupted
- whether reset occurred

This may reuse the existing tool/event observation layer or extend it, but first version only needs enough observability to make `inspect` and local debugging reasonable.

## Lifecycle And Cleanup

Shell session ownership is tied to chat session ownership.

Rules:

- A shell session is created lazily on the first `shell` call for a chat session.
- `shell_status` alone must not create a shell session.
- When a chat session ends normally, its shell session should be closed.
- When the agent process exits, all shell sessions should be closed best-effort.
- If idle-time reclamation is added later, it must be explicitly documented; first version does not require it.

## Verification

Do not use `go build` or `go test` unless explicitly requested.

Recommended smoke checks:

1. State retention:

```text
shell: pwd
shell: cd internal
shell: pwd
```

2. Environment retention:

```text
shell: export FOO=bar
shell: echo $FOO
```

3. Running -> status:

```text
shell: sleep 5
shell_status(wait_ms=1000)
```

4. Interrupt preserves shell:

```text
shell: sleep 30
shell_interrupt
shell: pwd
```

5. Reset discards state:

```text
shell: export FOO=bar
shell_reset
shell: echo $FOO
```

6. Broken -> reset:

simulate PTY/session failure
shell_reset
```

Acceptance:

- Same chat session retains cwd/env/sourced state across commands
- Different chat sessions do not share shell state
- Long-running commands return `running` instead of blocking forever
- `shell_status` can observe progress
- `shell_interrupt` usually preserves the shell session
- `shell_reset` restores a clean shell
