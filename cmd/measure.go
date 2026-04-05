package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/chromedp/chromedp"

	"github.com/ryo-morimoto/devmon/internal/chrome"
	"github.com/ryo-morimoto/devmon/internal/logging"
)

const (
	measureFallbackTarget   = "app"
	measureSessionReady     = "ready"
	measureTargetReady      = "ready"
	measureMetricFCP        = "fcp"
	measureMetricLCP        = "lcp"
	measureMetricCLS        = "cls"
	inverseErfcOneFifth     = 0.9061938024368232
	measureMetricsJSSnippet = `(function () {
  const paints = performance.getEntriesByType("paint") || [];
  let fcp = null;
  for (const entry of paints) {
    if (entry.name === "first-contentful-paint") {
      fcp = entry.startTime;
    }
  }

  const lcpEntries = performance.getEntriesByType("largest-contentful-paint") || [];
  const lcp = lcpEntries.length > 0 ? lcpEntries[lcpEntries.length - 1].startTime : null;

  let cls = 0;
  const clsEntries = performance.getEntriesByType("layout-shift") || [];
  for (const entry of clsEntries) {
    if (!entry.hadRecentInput && typeof entry.value === "number") {
      cls += entry.value;
    }
  }

  return { fcp, lcp, cls };
})()`
)

type measuredVitals struct {
	FCP *float64 `json:"fcp"`
	LCP *float64 `json:"lcp"`
	CLS *float64 `json:"cls"`
}

type measureMetricSpec struct {
	P10           float64
	Median        float64
	Weight        float64
	ZeroIsPerfect bool
}

var measureMetricSpecs = map[string]measureMetricSpec{
	measureMetricFCP: {
		P10:           934,
		Median:        1600,
		Weight:        24,
		ZeroIsPerfect: true,
	},
	measureMetricLCP: {
		P10:           1200,
		Median:        2400,
		Weight:        38,
		ZeroIsPerfect: true,
	},
	measureMetricCLS: {
		P10:           0.1,
		Median:        0.25,
		Weight:        38,
		ZeroIsPerfect: true,
	},
}

type measureOutput struct {
	SessionID        string             `json:"sessionId"`
	SessionStatus    string             `json:"sessionStatus"`
	Target           string             `json:"target"`
	URL              string             `json:"url"`
	Timestamp        time.Time          `json:"timestamp"`
	Metrics          map[string]float64 `json:"metrics"`
	Scores           map[string]float64 `json:"scores"`
	Performance      float64            `json:"performance"`
	MetricsAvailable []string           `json:"metricsAvailable"`
}

func (m measureOutput) String() string {
	return fmt.Sprintf("session=%s target=%s performance=%.0f url=%s", m.SessionID, m.Target, m.Performance, m.URL)
}

type measureIdentityOverrides struct {
	SessionID     string
	SessionStatus string
	Target        string
}

