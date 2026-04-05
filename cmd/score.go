package cmd

import (
	"context"
	"fmt"
	"os/signal"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/ryo-morimoto/devmon/internal/logging"
)

type scoreCommandResult struct {
	SessionID        string             `json:"sessionId,omitempty"`
	SessionStatus    string             `json:"sessionStatus,omitempty"`
	PrimaryTarget    string             `json:"primaryTarget,omitempty"`
	ScopeTarget      string             `json:"scopeTarget,omitempty"`
	Available        bool               `json:"available"`
	Reason           string             `json:"reason,omitempty"`
	Timestamp        *time.Time         `json:"timestamp,omitempty"`
	URL              string             `json:"url,omitempty"`
	Metrics          map[string]float64 `json:"metrics,omitempty"`
	Scores           map[string]float64 `json:"scores,omitempty"`
	MetricsAvailable []string           `json:"metricsAvailable,omitempty"`
	Performance      *float64           `json:"performance,omitempty"`
}

func (r scoreCommandResult) String() string {
	target := strings.TrimSpace(r.ScopeTarget)
	if target == "" {
		target = "(default)"
	}

	if !r.Available {
		if strings.TrimSpace(r.SessionID) == "" {
			return fmt.Sprintf("score=unavailable reason=%s", r.Reason)
		}
		return fmt.Sprintf("session=%s target=%s score=unavailable reason=%s", r.SessionID, target, r.Reason)
	}

	performance := 0.0
	if r.Performance != nil {
		performance = *r.Performance
	}

	timestamp := ""
	if r.Timestamp != nil {
		timestamp = r.Timestamp.UTC().Format(time.RFC3339)
	}

	return fmt.Sprintf("session=%s target=%s performance=%.0f url=%s timestamp=%s", r.SessionID, target, performance, r.URL, timestamp)
}

func newScoreCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "score",
		Aliases: []string{"measure"},
		Short:   "Read latest score or run a measurement",
		RunE: func(cmd *cobra.Command, args []string) error {
			options, err := resolveRootOptions(cmd)
			if err != nil {
				return err
			}

			targetURL, err := cmd.Flags().GetString("url")
			if err != nil {
				return err
			}
			timeout, err := cmd.Flags().GetDuration("timeout")
			if err != nil {
				return err
			}

			targetOverride, err := cmd.Flags().GetString("target")
			if err != nil {
				return err
			}

			logDir, err := logging.DefaultDir(options.logDir)
			if err != nil {
				return err
			}

			if strings.TrimSpace(targetURL) != "" {
				if err := validateMeasureURL(targetURL); err != nil {
					return err
				}

				store, err := logging.OpenStore(logDir)
				if err != nil {
					return err
				}
				defer func() { _ = store.Close() }()

				ctx, stop := signal.NotifyContext(cmd.Context(), shutdownSignals()...)
				defer stop()

				runCtx, cancel := context.WithTimeout(ctx, timeout)
				defer cancel()

				measurement, err := runMeasurement(runCtx, store, logDir, targetURL, measureIdentityOverrides{})
				if err != nil {
					return err
				}

				return writeOutput(cmd, options.format, scoreCommandResultFromMeasurement(measurement))
			}

			session, err := logging.ReadSessionState(logDir)
			if err != nil {
				return err
			}

			if session == nil {
				return writeOutput(cmd, options.format, scoreCommandResult{
					Available: false,
					Reason:    "no active session metadata found",
				})
			}

			scopeTarget := strings.TrimSpace(targetOverride)
			if scopeTarget == "" {
				scopeTarget = strings.TrimSpace(session.PrimaryTarget)
				if scopeTarget == "" && len(session.Targets) > 0 {
					scopeTarget = strings.TrimSpace(session.Targets[0].Name)
				}
			}

			result := scoreCommandResult{
				SessionID:     session.SessionID,
				SessionStatus: session.Status,
				PrimaryTarget: session.PrimaryTarget,
				ScopeTarget:   scopeTarget,
			}

			score, err := logging.ReadLatestScore(logDir, session.SessionID, scopeTarget)
			if err != nil {
				return err
			}

			if score == nil {
				result.Available = false
				result.Reason = "score is not available yet for the active session"
				return writeOutput(cmd, options.format, result)
			}

			result.Available = true
			timestamp := score.Timestamp.UTC()
			result.Timestamp = &timestamp
			result.URL = score.URL
			result.Metrics = score.Metrics
			result.Scores = score.Scores
			result.MetricsAvailable = score.MetricsAvailable
			performance := score.Performance
			result.Performance = &performance

			return writeOutput(cmd, options.format, result)
		},
	}

	cmd.Flags().String("url", "", "Run a measurement against this URL before returning score output.")
	cmd.Flags().Duration("timeout", 30*time.Second, "Maximum time allowed for score measurement runs.")
	cmd.Flags().String("target", "", "Target scope for score lookup. Defaults to the active session primary target.")

	return cmd
}

func scoreCommandResultFromMeasurement(measurement *measureOutput) scoreCommandResult {
	if measurement == nil {
		return scoreCommandResult{
			Available: false,
			Reason:    "measurement result is unavailable",
		}
	}

	timestamp := measurement.Timestamp.UTC()
	performance := measurement.Performance

	return scoreCommandResult{
		SessionID:        measurement.SessionID,
		SessionStatus:    measurement.SessionStatus,
		ScopeTarget:      measurement.Target,
		Available:        true,
		Timestamp:        &timestamp,
		URL:              measurement.URL,
		Metrics:          measurement.Metrics,
		Scores:           measurement.Scores,
		MetricsAvailable: measurement.MetricsAvailable,
		Performance:      &performance,
	}
}
