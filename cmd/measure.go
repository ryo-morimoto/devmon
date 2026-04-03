package cmd

import (
	"time"

	"github.com/spf13/cobra"
)

func newMeasureCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "measure",
		Short: "Run an ad hoc measurement session against a URL",
		RunE:  notImplementedRunner("measure"),
	}

	cmd.Flags().String("url", "", "Target URL to measure.")
	cmd.Flags().Duration("timeout", 30*time.Second, "Maximum time allowed for the measurement run.")
	mustMarkFlagRequired(cmd, "url")

	return cmd
}
