# Eino CLI Agent MVP Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build a local-first Go command-line AI agent MVP using Eino that can chat in the terminal first, then incrementally gain session, turn, task, and observability capabilities.

**Architecture:** The MVP should treat Eino as the agent execution kernel and keep product responsibilities in a thin outer runtime. Phase 1 only scaffolds a standalone Go CLI app and wires a minimal terminal chat loop through Eino. Later phases add SQLite-backed session runtime data, structured tool records, task tracking, stop policy, and inspectable local observability.

**Tech Stack:** Go, Eino, Cobra or equivalent CLI framework, SQLite, local filesystem artifact storage, structured logging.

---

## File Structure

```text
/Users/bytedance/GolandolandProjects/cli-Agent/
├── cmd/
│   └── agent/
│       └── main.go                    # CLI entrypoint
├── internal/
│   ├── app/
│   │   ├── bootstrap.go              # App wiring and dependency init
│   │   └── config.go                 # Config loading and defaults
│   ├── cli/
│   │   ├── root.go                   # Root command
│   │   ├── chat.go                   # Interactive terminal chat command
│   │   └── render.go                 # CLI output rendering helpers
│   ├── eino/
│   │   ├── agent_factory.go          # Build minimal Eino chat agent
│   │   ├── runner_adapter.go         # Wrap Eino execution for app use
│   │   └── model_config.go           # Model/provider config mapping
│   ├── runtime/
│   │   ├── orchestrator.go           # Outer runtime facade for Phase 2+
│   │   └── types.go                  # Shared runtime request/response structs
│   ├── store/
│   │   └── sqlite/                   # Phase 2+ persistence repos
│   └── domain/
│       ├── session.go                # Phase 2+ session model
│       ├── turn.go                   # Phase 2+ turn model
│       └── task.go                   # Phase 3+ task model
├── migrations/
│   └── 001_init.sql                  # Phase 2+ initial schema
├── docs/
│   └── architecture/
│       └── mvp.md                    # Short architecture note after Phase 1
├── go.mod
├── go.sum
└── README.md
```

The early phases intentionally create some empty or placeholder modules so the boundaries are established before persistence and orchestration logic arrive.

### Task 1: Create the standalone Go project skeleton

**Files:**
- Create: `/Users/bytedance/GolandolandProjects/cli-Agent/go.mod`
- Create: `/Users/bytedance/GolandolandProjects/cli-Agent/cmd/agent/main.go`
- Create: `/Users/bytedance/GolandolandProjects/cli-Agent/internal/app/bootstrap.go`
- Create: `/Users/bytedance/GolandolandProjects/cli-Agent/internal/app/config.go`
- Create: `/Users/bytedance/GolandolandProjects/cli-Agent/internal/cli/root.go`
- Create: `/Users/bytedance/GolandolandProjects/cli-Agent/README.md`

- [ ] **Step 1: Initialize the Go module and choose the module path**

Decide the module path and write `go.mod` with the minimum required dependencies only. Keep Eino-related dependencies out until Task 2 if that makes dependency setup easier to reason about.

Expected result:
```go
module github.com/<you>/cli-agent

go 1.23
```

- [ ] **Step 2: Create the minimal CLI entrypoint**

Write `cmd/agent/main.go` so it calls a root command and exits with a non-zero status on error.

Expected shape:
```go
func main() {
    if err := cli.NewRootCmd().Execute(); err != nil {
        os.Exit(1)
    }
}
```

- [ ] **Step 3: Create the root command scaffold**

Write `internal/cli/root.go` with a root command such as `agent`, plus a short description and placeholder subcommands.

Expected behavior:
- `agent --help` works
- no Eino logic yet
- no persistence yet

- [ ] **Step 4: Create config/bootstrap placeholders**

Add `internal/app/config.go` and `internal/app/bootstrap.go` with minimal structs and constructors so later phases have a stable composition point.

Expected shape:
```go
type Config struct {
    Model string
}

type App struct {}
```

- [ ] **Step 5: Add a README with scope and phase goals**

Document that Phase 1 only aims to build a terminal-chatting AI shell on top of Eino and deliberately defers sessions/tasks/observability.

