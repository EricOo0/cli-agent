package cli

import (
	"fmt"
	"os"
	"strings"

	"github.com/bytedance/cli-agent/internal/agentcatalog"
	"github.com/bytedance/cli-agent/internal/app"
	skillruntime "github.com/bytedance/cli-agent/internal/skills"
	"github.com/spf13/cobra"
)

func NewRootCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:           "agent",
		Short:         "Local-first terminal AI agent MVP",
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return cmd.Help()
		},
	}

	cmd.CompletionOptions.DisableDefaultCmd = true
	cmd.AddCommand(newChatCmd())
	cmd.AddCommand(newConfigCmd())
	cmd.AddCommand(newStatusCmd())
	cmd.AddCommand(newInspectCmd())
	cmd.AddCommand(newExportCmd())
	cmd.AddCommand(newAgentsCmd())
	cmd.AddCommand(newSkillsCmd())

	return cmd
}

func loadSkillsIndexForCLI() (*skillruntime.Index, error) {
	workspaceRoot, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	return skillruntime.BuildIndex(workspaceRoot, skillruntime.Scan(workspaceRoot)), nil
}

func newSkillsCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "skills",
		Short: "Inspect project skills",
		RunE: func(cmd *cobra.Command, args []string) error {
			return cmd.Help()
		},
	}

	cmd.AddCommand(newSkillsListCmd())
	cmd.AddCommand(newSkillsSearchCmd())
	cmd.AddCommand(newSkillsShowCmd())
	return cmd
}

func newSkillsListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List available skills",
		RunE: func(cmd *cobra.Command, args []string) error {
			index, err := loadSkillsIndexForCLI()
			if err != nil {
				return err
			}

			_, err = fmt.Fprintln(cmd.OutOrStdout(), index.FormatList(50, true))
			return err
		},
	}
}

func newSkillsSearchCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "search <query>",
		Short: "Search skills by keyword",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			index, err := loadSkillsIndexForCLI()
			if err != nil {
				return err
			}

			query := strings.Join(args, " ")
			_, err = fmt.Fprintln(cmd.OutOrStdout(), index.FormatSearch(query, true))
			return err
		},
	}
}

func newSkillsShowCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "show <name>",
		Short: "Show a skill's instructions",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			index, err := loadSkillsIndexForCLI()
			if err != nil {
				return err
			}

			output, loadErr := index.FormatLoad(args[0])
			if loadErr != nil {
				if output != "" {
					_, _ = fmt.Fprintln(cmd.ErrOrStderr(), output)
				}
				return loadErr
			}

			_, err = fmt.Fprintln(cmd.OutOrStdout(), output)
			return err
		},
	}
}

func newAgentsCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "agents",
		Short: "List built-in agents",
		RunE: func(cmd *cobra.Command, args []string) error {
			for _, agent := range agentcatalog.List() {
				aliases := "-"
				if len(agent.Aliases) > 0 {
					aliases = strings.Join(agent.Aliases, ",")
				}
				if _, err := fmt.Fprintf(cmd.OutOrStdout(), "%-23s aliases: %-13s %s\n", agent.Name, aliases, agent.Description); err != nil {
					return err
				}
			}
			return nil
		},
	}
}

func newConfigCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Show configuration helpers",
		RunE: func(cmd *cobra.Command, args []string) error {
			return cmd.Help()
		},
	}

	cmd.AddCommand(&cobra.Command{
		Use:   "env",
		Short: "Print a shell template for required environment variables",
		RunE: func(cmd *cobra.Command, args []string) error {
			_, err := fmt.Fprintln(cmd.OutOrStdout(), `export AGENT_PROVIDER=openai-compatible
export AGENT_BASE_URL=https://your-openai-compatible-endpoint/v1
export AGENT_API_KEY=your-api-key
export AGENT_MODEL=your-model-id
export AGENT_TIMEOUT=2m
export AGENT_DB_PATH=.cli-agent/agent.db
# Optional: appended after the selected built-in Agent prompt.
export AGENT_SYSTEM_PROMPT='Always answer in concise Chinese and call out missing data.'`)
			return err
		},
	})

	return cmd
}

func newExportCmd() *cobra.Command {
	var sessionID string
	var limit int

	cmd := &cobra.Command{
		Use:   "export",
		Short: "Export a session inspect view to local JSON",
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

			path, err := application.ExportService.ExportSessionJSON(cmd.Context(), sessionID, limit)
			if err != nil {
				return err
			}

			_, err = fmt.Fprintf(cmd.OutOrStdout(), "export> %s\n", path)
			return err
		},
	}

	cmd.Flags().StringVar(&sessionID, "session", "", "session id to export; defaults to latest session")
	cmd.Flags().IntVar(&limit, "limit", 50, "maximum number of recent messages/tools/events to export")
	return cmd
}
