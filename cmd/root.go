package cmd

import (
	"encoding/json"
	"fmt"
	"os"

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
		newDoctorCmd(),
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

func writeOutput(cmd *cobra.Command, format string, value any) error {
	if format == "json" {
		encoder := json.NewEncoder(cmd.OutOrStdout())
		encoder.SetIndent("", "  ")
		return encoder.Encode(value)
	}

	_, err := fmt.Fprint(cmd.OutOrStdout(), value)
	if err != nil {
		return err
	}
	if stringer, ok := value.(fmt.Stringer); ok {
		_ = stringer
		return nil
	}
	_, err = fmt.Fprintln(cmd.OutOrStdout())
	return err
}

func resolveRootOptions(cmd *cobra.Command) (*rootOptions, error) {
	format, err := cmd.Root().PersistentFlags().GetString("format")
	if err != nil {
		return nil, err
	}
	verbose, err := cmd.Root().PersistentFlags().GetBool("verbose")
	if err != nil {
		return nil, err
	}
	logDir, err := cmd.Root().PersistentFlags().GetString("log-dir")
	if err != nil {
		return nil, err
	}
	return &rootOptions{format: format, verbose: verbose, logDir: logDir}, nil
}

func stderrf(cmd *cobra.Command, format string, args ...any) {
	_, _ = fmt.Fprintf(os.Stderr, format+"\n", args...)
}