- [ ] **Step 6: Verify the CLI skeleton compiles at the package level**

Run: `go vet ./cmd/... ./internal/...`
Expected: no compile-shape issues from missing references

- [ ] **Step 7: Commit the skeleton**

```bash
git add go.mod cmd/agent/main.go internal/app/bootstrap.go internal/app/config.go internal/cli/root.go README.md
git commit -m "chore: scaffold cli-agent project"
```

### Task 2: Wire a minimal Eino-backed terminal chat command

**Files:**
- Create: `/Users/bytedance/GolandolandProjects/cli-Agent/internal/cli/chat.go`
- Create: `/Users/bytedance/GolandolandProjects/cli-Agent/internal/cli/render.go`
- Create: `/Users/bytedance/GolandolandProjects/cli-Agent/internal/eino/agent_factory.go`
- Create: `/Users/bytedance/GolandolandProjects/cli-Agent/internal/eino/runner_adapter.go`
- Create: `/Users/bytedance/GolandolandProjects/cli-Agent/internal/eino/model_config.go`
- Modify: `/Users/bytedance/GolandolandProjects/cli-Agent/internal/cli/root.go`
- Modify: `/Users/bytedance/GolandolandProjects/cli-Agent/internal/app/bootstrap.go`
- Modify: `/Users/bytedance/GolandolandProjects/cli-Agent/internal/app/config.go`

- [ ] **Step 1: Add the chat subcommand contract**

Define a `chat` subcommand that enters an interactive REPL loop.

Expected behavior:
- reads one line at a time from stdin
- supports `exit` / `quit`
- prints assistant output to stdout

- [ ] **Step 2: Define minimal app/bootstrap wiring for chat execution**

Update bootstrap so CLI can request an `EinoChatRunner` or similarly named interface.

Expected interface:
```go
type ChatRunner interface {
    Reply(ctx context.Context, input string) (string, error)
}
```

- [ ] **Step 3: Add model/provider config loading**

In `internal/app/config.go` and `internal/eino/model_config.go`, define how model name, API key, base URL, and provider-specific settings are read from env/config.

Expected behavior:
- missing required config returns clear startup error
- config parsing is isolated from CLI logic

- [ ] **Step 4: Implement the minimal Eino agent factory**

Create an Eino-backed agent using the smallest viable abstraction: chat model + prompt + no custom tools.

Constraint:
- Phase 1 does not add self-managed ReAct runtime logic
- rely on Eino for the basic model invocation path

- [ ] **Step 5: Implement the runner adapter**

Wrap Eino invocation behind `Reply(ctx, input)` so the outer app does not depend on Eino types directly.

Expected behavior:
- string input in
- string output out
- transport/model errors wrapped with helpful messages

- [ ] **Step 6: Implement terminal rendering helpers**

Add a tiny renderer for assistant responses and errors. Keep output plain and readable.

- [ ] **Step 7: Run a manual smoke test**

Run: `go run ./cmd/agent chat`
Expected:
- REPL opens
- entering a prompt yields a model response
- entering `exit` quits cleanly

- [ ] **Step 8: Commit the first usable terminal AI**

```bash
git add internal/cli/chat.go internal/cli/render.go internal/eino/agent_factory.go internal/eino/runner_adapter.go internal/eino/model_config.go internal/cli/root.go internal/app/bootstrap.go internal/app/config.go
git commit -m "feat: add minimal eino terminal chat"
```

### Task 3: Introduce runtime boundary types without persistence yet

**Files:**
- Create: `/Users/bytedance/GolandolandProjects/cli-Agent/internal/runtime/orchestrator.go`
- Create: `/Users/bytedance/GolandolandProjects/cli-Agent/internal/runtime/types.go`
- Modify: `/Users/bytedance/GolandolandProjects/cli-Agent/internal/app/bootstrap.go`
- Modify: `/Users/bytedance/GolandolandProjects/cli-Agent/internal/cli/chat.go`

- [ ] **Step 1: Define runtime request/response structs**

Create types such as:
```go
type ChatTurnRequest struct {
    SessionID string
    UserInput string
}

type ChatTurnResult struct {
    AssistantText string
}
```

- [ ] **Step 2: Add a no-persistence orchestrator**

