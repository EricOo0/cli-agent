# Project Skills Loading Design

## Goal

Add Codex-style project skills to `cli-agent` so Agents can discover and load skill instructions from a project-local `./skills` directory.

First version scope:

- Scan standard `SKILL.md` directories under `./skills`.
- Expose model tools for skill discovery and loading:
  - `skills_list`
  - `skills_search`
  - `skill_load`
- Inject a small summary of the first 5 skills into the system prompt.
- Add CLI debugging commands:
  - `agent skills list`
  - `agent skills search <query>`
  - `agent skills show <name>`

This version does not auto-register skill scripts as Eino tools. Skill scripts can still be run through the existing `shell` tool after a skill's instructions are loaded, so current shell approval rules continue to apply.

## Non-Goals

- No executable tool manifest format.
- No automatic registration of scripts under `skills/*/scripts` as model tools.
- No global skills directory.
- No remote skill registry or installer.
- No semantic embeddings or external search service.
- No database schema changes.
- No changes to Eino runtime beyond registering new tools and adding a system prompt snippet.

## Skill Directory Contract

Only project-local skills are supported:

```text
skills/
  skill-name/
    SKILL.md
    scripts/
    references/
    assets/
```

`SKILL.md` must use standard YAML frontmatter:

```markdown
---
name: stock-research
description: 用于股票研究、行情分析、财报解读时触发
---

# Stock Research

具体使用说明...
```

Required metadata:

- `name`
- `description`

Both values must be YAML scalar strings after parsing and must be non-empty after trimming. Non-string YAML types such as arrays, maps, booleans, or numbers make the skill invalid. `name` must be a single-line scalar string; any newline in the parsed `name` value makes the skill invalid. Block scalar strings are allowed for `description` if the final trimmed value is non-empty.

Parsing rules:

- Allow a UTF-8 BOM before the opening frontmatter delimiter.
- Allow blank lines before the opening frontmatter delimiter.
- Frontmatter starts at the first non-blank line and must be `---`.
- Frontmatter ends at the next line that is exactly `---`.
- Duplicate `name` or `description` keys make the skill invalid.

Optional directories:

- `scripts/`: executable helper scripts. Not auto-executed and not auto-registered as tools.
- `references/`: additional docs that the Agent may read with `read_file`.
- `assets/`: output resources or templates. Not read automatically.

The scanner should ignore any extra frontmatter fields. This keeps the first version compatible with the standard skill protocol and avoids project-specific extensions such as `priority`.

## Startup Behavior

`agent chat` scans skills once during chat bootstrap:

```text
agent chat
  -> app.LoadConfigFromEnv()
  -> agentcatalog.Resolve/ComposeSystemPrompt()
  -> app.BootstrapChatApp(cfg)
      -> workspaceRoot = os.Getwd()
      -> skills.Scan(workspaceRoot)
      -> skills.BuildIndex()
      -> append skills prompt snippet to model system prompt
      -> register read/write/edit/shell/todo tools
      -> register skills_list/skills_search/skill_load
      -> Eino BindTools()
```

Other commands must not scan skills unless they are explicitly skill commands:

- `status`: no scan
- `inspect`: no scan
- `export`: no scan
- `agents`: no scan
- `config env`: no scan

Skill debugging commands scan skills because their only purpose is to inspect the local skills directory:

- `agent skills list`
- `agent skills search <query>`
- `agent skills show <name>`

## Prompt Injection

After the selected built-in Agent prompt and optional `AGENT_SYSTEM_PROMPT` have been composed, chat bootstrap appends a short skills snippet if at least one valid skill exists.

Only the first 5 valid skills are injected. Selection is deterministic:

1. Normalize each valid skill name with trim + lower-case.
2. Sort ascending by normalized name.
3. Take the first 5.

Prompt snippet:

```text
Skill usage:
Project skills are available under ./skills.
A short list of visible skills:
- stock-research: 用于股票研究、行情分析、财报解读时触发
- ...

For domain-specific procedures or bundled scripts/references, use skills_list or skills_search to discover relevant skills, then use skill_load before relying on a skill's instructions. Do not assume a skill's full instructions until loaded.
```

If more than 5 valid skills exist, add:

```text
More skills are available. Use skills_list or skills_search to inspect them.
```

If no valid skills exist, do not add this snippet.

## Scanning And Indexing Rules

Root:

- Use the current workspace root from `os.Getwd()`, same as existing file and shell tools.
- Only scan `workspaceRoot/skills`.

Directory handling:

- Missing `skills/`: valid empty index.
- `skills/*/SKILL.md` missing: ignore that child directory.
- Do not recurse for skill roots. Only immediate children of `skills/` are skill candidates.

Metadata handling:

- Unreadable `SKILL.md`, permission errors, partial reads, or other filesystem read failures: invalid skill diagnostic.
- Missing YAML frontmatter: invalid skill.
- Invalid YAML frontmatter: invalid skill.
- Missing `name`: invalid skill.
- Missing `description`: invalid skill.
- Non-string `name` or `description`: invalid skill.
- Multiline `name`: invalid skill.
- Duplicate `name` or `description` frontmatter keys: invalid skill.
- Empty `name` or `description` after trim: invalid skill.
- Duplicate normalized `name`: all skills with that normalized name are invalid.

Name normalization:

- trim surrounding spaces
- lower-case for matching and sorting
- preserve the trimmed metadata `name` for display

Display rule:

- `skills_list`, `skills_search`, `skill_load`, prompt snippets, and CLI outputs show the trimmed metadata `name`, not the normalized lower-case key.
- `skill_load` lookup remains case-insensitive against the normalized key.

Diagnostics:

- Invalid skills do not prevent chat startup.
- Invalid skills are not returned as valid search/list/load results.
- `skills_list` and `agent skills list` always include diagnostics when any invalid skill exists.
- `skills_search` and `agent skills search` include diagnostics when invalid skills exist, because failed discovery can be relevant to search misses.
- Successful `skill_load` and `agent skills show` do not include unrelated diagnostics.
- Failed `skill_load` and failed `agent skills show` include available valid skill names and diagnostics.

Diagnostics emission matrix:

| Operation | Success with valid results | No match / empty list | Unknown skill | Invalid skills exist |
|-----------|----------------------------|------------------------|---------------|----------------------|
| `skills_list` / `agent skills list` | Include diagnostics section only if invalid skills exist | Include diagnostics section only if invalid skills exist | N/A | Yes |
| `skills_search` / `agent skills search` | Include diagnostics section only if invalid skills exist | Include diagnostics section only if invalid skills exist | N/A | Yes |
| `skill_load` / `agent skills show` | Do not include unrelated invalid-skill diagnostics | N/A | Include available valid skills and diagnostics if any invalid skills exist | Only on failure |
| `skill_load` resource traversal | Include resource diagnostics in the successful load output if resource listing had errors | N/A | N/A | N/A |

## Model Tools

### `skills_list`

Permission: `auto`.

Input: none.

Returns all valid skills sorted by normalized name, up to 50 entries:

```text
Skills:
1. stock-research
   path: skills/stock-research/SKILL.md
   description: 用于股票研究、行情分析、财报解读时触发

Diagnostics:
- invalid skill skills/broken/SKILL.md: missing description
```

If more than 50 valid skills exist, return the first 50 and include:

```text
More skills exist. Use skills_search with a query to narrow results.
```

### `skills_search`

Permission: `auto`.

Input:

```json
{
  "query": "股票 财报"
}
```

Matching:

- Trim the query before matching.
- Split query by whitespace.
- Match case-insensitively against `name + description`.
- Score by number of query terms matched.
- If the trimmed query is empty, behave like `skills_list` but cap at 10 entries.
- Sort by score descending, then normalized name ascending.
- Return up to 10 entries.

Returns:

```text
skills_search results for: 股票 财报

1. stock-research
   path: skills/stock-research/SKILL.md
   description: 用于股票研究、行情分析、财报解读时触发

Diagnostics:
- invalid skill skills/broken/SKILL.md: missing description
```

No match is not an error. Return:

```text
No matching skills found for: <query>
Use skills_list to inspect all available skills.
```

If invalid skills exist, append the same diagnostics section used by successful `skills_search` output.

### `skill_load`

Permission: `auto`.

Input:

```json
{
  "name": "stock-research"
}
```

Behavior:

- Match skill name case-insensitively after trim.
- Return the full `SKILL.md` content.
- List resources under `scripts/`, `references/`, and `assets/`.
- Do not read resource contents.
- Do not execute scripts.

Content size limit:

- `SKILL.md` content returned by `skill_load` is capped at 64 KiB.
- If the file is larger, return the first 64 KiB and append:

```text
[truncated: SKILL.md exceeds 65536 bytes; use read_file on <path> for targeted follow-up]
```

- The scanner may still parse metadata from files larger than 64 KiB, but `skill_load` output must be capped.

Resource listing:

- Paths are relative to workspace root.
- Recursively list files under `scripts/`, `references/`, and `assets/`.
- Cap at 50 resource paths.
- If more exist, include a truncation note.
- Do not follow symlinked directories.
- Ignore symlinked files whose resolved path is outside `workspaceRoot/skills`.
- Track visited real directories during traversal to prevent cycles.
- Any resource traversal error becomes a resource diagnostics line in `skill_load` output, not a process error.

Returns:

```text
# Skill: stock-research
Path: skills/stock-research/SKILL.md

<full SKILL.md content>

Resources:
- skills/stock-research/scripts/query.py
- skills/stock-research/references/schema.md
- skills/stock-research/assets/template.xlsx
```

If the skill does not exist:

```text
skill_load failed: unknown skill "foo"; available skills: stock-research, ...
```

## Tool Permissions And Safety

Add default tool permissions:

```text
skills_list   auto
skills_search auto
skill_load    auto
```

Reason:

- They only read project-local skill metadata or `SKILL.md`.
- They do not execute scripts.
- They do not write files.
- They do not access network.

Safety rules:

- Scanner and loader must stay inside `workspaceRoot/skills`.
- Returned paths must be relative to workspace root.
- Ignore symlinked skill roots or resource files that resolve outside `workspaceRoot/skills`.
- `skill_load` reads only `SKILL.md`; resource contents require existing `read_file`.
- Any script execution must happen through existing `shell`, which is already `confirm`.

## CLI Commands

Add:

```bash
agent skills list
agent skills search <query>
agent skills show <name>
```

Behavior:

- Do not require model config.
- Do not open SQLite.
- Do not bootstrap chat.
- Use the same scanner/index as model tools.
- Use current working directory as workspace root.

Output mirrors model tools:

- `agent skills list` mirrors `skills_list`.
- `agent skills search <query>` mirrors `skills_search`.
- `agent skills show <name>` mirrors `skill_load`.

`agent skills show` mirrors `skill_load` output exactly. It prints diagnostics when load fails, and also prints resource traversal diagnostics when a successful load had resource listing warnings. It does not print unrelated invalid-skill diagnostics on successful loads.

## Code Structure

Add:

```text
internal/skills/
  scanner.go
  index.go
  prompt.go
  tools.go
```

Responsibilities:

- `scanner.go`
  - Filesystem scan under `workspaceRoot/skills`.
  - Parse `SKILL.md` frontmatter.
  - Produce valid candidates and invalid diagnostics.
- `index.go`
  - Normalize names.
  - Detect duplicates.
  - Provide `List`, `Search`, and `Load` operations.
- `prompt.go`
  - Build the top-5 prompt snippet.
- `tools.go`
  - Wrap `List`, `Search`, and `Load` as Eino `InvokableTool`s.

Modify:

```text
internal/app/bootstrap.go
internal/tools/registry.go
internal/cli/root.go
README.md
```

Expected app changes:

- `BootstrapChatApp` scans skills after workspace root is known.
- `BootstrapChatApp` appends `skills.BuildPromptSnippet(index)` to `modelCfg.SystemPrompt`.
- `BootstrapChatApp` registers `skills_list`, `skills_search`, and `skill_load`.

Expected registry changes:

- Add the three skill tools to default permissions as `auto`.

Expected CLI changes:

- Add `skills` command group with `list`, `search`, `show`.
- These commands directly use `internal/skills`, not `app.BootstrapLocalApp`.

## Error Handling

Startup:

- Missing skills directory: no error.
- Invalid skill files: no startup failure.
- Duplicate names: duplicate skills excluded, no startup failure.

Tools:

- Tool output should include diagnostics when useful.
- Tool execution should return normal tool text for no matches.
- `skill_load` unknown name should return a tool failure message to the model, not crash the chat process.

CLI:

- `agent skills show unknown` exits non-zero and prints available valid skill names.
- `agent skills list` exits zero even with no skills.
- `agent skills list` exits zero with invalid skills, and prints diagnostics.

## Verification

Do not use `go build` or `go test` unless the user explicitly asks.

Use:

```bash
gofmt -w internal/skills/*.go internal/app/bootstrap.go internal/tools/registry.go internal/cli/root.go
go vet ./...
```

Manual fixtures:

```text
skills/stock-research/SKILL.md
skills/broken/SKILL.md
skills/duplicate-a/SKILL.md
skills/duplicate-b/SKILL.md
```

Manual verification:

```bash
go run ./cmd/agent skills list
go run ./cmd/agent skills search 股票
go run ./cmd/agent skills show stock-research
go run ./cmd/agent skills show unknown
env -u AGENT_MODEL -u AGENT_API_KEY -u AGENT_BASE_URL go run ./cmd/agent chat --agent tech
```

Acceptance:

- `skills_list`, `skills_search`, and `skill_load` are bound as model tools during chat.
- `agent skills list/search/show` work without model env and without SQLite.
- Invalid skills are reported but do not block startup.
- Duplicate names are excluded.
- The system prompt includes at most 5 skill summaries.
- `skill_load` returns full `SKILL.md` and resource paths, not resource contents.
- Skill scripts are not auto-executed or auto-registered as tools.