func runMeasurement(ctx context.Context, store *logging.Store, logDir, targetURL string, overrides measureIdentityOverrides) (*measureOutput, error) {
	sessionState, err := logging.ReadSessionState(logDir)
	if err != nil {
		return nil, err
	}

	sessionID, target, sessionStatus := resolveMeasureSessionState(sessionState)
	if trimmed := strings.TrimSpace(overrides.SessionID); trimmed != "" {
		sessionID = trimmed
	}
	if trimmed := strings.TrimSpace(overrides.Target); trimmed != "" {
		target = trimmed
	}
	if trimmed := strings.TrimSpace(overrides.SessionStatus); trimmed != "" {
		sessionStatus = trimmed
	}

	browserOutput := &logging.LineWriter{Store: store, Source: "chrome", Level: "info"}
	cdpOutput := &logging.LineWriter{Store: store, Source: "cdp", Level: "debug"}
	cdpBrowserOutput := &logging.LineWriter{Store: store, Source: "cdp-browser", Level: "debug"}
	defer func() { _ = browserOutput.Flush() }()
	defer func() { _ = cdpOutput.Flush() }()
	defer func() { _ = cdpBrowserOutput.Flush() }()

	browserCtx, cancelBrowser, err := chrome.Launch(
		ctx,
		true,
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
		appendErr := store.Append(logging.Entry{
			Timestamp: time.Now().UTC(),
			Source:    "devmon",
			Level:     "error",
			Message:   fmt.Sprintf("measure failed to launch browser: %v", err),
		})
		return nil, errors.Join(err, appendErr)
	}
	defer cancelBrowser()

	vitals, err := collectMeasuredVitals(browserCtx, targetURL)
	if err != nil {
		appendErr := store.Append(logging.Entry{
			Timestamp: time.Now().UTC(),
			Source:    "devmon",
			Level:     "error",
			Message:   fmt.Sprintf("measure failed to collect vitals: %v", err),
		})
		return nil, errors.Join(err, appendErr)
	}

	metrics, scores, performance, available, err := scoreMeasuredVitals(vitals)
	if err != nil {
		appendErr := store.Append(logging.Entry{
			Timestamp: time.Now().UTC(),
			Source:    "devmon",
			Level:     "error",
			Message:   fmt.Sprintf("measure failed to score vitals: %v", err),
		})
		return nil, errors.Join(err, appendErr)
	}

	now := time.Now().UTC()
	scoreMessage, err := json.Marshal(map[string]any{
		"kind":             "score",
		"sessionId":        sessionID,
		"target":           target,
		"url":              targetURL,
		"metrics":          metrics,
		"scores":           scores,
		"performance":      performance,
		"metricsAvailable": available,
	})
	if err != nil {
		return nil, fmt.Errorf("marshal score entry: %w", err)
	}

	if err := store.Append(logging.Entry{
		Timestamp: now,
		Source:    "devmon",
		Level:     "info",
		Message:   string(scoreMessage),
	}); err != nil {
		return nil, err
	}

	updatedState := updateMeasureSessionState(sessionState, sessionID, sessionStatus, target, targetURL, now)
	if err := logging.WriteSessionState(logDir, updatedState); err != nil {
		return nil, err
	}

	result := &measureOutput{
		SessionID:        sessionID,
		SessionStatus:    updatedState.Status,
		Target:           target,
		URL:              targetURL,
		Timestamp:        now,
		Metrics:          metrics,
		Scores:           scores,
		Performance:      performance,
		MetricsAvailable: available,
	}

	return result, nil
}

func validateMeasureURL(rawURL string) error {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return fmt.Errorf("parse --url: %w", err)
	}
	if parsed.Scheme == "" || parsed.Host == "" {
		return fmt.Errorf("--url must include scheme and host")
	}
	return nil
}

func resolveMeasureSessionState(state *logging.SessionState) (string, string, string) {
	if state == nil || strings.TrimSpace(state.SessionID) == "" {
		return fmt.Sprintf("sess_%d", time.Now().UnixNano()), measureFallbackTarget, measureSessionReady
	}

	sessionID := strings.TrimSpace(state.SessionID)
	target := strings.TrimSpace(state.PrimaryTarget)
	if target == "" && len(state.Targets) > 0 {
		target = strings.TrimSpace(state.Targets[0].Name)
	}
	if target == "" {
		target = measureFallbackTarget
	}

	status := strings.TrimSpace(state.Status)
	if status == "" {
		status = measureSessionReady
	}

	return sessionID, target, status
}

