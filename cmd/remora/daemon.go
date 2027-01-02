package remora

import (
	"crypto/tls"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"syscall"
	"time"

	"github.com/gopteran/remora/daemon"
	"github.com/gopteran/remora/daemon/filesystem"
	"github.com/gopteran/remora/pkg/config"
	"github.com/gopteran/remora/pkg/logging"
	"github.com/spf13/cobra"
)

func initDaemonCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "daemon",
		Short: "Manage the Remora daemon",
		Long:  "Manage the Remora daemon service (start, stop, status, restart).",
		RunE: func(cmd *cobra.Command, args []string) error {
			return cmd.Help()
		},
	}

	cmd.AddCommand(daemonStartCmd())
	cmd.AddCommand(daemonStopCmd())
	cmd.AddCommand(daemonRestartCmd())

	return cmd
}

func daemonStartCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "start",
		Short: "Start the daemon",
		Long:  "Start the Remora daemon to handle background tasks and services.",
		RunE: func(cmd *cobra.Command, args []string) error {
			if daemon.IsDaemonRunning() {
				cmd.PrintErrf("Daemon is already running\n")
				return nil
			}

			// Load configuration
			cfg, err := config.Load("")
			if err != nil {
				return fmt.Errorf("failed to load configuration: %v", err)
			}

			// Initialize logger
			logger, err := logging.NewLogger(cfg.GetLogConfig())
			if err != nil {
				return fmt.Errorf("failed to initialize logger: %v", err)
			}

			// Initialize filesystem paths
			if err := filesystem.Init(logger); err != nil {
				logger.Fatal().Err(err).Msg("Failed to initialize filesystem paths")
				return err
			}

			daemon.StartDaemonRouter(cfg, logger, filesystem.CertsDir)
			return nil
		},
	}
}

func daemonStopCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "stop",
		Short: "Stop the daemon",
		Long:  "Stop the running Remora daemon gracefully.",
		RunE: func(cmd *cobra.Command, args []string) error {
			// Find daemon process by searching for remora daemon processes
			output, err := exec.Command("pgrep", "-f", "remora.*daemon.*start").Output()
			if err != nil {
				cmd.PrintErrf("Daemon is not running\n")
				return nil
			}

			var pid int
			_, err = fmt.Sscanf(string(output), "%d", &pid)
			if err != nil {
				cmd.PrintErrf("Failed to parse daemon PID\n")
				return nil
			}

			// Send SIGTERM to daemon process
			proc, err := os.FindProcess(pid)
			if err != nil {
				cmd.PrintErrf("Daemon process not found (PID %d)\n", pid)
				return nil
			}

			if err := proc.Signal(syscall.SIGTERM); err != nil {
				cmd.PrintErrf("Failed to stop daemon: %v\n", err)
				return nil
			}

			cmd.Printf("Sent SIGTERM to daemon (PID %d)\n", pid)
			cmd.Println("Waiting for daemon to shut down...")
			time.Sleep(1 * time.Second)
			cmd.Println("Daemon stopped")
			return nil
		},
	}
}

func daemonStatusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Get daemon status",
		Long:  "Get the status of the running Remora daemon.",
		RunE: func(cmd *cobra.Command, args []string) error {
			client := &http.Client{
				Transport: &http.Transport{
					TLSClientConfig: &tls.Config{
						//gosec:disable G402 -- self-signed cert on localhost, request carries no credentials
						InsecureSkipVerify: true,
					},
				},
			}

			resp, err := client.Get("https://" + daemon.StatusHost() + "/status")
			if err != nil {
				cmd.PrintErrf("Daemon is not running or unreachable: %v\n", err)
				return nil
			}
			defer resp.Body.Close()

			if resp.StatusCode != http.StatusOK {
				cmd.PrintErrf("Failed to get daemon status (HTTP %d)\n", resp.StatusCode)
				return nil
			}

			// Print response body
			cmd.Println("Daemon Status:")
			fmt.Println(resp.Body)
			return nil
		},
	}
}

func daemonRestartCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "restart",
		Short: "Restart the daemon",
		Long:  "Restart the Remora daemon (stop and then start).",
		RunE: func(cmd *cobra.Command, args []string) error {
			// Stop the daemon
			cmd.Println("Stopping daemon...")
			stopCmd := daemonStopCmd()
			if err := stopCmd.RunE(cmd, args); err != nil {
				return err
			}

			// Wait a moment for graceful shutdown
			cmd.Println("Waiting for daemon to stop...")
			time.Sleep(2 * time.Second)

			// Start the daemon
			cmd.Println("Starting daemon...")
			startCmd := daemonStartCmd()
			return startCmd.RunE(cmd, args)
		},
	}
}

// findDaemonPIDs finds running daemon process IDs
func findDaemonPIDs() ([]int, error) {
	// Simple implementation - in production, you might use /proc
	// For now, return empty as we rely on HTTP API
	return []int{}, nil
}
