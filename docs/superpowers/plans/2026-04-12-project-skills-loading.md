# Project Skills Loading Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add Codex-style project skills so `cli-agent` can discover `./skills/*/SKILL.md`, expose skill discovery/loading tools to the model, and provide CLI commands for local inspection.

**Architecture:** Add a focused `internal/skills` package that scans project-local skill directories, builds a deterministic index, formats prompt snippets, and exposes Eino tools. Chat bootstrap scans skills once after the workspace root is known, appends a short top-5 skill summary to the model system prompt, and registers `skills_list`, `skills_search`, and `skill_load`. CLI `agent skills` commands use the same package directly and bypass model config, SQLite, and app bootstrap.

**Tech Stack:** Go, Cobra CLI, Eino `utils.InferTool`, YAML parsing with existing `gopkg.in/yaml.v3`, existing tool registry and app bootstrap.

---

## Scope And Constraints

- Do not auto-register scripts under `skills/*/scripts` as Eino tools.
- Do not execute any skill script from skill tooling.
- Do not add global skills, remote registries, embeddings, installers, or database schema changes.
- Do not use `go build` or `go test` unless the user explicitly asks.
- Use `gofmt`, `go vet`, and `go run` for verification.
- Do not stage or revert the existing unrelated `.gitignore` local change.
- Temporary manual `skills/` fixtures may be created for verification, but must be removed before final handoff.

## File Structure

- Create `internal/skills/scanner.go`
  - Scans `workspaceRoot/skills/*/SKILL.md`.
  - Parses frontmatter metadata.
  - Records invalid skill diagnostics.
- Create `internal/skills/index.go`
  - Builds deterministic valid skill index.
  - Excludes duplicate normalized names.
  - Implements list/search/load formatting.
- Create `internal/skills/prompt.go`
  - Builds the system prompt snippet for the first 5 sorted skills.
- Create `internal/skills/tools.go`
  - Wraps list/search/load operations as Eino invokable tools.
- Modify `internal/tools/registry.go`
  - Add default `auto` permissions for `skills_list`, `skills_search`, and `skill_load`.
- Modify `internal/app/bootstrap.go`
  - Scan skills during chat bootstrap.
  - Append prompt snippet to `modelCfg.SystemPrompt`.
  - Register skill tools with existing tools.
- Modify `internal/cli/root.go`
  - Add `agent skills list/search/show`.
  - Commands scan only local skills; no env/model/SQLite/bootstrap dependency.
- Modify `README.md`
  - Document project skills directory, tools, and CLI commands.

---

### Task 1: Add Skill Scanner

**Files:**
- Create: `internal/skills/scanner.go`

- [ ] **Step 1: Define scanner types**

Create `internal/skills/scanner.go`:

```go
package skills

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	skillsDirName = "skills"
	skillFileName = "SKILL.md"
)

type Skill struct {
	Name        string
	Description string
	Path        string
	Dir         string
	Content     string
}

type Diagnostic struct {
	Path   string
	Reason string
}

type ScanResult struct {
	Skills      []Skill
	Diagnostics []Diagnostic
}
```

`Path` and `Dir` must be workspace-relative slash paths, for example `skills/foo/SKILL.md` and `skills/foo`.

- [ ] **Step 2: Implement `Scan`**

Add:

```go
func Scan(workspaceRoot string) ScanResult {
	root := filepath.Clean(workspaceRoot)
	skillsRoot := filepath.Join(root, skillsDirName)

	entries, err := os.ReadDir(skillsRoot)
	if err != nil {
		if os.IsNotExist(err) {
			return ScanResult{}
		}
		return ScanResult{Diagnostics: []Diagnostic{{Path: skillsDirName, Reason: fmt.Sprintf("read skills dir: %v", err)}}}
	}

	var result ScanResult
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		skillPath := filepath.Join(skillsRoot, entry.Name(), skillFileName)
		if _, err := os.Stat(skillPath); err != nil {
			if os.IsNotExist(err) {
				continue
			}
			result.Diagnostics = append(result.Diagnostics, Diagnostic{
				Path:   relSlash(root, skillPath),
				Reason: fmt.Sprintf("stat SKILL.md: %v", err),
			})
			continue
		}
		skill, diag := readSkill(root, skillPath)
		if diag != nil {
			result.Diagnostics = append(result.Diagnostics, *diag)
			continue
		}
		result.Skills = append(result.Skills, skill)
	}
	return result
}
```

