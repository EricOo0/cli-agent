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

type shellStatusInput struct {
	WaitMS int `json:"wait_ms,omitempty" jsonschema:"description=等待状态变化的毫秒数,default=1000"`
}

type shellStatusOutput struct {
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
}

func NewShellStatusTool(manager *shellsession.Manager) (einotool.InvokableTool, error) {
	return utils.InferTool("shell_status", "查看当前 shell session 的状态。", func(ctx context.Context, input shellStatusInput) (shellStatusOutput, error) {
		if manager == nil {
			return shellStatusOutput{}, fmt.Errorf("shell manager is required")
		}
		execCtx, ok := ExecutionContextFromContext(ctx)
		if !ok || strings.TrimSpace(execCtx.SessionID) == "" {
			return shellStatusOutput{}, fmt.Errorf("missing session context for shell_status")
		}
		snapshot := manager.Status(execCtx.SessionID, time.Duration(input.WaitMS)*time.Millisecond)
		return shellStatusOutput{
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
		}, nil
	})
}
