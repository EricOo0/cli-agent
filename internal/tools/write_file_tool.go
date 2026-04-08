package tools

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	einotool "github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/components/tool/utils"
)

type writeFileInput struct {
	Path    string `json:"path" jsonschema:"description=要写入的文件路径"`
	Content string `json:"content" jsonschema:"description=写入文件的完整文本内容"`
	Append  bool   `json:"append,omitempty" jsonschema:"description=是否以追加模式写入"`
}

type writeFileOutput struct {
	OK           bool   `json:"ok"`
	Path         string `json:"path"`
	BytesWritten int    `json:"bytes_written"`
	Mode         string `json:"mode"`
	ArtifactPath string `json:"artifact_path"`
}

// NewWriteFileTool 创建写入工作区文件的工具。
func NewWriteFileTool(workspaceRoot string) (einotool.InvokableTool, error) {
	return utils.InferTool("write_file", "写入工作区内的文本文件内容。", func(ctx context.Context, input writeFileInput) (writeFileOutput, error) {
		path, err := resolveWorkspacePath(workspaceRoot, input.Path)
		if err != nil {
			return writeFileOutput{}, err
		}

		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return writeFileOutput{}, fmt.Errorf("create parent directory: %w", err)
		}

		flag := os.O_CREATE | os.O_WRONLY | os.O_TRUNC
		mode := "overwrite"
		if input.Append {
			flag = os.O_CREATE | os.O_WRONLY | os.O_APPEND
			mode = "append"
		}

		file, err := os.OpenFile(path, flag, 0o644)
		if err != nil {
			return writeFileOutput{}, fmt.Errorf("open file: %w", err)
		}
		defer file.Close()

		n, err := file.WriteString(input.Content)
		if err != nil {
			return writeFileOutput{}, fmt.Errorf("write file: %w", err)
		}

		return writeFileOutput{
			OK:           true,
			Path:         path,
			BytesWritten: n,
			Mode:         mode,
			ArtifactPath: "",
		}, nil
	})
}
