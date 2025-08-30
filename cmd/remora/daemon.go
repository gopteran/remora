package remora

import (
	"github.com/gopteran/remora/daemon"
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
			daemon.StartDaemonRouter()
		},
	}
	return cmd
}
