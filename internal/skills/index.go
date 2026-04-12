package skills

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"
)

const (
	listLimit        = 50
	searchLimit      = 10
	loadContentLimit = 64 * 1024
	resourceLimit    = 50
)

type Index struct {
	skills        []Skill
	byName        map[string]Skill
	diagnostics   []Diagnostic
	workspaceRoot string
}

func BuildIndex(workspaceRoot string, scan ScanResult) *Index {
	normalizedCounts := make(map[string]int, len(scan.Skills))
	for _, skill := range scan.Skills {
		normalizedCounts[normalizeName(strings.ToLower(strings.TrimSpace(skill.Name)))]++
	}

	valid := make([]Skill, 0, len(scan.Skills))
	diagnostics := append([]Diagnostic(nil), scan.Diagnostics...)
	for _, skill := range scan.Skills {
		key := normalizeName(strings.ToLower(strings.TrimSpace(skill.Name)))
		if normalizedCounts[key] > 1 {
			diagnostics = append(diagnostics, Diagnostic{
				Path:   skill.Path,
				Reason: fmt.Sprintf("duplicate skill name %q", skill.Name),
			})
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

func (idx *Index) Skills() []Skill {
	if idx == nil {
		return nil
	}
	out := make([]Skill, len(idx.skills))
	copy(out, idx.skills)
	return out
}

func (idx *Index) Diagnostics() []Diagnostic {
	if idx == nil {
		return nil
	}
	out := make([]Diagnostic, len(idx.diagnostics))
	copy(out, idx.diagnostics)
	return out
}

func (idx *Index) AvailableNames() string {
	if idx == nil {
		return ""
	}
	names := make([]string, 0, len(idx.skills))
	for _, skill := range idx.skills {
		names = append(names, skill.Name)
	}
	return strings.Join(names, ", ")
}

func (idx *Index) FormatList(limit int, includeDiagnostics bool) string {
	if idx == nil {
		idx = &Index{}
	}
	if limit <= 0 {
		limit = listLimit
	}

	var b strings.Builder
	b.WriteString("Skills:\n")
	if len(idx.skills) == 0 {
		b.WriteString("No valid skills found.")
		if includeDiagnostics && len(idx.diagnostics) > 0 {
			b.WriteString("\n\n")
			appendDiagnostics(&b, idx.diagnostics)
		}
		return b.String()
	}

	max := limit
	if max > len(idx.skills) {
		max = len(idx.skills)
	}
	for i := 0; i < max; i++ {
		appendSkillEntry(&b, i+1, idx.skills[i])
	}
	if len(idx.skills) > max {
		b.WriteString("More skills exist. Use skills_search with a query to narrow results.\n")
	}
	if includeDiagnostics && len(idx.diagnostics) > 0 {
		b.WriteString("\n")
		appendDiagnostics(&b, idx.diagnostics)
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func (idx *Index) FormatSearch(query string, includeDiagnostics bool) string {
	if idx == nil {
		idx = &Index{}
	}
	trimmed := strings.TrimSpace(query)
	if trimmed == "" {
		return idx.FormatList(searchLimit, includeDiagnostics)
	}

	terms := strings.Fields(trimmed)
	type scoredSkill struct {
		skill Skill
		score int
	}

	matches := make([]scoredSkill, 0, len(idx.skills))
	for _, skill := range idx.skills {
		haystack := strings.ToLower(skill.Name + " " + skill.Description)
		score := 0
		for _, term := range terms {
			if strings.Contains(haystack, strings.ToLower(term)) {
				score++
			}
		}
		if score > 0 {
			matches = append(matches, scoredSkill{skill: skill, score: score})
		}
	}

	if len(matches) == 0 {
		var b strings.Builder
		b.WriteString(fmt.Sprintf("No matching skills found for: %s\n", trimmed))
		b.WriteString("Use skills_list to inspect all available skills.")
		if includeDiagnostics && len(idx.diagnostics) > 0 {
			b.WriteString("\n\n")
			appendDiagnostics(&b, idx.diagnostics)
		}
		return b.String()
	}

	sort.Slice(matches, func(i, j int) bool {
		if matches[i].score != matches[j].score {
			return matches[i].score > matches[j].score
		}
		return normalizeName(matches[i].skill.Name) < normalizeName(matches[j].skill.Name)
	})

	if len(matches) > searchLimit {
		matches = matches[:searchLimit]
	}

	var b strings.Builder
	b.WriteString("skills_search results for: ")
	b.WriteString(trimmed)
	b.WriteString("\n")
	for i, match := range matches {
		appendSkillEntry(&b, i+1, match.skill)
	}
	if includeDiagnostics && len(idx.diagnostics) > 0 {
		b.WriteString("\n")
		appendDiagnostics(&b, idx.diagnostics)
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func (idx *Index) FormatLoad(name string) (string, error) {
	if idx == nil {
		idx = &Index{}
	}
	trimmed := strings.TrimSpace(name)
	key := normalizeName(trimmed)
	skill, ok := idx.byName[key]
	if !ok {
		var b strings.Builder
		b.WriteString(fmt.Sprintf("skill_load failed: unknown skill %q; available skills: %s", trimmed, idx.AvailableNames()))
		if len(idx.diagnostics) > 0 {
			b.WriteString("\n\n")
			appendDiagnostics(&b, idx.diagnostics)
		}
		return b.String(), fmt.Errorf("unknown skill %q", trimmed)
	}

	resourcePaths, resourceDiagnostics, truncated := idx.listResources(skill)
	var b strings.Builder
	b.WriteString("# Skill: ")
	b.WriteString(skill.Name)
	b.WriteString("\nPath: ")
	b.WriteString(skill.Path)
	b.WriteString("\n\n")

	content := skill.Content
	if len(content) > loadContentLimit {
		content = truncateUTF8(content, loadContentLimit)
	}
	b.WriteString(content)
	if len(skill.Content) > loadContentLimit {
		if !strings.HasSuffix(content, "\n") {
			b.WriteString("\n")
		}
		b.WriteString("\n[truncated: SKILL.md exceeds 65536 bytes; use read_file on ")
		b.WriteString(skill.Path)
		b.WriteString(" for targeted follow-up]")
	}

	if len(resourcePaths) > 0 || truncated || len(resourceDiagnostics) > 0 {
		if !strings.HasSuffix(b.String(), "\n") {
			b.WriteString("\n")
		}
		b.WriteString("\nResources:\n")
		for _, path := range resourcePaths {
			b.WriteString("- ")
			b.WriteString(path)
			b.WriteString("\n")
		}
		if truncated {
			b.WriteString("Resources truncated: more than 50 resource files found.\n")
		}
		if len(resourceDiagnostics) > 0 {
			b.WriteString("\n")
			appendDiagnostics(&b, resourceDiagnostics)
		}
	}

	return strings.TrimSuffix(b.String(), "\n"), nil
}

func (idx *Index) listResources(skill Skill) ([]string, []Diagnostic, bool) {
	if idx == nil {
		return nil, nil, false
	}

	skillsRoot := filepath.Join(idx.workspaceRoot, skillsDirName)
	absSkillsRoot, err := filepath.Abs(skillsRoot)
	if err != nil {
		absSkillsRoot = skillsRoot
	}
	if realRoot, err := filepath.EvalSymlinks(absSkillsRoot); err == nil {
		absSkillsRoot = realRoot
	}

	start := filepath.Join(idx.workspaceRoot, skill.Dir)
	resourceDirs := []string{
		filepath.Join(start, "scripts"),
		filepath.Join(start, "references"),
		filepath.Join(start, "assets"),
	}

	visited := make(map[string]struct{})
	var resources []string
	var diagnostics []Diagnostic

	var walk func(string)
	walk = func(dir string) {
		realDir, err := filepath.EvalSymlinks(dir)
		if err != nil {
			diagnostics = append(diagnostics, Diagnostic{
				Path:   relSlash(idx.workspaceRoot, dir),
				Reason: fmt.Sprintf("resource warning: eval symlinks: %v", err),
			})
			return
		}
		if _, seen := visited[realDir]; seen {
			return
		}
		visited[realDir] = struct{}{}

		entries, err := os.ReadDir(dir)
		if err != nil {
			diagnostics = append(diagnostics, Diagnostic{
				Path:   relSlash(idx.workspaceRoot, dir),
				Reason: fmt.Sprintf("resource warning: read dir: %v", err),
			})
			return
		}

		sort.Slice(entries, func(i, j int) bool {
			return entries[i].Name() < entries[j].Name()
		})

		for _, entry := range entries {
			fullPath := filepath.Join(dir, entry.Name())
			info, err := os.Lstat(fullPath)
			if err != nil {
				diagnostics = append(diagnostics, Diagnostic{
					Path:   relSlash(idx.workspaceRoot, fullPath),
					Reason: fmt.Sprintf("resource warning: lstat: %v", err),
				})
				continue
			}

			mode := info.Mode()
			switch {
			case mode&os.ModeSymlink != 0:
				targetInfo, err := os.Stat(fullPath)
				if err != nil {
					diagnostics = append(diagnostics, Diagnostic{
						Path:   relSlash(idx.workspaceRoot, fullPath),
						Reason: fmt.Sprintf("resource warning: stat symlink: %v", err),
					})
					continue
				}
				if targetInfo.IsDir() {
					continue
				}

				targetPath, err := filepath.EvalSymlinks(fullPath)
				if err != nil {
					diagnostics = append(diagnostics, Diagnostic{
						Path:   relSlash(idx.workspaceRoot, fullPath),
						Reason: fmt.Sprintf("resource warning: resolve symlink: %v", err),
					})
					continue
				}
				if !pathWithinRoot(targetPath, absSkillsRoot) {
					continue
				}
				resources = append(resources, relSlash(idx.workspaceRoot, fullPath))

			case info.IsDir():
				targetPath := fullPath
				if realPath, err := filepath.EvalSymlinks(fullPath); err == nil {
					targetPath = realPath
				}
				if !pathWithinRoot(targetPath, absSkillsRoot) {
					continue
				}
				walk(fullPath)

			case mode.IsRegular():
				resources = append(resources, relSlash(idx.workspaceRoot, fullPath))
			}
		}
	}

	for _, dir := range resourceDirs {
		info, err := os.Lstat(dir)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			diagnostics = append(diagnostics, Diagnostic{
				Path:   relSlash(idx.workspaceRoot, dir),
				Reason: fmt.Sprintf("resource warning: lstat resource root: %v", err),
			})
			continue
		}
		if info.Mode()&os.ModeSymlink != 0 {
			targetInfo, err := os.Stat(dir)
			if err != nil {
				diagnostics = append(diagnostics, Diagnostic{
					Path:   relSlash(idx.workspaceRoot, dir),
					Reason: fmt.Sprintf("resource warning: stat resource root symlink: %v", err),
				})
				continue
			}
			if !targetInfo.IsDir() {
				continue
			}
			targetPath, err := filepath.EvalSymlinks(dir)
			if err != nil {
				diagnostics = append(diagnostics, Diagnostic{
					Path:   relSlash(idx.workspaceRoot, dir),
					Reason: fmt.Sprintf("resource warning: resolve resource root symlink: %v", err),
				})
				continue
			}
			if !pathWithinRoot(targetPath, absSkillsRoot) {
				continue
			}
			continue
		}
		if !info.IsDir() {
			continue
		}
		walk(dir)
	}

	sort.Strings(resources)
	truncated := false
	if len(resources) > resourceLimit {
		resources = resources[:resourceLimit]
		truncated = true
	}

	return resources, diagnostics, truncated
}

func pathWithinRoot(path string, root string) bool {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func appendDiagnostics(builder *strings.Builder, diagnostics []Diagnostic) {
	if len(diagnostics) == 0 {
		return
	}
	builder.WriteString("Diagnostics:\n")
	for _, diagnostic := range diagnostics {
		if strings.HasPrefix(diagnostic.Reason, "resource warning: ") {
			builder.WriteString("- resource warning ")
			builder.WriteString(diagnostic.Path)
			builder.WriteString(": ")
			builder.WriteString(strings.TrimPrefix(diagnostic.Reason, "resource warning: "))
			builder.WriteString("\n")
			continue
		}
		builder.WriteString("- invalid skill ")
		builder.WriteString(diagnostic.Path)
		builder.WriteString(": ")
		builder.WriteString(diagnostic.Reason)
		builder.WriteString("\n")
	}
}

func appendSkillEntry(builder *strings.Builder, number int, skill Skill) {
	builder.WriteString(fmt.Sprintf("%d. %s\n", number, skill.Name))
	builder.WriteString("   path: ")
	builder.WriteString(skill.Path)
	builder.WriteString("\n")
	builder.WriteString("   description: ")
	builder.WriteString(oneLineText(skill.Description))
	builder.WriteString("\n")
}

func oneLineText(value string) string {
	fields := strings.Fields(value)
	if len(fields) == 0 {
		return ""
	}
	return strings.Join(fields, " ")
}

func truncateUTF8(value string, limit int) string {
	if limit <= 0 || len(value) <= limit {
		return value
	}
	end := limit
	for end > 0 && !utf8.RuneStart(value[end]) {
		end--
	}
	return value[:end]
}