Implement an orchestrator that forwards `UserInput` to the Eino runner and returns `AssistantText`. This is a placeholder runtime boundary for later phases.

- [ ] **Step 3: Route CLI chat through orchestrator**

Update the chat command so it does not call Eino directly anymore.

Expected result:
- CLI depends on runtime interface
- runtime depends on Eino adapter

- [ ] **Step 4: Run a smoke test again**

Run: `go run ./cmd/agent chat`
Expected: behavior unchanged, but layering is now in place

- [ ] **Step 5: Commit the runtime boundary**

```bash
git add internal/runtime/orchestrator.go internal/runtime/types.go internal/app/bootstrap.go internal/cli/chat.go
git commit -m "refactor: add runtime boundary for chat execution"
```

### Task 4: Add session and turn persistence with SQLite

**Files:**
- Create: `/Users/bytedance/GolandolandProjects/cli-Agent/migrations/001_init.sql`
- Create: `/Users/bytedance/GolandolandProjects/cli-Agent/internal/domain/session.go`
- Create: `/Users/bytedance/GolandolandProjects/cli-Agent/internal/domain/turn.go`
- Create: `/Users/bytedance/GolandolandProjects/cli-Agent/internal/store/db.go`
- Create: `/Users/bytedance/GolandolandProjects/cli-Agent/internal/store/session_repo.go`
- Create: `/Users/bytedance/GolandolandProjects/cli-Agent/internal/store/turn_repo.go`
- Modify: `/Users/bytedance/GolandolandProjects/cli-Agent/internal/runtime/orchestrator.go`
- Modify: `/Users/bytedance/GolandolandProjects/cli-Agent/internal/app/bootstrap.go`
- Modify: `/Users/bytedance/GolandolandProjects/cli-Agent/internal/cli/chat.go`

- [ ] **Step 1: Define the initial session and turn schema**

Schema should include:
- `sessions(id, title, goal, status, created_at, updated_at)`
- `turns(id, session_id, turn_index, status, user_input, assistant_output, created_at, ended_at)`

- [ ] **Step 2: Implement SQLite bootstrap and migrations**

Create DB initialization code that opens a local sqlite file and applies `001_init.sql`.

- [ ] **Step 3: Implement session and turn repos**

Add repository methods for:
- create session
- get session
- create turn
- complete turn
- list recent turns

- [ ] **Step 4: Update orchestrator to create/append turns**

Expected behavior:
- first `chat` interaction creates a session if missing
- each user input becomes a persisted turn
- assistant output is stored after model reply

- [ ] **Step 5: Surface session ID in CLI output**

The REPL should show the session ID once so the user can resume or inspect later.

- [ ] **Step 6: Verify persistence manually**

Run:
- `go run ./cmd/agent chat`
- send 2 prompts
- inspect sqlite file manually using a DB tool or simple query helper

Expected: session row + two turn rows present

- [ ] **Step 7: Commit session/turn persistence**

```bash
git add migrations/001_init.sql internal/domain/session.go internal/domain/turn.go internal/store/db.go internal/store/session_repo.go internal/store/turn_repo.go internal/runtime/orchestrator.go internal/app/bootstrap.go internal/cli/chat.go
git commit -m "feat: persist sessions and turns"
```

### Task 5: Add message, tool-call, and tool-result recording

**Files:**
- Create: `/Users/bytedance/GolandolandProjects/cli-Agent/internal/domain/message.go`
- Create: `/Users/bytedance/GolandolandProjects/cli-Agent/internal/domain/tool.go`
- Create: `/Users/bytedance/GolandolandProjects/cli-Agent/internal/store/message_repo.go`
- Create: `/Users/bytedance/GolandolandProjects/cli-Agent/internal/store/tool_repo.go`
- Modify: `/Users/bytedance/GolandolandProjects/cli-Agent/migrations/001_init.sql`
- Modify: `/Users/bytedance/GolandolandProjects/cli-Agent/internal/eino/callback_bridge.go` (create if needed here)
- Modify: `/Users/bytedance/GolandolandProjects/cli-Agent/internal/runtime/orchestrator.go`

- [ ] **Step 1: Extend schema with messages/tool records**

