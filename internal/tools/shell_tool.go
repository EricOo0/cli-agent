// ignore_security_alert_file RCE
package tools

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"

	einotool "github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/components/tool/utils"
)

type shellInput struct {
	Command string `json:"command" jsonschema:"description=要执行的完整 shell 命令"`
	Workdir string `json:"workdir,omitempty" jsonschema:"description=相对工作区的执行目录"`
}

type shellOutput struct {
	OK           bool   `json:"ok"`
	Command      string `json:"command"`
	ExitCode     int    `json:"exit_code"`
	Stdout       string `json:"stdout"`
	Stderr       string `json:"stderr"`
	Truncated    bool   `json:"truncated"`
	ArtifactPath string `json:"artifact_path"`
}

// NewShellTool 创建全能 shell 工具，通过 sh -c 执行任意命令。
// 安全性由 Registry 的权限确认机制保障。
func NewShellTool(workspaceRoot string) (einotool.InvokableTool, error) {
	return utils.InferTool("shell", "执行 shell 命令，支持管道、重定向等 shell 特性。", func(ctx context.Context, input shellInput) (shellOutput, error) {
		command := strings.TrimSpace(input.Command)
		if command == "" {
			return shellOutput{}, fmt.Errorf("command cannot be empty")
		}

		workdir := workspaceRoot
		if strings.TrimSpace(input.Workdir) != "" {
			resolved, err := resolveWorkspacePath(workspaceRoot, input.Workdir)
			if err != nil {
				return shellOutput{}, err
			}
			workdir = resolved
		}

		cmd := exec.CommandContext(ctx, "sh", "-c", command)
		cmd.Dir = workdir

		var stdout bytes.Buffer
		var stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr

		err := cmd.Run()
		exitCode := 0
		if err != nil {
			if exitErr, ok := err.(*exec.ExitError); ok {
				exitCode = exitErr.ExitCode()
			} else {
				return shellOutput{}, fmt.Errorf("run command: %w", err)
			}
		}

		const maxOutputLen = 8000
		stdoutText, stdoutTruncated := truncateString(stdout.String(), maxOutputLen)
		stderrText, stderrTruncated := truncateString(stderr.String(), maxOutputLen)

		return shellOutput{
			OK:           err == nil,
			Command:      command,
			ExitCode:     exitCode,
			Stdout:       stdoutText,
			Stderr:       stderrText,
			Truncated:    stdoutTruncated || stderrTruncated,
			ArtifactPath: "",
		}, nil
	})
}

func truncateString(value string, maxLen int) (string, bool) {
	if len(value) <= maxLen {
		return value, false
	}
	return value[:maxLen], true
}
