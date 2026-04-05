package cmd

import (
	"math"
	"testing"
	"time"
)

func TestShouldRunAutoMeasureRespectsCooldown(t *testing.T) {
	t.Parallel()

	base := time.Date(2026, time.April, 5, 10, 0, 0, 0, time.UTC)
	cfg := defaultAutoMeasureConfig()
	state := autoMeasureState{
		nextEligibleAt: base.Add(10 * time.Second),
		lastActivityAt: base,
	}

	allowed, _ := shouldRunAutoMeasure(base.Add(5*time.Second), state, cfg)
	if allowed {
		t.Fatalf("expected auto-measure to be blocked during cooldown")
	}
}

func TestShouldRunAutoMeasureRequiresQuietWindow(t *testing.T) {
	t.Parallel()

	base := time.Date(2026, time.April, 5, 10, 0, 0, 0, time.UTC)
	cfg := defaultAutoMeasureConfig()
	cfg.QuietWindow = 10 * time.Second
	state := autoMeasureState{
		nextEligibleAt: base,
		lastActivityAt: base,
	}

	allowedEarly, _ := shouldRunAutoMeasure(base.Add(4*time.Second), state, cfg)
	if allowedEarly {
		t.Fatalf("expected auto-measure to wait for quiet window")
	}

	allowedLate, _ := shouldRunAutoMeasure(base.Add(12*time.Second), state, cfg)
	if !allowedLate {
		t.Fatalf("expected auto-measure after quiet window")
	}
}

func TestShouldRunAutoMeasureRespectsRunLimit(t *testing.T) {
	t.Parallel()

	base := time.Date(2026, time.April, 5, 10, 0, 0, 0, time.UTC)
	cfg := defaultAutoMeasureConfig()
	state := autoMeasureState{
		nextEligibleAt: base,
		lastActivityAt: base.Add(-cfg.QuietWindow),
		successfulRuns: cfg.MaxSuccessfulRuns,
	}

	allowed, _ := shouldRunAutoMeasure(base, state, cfg)
	if allowed {
		t.Fatalf("expected auto-measure to stop after max successful runs")
	}
}

func TestParseLoadAverageOneMinute(t *testing.T) {
	t.Parallel()

	load, err := parseLoadAverageOneMinute("2.46 1.82 1.50 2/981 12345")
	if err != nil {
		t.Fatalf("parse load average: %v", err)
	}
	if math.Abs(load-2.46) > 1e-9 {
		t.Fatalf("unexpected load average: %v", load)
	}
}

func TestParseMemAvailableBytes(t *testing.T) {
	t.Parallel()

	content := "MemTotal:       32753044 kB\nMemAvailable:   15222836 kB\n"
	available, err := parseMemAvailableBytes(content)
	if err != nil {
		t.Fatalf("parse MemAvailable: %v", err)
	}

	want := uint64(15222836 * 1024)
	if available != want {
		t.Fatalf("unexpected MemAvailable bytes: got %d want %d", available, want)
	}
}

func TestBuildAutoMeasureConfigUsesBalancedProfileByDefault(t *testing.T) {
	t.Parallel()

	cfg, err := buildAutoMeasureConfig(&startConfig{
		AutoMeasureProfile: autoMeasureProfileBalanced,
	})
	if err != nil {
		t.Fatalf("buildAutoMeasureConfig failed: %v", err)
	}

	if cfg.InitialDelay != autoMeasureInitialDelay {
		t.Fatalf("unexpected balanced initial delay: %s", cfg.InitialDelay)
	}
	if cfg.Cooldown != autoMeasureCooldown {
		t.Fatalf("unexpected balanced cooldown: %s", cfg.Cooldown)
	}
	if cfg.MaxSuccessfulRuns != autoMeasureMaxSuccessfulRuns {
		t.Fatalf("unexpected balanced run cap: %d", cfg.MaxSuccessfulRuns)
	}
	if cfg.MinMemAvailableBytes != autoMeasureMinMemAvailable {
		t.Fatalf("unexpected balanced min mem bytes: %d", cfg.MinMemAvailableBytes)
	}
}

func TestBuildAutoMeasureConfigUsesConservativeProfile(t *testing.T) {
	t.Parallel()

	cfg, err := buildAutoMeasureConfig(&startConfig{
		AutoMeasureProfile: autoMeasureProfileConservative,
	})
	if err != nil {
		t.Fatalf("buildAutoMeasureConfig failed: %v", err)
	}

	if cfg.Cooldown <= autoMeasureCooldown {
		t.Fatalf("expected conservative cooldown to be longer, got %s", cfg.Cooldown)
	}
	if cfg.MinMemAvailableBytes <= autoMeasureMinMemAvailable {
		t.Fatalf("expected conservative mem gate to be stricter, got %d", cfg.MinMemAvailableBytes)
	}
	if cfg.MaxSuccessfulRuns >= autoMeasureMaxSuccessfulRuns {
		t.Fatalf("expected conservative run cap to be lower, got %d", cfg.MaxSuccessfulRuns)
	}
}

func TestBuildAutoMeasureConfigUsesResponsiveProfile(t *testing.T) {
	t.Parallel()

	cfg, err := buildAutoMeasureConfig(&startConfig{
		AutoMeasureProfile: autoMeasureProfileResponsive,
	})
	if err != nil {
		t.Fatalf("buildAutoMeasureConfig failed: %v", err)
	}

	if cfg.InitialDelay >= autoMeasureInitialDelay {
		t.Fatalf("expected responsive initial delay to be shorter, got %s", cfg.InitialDelay)
	}
	if cfg.Cooldown >= autoMeasureCooldown {
		t.Fatalf("expected responsive cooldown to be shorter, got %s", cfg.Cooldown)
	}
	if cfg.MaxSuccessfulRuns <= autoMeasureMaxSuccessfulRuns {
		t.Fatalf("expected responsive run cap to be higher, got %d", cfg.MaxSuccessfulRuns)
	}
}

func TestBuildAutoMeasureConfigRejectsUnknownProfile(t *testing.T) {
	t.Parallel()

	_, err := buildAutoMeasureConfig(&startConfig{AutoMeasureProfile: "turbo"})
	if err == nil {
		t.Fatalf("expected profile validation error")
	}
}
