package cli

import (
	"fmt"
	"strings"
	"time"

	"github.com/bytedance/cli-agent/internal/app"
	"github.com/bytedance/cli-agent/internal/domain"
	"github.com/spf13/cobra"
)

func newInspectCmd() *cobra.Command {
	var sessionID string
	var limit int

	cmd := &cobra.Command{
		Use:   "inspect",
		Short: "Inspect recent messages, tools, tasks, and events for a session",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := app.LoadConfigFromEnv()
			if err != nil {
				return err
			}

			application, err := app.BootstrapLocalApp(cmd.Context(), cfg)
			if err != nil {
				return err
			}

			if sessionID == "" {
				session, err := application.SessionRepo.GetLatest(cmd.Context())
				if err != nil {
					return err
				}
				sessionID = session.ID
			}

			view, err := application.InspectService.LoadSessionView(cmd.Context(), sessionID, limit)
			if err != nil {
				return err
			}

			openCount, runningCount, blockedCount, doneCount := summarizeTasks(view.Tasks)

			fmt.Fprintf(cmd.OutOrStdout(), "session> %s\n", view.Session.ID)
			fmt.Fprintf(cmd.OutOrStdout(), "title> %s\n", emptyAsDash(view.Session.Title))
			fmt.Fprintf(cmd.OutOrStdout(), "goal> %s\n", emptyAsDash(view.Session.Goal))
			fmt.Fprintf(cmd.OutOrStdout(), "status> %s\n", view.Session.Status)
			fmt.Fprintf(cmd.OutOrStdout(), "updated> %s\n", formatInspectTime(view.Session.UpdatedAt))
			fmt.Fprintf(cmd.OutOrStdout(), "summary> messages=%d tools=%d events=%d tasks(open=%d running=%d blocked=%d done=%d)\n",
				len(view.Messages), len(view.Tools), len(view.Events), openCount, runningCount, blockedCount, doneCount)

			fmt.Fprintf(cmd.OutOrStdout(), "\nshell>\n")
			if view.Shell == nil {
				fmt.Fprintf(cmd.OutOrStdout(), "  (none)\n")
			} else {
				fmt.Fprintf(cmd.OutOrStdout(), "  tool=%s status=%s exists=%v cwd=%s exit=%s\n",
					view.Shell.SourceTool,
					emptyAsDash(view.Shell.Status),
					view.Shell.Exists,
					emptyAsDash(view.Shell.Cwd),
					emptyAsDash(view.Shell.LastExitCode),
				)
				if strings.TrimSpace(view.Shell.CurrentCommand) != "" {
					fmt.Fprintf(cmd.OutOrStdout(), "  command=%s elapsed_ms=%d idle_ms=%d\n",
						compactInspectText(view.Shell.CurrentCommand, 120),
						view.Shell.ElapsedMS,
						view.Shell.IdleMS,
					)
				}
				if strings.TrimSpace(view.Shell.StatusMessage) != "" {
					fmt.Fprintf(cmd.OutOrStdout(), "  message=%s\n", compactInspectText(view.Shell.StatusMessage, 120))
				}
				if strings.TrimSpace(view.Shell.CleanupStatus) != "" {
					fmt.Fprintf(cmd.OutOrStdout(), "  cleanup=%s\n", compactInspectText(view.Shell.CleanupStatus, 120))
				}
				if strings.TrimSpace(view.Shell.RecentOutput) != "" {
					fmt.Fprintf(cmd.OutOrStdout(), "  recent=%s\n", compactInspectText(view.Shell.RecentOutput, 120))
				}
			}

			fmt.Fprintf(cmd.OutOrStdout(), "\nmessages>\n")
			if len(view.Messages) == 0 {
				fmt.Fprintf(cmd.OutOrStdout(), "  (none)\n")
			} else {
				for index, message := range view.Messages {
					fmt.Fprintf(cmd.OutOrStdout(), "  %02d. [%s] %s\n", index+1, message.Role, compactInspectText(message.Content, 160))
				}
			}

			fmt.Fprintf(cmd.OutOrStdout(), "\ntools>\n")
			if len(view.Tools) == 0 {
				fmt.Fprintf(cmd.OutOrStdout(), "  (none)\n")
			} else {
				for index, tool := range view.Tools {
					line := fmt.Sprintf("  %02d. [%s] %s", index+1, tool.Status, tool.ToolName)
					if strings.TrimSpace(tool.InputJSON) != "" {
						line += " args=" + compactInspectText(tool.InputJSON, 120)
					}
					if strings.TrimSpace(tool.OutputText) != "" {
						line += " out=" + compactInspectText(tool.OutputText, 120)
					}
					if strings.TrimSpace(tool.ErrorText) != "" {
						line += " error=" + compactInspectText(tool.ErrorText, 120)
					}
					fmt.Fprintln(cmd.OutOrStdout(), line)
				}
			}

			fmt.Fprintf(cmd.OutOrStdout(), "\ntasks>\n")
			if len(view.Tasks) == 0 {
				fmt.Fprintf(cmd.OutOrStdout(), "  (none)\n")
			} else {
				for _, task := range view.Tasks {
					fmt.Fprintf(cmd.OutOrStdout(), "  - [%s] #%d %s\n", task.Status, task.Position, compactInspectText(task.Title, 120))
				}
			}

			fmt.Fprintf(cmd.OutOrStdout(), "\nevents>\n")
			if len(view.Events) == 0 {
				fmt.Fprintf(cmd.OutOrStdout(), "  (none)\n")
			} else {
				for index, event := range view.Events {
					fmt.Fprintf(cmd.OutOrStdout(), "  %02d. %s %s\n", index+1, event.Type, compactInspectText(event.Summary, 120))
				}
			}

			return nil
		},
	}

	cmd.Flags().StringVar(&sessionID, "session", "", "session id to inspect; defaults to latest session")
	cmd.Flags().IntVar(&limit, "limit", 20, "maximum number of recent messages/tools/events to show")
	return cmd
}

func summarizeTasks(tasks []domain.Task) (openCount int, runningCount int, blockedCount int, doneCount int) {
	for _, task := range tasks {
		switch task.Status {
		case domain.TaskStatusOpen:
			openCount++
		case domain.TaskStatusRunning:
			runningCount++
		case domain.TaskStatusBlocked:
			blockedCount++
		case domain.TaskStatusDone:
			doneCount++
		}
	}

	return
}

func compactInspectText(value string, maxLen int) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "-"
	}

	value = strings.ReplaceAll(value, "\n", " ")
	value = strings.Join(strings.Fields(value), " ")
	if len(value) <= maxLen {
		return value
	}

	return value[:maxLen] + "..."
}

func emptyAsDash(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "-"
	}

	return value
}

func formatInspectTime(t time.Time) string {
	if t.IsZero() {
		return "-"
	}

	return t.Local().Format("2006-01-02 15:04:05")
}