Do not recurse for skill roots. Only immediate children of `skills/` are candidates.

- [ ] **Step 3: Implement frontmatter parsing**

Add helper functions:

```go
func readSkill(workspaceRoot string, skillPath string) (Skill, *Diagnostic) {
	content, err := os.ReadFile(skillPath)
	rel := relSlash(workspaceRoot, skillPath)
	if err != nil {
		return Skill{}, &Diagnostic{Path: rel, Reason: fmt.Sprintf("read SKILL.md: %v", err)}
	}

	meta, diag := parseMetadata(content)
	if diag != "" {
		return Skill{}, &Diagnostic{Path: rel, Reason: diag}
	}

	dir := filepath.Dir(skillPath)
	return Skill{
		Name:        meta.Name,
		Description: meta.Description,
		Path:        rel,
		Dir:         relSlash(workspaceRoot, dir),
		Content:     string(content),
	}, nil
}

type metadata struct {
	Name        string
	Description string
}
```

`parseMetadata` must implement:

- Allow UTF-8 BOM before the frontmatter delimiter.
- Allow blank lines before the frontmatter delimiter.
- First non-blank line must be `---`.
- Frontmatter ends at next line exactly `---`.
- `name` and `description` are required.
- `name` and `description` must be YAML scalar strings.
- `name` must be single-line after parsing; reject if it contains `\n` or `\r`.
- `description` may be block scalar.
- Trim both values.
- Empty values are invalid.
- Duplicate `name` or `description` keys are invalid.

Use `yaml.Node` instead of unmarshalling into `map[string]string`, so duplicate keys and non-string node kinds can be detected.

- [ ] **Step 4: Implement duplicate-key detection**

Inside metadata parsing, iterate over mapping node `Content` pairs:

```go
seen := map[string]bool{}
for i := 0; i < len(mapping.Content); i += 2 {
	keyNode := mapping.Content[i]
	valueNode := mapping.Content[i+1]
	key := strings.TrimSpace(keyNode.Value)
	if key == "name" || key == "description" {
		if seen[key] {
			return metadata{}, fmt.Sprintf("duplicate %s", key)
		}
		seen[key] = true
		// validate scalar string value here
	}
}
```

Ignore extra frontmatter fields.

- [ ] **Step 5: Implement relative path helper**

Add:

```go
func relSlash(workspaceRoot string, path string) string {
	rel, err := filepath.Rel(workspaceRoot, path)
	if err != nil {
		return filepath.ToSlash(path)
	}
	return filepath.ToSlash(rel)
}
```

- [ ] **Step 6: Format and inspect**

Run:

```bash
gofmt -w internal/skills/scanner.go
sed -n '1,260p' internal/skills/scanner.go
```

Expected: scanner code is formatted and does not import any app/CLI packages.

- [ ] **Step 7: Commit**

```bash
git add internal/skills/scanner.go
git commit -m "feat: add project skill scanner"
```

---

### Task 2: Add Skill Index, Search, Load Formatting

**Files:**
- Create: `internal/skills/index.go`

- [ ] **Step 1: Define index type**

Create `internal/skills/index.go`:

```go
package skills

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const (
	listLimit       = 50
	searchLimit     = 10
	loadContentLimit = 64 * 1024
	resourceLimit   = 50
)

type Index struct {
	skills      []Skill
	byName      map[string]Skill
	diagnostics []Diagnostic
	workspaceRoot string
}
```

- [ ] **Step 2: Build deterministic index**

Add:

```go
func BuildIndex(workspaceRoot string, scan ScanResult) *Index {
	normalizedCounts := map[string]int{}
	for _, skill := range scan.Skills {
		normalizedCounts[normalizeName(skill.Name)]++
	}

	var valid []Skill
	diagnostics := append([]Diagnostic(nil), scan.Diagnostics...)
	for _, skill := range scan.Skills {
		key := normalizeName(skill.Name)
		if normalizedCounts[key] > 1 {
			diagnostics = append(diagnostics, Diagnostic{Path: skill.Path, Reason: fmt.Sprintf("duplicate skill name %q", skill.Name)})
			continue
		}
		valid = append(valid, skill)
	}

	sort.Slice(valid, func(i, j int) bool {
		return normalizeName(valid[i].Name) < normalizeName(valid[j].Name)
	})

	byName := make(map[string]Skill, len(valid))
	for _, skill := range valid {
		byName[normalizeName(skill.Name)] = skill
	}

	return &Index{
		skills:        valid,
		byName:        byName,
		diagnostics:   diagnostics,
		workspaceRoot: filepath.Clean(workspaceRoot),
	}
}

func normalizeName(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}
```

- [ ] **Step 3: Add list and diagnostics helpers**

Add:

```go
func (idx *Index) Skills() []Skill {
	out := make([]Skill, len(idx.skills))
	copy(out, idx.skills)
	return out
}

func (idx *Index) Diagnostics() []Diagnostic {
	out := make([]Diagnostic, len(idx.diagnostics))
	copy(out, idx.diagnostics)
	return out
}

func (idx *Index) AvailableNames() string {
	names := make([]string, 0, len(idx.skills))
	for _, skill := range idx.skills {
		names = append(names, skill.Name)
	}
	return strings.Join(names, ", ")
}
```

- [ ] **Step 4: Add list output formatter**

Add:

```go
func (idx *Index) FormatList(limit int, includeDiagnostics bool) string
```

Required behavior:

- If `limit <= 0`, use `listLimit`.
- Output `Skills:` followed by numbered entries.
- If no valid skills, output `Skills:\nNo valid skills found.`
- Include only first `limit` skills.
- If more skills exist, append `More skills exist. Use skills_search with a query to narrow results.`
- Append diagnostics section only when `includeDiagnostics` is true and diagnostics exist.

- [ ] **Step 5: Add search**

Add:

```go
func (idx *Index) FormatSearch(query string, includeDiagnostics bool) string
```

Required behavior:

- Trim query first.
- Empty query behaves like list capped at 10.
- Split query with `strings.Fields`.
- Match against `skill.Name + " " + skill.Description`, lower-case.
- Score by matched term count.
- Sort by score descending, then normalized name ascending.
- Return at most 10.
- No matches returns:

```text
No matching skills found for: <query>
Use skills_list to inspect all available skills.
```

- Append diagnostics section when `includeDiagnostics` is true and diagnostics exist, including no-match output.

- [ ] **Step 6: Add load**

Add:

```go
func (idx *Index) FormatLoad(name string) (string, error)
```

Required behavior:

- Normalize requested name.
- Unknown name returns error text including available valid skills and diagnostics if any.
- Successful output starts:

```text
# Skill: <display name>
Path: <relative SKILL.md path>
```

- Include content capped at `loadContentLimit`.
- If content is truncated, append:

```text
[truncated: SKILL.md exceeds 65536 bytes; use read_file on <path> for targeted follow-up]
```

- Include resource listing from `scripts`, `references`, `assets`.
- Do not include unrelated invalid-skill diagnostics on success.
- Include resource diagnostics on success if resource traversal had warnings.
- If more than 50 resource paths exist, list the first 50 and append `Resources truncated: more than 50 resource files found.`

- [ ] **Step 7: Add resource traversal**

Implement helper:

```go
func (idx *Index) listResources(skill Skill) ([]string, []Diagnostic, bool)
```

Rules:

- Recursively list files under `scripts/`, `references/`, and `assets/`.
- Do not follow symlinked directories.
- Ignore symlinked files resolving outside `workspaceRoot/skills`.
- Track visited real directories to prevent cycles.
- Sort resource paths lexicographically before applying the cap.
- Cap resources at 50.
- Return `truncated=true` when more than 50 resource paths exist, so `FormatLoad` can append `Resources truncated: more than 50 resource files found.`
- Traversal errors become diagnostics, not returned errors.
- Returned paths are workspace-relative slash paths.