Add tables:
- `messages`
- `tool_calls`
- `tool_results`

- [ ] **Step 2: Persist user/assistant messages for each turn**

Store the textual chat transcript explicitly rather than only in the turn row.

- [ ] **Step 3: Add callback/event bridge for tool activity**

As tools arrive later, callback hooks should be able to record tool start/end and outputs without changing outer orchestrator flow.

- [ ] **Step 4: Keep Phase 1 behavior working**

Even before real tools exist, ensure message persistence works and the callback bridge is safe when no tools are used.

- [ ] **Step 5: Commit transcript persistence groundwork**

```bash
git add internal/domain/message.go internal/domain/tool.go internal/store/message_repo.go internal/store/tool_repo.go migrations/001_init.sql internal/runtime/orchestrator.go
if [ -f internal/eino/callback_bridge.go ]; then git add internal/eino/callback_bridge.go; fi
git commit -m "feat: add transcript and tool record persistence"
```

### Task 6: Add the first real Eino tools and task tracker

**Files:**
- Create: `/Users/bytedance/GolandolandProjects/cli-Agent/internal/domain/task.go`
- Create: `/Users/bytedance/GolandolandProjects/cli-Agent/internal/store/task_repo.go`
- Create: `/Users/bytedance/GolandolandProjects/cli-Agent/internal/tools/registry.go`
- Create: `/Users/bytedance/GolandolandProjects/cli-Agent/internal/tools/shell_tool.go`
- Create: `/Users/bytedance/GolandolandProjects/cli-Agent/internal/tools/read_file_tool.go`
- Create: `/Users/bytedance/GolandolandProjects/cli-Agent/internal/tools/write_file_tool.go`
- Create: `/Users/bytedance/GolandolandProjects/cli-Agent/internal/tools/todo_write_tool.go`
- Modify: `/Users/bytedance/GolandolandProjects/cli-Agent/internal/eino/agent_factory.go`
- Modify: `/Users/bytedance/GolandolandProjects/cli-Agent/migrations/001_init.sql`

- [ ] **Step 1: Add task schema and repo**

Create a `tasks` table with basic states: `open`, `running`, `blocked`, `done`.

- [ ] **Step 2: Implement tool registry and register only the minimum safe tools**

Initial set:
- `read_file`
- `write_file`
- `shell`
- `todo_write`

Keep them narrow and explicit.

- [ ] **Step 3: Define tool result output contracts**

Every tool should return structured output, not just free-form text. Reserve an artifact path field for larger outputs.

- [ ] **Step 4: Register tools in the Eino agent factory**

Now move from plain chat AI to a basic tool-using terminal agent.

- [ ] **Step 5: Make `todo_write` update persisted tasks**

This becomes the first long-running task anchor.

- [ ] **Step 6: Run a manual tool-use smoke test**

Run: `go run ./cmd/agent chat`
Prompt it to:
- create a todo list
- read a file
- optionally run a harmless shell command

Expected: tool actions are executed and persisted.

- [ ] **Step 7: Commit the first tool-using runtime**

```bash
git add internal/domain/task.go internal/store/task_repo.go internal/tools/registry.go internal/tools/shell_tool.go internal/tools/read_file_tool.go internal/tools/write_file_tool.go internal/tools/todo_write_tool.go internal/eino/agent_factory.go migrations/001_init.sql
git commit -m "feat: add initial tools and task tracker"
```

### Task 7: Add stop policy so the agent does not end too early

**Files:**
- Create: `/Users/bytedance/GolandolandProjects/cli-Agent/internal/runtime/stop_policy.go`
- Create: `/Users/bytedance/GolandolandProjects/cli-Agent/internal/runtime/progress_tracker.go`
- Create: `/Users/bytedance/GolandolandProjects/cli-Agent/internal/runtime/reminder_builder.go`
- Modify: `/Users/bytedance/GolandolandProjects/cli-Agent/internal/runtime/orchestrator.go`
- Modify: `/Users/bytedance/GolandolandProjects/cli-Agent/internal/store/task_repo.go`

- [ ] **Step 1: Define stop-policy inputs and outputs**

The decision should support:
- `complete`
- `continue`
- `ask_user`
- `stalled`

