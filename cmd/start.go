package cmd

import (
	"time"

	"github.com/spf13/cobra"
)

func newStartCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "start",
		Short: "Start a dev server and begin monitoring it",
		RunE:  notImplementedRunner("start"),
	}

	cmd.Flags().Int("port", 0, "Expected application port for readiness checks.")
	cmd.Flags().String("command", "", "Command used to start the dev server.")
	cmd.Flags().Bool("headless", true, "Launch Chrome in headless mode when devmon owns the browser process.")
	cmd.Flags().Int("cdp-port", 9222, "Chrome DevTools Protocol port to bind or attach to.")
	cmd.Flags().Duration("startup-timeout", 30*time.Second, "Maximum time allowed for dev server startup.")

	return cmd
}
