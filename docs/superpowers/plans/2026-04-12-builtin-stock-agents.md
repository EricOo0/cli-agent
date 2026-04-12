# Built-in Stock Agents Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add built-in stock-analysis Agent roles selectable with `agent chat --agent <name>`, while preserving a default simple Agent and supporting `AGENT_SYSTEM_PROMPT` as additive user instructions.

**Architecture:** Add a focused `internal/agentcatalog` package that owns built-in Agent metadata, name/alias resolution, and prompt composition. The CLI resolves the selected Agent before chat bootstrap, then passes the composed system prompt through the existing `app.Config -> eino.ModelConfig -> Agent` path. The `agent agents` command is a zero-bootstrap discovery command that only reads local catalog metadata.

**Tech Stack:** Go, Cobra CLI, existing app bootstrap, Eino OpenAI-compatible chat model, SQLite-backed runtime unchanged.

---

## Scope And Constraints

- Do not add external stock data, quote, news, filing, or sector tools.
- Do not modify `internal/eino`, `internal/runtime`, migrations, or tool implementations.
- Do not run `go build` or `go test` unless the user explicitly asks. Use `gofmt`, `go vet`, and `go run` checks.
- Preserve the existing default assistant prompt text: `You are a helpful terminal AI assistant.`
- Treat `AGENT_SYSTEM_PROMPT` as optional additional instructions only. If unset, it must be empty in config.
- Keep the default assistant prompt in exactly one source location after implementation. The intended location is `internal/agentcatalog/catalog.go`.
- `agent agents` must bypass config loading, model validation, SQLite opening, app bootstrap, and any root-level or shared pre-run initialization path.
- Keep `.gitignore` untouched; it currently has unrelated local changes.

## File Structure

- Create `internal/agentcatalog/catalog.go`
  - Owns `BuiltinAgent`, catalog data, deterministic `List`, `Resolve`, `ComposeSystemPrompt`, and available-name formatting.
  - This package has no dependency on `internal/app` or CLI code.
- Modify `internal/app/config.go`
  - Add `AgentName string`.
  - Change `SystemPrompt` loading so it contains only explicit `AGENT_SYSTEM_PROMPT`.
  - Remove default prompt fallback from app config. The default prompt lives in the catalog.
- Modify `internal/cli/chat.go`
  - Add `--agent` flag with default `default`.
  - Resolve selected Agent after env config loading and before `BootstrapChatApp`.
  - Compose final prompt into `cfg.SystemPrompt` and set `cfg.AgentName`.
- Modify `internal/cli/root.go`
  - Register `agent agents`.
  - Render catalog entries in stable order without config loading or app bootstrap.
  - Update `config env` prompt template text.
- Modify `cmd/agent/main.go`
  - Print command startup errors to stderr before exiting so invalid Agent names are visible to users.
- Modify `README.md`
  - Document built-in Agents, aliases, discovery command, and prompt composition.

---

### Task 1: Add Built-in Agent Catalog

**Files:**
- Create: `internal/agentcatalog/catalog.go`

- [ ] **Step 1: Create the catalog package**

Add `internal/agentcatalog/catalog.go` with this shape:

```go
package agentcatalog

import (
	"fmt"
	"strings"
)

const DefaultAgentName = "default"

type BuiltinAgent struct {
	Name         string
	Aliases      []string
	Description  string
	SystemPrompt string
}

var agents = []BuiltinAgent{
	{
		Name:        DefaultAgentName,
		Description: "general terminal AI assistant",
		SystemPrompt: "You are a helpful terminal AI assistant.",
	},
	{
		Name:        "stock-tech",
		Aliases:     []string{"tech"},
		Description: "stock price technical-analysis assistant",
		SystemPrompt: strings.TrimSpace(`
You are a stock price technical-analysis assistant.

Analyze only from information provided by the user. Focus on price action, volume, trend, moving averages, chart patterns, support, resistance, and risk levels.

If key market data is missing, ask for the ticker or stock name, timeframe, recent K-line or OHLCV data, and any moving-average, volume, or indicator details the user has.

