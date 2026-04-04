package cmd

import (
	"encoding/json"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/ryo-morimoto/devmon/internal/logging"
)

func newLogsCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "logs",
		Short: "Read structured monitor logs",
		RunE: func(cmd *cobra.Command, args []string) error {
			options, err := resolveRootOptions(cmd)
			if err != nil {
				return err
			}

			logDir, err := logging.DefaultDir(options.logDir)
			if err != nil {
				return err
			}

			entries, err := logging.ReadAll(logDir)
			if err != nil {
				return err
			}

			if options.format == "json" {
				encoder := json.NewEncoder(cmd.OutOrStdout())
				return encoder.Encode(entries)
			}

			for _, entry := range entries {
				if _, err := fmt.Fprintf(cmd.OutOrStdout(), "%s [%s/%s] %s\n", entry.Timestamp.Format("2006-01-02T15:04:05Z07:00"), entry.Source, entry.Level, entry.Message); err != nil {
					return err
				}
			}

			return nil
		},
	}

	cmd.Flags().Bool("tail", false, "Stream new log entries as they arrive.")

	return cmd
}
