package tools

import (
	"context"
	"fmt"
	"strings"

	"github.com/bytedance/cli-agent/internal/shellsession"
	einotool "github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/components/tool/utils"
)

type shellResetOutput struct {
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
	Output         string `json:"output"`
	CleanupStatus  string `json:"cleanup_status,omitempty"`
}

func NewShellResetTool(manager *shellsession.Manager) (einotool.InvokableTool, error) {
	return utils.InferTool("shell_reset", "重置当前 shell session。", func(ctx context.Context, input struct{}) (shellResetOutput, error) {
		if manager == nil {
			return shellResetOutput{}, fmt.Errorf("shell manager is required")
		}
		execCtx, ok := ExecutionContextFromContext(ctx)
		if !ok || strings.TrimSpace(execCtx.SessionID) == "" {
			return shellResetOutput{}, fmt.Errorf("missing session context for shell_reset")
		}
		result := manager.Reset(execCtx.SessionID)
		snapshot := result.Snapshot
		return shellResetOutput{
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
			Output:         result.Output,
			CleanupStatus:  result.CleanupStatus,
		}, nil
	})
}