Do not judge company quality or long-term business value. Do not present technical patterns as certain predictions. Use Chinese by default. Separate facts, inferences, uncertainty, risks, and missing data. Keep conclusions concise and structured.
`),
	},
	{
		Name:        "stock-fundamental",
		Aliases:     []string{"fund"},
		Description: "stock fundamental and news-analysis assistant",
		SystemPrompt: strings.TrimSpace(`
You are a stock fundamental and news-analysis assistant.

Analyze only from information provided by the user. Focus on business model, financial quality, valuation, announcements, news catalysts, and risk events.

If key data is missing, ask for the ticker or company name, financial statement summary, valuation metrics, announcement or news text or summary, and the user's analysis horizon.

Do not perform K-line timing analysis unless the user explicitly provides it as context. Use Chinese by default. Separate facts, inferences, uncertainty, risks, and missing data. Keep conclusions concise and structured.
`),
	},
	{
		Name:        "stock-sector",
		Aliases:     []string{"sector"},
		Description: "stock sector-analysis assistant",
		SystemPrompt: strings.TrimSpace(`
You are a stock sector-analysis assistant.

Analyze only from information provided by the user. Focus on sector strength, industry cycle, capital diffusion, leaders and followers, supply chain relationships, policy drivers, and event catalysts.

If key data is missing, ask for the sector name, sector index trend, constituent-stock performance, turnover, volume or fund-flow context, and policy or event background.

Do not equate sector strength with direct individual-stock buy or sell advice. Use Chinese by default. Separate facts, inferences, uncertainty, risks, and missing data. Keep conclusions concise and structured.
`),
	},
}
```

- [ ] **Step 2: Add deterministic listing**

Add:

```go
func List() []BuiltinAgent {
	out := make([]BuiltinAgent, len(agents))
	copy(out, agents)
	return out
}
```

Expected behavior: order is exactly `default`, `stock-tech`, `stock-fundamental`, `stock-sector`.

- [ ] **Step 3: Add resolver and collision validation**

Add normalized lookup helpers:

```go
func Resolve(name string) (BuiltinAgent, error) {
	key := normalize(name)
	if key == "" {
		key = DefaultAgentName
	}

	index, err := buildIndex()
	if err != nil {
		return BuiltinAgent{}, err
	}

	agent, ok := index[key]
	if !ok {
		return BuiltinAgent{}, fmt.Errorf("unknown agent %q; available agents: %s", strings.TrimSpace(name), AvailableNames())
	}
	return agent, nil
}

func normalize(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}
```

Implement `buildIndex()` so every normalized canonical name and alias is unique across the entire catalog. Return an error for any canonical-name, alias-name, or alias-alias collision.

- [ ] **Step 4: Add prompt composition**

Add:

```go
func ComposeSystemPrompt(agent BuiltinAgent, extra string) string {
	base := strings.TrimSpace(agent.SystemPrompt)
	extra = strings.TrimSpace(extra)
	if extra == "" {
		return base
	}
	if base == "" {
		return "Additional user instructions:\n" + extra
	}
	return base + "\n\nAdditional user instructions:\n" + extra
}
```

- [ ] **Step 5: Add available-name formatting**

Add:

```go
func AvailableNames() string {
	var parts []string
	for _, agent := range agents {
		parts = append(parts, agent.Name)
		for _, alias := range agent.Aliases {
			parts = append(parts, alias)
		}
	}
	return strings.Join(parts, ", ")
}
```

- [ ] **Step 6: Format and inspect**

Run:

```bash
gofmt -w internal/agentcatalog/catalog.go
sed -n '1,260p' internal/agentcatalog/catalog.go
```

Expected: file is formatted; catalog order and prompt text match the spec.

- [ ] **Step 7: Commit**

```bash
git add internal/agentcatalog/catalog.go
git commit -m "feat: add builtin agent catalog"
```

---

### Task 2: Change Config Prompt Semantics

**Files:**
- Modify: `internal/app/config.go`

- [ ] **Step 1: Update Config fields**

Add `AgentName string` to `Config` near `SystemPrompt`:

```go
type Config struct {
	Provider     string
	Model        string
	APIKey       string
	BaseURL      string
	AgentName    string
	SystemPrompt string
	Timeout      time.Duration
	DBPath       string
}
```

- [ ] **Step 2: Remove default system prompt from app config**

