package cli

import (
	"fmt"

	"github.com/bytedance/cli-agent/internal/app"
	"github.com/spf13/cobra"
)

func newStatusCmd() *cobra.Command {
	var sessionID string

	cmd := &cobra.Command{
		Use:   "status",
		Short: "Show session status summary",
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

			view, err := application.InspectService.LoadSessionView(cmd.Context(), sessionID, 20)
			if err != nil {
				return err
			}

			var openCount, runningCount, blockedCount, doneCount int
			for _, task := range view.Tasks {
				switch task.Status {
				case "open":
					openCount++
				case "running":
					runningCount++
				case "blocked":
					blockedCount++
				case "done":
					doneCount++
				}
			}

			_, err = fmt.Fprintf(cmd.OutOrStdout(),
				"session> %s\nstatus> %s\nturns> %d\nmessages> %d\ntasks> open=%d running=%d blocked=%d done=%d\ntools> %d\nevents> %d\n",
				view.Session.ID,
				view.Session.Status,
				len(view.Messages)/2,
				len(view.Messages),
				openCount,
				runningCount,
				blockedCount,
				doneCount,
				len(view.Tools),
				len(view.Events),
			)
			return err
		},
	}

	cmd.Flags().StringVar(&sessionID, "session", "", "session id to inspect; defaults to latest session")
	return cmd
}
