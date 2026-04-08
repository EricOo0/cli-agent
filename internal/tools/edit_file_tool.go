package tools

import (
	"context"
	"fmt"
	"os"
	"strings"

	einotool "github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/components/tool/utils"
)

type editFileInput struct {
	Path string `json:"path" jsonschema:"description=要编辑的文件路径"`
	// 模式一：精确字符串替换
	OldString string `json:"old_string,omitempty" jsonschema:"description=要替换的原始文本，必须在文件中唯一匹配"`
	NewString string `json:"new_string,omitempty" jsonschema:"description=替换后的文本"`
	// 模式二：行号范围替换
	StartLine int    `json:"start_line,omitempty" jsonschema:"description=起始行号（从1开始）"`
	EndLine   int    `json:"end_line,omitempty" jsonschema:"description=结束行号（含）"`
	Content   string `json:"content,omitempty" jsonschema:"description=替换该行范围的新内容"`
}

type editFileOutput struct {
	OK           bool   `json:"ok"`
	Path         string `json:"path"`
	Mode         string `json:"mode"`
	LinesChanged int    `json:"lines_changed"`
}

// NewEditFileTool 创建双模式文件编辑工具。
func NewEditFileTool(workspaceRoot string) (einotool.InvokableTool, error) {
	return utils.InferTool("edit_file", "编辑工作区内的文本文件，支持精确字符串替换或行号范围替换。", func(ctx context.Context, input editFileInput) (editFileOutput, error) {
		path, err := resolveWorkspacePath(workspaceRoot, input.Path)
		if err != nil {
			return editFileOutput{}, err
		}

		hasStringMode := input.OldString != ""
		hasLineMode := input.StartLine > 0

		if hasStringMode && hasLineMode {
			return editFileOutput{}, fmt.Errorf("不能同时使用 old_string 和 start_line，请选择一种编辑模式")
		}
		if !hasStringMode && !hasLineMode {
			return editFileOutput{}, fmt.Errorf("必须提供 old_string 或 start_line 之一")
		}

		content, err := os.ReadFile(path)
		if err != nil {
			return editFileOutput{}, fmt.Errorf("read file: %w", err)
		}
		original := string(content)

		if hasStringMode {
			return editStringReplace(path, original, input.OldString, input.NewString)
		}
		return editLineReplace(path, original, input.StartLine, input.EndLine, input.Content)
	})
}

// editStringReplace 执行精确字符串替换。
func editStringReplace(path, original, oldStr, newStr string) (editFileOutput, error) {
	count := strings.Count(original, oldStr)
	if count == 0 {
		return editFileOutput{}, fmt.Errorf("old_string 在文件中未找到匹配")
	}
	if count > 1 {
		return editFileOutput{}, fmt.Errorf("old_string 在文件中匹配了 %d 处，请提供更多上下文使其唯一", count)
	}

	result := strings.Replace(original, oldStr, newStr, 1)
	if err := os.WriteFile(path, []byte(result), 0o644); err != nil {
		return editFileOutput{}, fmt.Errorf("write file: %w", err)
	}

	oldLines := strings.Count(oldStr, "\n")
	newLines := strings.Count(newStr, "\n")
	changed := oldLines
	if newLines > oldLines {
		changed = newLines
	}
	if changed == 0 {
		changed = 1
	}

	return editFileOutput{
		OK:           true,
		Path:         path,
		Mode:         "string_replace",
		LinesChanged: changed,
	}, nil
}

// editLineReplace 执行行号范围替换。
func editLineReplace(path, original string, startLine, endLine int, newContent string) (editFileOutput, error) {
	lines := strings.Split(original, "\n")
	totalLines := len(lines)

	if startLine < 1 || startLine > totalLines {
		return editFileOutput{}, fmt.Errorf("start_line %d 超出文件范围（共 %d 行）", startLine, totalLines)
	}
	if endLine < startLine {
		return editFileOutput{}, fmt.Errorf("end_line %d 不能小于 start_line %d", endLine, startLine)
	}
	if endLine > totalLines {
		return editFileOutput{}, fmt.Errorf("end_line %d 超出文件范围（共 %d 行）", endLine, totalLines)
	}

	// 构建替换后的内容：前段 + 新内容 + 后段
	var parts []string
	if startLine > 1 {
		parts = append(parts, strings.Join(lines[:startLine-1], "\n"))
	}
	if newContent != "" {
		parts = append(parts, newContent)
	}
	if endLine < totalLines {
		parts = append(parts, strings.Join(lines[endLine:], "\n"))
	}

	result := strings.Join(parts, "\n")
	if err := os.WriteFile(path, []byte(result), 0o644); err != nil {
		return editFileOutput{}, fmt.Errorf("write file: %w", err)
	}

	replacedLines := endLine - startLine + 1
	newLines := 0
	if newContent != "" {
		newLines = strings.Count(newContent, "\n") + 1
	}
	changed := replacedLines
	if newLines > changed {
		changed = newLines
	}

	return editFileOutput{
		OK:           true,
		Path:         path,
		Mode:         "line_replace",
		LinesChanged: changed,
	}, nil
}
