package cmd

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/ryo-morimoto/devmon/internal/logging"
)

const (
	autoMeasureProfileConservative = "conservative"
	autoMeasureProfileBalanced     = "balanced"
	autoMeasureProfileResponsive   = "responsive"

	autoMeasureInitialDelay        = 20 * time.Second
	autoMeasureQuietWindow         = 10 * time.Second
	autoMeasureCooldown            = 5 * time.Minute
	autoMeasureEvaluationInterval  = 2 * time.Second
	autoMeasureStreamPollInterval  = 500 * time.Millisecond
	autoMeasureTimeout             = 12 * time.Second
	autoMeasureMaxSuccessfulRuns   = 3
	autoMeasureMaxConsecutiveFails = 3
	autoMeasurePressureRetry       = 1 * time.Minute
	autoMeasurePressureLogInterval = 1 * time.Minute
	autoMeasureMaxLoadPerCPU       = 1.25
	autoMeasureMinMemAvailable     = 512 * 1024 * 1024
)

var autoMeasureFailureBackoff = []time.Duration{1 * time.Minute, 3 * time.Minute, 10 * time.Minute}

type autoMeasureRuntime struct {
	done <-chan error
	stop func()
}

type autoMeasureSession struct {
	LogDir        string
	AppURL        string
	SessionID     string
	SessionStatus string
	PrimaryTarget string
}

type autoMeasureConfig struct {
	InitialDelay          time.Duration
	QuietWindow           time.Duration
	Cooldown              time.Duration
	EvaluationInterval    time.Duration
	StreamPollInterval    time.Duration
	MeasureTimeout        time.Duration
	MaxSuccessfulRuns     int
	MaxConsecutiveFailure int
	FailureBackoff        []time.Duration
	PressureRetry         time.Duration
	PressureLogInterval   time.Duration
	MaxLoadPerCPU         float64
	MinMemAvailableBytes  uint64
}

type autoMeasureState struct {
	nextEligibleAt      time.Time
	lastActivityAt      time.Time
	lastPressureLogAt   time.Time
	successfulRuns      int
	consecutiveFailures int
	running             bool
}

func defaultAutoMeasureConfig() autoMeasureConfig {
	return autoMeasureConfig{
		InitialDelay:          autoMeasureInitialDelay,
		QuietWindow:           autoMeasureQuietWindow,
		Cooldown:              autoMeasureCooldown,
		EvaluationInterval:    autoMeasureEvaluationInterval,
		StreamPollInterval:    autoMeasureStreamPollInterval,
		MeasureTimeout:        autoMeasureTimeout,
		MaxSuccessfulRuns:     autoMeasureMaxSuccessfulRuns,
		MaxConsecutiveFailure: autoMeasureMaxConsecutiveFails,
		FailureBackoff:        append([]time.Duration(nil), autoMeasureFailureBackoff...),
		PressureRetry:         autoMeasurePressureRetry,
		PressureLogInterval:   autoMeasurePressureLogInterval,
		MaxLoadPerCPU:         autoMeasureMaxLoadPerCPU,
		MinMemAvailableBytes:  autoMeasureMinMemAvailable,
	}
}

func conservativeAutoMeasureConfig() autoMeasureConfig {
	cfg := defaultAutoMeasureConfig()
	cfg.InitialDelay = 30 * time.Second
	cfg.QuietWindow = 15 * time.Second
	cfg.Cooldown = 10 * time.Minute
	cfg.MeasureTimeout = 10 * time.Second
	cfg.MaxSuccessfulRuns = 2
	cfg.MaxConsecutiveFailure = 2
	cfg.FailureBackoff = []time.Duration{2 * time.Minute, 5 * time.Minute, 10 * time.Minute}
	cfg.PressureRetry = 2 * time.Minute
	cfg.MaxLoadPerCPU = 1.0
	cfg.MinMemAvailableBytes = 1024 * 1024 * 1024
	return cfg
}

func responsiveAutoMeasureConfig() autoMeasureConfig {
	cfg := defaultAutoMeasureConfig()
	cfg.InitialDelay = 10 * time.Second
	cfg.QuietWindow = 5 * time.Second
	cfg.Cooldown = 2 * time.Minute
	cfg.MeasureTimeout = 14 * time.Second
	cfg.MaxSuccessfulRuns = 6
	cfg.MaxConsecutiveFailure = 5
	cfg.FailureBackoff = []time.Duration{30 * time.Second, 1 * time.Minute, 3 * time.Minute}
	cfg.PressureRetry = 30 * time.Second
	cfg.MaxLoadPerCPU = 2.0
	cfg.MinMemAvailableBytes = 256 * 1024 * 1024
	return cfg
}

