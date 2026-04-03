package cmd

import "github.com/spf13/cobra"

func newErrorsCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "errors",
		Short: "Show captured runtime and network errors",
		RunE:  notImplementedRunner("errors"),
	}

	cmd.Flags().Int("limit", 50, "Maximum number of error entries to display.")

	return cmd
}
