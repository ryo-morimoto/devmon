package cmd

import (
	"encoding/json"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/ryo-morimoto/devmon/internal/logging"
)

func newErrorsCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "errors",
		Short: "Show captured runtime and network errors",
		RunE: func(cmd *cobra.Command, args []string) error {
			options, err := resolveRootOptions(cmd)
			if err != nil {
				return err
			}
			limit, err := cmd.Flags().GetInt("limit")
			if err != nil {
				return err
			}

			logDir, err := logging.DefaultDir(options.logDir)
			if err != nil {
				return err
			}

			entries, err := logging.ReadErrors(logDir, limit)
			if err != nil {
				return err
			}

			if options.format == "json" {
				encoder := json.NewEncoder(cmd.OutOrStdout())
				return encoder.Encode(entries)
			}

			for _, entry := range entries {
				if _, err := fmt.Fprintf(cmd.OutOrStdout(), "%s [%s] %s\n", entry.Timestamp.Format("2006-01-02T15:04:05Z07:00"), entry.Source, entry.Message); err != nil {
					return err
				}
			}

			return nil
		},
	}

	cmd.Flags().Int("limit", 50, "Maximum number of error entries to display.")

	return cmd
}