- [ ] **Step 8: Add diagnostics formatting**

Add:

```go
func appendDiagnostics(builder *strings.Builder, diagnostics []Diagnostic)
```

Format:

```text
Diagnostics:
- invalid skill skills/broken/SKILL.md: missing description
```

For resource diagnostics, use:

```text
- resource warning skills/foo/assets: permission denied
```

- [ ] **Step 9: Format and inspect**

Run:

```bash
gofmt -w internal/skills/index.go
sed -n '1,320p' internal/skills/index.go
```

- [ ] **Step 10: Commit**

```bash
git add internal/skills/index.go
git commit -m "feat: add project skill index"
```

---

### Task 3: Add Skills Prompt Snippet

**Files:**
- Create: `internal/skills/prompt.go`

- [ ] **Step 1: Implement prompt snippet builder**

Create `internal/skills/prompt.go`:

```go
package skills

import (
	"strings"
)

const promptSkillLimit = 5

func BuildPromptSnippet(index *Index) string {
	if index == nil {
		return ""
	}

	available := index.Skills()
	if len(available) == 0 {
		return ""
	}

	limit := len(available)
	if limit > promptSkillLimit {
		limit = promptSkillLimit
	}

	var b strings.Builder
	b.WriteString("Skill usage:\n")
	b.WriteString("Project skills are available under ./skills.\n")
	b.WriteString("A short list of visible skills:\n")
	for _, skill := range available[:limit] {
		b.WriteString("- ")
		b.WriteString(skill.Name)
		b.WriteString(": ")
		b.WriteString(skill.Description)
		b.WriteString("\n")
	}
	b.WriteString("\n")
	b.WriteString("For domain-specific procedures or bundled scripts/references, use skills_list or skills_search to discover relevant skills, then use skill_load before relying on a skill's instructions. Do not assume a skill's full instructions until loaded.")
	if len(available) > promptSkillLimit {
		b.WriteString("\nMore skills are available. Use skills_list or skills_search to inspect them.")
	}
	return b.String()
}
```

- [ ] **Step 2: Format and inspect**

Run:

```bash
gofmt -w internal/skills/prompt.go
sed -n '1,160p' internal/skills/prompt.go
```

- [ ] **Step 3: Commit**

```bash
git add internal/skills/prompt.go
git commit -m "feat: build skills prompt snippet"
```

---

### Task 4: Add Skills Eino Tools

**Files:**
- Create: `internal/skills/tools.go`
- Modify: `internal/tools/registry.go`

- [ ] **Step 1: Create Eino tool wrappers**

Create `internal/skills/tools.go`:

```go
package skills

import (
	"context"

	einotool "github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/components/tool/utils"
)

type searchInput struct {
	Query string `json:"query" jsonschema:"description=Search query for skill name or description"`
}

type loadInput struct {
	Name string `json:"name" jsonschema:"description=Skill name to load"`
}

func ensureIndex(index *Index) *Index {
	if index != nil {
		return index
	}
	return BuildIndex("", ScanResult{})
}

func NewListTool(index *Index) (einotool.InvokableTool, error) {
	index = ensureIndex(index)
	return utils.InferTool("skills_list", "List available project skills.", func(ctx context.Context, input struct{}) (string, error) {
		return index.FormatList(listLimit, true), nil
	})
}

func NewSearchTool(index *Index) (einotool.InvokableTool, error) {
	index = ensureIndex(index)
	return utils.InferTool("skills_search", "Search project skills by name or description.", func(ctx context.Context, input searchInput) (string, error) {
		return index.FormatSearch(input.Query, true), nil
	})
}

func NewLoadTool(index *Index) (einotool.InvokableTool, error) {
	index = ensureIndex(index)
	return utils.InferTool("skill_load", "Load full instructions for a project skill.", func(ctx context.Context, input loadInput) (string, error) {
		return index.FormatLoad(input.Name)
	})
}
```

If `index` is nil, constructors should use an empty index rather than panic.