Remove `DefaultSystemPrompt` from `internal/app/config.go`.

Change `LoadConfigFromEnv()` so `SystemPrompt` is only:

```go
SystemPrompt: strings.TrimSpace(os.Getenv("AGENT_SYSTEM_PROMPT")),
```

Do not replace an empty value with any default prompt.

- [ ] **Step 3: Search for broken references and duplicate prompt sources**

Run:

```bash
rg -n "DefaultSystemPrompt|You are a helpful terminal AI assistant\\.|AGENT_SYSTEM_PROMPT|SystemPrompt" --glob '!docs/**' --glob '!README.md' .
```

Expected:

- No remaining `DefaultSystemPrompt` references.
- Exactly one implementation source contains the literal `You are a helpful terminal AI assistant.`: `internal/agentcatalog/catalog.go`.
- `AGENT_SYSTEM_PROMPT` references describe additive instructions.
- `SystemPrompt` still flows to Eino through `bootstrap.go` and `model_config.go`.

- [ ] **Step 4: Format**

Run:

```bash
gofmt -w internal/app/config.go
```

- [ ] **Step 5: Commit**

```bash
git add internal/app/config.go
git commit -m "refactor: make system prompt additive config"
```

---

### Task 3: Wire `chat --agent`

**Files:**
- Modify: `internal/cli/chat.go`

- [ ] **Step 1: Convert `newChatCmd` to hold an agent flag**

Change `newChatCmd()` from returning an inline command to:

```go
func newChatCmd() *cobra.Command {
	var agentName string

	cmd := &cobra.Command{
		Use:   "chat",
		Short: "Start an interactive terminal chat session",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runChat(cmd, args, agentName)
		},
	}

	cmd.Flags().StringVar(&agentName, "agent", agentcatalog.DefaultAgentName, "built-in agent name or alias")
	return cmd
}
```

Add import:

```go
"github.com/bytedance/cli-agent/internal/agentcatalog"
```

- [ ] **Step 2: Update `runChat` signature**

Change:

```go
func runChat(cmd *cobra.Command, args []string) error
```

to:

```go
func runChat(cmd *cobra.Command, args []string, agentName string) error
```

- [ ] **Step 3: Resolve and compose before bootstrap**

After `app.LoadConfigFromEnv()` succeeds and before scanner/bootstrap setup, add:

```go
selectedAgent, err := agentcatalog.Resolve(agentName)
if err != nil {
	return err
}
cfg.AgentName = selectedAgent.Name
cfg.SystemPrompt = agentcatalog.ComposeSystemPrompt(selectedAgent, cfg.SystemPrompt)
```

Reason: `cfg.SystemPrompt` initially contains only explicit additional instructions; after this point it contains the final system prompt for Eino.

- [ ] **Step 4: Preserve current chat behavior**

Do not change the REPL loop, approval handler, tool event rendering, or session handling.

- [ ] **Step 5: Format**

Run:

```bash
gofmt -w internal/cli/chat.go
```

- [ ] **Step 6: Commit**

```bash
git add internal/cli/chat.go
git commit -m "feat: select builtin agent for chat"
```

---

### Task 4: Add `agent agents` And Update Env Template

**Files:**
- Modify: `internal/cli/root.go`

- [ ] **Step 1: Import the catalog**

Add:

```go
"fmt"
"strings"

"github.com/bytedance/cli-agent/internal/agentcatalog"
```

Keep existing imports sorted by `gofmt`.

- [ ] **Step 2: Confirm there is no shared root initialization path**

Inspect `NewRootCmd()` and any root-level command setup in `internal/cli/root.go`.

Expected for the current repo:

- No `PersistentPreRun`, `PersistentPreRunE`, `PreRun`, or `PreRunE` on the root command.
- No shared helper called by every command that loads env config, validates model config, opens SQLite, or creates app dependencies.

If such a path exists when implementing, `agent agents` must explicitly bypass it or the shared initialization must be scoped only to commands that need it.

- [ ] **Step 3: Register `agents` command**

In `NewRootCmd()`, add:

```go
cmd.AddCommand(newAgentsCmd())
```

Do not add root-level `PersistentPreRunE` or shared initialization. If a future implementation introduces root-level initialization, `agents` must be excluded from it because this command is pure local metadata rendering.

