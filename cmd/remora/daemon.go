package remora

import (
	"github.com/gopteran/remora/daemon"
	"github.com/gopteran/remora/pkg/config"
	"github.com/gopteran/remora/pkg/logging"
	"github.com/spf13/cobra"
)

func initDaemonCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "daemon",
		Short: "Start the daemon",
		Long:  "Start the Remora daemon to handle background tasks and services.",
		Run: func(cmd *cobra.Command, args []string) {
			if daemon.IsDaemonRunning() {
				cmd.PrintErrf("Daemon is already running\n")
				return
			}

			// Load configuration
			cfg, err := config.Load("")
			if err != nil {
				cmd.PrintErrf("Failed to load configuration: %v\n", err)
				return
			}

			// Initialize logger
			logger, err := logging.NewLogger(cfg.GetLogConfig())
			if err != nil {
				cmd.PrintErrf("Failed to initialize logger: %v\n", err)
				return
			}

			daemon.StartDaemonRouter(cfg, logger)
		},
	}
	return cmd
}
