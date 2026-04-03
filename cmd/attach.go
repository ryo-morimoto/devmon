package cmd

import "github.com/spf13/cobra"

func newAttachCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "attach",
		Short: "Attach to an existing browser session for monitoring",
		RunE:  notImplementedRunner("attach"),
	}

	cmd.Flags().String("cdp", "", "WebSocket URL for an existing Chrome DevTools Protocol endpoint.")
	mustMarkFlagRequired(cmd, "cdp")

	return cmd
}