func updateMeasureSessionState(state *logging.SessionState, sessionID, sessionStatus, target, targetURL string, now time.Time) logging.SessionState {
	if state == nil {
		return logging.SessionState{
			SessionID:     sessionID,
			Status:        measureSessionReady,
			PrimaryTarget: target,
			AppURL:        targetURL,
			Targets: []logging.SessionTargetState{
				{Name: target, Status: measureTargetReady, AppURL: targetURL},
			},
			UpdatedAt: now,
		}
	}

	updated := *state
	updated.SessionID = sessionID
	if strings.TrimSpace(updated.Status) == "" {
		updated.Status = sessionStatus
	}
	if strings.TrimSpace(updated.PrimaryTarget) == "" {
		updated.PrimaryTarget = target
	}

	targets := append([]logging.SessionTargetState(nil), state.Targets...)
	found := false
	for idx := range targets {
		if strings.TrimSpace(targets[idx].Name) != target {
			continue
		}
		found = true
		if strings.TrimSpace(targets[idx].Status) == "" {
			targets[idx].Status = measureTargetReady
		}
		if strings.TrimSpace(targets[idx].AppURL) == "" {
			targets[idx].AppURL = targetURL
		}
		break
	}
	if !found {
		targets = append(targets, logging.SessionTargetState{Name: target, Status: measureTargetReady, AppURL: targetURL})
	}
	updated.Targets = targets
	updated.UpdatedAt = now

	if updated.PrimaryTarget == target && strings.TrimSpace(updated.AppURL) == "" {
		updated.AppURL = targetURL
	}

	return updated
}

func collectMeasuredVitals(ctx context.Context, targetURL string) (measuredVitals, error) {
	var vitals measuredVitals
	if err := chromedp.Run(ctx,
		chromedp.Navigate(targetURL),
		chromedp.Sleep(2*time.Second),
		chromedp.Evaluate(measureMetricsJSSnippet, &vitals),
	); err != nil {
		return measuredVitals{}, fmt.Errorf("run measurement actions: %w", err)
	}

	return vitals, nil
}

func scoreMeasuredVitals(vitals measuredVitals) (map[string]float64, map[string]float64, float64, []string, error) {
	metrics := map[string]float64{}
	if vitals.FCP != nil && *vitals.FCP >= 0 {
		metrics[measureMetricFCP] = *vitals.FCP
	}
	if vitals.LCP != nil && *vitals.LCP >= 0 {
		metrics[measureMetricLCP] = *vitals.LCP
	}
	if vitals.CLS != nil && *vitals.CLS >= 0 {
		metrics[measureMetricCLS] = *vitals.CLS
	}

	if len(metrics) == 0 {
		return nil, nil, 0, nil, fmt.Errorf("no measurable web vitals captured")
	}

	scores := map[string]float64{}
	available := make([]string, 0, len(metrics))
	totalWeight := 0.0
	weightedScore := 0.0

	for name, value := range metrics {
		spec, ok := measureMetricSpecs[name]
		if !ok {
			continue
		}

		score := computeMetricScore(value, spec)
		scores[name] = score
		available = append(available, name)
		totalWeight += spec.Weight
		weightedScore += score * spec.Weight
	}

	if totalWeight <= 0 {
		return nil, nil, 0, nil, fmt.Errorf("no scoreable web vitals captured")
	}

	sort.Strings(available)
	performance := math.Floor((weightedScore/totalWeight)*100 + 1e-9)
	if performance < 0 {
		performance = 0
	}
	if performance > 100 {
		performance = 100
	}

	return metrics, scores, performance, available, nil
}

func computeMetricScore(value float64, spec measureMetricSpec) float64 {
	if value <= 0 {
		if spec.ZeroIsPerfect {
			return 1
		}
		return 0
	}
	if spec.P10 <= 0 || spec.Median <= 0 || spec.P10 == spec.Median {
		return 0
	}

	spread := -math.Log(spec.P10 / spec.Median)
	if spread == 0 {
		return 0
	}

	score := math.Erfc(math.Log(value/spec.Median)*inverseErfcOneFifth/spread) / 2
	if score > 0.9 {
		score += 0.05 * (score - 0.9)
	}

	if math.IsNaN(score) || math.IsInf(score, 0) {
		return 0
	}
	if score < 0 {
		return 0
	}
	if score > 1 {
		return 1
	}

	return score
}
