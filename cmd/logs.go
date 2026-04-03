package cmd

import "github.com/spf13/cobra"

func newLogsCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "logs",
		Short: "Read structured monitor logs",
		RunE:  notImplementedRunner("logs"),
	}

	cmd.Flags().Bool("tail", false, "Stream new log entries as they arrive.")

	return cmd
}
