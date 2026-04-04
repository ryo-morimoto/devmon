package cmd

import (
	"errors"
	"fmt"
	"os/signal"
	"sync"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/spf13/cobra"

	"github.com/ryo-morimoto/devmon/internal/chrome"
	"github.com/ryo-morimoto/devmon/internal/logging"
	"github.com/ryo-morimoto/devmon/internal/monitor"
	"github.com/ryo-morimoto/devmon/internal/process"
)

func newStartCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "start",
		Short: "Start a dev server and begin monitoring it",
		RunE: func(cmd *cobra.Command, args []string) error {
			options, err := resolveRootOptions(cmd)
			if err != nil {
				return err
			}

			command, err := cmd.Flags().GetString("command")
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

			ctx, stop := signal.NotifyContext(cmd.Context(), shutdownSignals()...)
			defer stop()

			headless, err := cmd.Flags().GetBool("headless")
			if err != nil {
				return err
			}
			startupTimeout, err := cmd.Flags().GetDuration("startup-timeout")
			if err != nil {
				return err
			}

			stderrf(cmd, "logging to %s", store.Path())

			runner := process.Runner{Store: store}
			browserOutput := &logging.LineWriter{Store: store, Source: "chrome", Level: "info"}
			cdpOutput := &logging.LineWriter{Store: store, Source: "cdp", Level: "debug"}
			cdpBrowserOutput := &logging.LineWriter{Store: store, Source: "cdp-browser", Level: "debug"}
			defer func() { _ = browserOutput.Flush() }()
			defer func() { _ = cdpOutput.Flush() }()
			defer func() { _ = cdpBrowserOutput.Flush() }()

			chromeCtx, cancelChrome, err := chrome.Launch(
				ctx,
				headless,
				browserOutput,
				[]chromedp.ContextOption{
					chromedp.WithDebugf(func(format string, args ...any) {
						_, _ = fmt.Fprintf(cdpOutput, format+"\n", args...)
					}),
				},
				[]chromedp.BrowserOption{
					chromedp.WithBrowserDebugf(func(format string, args ...any) {
						_, _ = fmt.Fprintf(cdpBrowserOutput, format+"\n", args...)
					}),
				},
			)
			if err != nil {
				if appendErr := store.Append(logging.Entry{
					Timestamp: time.Now().UTC(),
					Source:    "devmon",
					Level:     "error",
					Message:   fmt.Sprintf("chrome launch failed: %v", err),
				}); appendErr != nil {
					return errors.Join(err, appendErr)
				}
				if flushErr := browserOutput.Flush(); flushErr != nil {
					return errors.Join(runner.Run(ctx, command), flushErr)
				}
				return runner.Run(ctx, command)
			}
			defer cancelChrome()

			monitorReady := make(chan struct{})
			monitorDone := make(chan struct{})
			monitorSession := monitor.Session{Store: store, Ready: monitorReady}
			processErrCh := make(chan error, 1)
			monitorErrCh := make(chan error, 1)
			var once sync.Once
			stopAll := func() { once.Do(stop) }

			go func() {
				processErr := runner.Run(ctx, command)
				select {
				case <-monitorReady:
				case <-monitorDone:
				case <-time.After(startupTimeout):
				}
				stopAll()
				processErrCh <- processErr
			}()

			go func() {
				defer close(monitorDone)
				monitorErrCh <- monitorSession.Run(chromeCtx)
			}()

			processErr := <-processErrCh
			monitorErr := <-monitorErrCh

			if monitorErr != nil {
				stderrf(cmd, "cdp monitoring failed: %v", monitorErr)
				appendErr := store.Append(logging.Entry{
					Timestamp: time.Now().UTC(),
					Source:    "devmon",
					Level:     "error",
					Message:   fmt.Sprintf("cdp monitoring failed: %v", monitorErr),
				})
				return errors.Join(processErr, appendErr)
			}

			return processErr
		},
	}

	cmd.Flags().Int("port", 0, "Expected application port for readiness checks.")
	cmd.Flags().String("command", "", "Command used to start the dev server.")
	cmd.Flags().Bool("headless", true, "Launch Chrome in headless mode when devmon owns the browser process.")
	cmd.Flags().Int("cdp-port", 9222, "Chrome DevTools Protocol port to bind or attach to.")
	cmd.Flags().Duration("startup-timeout", 30*time.Second, "Maximum time allowed for dev server startup.")

	mustMarkFlagRequired(cmd, "command")

	return cmd
}
