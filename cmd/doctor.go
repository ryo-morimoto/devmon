package cmd

import (
	"errors"
	"fmt"
	"os/signal"
	"time"

	"github.com/spf13/cobra"

	"github.com/ryo-morimoto/devmon/internal/chrome"
	"github.com/ryo-morimoto/devmon/internal/logging"
)

func newDoctorCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "doctor",
		Short: "Run diagnostic checks for browser monitoring",
	}

	cmd.AddCommand(newDoctorChromeCmd(), newDoctorChromedpCmd())
	return cmd
}

func newDoctorChromeCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "chrome",
		Short: "Launch Chromium directly and capture startup diagnostics",
		RunE: func(cmd *cobra.Command, args []string) error {
			options, err := resolveRootOptions(cmd)
			if err != nil {
				return err
			}

			logDir, err := logging.DefaultDir(options.logDir)
			if err != nil {
				return err
			}

			store, err := logging.OpenStore(logDir)
			if err != nil {
				return err
			}
			defer func() { _ = store.Close() }()

			headless, err := cmd.Flags().GetBool("headless")
			if err != nil {
				return err
			}
			timeout, err := cmd.Flags().GetDuration("timeout")
			if err != nil {
				return err
			}
			includeProtocol, err := cmd.Flags().GetBool("include-protocol")
			if err != nil {
				return err
			}

			ctx, stop := signal.NotifyContext(cmd.Context(), shutdownSignals()...)
			defer stop()

			stderrf(cmd, "logging to %s", store.Path())

			result, err := chrome.Diagnose(ctx, store, headless, timeout, includeProtocol)
			if err != nil {
				appendErr := store.Append(logging.Entry{
					Timestamp: time.Now().UTC(),
					Source:    "devmon",
					Level:     "error",
					Message:   fmt.Sprintf("chrome doctor failed: %v", err),
				})
				return errors.Join(err, appendErr)
			}

			return writeOutput(cmd, options.format, result)
		},
	}

	cmd.Flags().Bool("headless", true, "Launch Chromium in headless mode.")
	cmd.Flags().Duration("timeout", 10*time.Second, "Maximum time to wait for Chromium startup diagnostics.")
	cmd.Flags().Bool("include-protocol", false, "Include /json/protocol payload in JSON output.")
	return cmd
}

func newDoctorChromedpCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "chromedp",
		Short: "Run a minimal ExecAllocator reproducer and capture chromedp diagnostics",
		RunE: func(cmd *cobra.Command, args []string) error {
			options, err := resolveRootOptions(cmd)
			if err != nil {
				return err
			}

			logDir, err := logging.DefaultDir(options.logDir)
			if err != nil {
				return err
			}

			store, err := logging.OpenStore(logDir)
			if err != nil {
				return err
			}
			defer func() { _ = store.Close() }()

			headless, err := cmd.Flags().GetBool("headless")
			if err != nil {
				return err
			}
			timeout, err := cmd.Flags().GetDuration("timeout")
			if err != nil {
				return err
			}
			includeProtocol, err := cmd.Flags().GetBool("include-protocol")
			if err != nil {
				return err
			}

			ctx, stop := signal.NotifyContext(cmd.Context(), shutdownSignals()...)
			defer stop()

			stderrf(cmd, "logging to %s", store.Path())

			result, err := chrome.DiagnoseChromedp(ctx, store, headless, timeout, includeProtocol)
			if err != nil {
				appendErr := store.Append(logging.Entry{
					Timestamp: time.Now().UTC(),
					Source:    "devmon",
					Level:     "error",
					Message:   fmt.Sprintf("chromedp doctor failed: %v", err),
				})
				if writeErr := writeOutput(cmd, options.format, result); writeErr != nil {
					return errors.Join(err, appendErr, writeErr)
				}
				return errors.Join(err, appendErr)
			}

			return writeOutput(cmd, options.format, result)
		},
	}

	cmd.Flags().Bool("headless", true, "Launch Chromium in headless mode.")
	cmd.Flags().Duration("timeout", 20*time.Second, "Maximum time to wait for chromedp allocator diagnostics.")
	cmd.Flags().Bool("include-protocol", false, "Include /json/protocol payload in JSON output.")
	return cmd
}
