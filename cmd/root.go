package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
)

type rootOptions struct {
	format  string
	verbose bool
	logDir  string
}

// Execute runs the root command.
func Execute() error {
	return NewRootCmd().Execute()
}

// NewRootCmd builds the top-level devmon command tree.
func NewRootCmd() *cobra.Command {
	options := &rootOptions{}

	cmd := &cobra.Command{
		Use:           "devmon",
		Short:         "Monitor dev servers and expose agent-readable diagnostics",
		Long:          "devmon is a Go CLI for bootstrapping dev server monitoring, log capture, and browser-side diagnostics.",
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return cmd.Help()
		},
	}

	cmd.PersistentFlags().StringVar(&options.format, "format", "text", "Output format. Supported values: text, json.")
	cmd.PersistentFlags().BoolVar(&options.verbose, "verbose", false, "Enable verbose diagnostic logging.")
	cmd.PersistentFlags().StringVar(&options.logDir, "log-dir", "", "Directory used for persisted logs and score artifacts.")

	cmd.AddCommand(
		newStartCmd(),
		newAttachCmd(),
		newMeasureCmd(),
		newLogsCmd(),
		newErrorsCmd(),
		newScoreCmd(),
	)

	return cmd
}

func notImplementedRunner(commandName string) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, args []string) error {
		return fmt.Errorf("%s is not implemented yet", commandName)
	}
}

func mustMarkFlagRequired(cmd *cobra.Command, name string) {
	if err := cmd.MarkFlagRequired(name); err != nil {
		panic(err)
	}
}
