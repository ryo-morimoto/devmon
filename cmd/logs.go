package cmd

import (
	"encoding/json"
	"fmt"
	"time"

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
			tail, err := cmd.Flags().GetBool("tail")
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

			if tail {
				if err := writeLogEntries(cmd, options.format, entries, true); err != nil {
					return err
				}

				return logging.Stream(cmd.Context(), logDir, len(entries), 250*time.Millisecond, func(entry logging.Entry) error {
					return writeLogEntries(cmd, options.format, []logging.Entry{entry}, true)
				})
			}

			return writeLogEntries(cmd, options.format, entries, false)
		},
	}

	cmd.Flags().Bool("tail", false, "Stream new log entries as they arrive.")

	return cmd

}

func writeLogEntries(cmd *cobra.Command, format string, entries []logging.Entry, streaming bool) error {
	if format == "json" {
		encoder := json.NewEncoder(cmd.OutOrStdout())
		if streaming {
			for _, entry := range entries {
				if err := encoder.Encode(entry); err != nil {
					return err
				}
			}
			return nil
		}
		return encoder.Encode(entries)
	}

	for _, entry := range entries {
		if _, err := fmt.Fprintf(cmd.OutOrStdout(), "%s [%s/%s] %s\n", entry.Timestamp.Format("2006-01-02T15:04:05Z07:00"), entry.Source, entry.Level, entry.Message); err != nil {
			return err
		}
	}

	return nil
}
