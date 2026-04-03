package cmd

import "github.com/spf13/cobra"

func newScoreCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "score",
		Short: "Show the latest computed performance score",
		RunE:  notImplementedRunner("score"),
	}

	cmd.Flags().Bool("latest", true, "Read the latest score entry for the current project.")

	return cmd
}
