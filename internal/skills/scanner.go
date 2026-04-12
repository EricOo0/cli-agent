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

type metadata struct {
	Name        string
	Description string
}

func Scan(workspaceRoot string) ScanResult {
	root := filepath.Clean(workspaceRoot)
	skillsRoot := filepath.Join(root, skillsDirName)

	entries, err := os.ReadDir(skillsRoot)
	if err != nil {
		if os.IsNotExist(err) {
			return ScanResult{}
		}
		return ScanResult{
			Diagnostics: []Diagnostic{{
				Path:   skillsDirName,
				Reason: fmt.Sprintf("read skills dir: %v", err),
			}},
		}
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

func readSkill(workspaceRoot string, skillPath string) (Skill, *Diagnostic) {
	content, err := os.ReadFile(skillPath)
	rel := relSlash(workspaceRoot, skillPath)
	if err != nil {
		return Skill{}, &Diagnostic{Path: rel, Reason: fmt.Sprintf("read SKILL.md: %v", err)}
	}

	meta, reason := parseMetadata(content)
	if reason != "" {
		return Skill{}, &Diagnostic{Path: rel, Reason: reason}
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

func parseMetadata(content []byte) (metadata, string) {
	body := bytes.TrimPrefix(content, []byte{0xEF, 0xBB, 0xBF})

	start, end, err := frontmatterBounds(body)
	if err != nil {
		return metadata{}, err.Error()
	}

	var doc yaml.Node
	if err := yaml.Unmarshal(body[start:end], &doc); err != nil {
		return metadata{}, fmt.Sprintf("parse frontmatter: %v", err)
	}
	if len(doc.Content) == 0 {
		return metadata{}, "missing frontmatter"
	}

	root := doc.Content[0]
	if root.Kind != yaml.MappingNode {
		return metadata{}, "frontmatter must be a mapping"
	}
	if len(root.Content)%2 != 0 {
		return metadata{}, "invalid frontmatter mapping"
	}

	var out metadata
	seen := map[string]bool{}
	var hasName bool
	var hasDescription bool
	for i := 0; i < len(root.Content); i += 2 {
		keyNode := root.Content[i]
		valueNode := root.Content[i+1]

		keyID := frontmatterKeyID(keyNode)
		if seen[keyID] {
			return metadata{}, fmt.Sprintf("duplicate %s", frontmatterKeyName(keyNode))
		}
		seen[keyID] = true

		if keyNode.Kind != yaml.ScalarNode || keyNode.Tag != "!!str" {
			continue
		}

		key := strings.TrimSpace(keyNode.Value)
		switch key {
		case "name", "description":
			value, reason := scalarStringValue(valueNode, key == "name")
			if reason != "" {
				return metadata{}, reason
			}
			if key == "name" {
				hasName = true
				out.Name = value
			} else {
				hasDescription = true
				out.Description = value
			}
		}
	}

	if !hasName {
		return metadata{}, "missing name"
	}
	if !hasDescription {
		return metadata{}, "missing description"
	}

	return out, ""
}

func scalarStringValue(node *yaml.Node, singleLine bool) (string, string) {
	if node.Kind != yaml.ScalarNode || node.Tag != "!!str" {
		return "", "metadata values must be scalar strings"
	}
	if singleLine && strings.ContainsAny(node.Value, "\n\r") {
		return "", "name must be a single-line string"
	}

	value := strings.TrimSpace(node.Value)
	if value == "" {
		return "", "metadata values must not be empty"
	}

	return value, ""
}

func frontmatterBounds(content []byte) (int, int, error) {
	offset := 0
	for offset < len(content) {
		lineStart := offset
		lineEnd, next := nextLine(content, offset)
		line := trimLineEnding(content[lineStart:lineEnd])

		if isBlankLine(line) {
			offset = next
			continue
		}
		if isDelimiterLine(line) {
			bodyStart := next
			for bodyStart < len(content) {
				frontStart := bodyStart
				frontEnd, frontNext := nextLine(content, bodyStart)
				frontLine := trimLineEnding(content[frontStart:frontEnd])
				if isDelimiterLine(frontLine) {
					return next, frontStart, nil
				}
				bodyStart = frontNext
			}
			return 0, 0, fmt.Errorf("missing frontmatter end delimiter")
		}
		return 0, 0, fmt.Errorf("missing frontmatter")
	}
	return 0, 0, fmt.Errorf("missing frontmatter")
}

func nextLine(content []byte, start int) (lineEnd int, next int) {
	if start >= len(content) {
		return len(content), len(content)
	}
	i := bytes.IndexByte(content[start:], '\n')
	if i < 0 {
		return len(content), len(content)
	}
	lineEnd = start + i
	next = lineEnd + 1
	return lineEnd, next
}

func trimLineEnding(line []byte) []byte {
	line = bytes.TrimSuffix(line, []byte{'\r'})
	return line
}

func isBlankLine(line []byte) bool {
	for _, b := range line {
		if b != ' ' && b != '\t' {
			return false
		}
	}
	return true
}

func isDelimiterLine(line []byte) bool {
	return bytes.Equal(line, []byte("---"))
}

func frontmatterKeyID(node *yaml.Node) string {
	if node.Kind == yaml.ScalarNode && node.Tag == "!!str" {
		return fmt.Sprintf("%d|%s|%s", node.Kind, node.Tag, strings.TrimSpace(node.Value))
	}
	return fmt.Sprintf("%d|%s|%s", node.Kind, node.Tag, node.Value)
}

func frontmatterKeyName(node *yaml.Node) string {
	if node.Kind == yaml.ScalarNode && node.Tag == "!!str" {
		key := strings.TrimSpace(node.Value)
		if key != "" {
			return key
		}
	}
	return "frontmatter key"
}

func relSlash(workspaceRoot string, path string) string {
	rel, err := filepath.Rel(workspaceRoot, path)
	if err != nil {
		return filepath.ToSlash(path)
	}
	return filepath.ToSlash(rel)
}
