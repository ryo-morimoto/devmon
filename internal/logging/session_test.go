package logging

import (
	"testing"
	"time"
)

func TestSessionStateRoundTrip(t *testing.T) {
	dir := t.TempDir()

	state := SessionState{
		SessionID:     "sess_123",
		Status:        "ready",
		RoutingMode:   "auto",
		PrimaryTarget: "@acme/web",
		AppURL:        "http://127.0.0.1:3000",
		Targets: []SessionTargetState{
			{Name: "@acme/web", RouteName: "acme-web", Status: "ready", AppURL: "http://127.0.0.1:3000"},
		},
		UpdatedAt: time.Date(2026, time.April, 5, 12, 30, 0, 0, time.UTC),
	}

	if err := WriteSessionState(dir, state); err != nil {
		t.Fatalf("write session state: %v", err)
	}

	loaded, err := ReadSessionState(dir)
	if err != nil {
		t.Fatalf("read session state: %v", err)
	}
	if loaded == nil {
		t.Fatalf("expected session state, got nil")
	}
	if loaded.SessionID != state.SessionID {
		t.Fatalf("unexpected session id: %s", loaded.SessionID)
	}
	if loaded.PrimaryTarget != state.PrimaryTarget {
		t.Fatalf("unexpected primary target: %s", loaded.PrimaryTarget)
	}
	if len(loaded.Targets) != 1 || loaded.Targets[0].Name != "@acme/web" {
		t.Fatalf("unexpected targets: %+v", loaded.Targets)
	}
}

func TestReadSessionStateWhenMissingReturnsNil(t *testing.T) {
	dir := t.TempDir()

	state, err := ReadSessionState(dir)
	if err != nil {
		t.Fatalf("read missing session state: %v", err)
	}
	if state != nil {
		t.Fatalf("expected nil session state, got %+v", state)
	}
}
