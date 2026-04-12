package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/bytedance/cli-agent/internal/agentcatalog"
	"github.com/bytedance/cli-agent/internal/app"
	"github.com/bytedance/cli-agent/internal/runtime"
	"github.com/bytedance/cli-agent/internal/tools"
	"github.com/spf13/cobra"
)

func newChatCmd() *cobra.Command {
	var agentName string

	cmd := &cobra.Command{
		Use:   "chat",
		Short: "Start an interactive terminal chat session",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runChat(cmd, args, agentName)
		},
	}

	cmd.Flags().StringVar(&agentName, "agent", agentcatalog.DefaultAgentName, "built-in agent name or alias")
	return cmd
}

func runChat(cmd *cobra.Command, args []string, agentName string) error {
	cfg, err := app.LoadConfigFromEnv()
	if err != nil {
		return err
	}

	selectedAgent, err := agentcatalog.Resolve(agentName)
	if err != nil {
		return err
	}
	cfg.AgentName = selectedAgent.Name
	cfg.SystemPrompt = agentcatalog.ComposeSystemPrompt(selectedAgent, cfg.SystemPrompt)

	scanner := bufio.NewScanner(cmd.InOrStdin())
	scanner.Buffer(make([]byte, 0, 1024), 1024*1024)

	approval := buildApprovalHandler(cmd, scanner)

	application, err := app.BootstrapChatApp(cmd.Context(), cfg, approval)
	if err != nil {
		return err
	}
	if application.ShellManager != nil {
		defer application.ShellManager.CloseAll()
	}

	renderInfo(cmd.OutOrStdout(), "chat ready; type `exit` or `quit` to leave")

	sessionID := ""

	for {
		if _, err := fmt.Fprint(cmd.OutOrStdout(), "> "); err != nil {
			return err
		}

		if !scanner.Scan() {
			if err := scanner.Err(); err != nil {
				return err
			}

			if _, err := fmt.Fprintln(cmd.OutOrStdout()); err != nil {
				return err
			}
			return nil
		}

		input := strings.TrimSpace(scanner.Text())
		if input == "" {
			continue
		}

		switch strings.ToLower(input) {
		case "exit", "quit":
			renderInfo(cmd.OutOrStdout(), "bye")
			return nil
		}

		turnCtx := tools.WithToolEventHandler(cmd.Context(), func(event tools.ToolEvent) {
			renderToolEvent(cmd.OutOrStdout(), event)
		})
		turnCtx = tools.WithTranscriptEventHandler(turnCtx, func(event tools.TranscriptEvent) {
			renderTranscriptEvent(cmd.OutOrStdout(), event)
		})

		result, err := application.Orchestrator.RunTurn(turnCtx, runtime.ChatTurnRequest{
			SessionID: sessionID,
			UserInput: input,
		})
		if err != nil {
			renderError(cmd.ErrOrStderr(), err)
			continue
		}

		// session id 只在首次拿到时打印一次，方便用户后续复用，
		// 同时避免每轮输出都重复刷屏。
		if sessionID == "" && result.SessionID != "" {
			renderInfo(cmd.OutOrStdout(), "session> "+result.SessionID)
		}
		sessionID = result.SessionID

		renderAssistant(cmd.OutOrStdout(), result.AssistantText)
	}
}