- [ ] **Step 2: Add tool permissions**

Modify `internal/tools/registry.go`:

```go
var DefaultPermissions = map[string]PermissionLevel{
	"read_file":     PermissionAuto,
	"todo_write":    PermissionAuto,
	"skills_list":   PermissionAuto,
	"skills_search": PermissionAuto,
	"skill_load":    PermissionAuto,
	"write_file":    PermissionConfirm,
	"edit_file":     PermissionConfirm,
	"shell":         PermissionConfirm,
}
```

- [ ] **Step 3: Format and inspect**

Run:

```bash
gofmt -w internal/skills/tools.go internal/tools/registry.go
sed -n '1,120p' internal/skills/tools.go
sed -n '1,50p' internal/tools/registry.go
```

- [ ] **Step 4: Commit**

```bash
git add internal/skills/tools.go internal/tools/registry.go
git commit -m "feat: add skills model tools"
```

---

### Task 5: Wire Skills Into Chat Bootstrap

**Files:**
- Modify: `internal/app/bootstrap.go`

- [ ] **Step 1: Import skills package**

Add:

```go
"strings"

skillruntime "github.com/bytedance/cli-agent/internal/skills"
```

Use alias `skillruntime` to avoid confusion with `internal/tools`.

- [ ] **Step 2: Scan and index after workspace root is known**

Inside `BootstrapChatApp`, after `bootstrapLocalApp` succeeds and before `modelCfg` is created, add:

```go
skillIndex := skillruntime.BuildIndex(deps.workspaceRoot, skillruntime.Scan(deps.workspaceRoot))
systemPrompt := cfg.SystemPrompt
if snippet := skillruntime.BuildPromptSnippet(skillIndex); strings.TrimSpace(snippet) != "" {
	if strings.TrimSpace(systemPrompt) != "" {
		systemPrompt += "\n\n" + snippet
	} else {
		systemPrompt = snippet
	}
}
```

Then set:

```go
SystemPrompt: systemPrompt,
```

in `modelCfg`.

- [ ] **Step 3: Create skill tools**

After existing tool constructors, add:

```go
skillsListTool, err := skillruntime.NewListTool(skillIndex)
if err != nil {
	return nil, fmt.Errorf("build skills_list tool: %w", err)
}
skillsSearchTool, err := skillruntime.NewSearchTool(skillIndex)
if err != nil {
	return nil, fmt.Errorf("build skills_search tool: %w", err)
}
skillLoadTool, err := skillruntime.NewLoadTool(skillIndex)
if err != nil {
	return nil, fmt.Errorf("build skill_load tool: %w", err)
}
```

- [ ] **Step 4: Register skill tools**

Change registry construction to include the new tools:

```go
registry, err := tools.NewRegistry(
	callbackBridge,
	nil,
	approval,
	readFileTool,
	writeFileTool,
	editFileTool,
	shellTool,
	todoWriteTool,
	skillsListTool,
	skillsSearchTool,
	skillLoadTool,
)
```

- [ ] **Step 5: Format and inspect**

Run:

```bash
gofmt -w internal/app/bootstrap.go
sed -n '35,130p' internal/app/bootstrap.go
```

- [ ] **Step 6: Commit**

```bash
git add internal/app/bootstrap.go
git commit -m "feat: load project skills during chat bootstrap"
```

---

### Task 6: Add `agent skills` CLI Commands

**Files:**
- Modify: `internal/cli/root.go`

- [ ] **Step 1: Import skills package**

Add:

```go
skillruntime "github.com/bytedance/cli-agent/internal/skills"
```

- [ ] **Step 2: Register skills command group**

In `NewRootCmd()`, add:

```go
cmd.AddCommand(newSkillsCmd())
```

Do not add root-level `PersistentPreRunE` or shared initialization.

- [ ] **Step 3: Implement local index helper**

Add:

```go
func loadSkillsIndexForCLI() (*skillruntime.Index, error) {
	workspaceRoot, err := os.Getwd()
	if err != nil {
		return nil, fmt.Errorf("get working directory: %w", err)
	}
	return skillruntime.BuildIndex(workspaceRoot, skillruntime.Scan(workspaceRoot)), nil
}
```