func validateAutoMeasureConfig(cfg autoMeasureConfig) error {
	if cfg.InitialDelay < 0 {
		return fmt.Errorf("--auto-measure-initial-delay must be >= 0")
	}
	if cfg.QuietWindow < 0 {
		return fmt.Errorf("--auto-measure-quiet-window must be >= 0")
	}
	if cfg.Cooldown < 0 {
		return fmt.Errorf("--auto-measure-cooldown must be >= 0")
	}
	if cfg.MeasureTimeout <= 0 {
		return fmt.Errorf("--auto-measure-timeout must be > 0")
	}
	if cfg.MaxSuccessfulRuns <= 0 {
		return fmt.Errorf("--auto-measure-max-runs must be > 0")
	}
	if cfg.MaxConsecutiveFailure <= 0 {
		return fmt.Errorf("--auto-measure-max-failures must be > 0")
	}
	if cfg.EvaluationInterval <= 0 {
		return fmt.Errorf("internal auto-measure evaluation interval must be > 0")
	}
	if cfg.StreamPollInterval <= 0 {
		return fmt.Errorf("internal auto-measure stream poll interval must be > 0")
	}
	if cfg.PressureRetry < 0 {
		return fmt.Errorf("--auto-measure-pressure-retry must be >= 0")
	}
	if cfg.MaxLoadPerCPU < 0 {
		return fmt.Errorf("--auto-measure-max-load-per-cpu must be >= 0")
	}

	return nil
}

func startAutoMeasureRuntime(ctx context.Context, store *logging.Store, result *startResult, cfg autoMeasureConfig, enabled bool) (*autoMeasureRuntime, string) {
	if !enabled {
		return nil, ""
	}

	if store == nil || result == nil {
		return nil, ""
	}

	appURL := strings.TrimSpace(result.AppURL)
	if appURL == "" {
		return nil, "auto-measure disabled: app_url unavailable"
	}

	if _, err := url.ParseRequestURI(appURL); err != nil {
		return nil, fmt.Sprintf("auto-measure disabled: invalid app_url %q", appURL)
	}

	session := autoMeasureSession{
		LogDir:        result.LogDir,
		AppURL:        appURL,
		SessionID:     result.SessionID,
		SessionStatus: result.Status,
		PrimaryTarget: result.PrimaryTarget,
	}

	runCtx, cancel := context.WithCancel(ctx)
	done := make(chan error, 1)
	go func() {
		defer cancel()
		done <- runAutoMeasureLoop(runCtx, store, session, cfg)
	}()

	return &autoMeasureRuntime{done: done, stop: cancel}, ""
}

func runAutoMeasureLoop(ctx context.Context, store *logging.Store, session autoMeasureSession, cfg autoMeasureConfig) error {
	if strings.TrimSpace(session.AppURL) == "" {
		return nil
	}

	initialEntries, err := logging.ReadAll(session.LogDir)
	if err != nil {
		return fmt.Errorf("read initial logs for auto-measure: %w", err)
	}

	entryCh := make(chan logging.Entry, 128)
	streamErrCh := make(chan error, 1)
	streamCtx, cancelStream := context.WithCancel(ctx)
	defer cancelStream()

	go func() {
		streamErrCh <- logging.Stream(streamCtx, session.LogDir, len(initialEntries), cfg.StreamPollInterval, func(entry logging.Entry) error {
			select {
			case entryCh <- entry:
				return nil
			case <-streamCtx.Done():
				return nil
			}
		})
	}()

	now := time.Now().UTC()
	state := autoMeasureState{
		nextEligibleAt: now.Add(cfg.InitialDelay),
		lastActivityAt: now,
	}

	ticker := time.NewTicker(cfg.EvaluationInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil
		case streamErr := <-streamErrCh:
			if streamErr != nil && !errors.Is(streamErr, context.Canceled) {
				return fmt.Errorf("stream auto-measure activity logs: %w", streamErr)
			}
			streamErrCh = nil
		case entry := <-entryCh:
			if isAutoMeasureActivity(entry) {
				activityAt := entry.Timestamp
				if activityAt.IsZero() {
					activityAt = time.Now().UTC()
				}
				if activityAt.After(state.lastActivityAt) {
					state.lastActivityAt = activityAt
				}
			}
		case <-ticker.C:
			now = time.Now().UTC()
			if ok, _ := shouldRunAutoMeasure(now, state, cfg); !ok {
				continue
			}

			pressure, pressureReason := checkAutoMeasureSystemPressure(cfg)
			if pressure {
				state.nextEligibleAt = now.Add(cfg.PressureRetry)
				if state.lastPressureLogAt.IsZero() || now.Sub(state.lastPressureLogAt) >= cfg.PressureLogInterval {
					_ = appendAutoMeasureInfo(store, fmt.Sprintf("auto-measure skipped due to system pressure: %s", pressureReason))
					state.lastPressureLogAt = now
				}
				continue
			}

			state.running = true
			measureCtx, cancelMeasure := context.WithTimeout(ctx, cfg.MeasureTimeout)
			measureResult, measureErr := runMeasurement(measureCtx, store, session.LogDir, session.AppURL, measureIdentityOverrides{
				SessionID:     session.SessionID,
				SessionStatus: session.SessionStatus,
				Target:        session.PrimaryTarget,
			})
			cancelMeasure()
			state.running = false

			if measureErr != nil {
				state.consecutiveFailures++
				state.nextEligibleAt = now.Add(autoMeasureFailureDelay(cfg, state.consecutiveFailures))
				_ = appendAutoMeasureError(store, fmt.Sprintf("auto-measure failed: %v", measureErr))
				if state.consecutiveFailures >= cfg.MaxConsecutiveFailure {
					_ = appendAutoMeasureInfo(store, fmt.Sprintf("auto-measure disabled after %d consecutive failures", state.consecutiveFailures))
					return nil
				}
				continue
			}

			state.successfulRuns++
			state.consecutiveFailures = 0
			state.lastActivityAt = now
			state.nextEligibleAt = now.Add(cfg.Cooldown)
			_ = appendAutoMeasureInfo(store, fmt.Sprintf("auto-measure completed target=%s performance=%.0f", measureResult.Target, measureResult.Performance))

			if state.successfulRuns >= cfg.MaxSuccessfulRuns {
				_ = appendAutoMeasureInfo(store, fmt.Sprintf("auto-measure reached max successful runs (%d)", cfg.MaxSuccessfulRuns))
				return nil
			}
		}
	}
}