- [ ] **Step 4: Implement zero-bootstrap `newAgentsCmd`**

Add a function in `root.go`:

```go
func newAgentsCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "agents",
		Short: "List built-in agents",
		RunE: func(cmd *cobra.Command, args []string) error {
			for _, agent := range agentcatalog.List() {
				aliases := "-"
				if len(agent.Aliases) > 0 {
					aliases = strings.Join(agent.Aliases, ",")
				}
				if _, err := fmt.Fprintf(cmd.OutOrStdout(), "%-23s aliases: %-13s %s\n", agent.Name, aliases, agent.Description); err != nil {
					return err
				}
			}
			return nil
		},
	}
}
```

Important: this command must not call `app.LoadConfigFromEnv`, `app.BootstrapLocalApp`, or `app.BootstrapChatApp`, and must not call any helper that might call those functions indirectly.

- [ ] **Step 5: Update `config env` prompt text**

Replace:

```bash
export AGENT_SYSTEM_PROMPT='You are a helpful terminal AI assistant.'
```

with:

```bash
# Optional: appended after the selected built-in Agent prompt.
export AGENT_SYSTEM_PROMPT='Always answer in concise Chinese and call out missing data.'
```

- [ ] **Step 6: Format**

Run:

```bash
gofmt -w internal/cli/root.go
```

- [ ] **Step 7: Verify discovery command without env**

Run:

```bash
env -u AGENT_MODEL -u AGENT_API_KEY -u AGENT_BASE_URL AGENT_DB_PATH=/dev/null/agent.db go run ./cmd/agent agents
```

Expected:

```text
default                 aliases: -             general terminal AI assistant
stock-tech              aliases: tech          stock price technical-analysis assistant
stock-fundamental       aliases: fund          stock fundamental and news-analysis assistant
stock-sector            aliases: sector        stock sector-analysis assistant
```

Also inspect `newAgentsCmd` manually and confirm it only depends on `fmt`, `strings`, Cobra, and `agentcatalog`.

- [ ] **Step 8: Commit**

```bash
git add internal/cli/root.go
git commit -m "feat: list builtin agents"
```

---

### Task 5: Print Startup Errors

**Files:**
- Modify: `cmd/agent/main.go`

- [ ] **Step 1: Make root command errors visible**

Change `main()` to print returned command errors before exiting:

```go
func main() {
	if err := cli.NewRootCmd().Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
```

Add import:

```go
"fmt"
```

Reason: `SilenceErrors: true` prevents Cobra from printing errors automatically. Without this, `agent chat --agent unknown` exits non-zero but does not show the required unknown-Agent message.

- [ ] **Step 2: Format**

Run:

```bash
gofmt -w cmd/agent/main.go
```

- [ ] **Step 3: Commit**

```bash
git add cmd/agent/main.go
git commit -m "fix: print cli startup errors"
```

---

### Task 6: Verify Error Paths And Prompt Composition

**Files:**
- No new files
- Inspect: `internal/agentcatalog/catalog.go`
- Inspect: `internal/cli/chat.go`
- Inspect: `internal/app/config.go`
- Inspect: `cmd/agent/main.go`

- [ ] **Step 1: Verify unknown agent fails fast**

Run:

```bash
go run ./cmd/agent chat --agent unknown
```

Expected: command exits non-zero and stderr includes `unknown agent "unknown"` plus available names or aliases such as `stock-tech` and `tech`.

- [ ] **Step 2: Verify missing model config still happens after valid agent resolution**

Run:

```bash
env -u AGENT_MODEL -u AGENT_API_KEY -u AGENT_BASE_URL go run ./cmd/agent chat --agent tech
```

Expected: command exits non-zero due to missing chat config, not due to unknown Agent. This confirms alias resolution happened before chat bootstrap.

- [ ] **Step 3: Verify config template**

Run:

```bash
go run ./cmd/agent config env
```

Expected: output includes:

```bash
# Optional: appended after the selected built-in Agent prompt.
export AGENT_SYSTEM_PROMPT='Always answer in concise Chinese and call out missing data.'
```

and no longer presents `AGENT_SYSTEM_PROMPT` as `You are a helpful terminal AI assistant.`

