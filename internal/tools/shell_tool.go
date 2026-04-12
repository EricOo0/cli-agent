// ignore_security_alert_file RCE
package tools

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/bytedance/cli-agent/internal/shellsession"
	einotool "github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/components/tool/utils"
)

type shellInput struct {
	Command string `json:"command" jsonschema:"description=要执行的完整 shell 命令"`
	WaitMS  int    `json:"wait_ms,omitempty" jsonschema:"description=等待命令完成的毫秒数,default=1500"`
}

type shellOutput struct {
	OK             bool   `json:"ok"`
	Command        string `json:"command"`
	Status         string `json:"status"`
	Exists         bool   `json:"exists"`
	SessionShellID string `json:"session_shell_id"`
	Cwd            string `json:"cwd"`
	CurrentCommand string `json:"current_command"`
	ElapsedMS      int64  `json:"elapsed_ms"`
	IdleMS         int64  `json:"idle_ms"`
	LastExitCode   string `json:"last_exit_code"`
	RecentOutput   string `json:"recent_output"`
	StatusMessage  string `json:"status_message"`
	CleanupStatus  string `json:"cleanup_status,omitempty"`
	ArtifactPath   string `json:"artifact_path"`
}

// NewShellTool 创建长活 shell 工具，通过 chat session 绑定的 shell session 执行命令。
func NewShellTool(manager *shellsession.Manager) (einotool.InvokableTool, error) {
	return utils.InferTool("shell", "执行 shell 命令，支持管道、重定向等 shell 特性。", func(ctx context.Context, input shellInput) (shellOutput, error) {
		command := strings.TrimSpace(input.Command)
		if command == "" {
			return shellOutput{}, fmt.Errorf("command cannot be empty")
		}

		execCtx, ok := ExecutionContextFromContext(ctx)
		if !ok || strings.TrimSpace(execCtx.SessionID) == "" {
			return shellOutput{}, fmt.Errorf("missing session context for shell")
		}

		if manager == nil {
			return shellOutput{}, fmt.Errorf("shell manager is required")
		}

		result := manager.Run(execCtx.SessionID, command, time.Duration(input.WaitMS)*time.Millisecond)
		snapshot := result.Snapshot

		return shellOutput{
			OK:             snapshot.Status != shellsession.ShellStateBroken,
			Command:        command,
			Status:         string(snapshot.Status),
			Exists:         snapshot.Exists,
			SessionShellID: snapshot.SessionShellID,
			Cwd:            snapshot.Cwd,
			CurrentCommand: snapshot.CurrentCommand,
			ElapsedMS:      snapshot.ElapsedMS,
			IdleMS:         snapshot.IdleMS,
			LastExitCode:   snapshot.LastExitCode,
			RecentOutput:   snapshot.RecentOutput,
			StatusMessage:  snapshot.StatusMessage,
			CleanupStatus:  result.CleanupStatus,
			ArtifactPath:   "",
		}, nil
	})
}
