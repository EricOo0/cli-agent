package tools

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	einotool "github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/components/tool/utils"
)

type readFileInput struct {
	Path     string `json:"path" jsonschema:"description=要读取的文件路径"`
	MaxBytes int    `json:"max_bytes,omitempty" jsonschema:"description=最多读取的字节数,default=8192"`
}

type readFileOutput struct {
	OK           bool   `json:"ok"`
	Path         string `json:"path"`
	Content      string `json:"content"`
	Truncated    bool   `json:"truncated"`
	ArtifactPath string `json:"artifact_path"`
}

// NewReadFileTool 创建读取工作区文件的工具。
func NewReadFileTool(workspaceRoot string) (einotool.InvokableTool, error) {
	return utils.InferTool("read_file", "读取工作区内的文本文件内容。", func(ctx context.Context, input readFileInput) (readFileOutput, error) {
		path, err := resolveWorkspacePath(workspaceRoot, input.Path)
		if err != nil {
			return readFileOutput{}, err
		}

		content, err := os.ReadFile(path)
		if err != nil {
			return readFileOutput{}, fmt.Errorf("read file: %w", err)
		}

		maxBytes := input.MaxBytes
		if maxBytes <= 0 {
			maxBytes = 8192
		}

		output := readFileOutput{
			OK:           true,
			Path:         path,
			Content:      string(content),
			ArtifactPath: "",
		}

		if len(content) > maxBytes {
			output.Content = string(content[:maxBytes])
			output.Truncated = true
		}

		return output, nil
	})
}

func resolveWorkspacePath(workspaceRoot string, candidate string) (string, error) {
	candidate = strings.TrimSpace(candidate)
	if candidate == "" {
		return "", fmt.Errorf("path is required")
	}

	var resolved string
	if filepath.IsAbs(candidate) {
		resolved = filepath.Clean(candidate)
	} else {
		resolved = filepath.Join(workspaceRoot, candidate)
	}

	workspaceRoot = filepath.Clean(workspaceRoot)
	resolved = filepath.Clean(resolved)
	if resolved != workspaceRoot && !strings.HasPrefix(resolved, workspaceRoot+string(os.PathSeparator)) {
		return "", fmt.Errorf("path %q escapes workspace root", candidate)
	}

	return resolved, nil
}