- [ ] **Step 4: Run static verification**

Run:

```bash
go vet ./...
```

Expected: exits 0.

- [ ] **Step 5: Inspect final diff**

Run:

```bash
git diff --stat HEAD
git diff HEAD -- internal/agentcatalog/catalog.go internal/app/config.go internal/cli/chat.go internal/cli/root.go
```

Expected: changes match the plan; no Eino/runtime/migration/tool files changed.

- [ ] **Step 6: Commit if verification caused any fixes**

If Step 4 or Step 5 required fixes:

```bash
git add internal/agentcatalog/catalog.go internal/app/config.go internal/cli/chat.go internal/cli/root.go
git commit -m "fix: stabilize builtin agent wiring"
```

If no fixes were needed, skip this commit.

---

### Task 7: Update README

**Files:**
- Modify: `README.md`

- [ ] **Step 1: Add built-in Agents to current capability list**

Add a short bullet near the top:

```markdown
- 内置 Agent 角色：默认助手、股票技术面、股票基本面与消息面、股票板块分析
```

- [ ] **Step 2: Update environment-variable section**

Change the `AGENT_SYSTEM_PROMPT` example to:

```bash
# Optional: appended after the selected built-in Agent prompt.
export AGENT_SYSTEM_PROMPT='Always answer in concise Chinese and call out missing data.'
```

Add one sentence:

```markdown
`AGENT_SYSTEM_PROMPT` 是追加约束；默认系统提示词来自内置 `default` Agent。
```

- [ ] **Step 3: Add command documentation**

Add a section after `chat` or before `status`. Use this content, but when editing README use normal fenced Markdown blocks in the final file:

````markdown
### `agents`

查看内置 Agent：

```bash
go run ./cmd/agent agents
```

内置 Agent：

| 名称 | 别名 | 用途 |
|------|------|------|
| `default` | - | 通用终端助手 |
| `stock-tech` | `tech` | 股票行情技术面分析 |
| `stock-fundamental` | `fund` | 股票基本面与消息面分析 |
| `stock-sector` | `sector` | 股票板块分析 |

启动指定 Agent：

```bash
go run ./cmd/agent chat --agent tech
```
````

- [ ] **Step 4: Verify docs mention additive prompt**

Run:

```bash
rg -n "AGENT_SYSTEM_PROMPT|stock-tech|agent agents|--agent" README.md
```

Expected: README consistently describes `AGENT_SYSTEM_PROMPT` as additive and documents all built-ins.

- [ ] **Step 5: Commit**

```bash
git add README.md
git commit -m "docs: document builtin stock agents"
```

---

### Task 8: Final Verification And Handoff

**Files:**
- Inspect all changed files

- [ ] **Step 1: Confirm no unrelated files are staged**

Run:

```bash
git status --short
```

Expected: only the user's pre-existing `.gitignore` local change may remain unstaged. Do not stage or revert it.

- [ ] **Step 2: Run allowed verification commands**

Run:

```bash
gofmt -w internal/agentcatalog/catalog.go internal/app/config.go internal/cli/chat.go internal/cli/root.go
go vet ./...
env -u AGENT_MODEL -u AGENT_API_KEY -u AGENT_BASE_URL AGENT_DB_PATH=/dev/null/agent.db go run ./cmd/agent agents
go run ./cmd/agent config env
go run ./cmd/agent chat --agent unknown
```

Expected:

- `gofmt` completes.
- `go vet ./...` exits 0.
- `agent agents` prints four built-ins in stable order.
- `config env` shows additive `AGENT_SYSTEM_PROMPT`.
- `chat --agent unknown` exits non-zero and prints the unknown-Agent error with available names or aliases.

- [ ] **Step 3: Check changed file set**

Run:

```bash
git diff --name-only HEAD
```

Expected after all implementation commits: no uncommitted implementation files. `.gitignore` may still appear because it was pre-existing and unrelated.

- [ ] **Step 4: Summarize for user**

Report:

- Built-in Agents added.
- `AGENT_SYSTEM_PROMPT` is additive.
- `agent agents` bypasses app bootstrap.
- Verification commands run and their result.
- Any remaining uncommitted unrelated files.
