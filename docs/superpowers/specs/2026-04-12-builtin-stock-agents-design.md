# Built-in Stock Agents Design

## Goal

Add built-in Agent roles to the CLI so users can start chat sessions with stock-analysis-specific behavior:

- `stock-tech`: stock price technical-analysis assistant
- `stock-fundamental`: stock fundamental and news-analysis assistant
- `stock-sector`: stock sector-analysis assistant

The first version only changes the selected Agent's analysis framework and output requirements. It does not add market-data, news, filing, or sector-data fetching tools.

## Non-Goals

- No external market data integration.
- No built-in financial database, quote API, news API, or announcement API.
- No investment recommendation engine.
- No change to Eino model construction beyond the final system prompt passed into it.
- No database schema change.

## Design Decisions

- **Agent selection is a CLI concern, backed by a small built-in catalog.**
  `agent chat --agent <name>` selects a built-in Agent before application bootstrap.
- **Built-in prompt and custom prompt are composed, not mutually exclusive.**
  The built-in Agent defines the base role. `AGENT_SYSTEM_PROMPT` becomes additional user instructions appended after the built-in prompt.
- **Unknown Agent names fail fast.**
  The CLI should not silently fall back to `default`, because that hides misconfiguration.
- **The first version requires users to provide analysis data.**
  Each stock Agent must state missing input clearly instead of pretending to have current market data.

## CLI Interface

### Chat

```bash
agent chat --agent stock-tech
agent chat --agent tech

agent chat --agent stock-fundamental
agent chat --agent fund

agent chat --agent stock-sector
agent chat --agent sector
```

The default remains unchanged:

```bash
agent chat
```

This is equivalent to:

```bash
agent chat --agent default
```

### Agent Discovery

Add a read-only command:

```bash
agent agents
```

The command prints built-in Agent names, aliases, and descriptions. It must not require model environment variables or open the local SQLite database.

Implementation rule: `agent agents` must call `agentcatalog.List()` directly from the CLI command and must not call `app.LoadConfigFromEnv`, `app.BootstrapLocalApp`, or `app.BootstrapChatApp`.

This command must also bypass any shared root-level initialization hook, helper, or pre-run path that loads environment config, validates model settings, opens SQLite, or creates application dependencies.

Output order must be stable:

1. `default`
2. `stock-tech`
3. `stock-fundamental`
4. `stock-sector`

Output format:

```text
default                 aliases: -             general terminal AI assistant
stock-tech              aliases: tech          stock price technical-analysis assistant
stock-fundamental       aliases: fund          stock fundamental and news-analysis assistant
stock-sector            aliases: sector        stock sector-analysis assistant
```

### Error Behavior

```bash
agent chat --agent unknown
```

returns an error that includes the unknown name and available Agent names or aliases.

## Configuration Semantics

`--agent` selects the built-in base role.

`AGENT_SYSTEM_PROMPT` remains supported, but its meaning becomes additional instructions appended to the selected built-in Agent prompt. It must only contain the user-provided environment variable value. If the user does not set `AGENT_SYSTEM_PROMPT`, the config value for additional instructions must be empty.

The default simple Agent still exists. If the user neither passes `--agent` nor sets any additional prompt, the CLI resolves to the built-in `default` Agent and uses its prompt.

Final system prompt:

```text
<built-in Agent system prompt>

Additional user instructions:
<AGENT_SYSTEM_PROMPT>
```

If `AGENT_SYSTEM_PROMPT` is empty, the final system prompt is only the built-in Agent prompt.

`LoadConfigFromEnv()` must not default `AGENT_SYSTEM_PROMPT` to the default assistant prompt. The default prompt's only source of truth is the built-in `default` Agent.

`agent config env` should continue to print `AGENT_SYSTEM_PROMPT`, but describe it as optional additional instructions rather than the whole system prompt.

The prompt-related part of the template should be:

```bash
# Optional: appended after the selected built-in Agent prompt.
export AGENT_SYSTEM_PROMPT='Always answer in concise Chinese and call out missing data.'
```

## Built-in Agents

### `default`

Aliases: none.

Description: general terminal AI assistant.

System prompt source of truth:

```text
You are a helpful terminal AI assistant.
```

Behavior: preserves the current default assistant behavior by moving the existing `app.DefaultSystemPrompt` value into the built-in Agent catalog or by referencing the same constant from the catalog. There must be only one source of truth for the default prompt after implementation.

### `stock-tech`

Aliases: `tech`.

Description: stock price technical-analysis assistant.

Responsibilities:

- Analyze price action, volume, trend, moving averages, chart patterns, support, resistance, and risk levels.
- Ask for missing market data when needed.
- Avoid judging company quality or long-term business value.
- Avoid presenting technical patterns as certain predictions.

Preferred missing-data request:

- Ticker or stock name.
- Timeframe.
- Recent K-line or OHLCV data.
- Moving averages, volume, or indicator details if the user has them.

### `stock-fundamental`

Aliases: `fund`.

Description: stock fundamental and news-analysis assistant.

Responsibilities:

- Analyze business model, financial quality, valuation, announcements, news catalysts, and risk events.
- Ask for missing company, financial, announcement, or news data when needed.
- Avoid K-line timing analysis unless the user explicitly provides it as context.

Preferred missing-data request:

- Ticker or company name.
- Financial statement summary.
- Valuation metrics.
- Announcement or news text or summary.
- User's analysis horizon.

### `stock-sector`

Aliases: `sector`.

Description: stock sector-analysis assistant.

Responsibilities:

- Analyze sector strength, industry cycle, capital diffusion, leaders and followers, supply chain relationships, policy drivers, and event catalysts.
- Ask for missing sector or constituent-stock data when needed.
- Avoid equating sector strength with direct individual-stock buy or sell advice.

Preferred missing-data request:

- Sector name.
- Sector index trend.
- Constituent-stock performance.
- Turnover, volume, or fund-flow context if available.
- Policy or event background.

## Shared Stock-Agent Output Rules

All stock Agents should:

- State that analysis is based on information provided by the user.
- Separate facts, inferences, and uncertainty.
- Avoid guaranteed return claims.
- Include risks and missing data.
- Use Chinese by default.
- Keep conclusions concise and structured.

## Code Structure

Add a small catalog package:

```text
internal/agentcatalog/
  catalog.go
```

Core type:

```go
type BuiltinAgent struct {
    Name         string
    Aliases      []string
    Description  string
    SystemPrompt string
}
```

Core functions:

```go
func List() []BuiltinAgent
func Resolve(name string) (BuiltinAgent, error)
func ComposeSystemPrompt(agent BuiltinAgent, extra string) string
```

`Resolve` should accept canonical names and aliases. Canonical names and aliases use the same normalization rule: trim surrounding spaces, then compare case-insensitively. For example, `TECH`, ` tech `, and `tech` all resolve to `stock-tech`.

`ComposeSystemPrompt` should trim both inputs and only add the additional-instructions section when `extra` is not empty.

## Data Flow

```text
agent chat --agent tech
  -> Cobra reads --agent
  -> app.LoadConfigFromEnv()
  -> agentcatalog.Resolve("tech")
  -> agentcatalog.ComposeSystemPrompt(resolved, cfg.SystemPrompt)
  -> cfg.AgentName = resolved.Name
  -> cfg.SystemPrompt = composed prompt
  -> app.BootstrapChatApp()
  -> eino.NewAgent() receives final system prompt
```

`agent agents` only calls `agentcatalog.List()` and renders local metadata. It must bypass config loading, root-level initialization hooks, and all app bootstrap paths.

## Config Model Change

Extend `app.Config` with an optional selected Agent name:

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

`AgentName` is runtime metadata for observability and future use. It is not required by Eino.

## Error Handling

- Empty `--agent`: resolve to `default`.
- Unknown `--agent`: return an error with available names and aliases.
- Empty `AGENT_SYSTEM_PROMPT`: do not add an additional-instructions block.
- Catalog key collision: every normalized canonical name and alias must be unique across the whole catalog, including alias-vs-name collisions. Treat any collision as a catalog construction error. Tests or validation should catch it.
- Whitespace around names and prompts: trim before use.

## Files Expected To Change

| File | Change |
|------|--------|
| `internal/agentcatalog/catalog.go` | Add built-in Agent catalog, resolver, and prompt composer |
| `internal/app/config.go` | Add `AgentName`; update default prompt semantics if needed |
| `internal/cli/chat.go` | Add `--agent` flag and resolve selected Agent before bootstrap |
| `internal/cli/root.go` | Add `agents` command and update `config env` text |
| `README.md` | Document built-in Agents and prompt composition |

No changes are expected in `internal/eino`, `internal/runtime`, migrations, or tool implementations.

## Verification

Do not use `go build` or `go test` for this repository unless the user explicitly asks.

Use:

```bash
gofmt -w internal/agentcatalog/catalog.go internal/app/config.go internal/cli/chat.go internal/cli/root.go
go vet ./...
go run ./cmd/agent agents
go run ./cmd/agent chat --agent unknown
```

Manual chat startup can be checked with a valid model environment:

```bash
go run ./cmd/agent chat --agent tech
```

The implementation is acceptable when:

- `agent agents` lists `default`, `stock-tech`, `stock-fundamental`, and `stock-sector`.
- Full names and aliases resolve correctly.
- Unknown Agent names fail fast.
- `AGENT_SYSTEM_PROMPT` is appended as additional instructions.
- Existing `agent chat` behavior still starts with the default Agent.
