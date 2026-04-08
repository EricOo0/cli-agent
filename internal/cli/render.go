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
	case "shell":
		var result struct {
			OK       bool   `json:"ok"`
			ExitCode int    `json:"exit_code"`
			Stdout   string `json:"stdout"`
			Stderr   string `json:"stderr"`
		}
		if err := json.Unmarshal([]byte(output), &result); err != nil {
			return
		}
		if !result.OK {
			if stderr := strings.TrimSpace(result.Stderr); stderr != "" {
				fmt.Fprintf(w, "  exit=%d stderr: %s\n", result.ExitCode, truncateOutput(stderr))
			} else {
				fmt.Fprintf(w, "  exit=%d\n", result.ExitCode)
			}
		} else if stdout := strings.TrimSpace(result.Stdout); stdout != "" {
			fmt.Fprintf(w, "  %s\n", truncateOutput(stdout))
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
