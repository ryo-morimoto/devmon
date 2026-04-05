package cmd

import (
	"slices"
	"testing"
	"time"

	"github.com/ryo-morimoto/devmon/internal/logging"
)

func TestScoreMeasuredVitalsRequiresAtLeastOneMetric(t *testing.T) {
	t.Parallel()

	_, _, _, _, err := scoreMeasuredVitals(measuredVitals{})
	if err == nil {
		t.Fatalf("expected error when no metrics are available")
	}
}

func TestScoreMeasuredVitalsComputesWeightedPerformance(t *testing.T) {
	t.Parallel()

	metrics, scores, performance, available, err := scoreMeasuredVitals(measuredVitals{
		FCP: float64Ptr(934),
		LCP: float64Ptr(1200),
		CLS: float64Ptr(0.1),
	})
	if err != nil {
		t.Fatalf("scoreMeasuredVitals failed: %v", err)
	}

	if len(metrics) != 3 {
		t.Fatalf("expected 3 metrics, got %d", len(metrics))
	}
	if len(scores) != 3 {
		t.Fatalf("expected 3 per-metric scores, got %d", len(scores))
	}
	if !slices.Equal(available, []string{"cls", "fcp", "lcp"}) {
		t.Fatalf("unexpected available metrics: %v", available)
	}
	if performance < 80 || performance > 100 {
		t.Fatalf("unexpected performance %.2f", performance)
	}
}

func TestResolveMeasureSessionStateUsesPrimaryTarget(t *testing.T) {
	t.Parallel()

	sessionID, target, status := resolveMeasureSessionState(&logging.SessionState{
		SessionID:     "sess_existing",
		Status:        "degraded",
		PrimaryTarget: "@acme/web",
		Targets: []logging.SessionTargetState{
			{Name: "@acme/web"},
			{Name: "@acme/api"},
		},
	})

	if sessionID != "sess_existing" {
		t.Fatalf("unexpected session id: %s", sessionID)
	}
	if target != "@acme/web" {
		t.Fatalf("unexpected target: %s", target)
	}
	if status != "degraded" {
		t.Fatalf("unexpected status: %s", status)
	}
}

func TestUpdateMeasureSessionStateCreatesFallbackSession(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.April, 5, 18, 0, 0, 0, time.UTC)
	state := updateMeasureSessionState(nil, "sess_new", measureSessionReady, "app", "http://127.0.0.1:3000", now)

	if state.SessionID != "sess_new" {
		t.Fatalf("unexpected session id: %s", state.SessionID)
	}
	if state.PrimaryTarget != "app" {
		t.Fatalf("unexpected primary target: %s", state.PrimaryTarget)
	}
	if len(state.Targets) != 1 || state.Targets[0].Name != "app" {
		t.Fatalf("unexpected targets: %+v", state.Targets)
	}
	if !state.UpdatedAt.Equal(now) {
		t.Fatalf("unexpected updatedAt: %s", state.UpdatedAt)
	}
}

func float64Ptr(value float64) *float64 {
	return &value
}