- [ ] **Step 2: Implement a rule-based first version**

Rules should check:
- open tasks remaining
- recent tool failures
- whether any verification evidence exists
- whether the assistant only asserted completion without proof

- [ ] **Step 3: Add progress tracker helpers**

The progress tracker should summarize tasks and recent evidence for stop-policy evaluation.

- [ ] **Step 4: Update orchestrator to inject runtime reminders when continuation is required**

If stop policy says `continue`, feed a short runtime note back into the next model call rather than ending the session.

- [ ] **Step 5: Manually validate a long-running flow**

Prompt the agent with a task requiring multiple steps and verify it does not stop after a single superficial answer.

- [ ] **Step 6: Commit stop-policy control**

```bash
git add internal/runtime/stop_policy.go internal/runtime/progress_tracker.go internal/runtime/reminder_builder.go internal/runtime/orchestrator.go internal/store/task_repo.go
git commit -m "feat: add stop policy for long-running tasks"
```

### Task 8: Add inspect/status/export and local observability

**Files:**
- Create: `/Users/bytedance/GolandolandProjects/cli-Agent/internal/domain/event.go`
- Create: `/Users/bytedance/GolandolandProjects/cli-Agent/internal/store/event_repo.go`
- Create: `/Users/bytedance/GolandolandProjects/cli-Agent/internal/observe/event_sink.go`
- Create: `/Users/bytedance/GolandolandProjects/cli-Agent/internal/observe/logger.go`
- Create: `/Users/bytedance/GolandolandProjects/cli-Agent/internal/artifact/store.go`
- Create: `/Users/bytedance/GolandolandProjects/cli-Agent/internal/service/inspect_service.go`
- Create: `/Users/bytedance/GolandolandProjects/cli-Agent/internal/service/export_service.go`
- Create: `/Users/bytedance/GolandolandProjects/cli-Agent/internal/cli/status.go`
- Create: `/Users/bytedance/GolandolandProjects/cli-Agent/internal/cli/inspect.go`
- Modify: `/Users/bytedance/GolandolandProjects/cli-Agent/migrations/001_init.sql`
- Modify: `/Users/bytedance/GolandolandProjects/cli-Agent/internal/eino/callback_bridge.go`

- [ ] **Step 1: Add event schema and event sink**

Persist a small set of structured events:
- `turn.started`
- `model.requested`
- `model.completed`
- `tool.started`
- `tool.completed`
- `turn.completed`

- [ ] **Step 2: Add artifact storage for large tool outputs**

Large shell outputs should be written to local files with DB references.

- [ ] **Step 3: Implement `status` command**

Show:
- session status
- recent turn count
- open/running/blocked task summary
- last stop decision if available

- [ ] **Step 4: Implement `inspect` command**

Show:
- recent messages
- recent tools
- recent events

- [ ] **Step 5: Implement transcript/event export**

Support exporting to local JSON or NDJSON files.

- [ ] **Step 6: Commit local observability features**

```bash
git add internal/domain/event.go internal/store/event_repo.go internal/observe/event_sink.go internal/observe/logger.go internal/artifact/store.go internal/service/inspect_service.go internal/service/export_service.go internal/cli/status.go internal/cli/inspect.go migrations/001_init.sql internal/eino/callback_bridge.go
git commit -m "feat: add local observability and inspect commands"
```

## Recommended execution order

```text
1. Task 1: Project skeleton
2. Task 2: Minimal terminal AI via Eino
3. Task 3: Runtime boundary
4. Task 4: Session/turn persistence
5. Task 5: Message/tool persistence groundwork
6. Task 6: First tool-using agent + task tracker
7. Task 7: Stop policy for long-running work
8. Task 8: Inspect/status/export
```

## First checkpoint recommendation

If you want to implement while reviewing, stop after **Task 2** first.
That checkpoint gives you exactly what you asked for as the first milestone:

```text
一个独立 Go 项目骨架
+ 一个可以终端对话的 AI
+ 核心能力尽量由 Eino 提供
+ 尚未引入复杂 runtime/persistence 负担
```

After Task 2, reassess whether to continue straight into persistence or tighten the chat/tool abstractions first.