func shouldRunAutoMeasure(now time.Time, state autoMeasureState, cfg autoMeasureConfig) (bool, string) {
	if state.running {
		return false, "measurement already running"
	}
	if state.successfulRuns >= cfg.MaxSuccessfulRuns {
		return false, "successful run limit reached"
	}
	if now.Before(state.nextEligibleAt) {
		return false, "cooldown not elapsed"
	}
	if state.lastActivityAt.IsZero() {
		return true, ""
	}
	if now.Sub(state.lastActivityAt) < cfg.QuietWindow {
		return false, "quiet window not reached"
	}

	return true, ""
}

func isAutoMeasureActivity(entry logging.Entry) bool {
	if entry.Source == "server" {
		return true
	}
	if entry.IsError() {
		return true
	}

	return false
}

func autoMeasureFailureDelay(cfg autoMeasureConfig, consecutiveFailures int) time.Duration {
	if len(cfg.FailureBackoff) == 0 {
		return cfg.Cooldown
	}
	if consecutiveFailures <= 0 {
		return cfg.FailureBackoff[0]
	}

	idx := consecutiveFailures - 1
	if idx >= len(cfg.FailureBackoff) {
		idx = len(cfg.FailureBackoff) - 1
	}

	return cfg.FailureBackoff[idx]
}

func appendAutoMeasureInfo(store *logging.Store, message string) error {
	return store.Append(logging.Entry{
		Timestamp: time.Now().UTC(),
		Source:    "devmon",
		Level:     "info",
		Message:   message,
	})
}

func appendAutoMeasureError(store *logging.Store, message string) error {
	return store.Append(logging.Entry{
		Timestamp: time.Now().UTC(),
		Source:    "devmon",
		Level:     "error",
		Message:   message,
	})
}

func checkAutoMeasureSystemPressure(cfg autoMeasureConfig) (bool, string) {
	if cfg.MaxLoadPerCPU > 0 {
		loadPerCPU, err := readLoadAveragePerCPU()
		if err == nil && loadPerCPU >= cfg.MaxLoadPerCPU {
			return true, fmt.Sprintf("load-per-cpu %.2f >= %.2f", loadPerCPU, cfg.MaxLoadPerCPU)
		}
	}

	if cfg.MinMemAvailableBytes > 0 {
		memAvailable, err := readMemAvailableBytes()
		if err == nil && memAvailable < cfg.MinMemAvailableBytes {
			return true, fmt.Sprintf("mem-available %d < %d", memAvailable, cfg.MinMemAvailableBytes)
		}
	}

	return false, ""
}

func readLoadAveragePerCPU() (float64, error) {
	content, err := os.ReadFile("/proc/loadavg")
	if err != nil {
		return 0, err
	}

	loadOneMinute, err := parseLoadAverageOneMinute(string(content))
	if err != nil {
		return 0, err
	}

	cpuCount := runtime.NumCPU()
	if cpuCount <= 0 {
		cpuCount = 1
	}

	return loadOneMinute / float64(cpuCount), nil
}

func parseLoadAverageOneMinute(raw string) (float64, error) {
	fields := strings.Fields(strings.TrimSpace(raw))
	if len(fields) == 0 {
		return 0, fmt.Errorf("missing load average fields")
	}

	load, err := strconv.ParseFloat(fields[0], 64)
	if err != nil {
		return 0, fmt.Errorf("parse load average: %w", err)
	}

	return load, nil
}

func readMemAvailableBytes() (uint64, error) {
	content, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0, err
	}

	return parseMemAvailableBytes(string(content))
}

func parseMemAvailableBytes(raw string) (uint64, error) {
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "MemAvailable:") {
			continue
		}

		fields := strings.Fields(line)
		if len(fields) < 2 {
			return 0, fmt.Errorf("parse MemAvailable: missing value")
		}

		valueKB, err := strconv.ParseUint(fields[1], 10, 64)
		if err != nil {
			return 0, fmt.Errorf("parse MemAvailable value: %w", err)
		}

		return valueKB * 1024, nil
	}

	return 0, fmt.Errorf("MemAvailable entry not found")
}