Add `os` import.

- [ ] **Step 4: Implement `newSkillsCmd`**

Add command group:

```go
func newSkillsCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "skills",
		Short: "Inspect project skills",
		RunE: func(cmd *cobra.Command, args []string) error {
			return cmd.Help()
		},
	}

	cmd.AddCommand(newSkillsListCmd())
	cmd.AddCommand(newSkillsSearchCmd())
	cmd.AddCommand(newSkillsShowCmd())
	return cmd
}
```

- [ ] **Step 5: Implement list/search/show**

`list`:

```go
func newSkillsListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List project skills",
		RunE: func(cmd *cobra.Command, args []string) error {
			index, err := loadSkillsIndexForCLI()
			if err != nil {
				return err
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), index.FormatList(50, true))
			return err
		},
	}
}
```

`search`:

```go
func newSkillsSearchCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "search <query>",
		Short: "Search project skills",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			index, err := loadSkillsIndexForCLI()
			if err != nil {
				return err
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), index.FormatSearch(strings.Join(args, " "), true))
			return err
		},
	}
}
```

`show`:

```go
func newSkillsShowCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "show <name>",
		Short: "Show project skill instructions",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			index, err := loadSkillsIndexForCLI()
			if err != nil {
				return err
			}
			output, err := index.FormatLoad(args[0])
			if err != nil {
				if output != "" {
					fmt.Fprintln(cmd.ErrOrStderr(), output)
				}
				return err
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), output)
			return err
		},
	}
}
```

These commands must not call `app.LoadConfigFromEnv`, `app.BootstrapLocalApp`, or `app.BootstrapChatApp`.

- [ ] **Step 6: Format and inspect**

Run:

```bash
gofmt -w internal/cli/root.go
sed -n '1,170p' internal/cli/root.go
```

- [ ] **Step 7: Commit**

```bash
git add internal/cli/root.go
git commit -m "feat: add skills cli commands"
```

---

### Task 7: Manual Fixture Verification

**Files:**
- Temporary create under `skills/`
- Remove before final commit/handoff

- [ ] **Step 1: Create manual fixtures**

Use `apply_patch` to add:

```text
skills/stock-research/SKILL.md
skills/stock-research/references/schema.md
skills/broken/SKILL.md
skills/duplicate-a/SKILL.md
skills/duplicate-b/SKILL.md
```

Fixture contents:

`skills/stock-research/SKILL.md`:

```markdown
---
name: Stock-Research
description: 用于股票研究、行情分析、财报解读时触发
---

# Stock Research

Use this skill when researching stocks from user-provided data.
```

`skills/stock-research/references/schema.md`:

```markdown
# Schema

Example reference file.
```

`skills/broken/SKILL.md`:

```markdown
---
name: broken
---

# Broken
```

`skills/duplicate-a/SKILL.md`:

```markdown
---
name: duplicate
description: first duplicate
---
```

`skills/duplicate-b/SKILL.md`:

```markdown
---
name: DUPLICATE
description: second duplicate
---
```

- [ ] **Step 2: Verify CLI list**

Run:

```bash
env -u AGENT_MODEL -u AGENT_API_KEY -u AGENT_BASE_URL go run ./cmd/agent skills list
```

Expected:

- Exits 0.
- Lists `Stock-Research`.
- Does not list `duplicate`.
- Includes diagnostics for missing description and duplicate names.

- [ ] **Step 3: Verify CLI search**

Run:

```bash
go run ./cmd/agent skills search 股票
go run ./cmd/agent skills search "   "
go run ./cmd/agent skills search missing-query
```

Expected:

- `股票` finds `Stock-Research`.
- whitespace query behaves like list capped at 10.
- missing query prints no-match text plus diagnostics.

- [ ] **Step 4: Verify CLI show**

Run:

```bash
go run ./cmd/agent skills show stock-research
go run ./cmd/agent skills show STOCK-RESEARCH
go run ./cmd/agent skills show unknown
```

Expected:

- Both valid lookups show full `SKILL.md`.
- Resource listing includes `skills/stock-research/references/schema.md`.
- Unknown exits non-zero and prints available valid skills plus diagnostics.

- [ ] **Step 5: Verify chat path reaches chat bootstrap**

Run:

```bash
AGENT_PROVIDER=openai-compatible AGENT_BASE_URL=http://127.0.0.1:1/v1 AGENT_API_KEY=dummy AGENT_MODEL=dummy AGENT_DB_PATH=/tmp/cli-agent-skills-smoke.db go run ./cmd/agent chat --agent tech
```

When `chat ready; type \`exit\` or \`quit\` to leave` appears, type:

```text
exit
```

Expected:

- Chat reaches bootstrap and prints `chat ready`.
- Invalid skill fixtures do not block startup.
- The command exits cleanly after `exit`.
- No real model request is made because no user turn is sent before exiting.

- [ ] **Step 6: Remove manual fixtures**

Use `apply_patch` or approved shell cleanup to remove the temporary `skills/` fixture tree.

Then run:

```bash
git status --short
```

Expected: no `skills/` files remain. The existing unrelated `.gitignore` change may remain.

---

### Task 8: Final Verification

**Files:**
- All changed implementation files

- [ ] **Step 1: Format all changed Go files**

Run:

```bash
gofmt -w internal/skills/*.go internal/app/bootstrap.go internal/tools/registry.go internal/cli/root.go
```

- [ ] **Step 2: Static verification**

Run:

```bash
go vet ./...
```

Expected: exits 0.

- [ ] **Step 3: Verify no fixture files remain**

Run:

```bash
git status --short
```

Expected: no implementation files are unstaged. `.gitignore` may remain as a pre-existing unrelated user change.

- [ ] **Step 4: Commit any verification fixes**

If any formatting or vet fixes were needed:

```bash
git add internal/skills/*.go internal/app/bootstrap.go internal/tools/registry.go internal/cli/root.go
git commit -m "fix: stabilize project skills loading"
```

If no fixes were needed, skip this commit.

---

### Task 9: Update README

**Files:**
- Modify: `README.md`

- [ ] **Step 1: Add capability bullet**

Add:

```markdown
- 项目级 skills：扫描 `./skills/*/SKILL.md`，支持搜索、加载和按需使用资源
```

- [ ] **Step 2: Add skills directory docs**

Add a short section:

````markdown
## 项目 Skills

项目可以添加本地 skills：

```text
skills/
  skill-name/
    SKILL.md
    scripts/
    references/
    assets/
```

`SKILL.md` 需要包含 frontmatter：

```markdown
---
name: stock-research
description: 用于股票研究、行情分析、财报解读时触发
---
```

聊天启动时会扫描 `./skills`，把按名称排序的前 5 个 skill 摘要注入 system prompt。完整 skill 内容需要通过 `skill_load` 按需加载。`scripts/` 不会自动执行，脚本执行仍需通过 `shell` 并经过确认。
````

- [ ] **Step 3: Add command docs**

Add:

```markdown
### `skills`

```bash
go run ./cmd/agent skills list
go run ./cmd/agent skills search 股票
go run ./cmd/agent skills show stock-research
```
```

- [ ] **Step 4: Verify README keywords**

Run:

```bash
rg -n "skills list|skills search|skills show|SKILL.md|skill_load|skills_search|skills_list" README.md
```

Expected: README documents CLI commands and model tool names.

- [ ] **Step 5: Commit**

```bash
git add README.md
git commit -m "docs: document project skills loading"
```

---

### Task 10: Final Handoff

**Files:**
- Inspect repository status and recent commits

- [ ] **Step 1: Final status**

Run:

```bash
git status --short
git log --oneline -12
```

Expected:

- Only unrelated `.gitignore` may remain modified.
- Recent commits show skills scanner/index/tools/bootstrap/CLI/docs.

- [ ] **Step 2: Summarize**

Report:

- Files changed.
- Commands run and outcomes.
- Temporary fixture cleanup status.
- Remaining `.gitignore` user change.
