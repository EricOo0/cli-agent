package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/bytedance/cli-agent/internal/tools"
)

func renderInfo(w io.Writer, text string) {
	fmt.Fprintf(w, "%s\n", text)
}

func renderAssistant(w io.Writer, text string) {
	fmt.Fprintf(w, "assistant> %s\n\n", text)
}

func renderError(w io.Writer, err error) {
	fmt.Fprintf(w, "error> %v\n", err)
}

func renderToolEvent(w io.Writer, event tools.ToolEvent) {
	switch event.Type {
	case tools.ToolEventStarted:
		fmt.Fprintf(w, "tool> start %s\n", event.Summary)
	case tools.ToolEventCompleted:
		fmt.Fprintf(w, "tool> done  %s\n", event.Tool)
		renderToolOutput(w, event.Tool, event.Output)
	case tools.ToolEventFailed:
		fmt.Fprintf(w, "tool> fail  %s: %s\n", event.Tool, event.Error)
	}
}

// renderToolOutput 展示工具执行结果中的关键信息。
func renderToolOutput(w io.Writer, toolName string, output string) {
	if output == "" {
		return
	}

	switch toolName {
	case "shell", "shell_status", "shell_interrupt", "shell_reset":
		var result struct {
			OK             bool   `json:"ok"`
			Status         string `json:"status"`
			Exists         bool   `json:"exists"`
			Cwd            string `json:"cwd"`
			CurrentCommand string `json:"current_command"`
			LastExitCode   string `json:"last_exit_code"`
			RecentOutput   string `json:"recent_output"`
			StatusMessage  string `json:"status_message"`
			Output         string `json:"output"`
			CleanupStatus  string `json:"cleanup_status"`
		}
		if err := json.Unmarshal([]byte(output), &result); err != nil {
			fmt.Fprintf(w, "  %s\n", truncateOutput(output))
			return
		}

		parts := make([]string, 0, 5)
		if strings.TrimSpace(result.Status) != "" {
			parts = append(parts, "status="+result.Status)
		}
		parts = append(parts, fmt.Sprintf("exists=%v", result.Exists))
		if cwd := strings.TrimSpace(result.Cwd); cwd != "" {
			parts = append(parts, "cwd="+cwd)
		}
		if cmd := strings.TrimSpace(result.CurrentCommand); cmd != "" {
			parts = append(parts, "cmd="+truncateOutput(cmd))
		}
		if exit := strings.TrimSpace(result.LastExitCode); exit != "" {
			parts = append(parts, "exit="+exit)
		}
		if len(parts) > 0 {
			fmt.Fprintf(w, "  %s\n", strings.Join(parts, " "))
		}
		if msg := strings.TrimSpace(result.Output); msg != "" {
			fmt.Fprintf(w, "  %s\n", truncateOutput(msg))
		}
		if msg := strings.TrimSpace(result.StatusMessage); msg != "" {
			fmt.Fprintf(w, "  message: %s\n", truncateOutput(msg))
		}
		if recent := strings.TrimSpace(result.RecentOutput); recent != "" {
			fmt.Fprintf(w, "  recent: %s\n", truncateOutput(recent))
		}
		if cleanup := strings.TrimSpace(result.CleanupStatus); cleanup != "" {
			fmt.Fprintf(w, "  cleanup: %s\n", truncateOutput(cleanup))
		}
	case "read_file":
		// 读取内容不需要打印
	default:
		var result struct {
			OK bool `json:"ok"`
		}
		if err := json.Unmarshal([]byte(output), &result); err == nil && !result.OK {
			fmt.Fprintf(w, "  %s\n", truncateOutput(output))
		}
	}
}

func truncateOutput(s string) string {
	const maxLen = 200
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}

func renderTranscriptEvent(w io.Writer, event tools.TranscriptEvent) {
	switch event.Role {
	case "assistant":
		fmt.Fprintf(w, "assistant> %s\n", event.Content)
	case "tool":
		fmt.Fprintf(w, "tool> output %s\n", event.Content)
	}
}
