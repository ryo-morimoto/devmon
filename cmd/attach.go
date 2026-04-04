package cmd

import (
	"os/signal"

	"github.com/spf13/cobra"

	"github.com/ryo-morimoto/devmon/internal/chrome"
	"github.com/ryo-morimoto/devmon/internal/logging"
	"github.com/ryo-morimoto/devmon/internal/monitor"
)

func newAttachCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "attach",
		Short: "Attach to an existing browser session for monitoring",
		RunE: func(cmd *cobra.Command, args []string) error {
			options, err := resolveRootOptions(cmd)
			if err != nil {
				return err
			}
			cdpURL, err := cmd.Flags().GetString("cdp")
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

			targetCtx, cancel, err := chrome.Dial(ctx, cdpURL)
			if err != nil {
				return err
			}
			defer cancel()

			stderrf(cmd, "logging to %s", store.Path())

			session := monitor.Session{Store: store}
			return session.Run(targetCtx)
		},
	}

	cmd.Flags().String("cdp", "", "WebSocket URL for an existing Chrome DevTools Protocol endpoint.")
	mustMarkFlagRequired(cmd, "cdp")

	return cmd
}