// buildApprovalHandler 构造基于终端交互的用户确认回调。
func buildApprovalHandler(cmd *cobra.Command, scanner *bufio.Scanner) tools.ApprovalHandler {
	w := cmd.OutOrStdout()

	return func(ctx context.Context, req tools.ApprovalRequest) (tools.ApprovalResult, error) {
		// 根据工具类型展示不同的确认信息
		switch req.ToolName {
		case "shell":
			renderShellApproval(w, req.ArgsJSON)
		case "edit_file":
			renderEditFileApproval(w, req.ArgsJSON)
		case "write_file":
			renderWriteFileApproval(w, req.ArgsJSON)
		default:
			fmt.Fprintf(w, "🔧 %s> %s\n", req.ToolName, truncateApprovalArgs(req.ArgsJSON))
		}

		for {
			if req.Editable {
				fmt.Fprint(w, "  [y] 执行  [n] 跳过  [e] 编辑命令: ")
			} else {
				fmt.Fprint(w, "  [y] 执行  [n] 跳过: ")
			}

			if !scanner.Scan() {
				return tools.ApprovalResult{Approved: false}, nil
			}

			choice := strings.TrimSpace(strings.ToLower(scanner.Text()))
			switch choice {
			case "y", "yes":
				return tools.ApprovalResult{Approved: true}, nil
			case "n", "no":
				return tools.ApprovalResult{Approved: false}, nil
			case "e", "edit":
				if !req.Editable {
					fmt.Fprintln(w, "  该工具不支持编辑参数")
					continue
				}
				editedArgs, err := promptEditShellCommand(w, scanner, req.ArgsJSON)
				if err != nil {
					return tools.ApprovalResult{}, err
				}
				req.ArgsJSON = editedArgs
				renderShellApproval(w, editedArgs)
				// 编辑后继续循环让用户确认
				continue
			default:
				continue
			}
		}
	}
}

// promptEditShellCommand 让用户编辑 shell 命令。
func promptEditShellCommand(w io.Writer, scanner *bufio.Scanner, argsJSON string) (string, error) {
	var shellArgs struct {
		Command string `json:"command"`
		Workdir string `json:"workdir,omitempty"`
	}
	_ = json.Unmarshal([]byte(argsJSON), &shellArgs)

	fmt.Fprint(w, "  编辑命令> ")
	if !scanner.Scan() {
		return argsJSON, nil
	}

	newCmd := strings.TrimSpace(scanner.Text())
	if newCmd == "" {
		return argsJSON, nil
	}

	shellArgs.Command = newCmd
	edited, err := json.Marshal(shellArgs)
	if err != nil {
		return argsJSON, nil
	}
	return string(edited), nil
}

// renderShellApproval 展示 shell 命令的确认信息。
func renderShellApproval(w io.Writer, argsJSON string) {
	var args struct {
		Command string `json:"command"`
	}
	if err := json.Unmarshal([]byte(argsJSON), &args); err == nil && args.Command != "" {
		fmt.Fprintf(w, "🔧 shell> %s\n", args.Command)
	} else {
		fmt.Fprintf(w, "🔧 shell> %s\n", truncateApprovalArgs(argsJSON))
	}
}

// renderEditFileApproval 展示 edit_file 的确认信息。
func renderEditFileApproval(w io.Writer, argsJSON string) {
	var args struct {
		Path      string `json:"path"`
		OldString string `json:"old_string"`
		NewString string `json:"new_string"`
		StartLine int    `json:"start_line"`
		EndLine   int    `json:"end_line"`
	}
	if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
		fmt.Fprintf(w, "🔧 edit_file> %s\n", truncateApprovalArgs(argsJSON))
		return
	}

	if args.OldString != "" {
		fmt.Fprintf(w, "🔧 edit_file> %s (string_replace)\n", args.Path)
		fmt.Fprintf(w, "  - old: %q\n", truncateApprovalArgs(args.OldString))
		fmt.Fprintf(w, "  + new: %q\n", truncateApprovalArgs(args.NewString))
	} else {
		fmt.Fprintf(w, "🔧 edit_file> %s (line_replace L%d-%d)\n", args.Path, args.StartLine, args.EndLine)
	}
}

// renderWriteFileApproval 展示 write_file 的确认信息。
func renderWriteFileApproval(w io.Writer, argsJSON string) {
	var args struct {
		Path    string `json:"path"`
		Content string `json:"content"`
		Append  bool   `json:"append"`
	}
	if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
		fmt.Fprintf(w, "🔧 write_file> %s\n", truncateApprovalArgs(argsJSON))
		return
	}

	mode := "overwrite"
	if args.Append {
		mode = "append"
	}
	fmt.Fprintf(w, "🔧 write_file> %s (%s, %d bytes)\n", args.Path, mode, len(args.Content))
}

func truncateApprovalArgs(s string) string {
	const maxLen = 120
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}
