package logging

import (
	"encoding/json"
	"testing"
	"time"
)

func TestReadLatestScoreUsesSessionAndTargetScope(t *testing.T) {
	dir := t.TempDir()
	store, err := OpenStore(dir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer func() { _ = store.Close() }()

	entries := []Entry{
		{Timestamp: time.Date(2026, time.April, 5, 13, 0, 0, 0, time.UTC), Source: "devmon", Level: "info", Message: `{"kind":"not-score","sessionId":"sess_a"}`},
		{Timestamp: time.Date(2026, time.April, 5, 13, 0, 1, 0, time.UTC), Source: "devmon", Level: "info", Message: mustScorePayload(t, scorePayload{Kind: "score", SessionID: "sess_a", Target: "web", Performance: 70})},
		{Timestamp: time.Date(2026, time.April, 5, 13, 0, 2, 0, time.UTC), Source: "devmon", Level: "info", Message: mustScorePayload(t, scorePayload{Kind: "score", SessionID: "sess_a", Target: "api", Performance: 90})},
		{Timestamp: time.Date(2026, time.April, 5, 13, 0, 3, 0, time.UTC), Source: "devmon", Level: "info", Message: mustScorePayload(t, scorePayload{Kind: "score", SessionID: "sess_b", Target: "web", Performance: 99})},
		{Timestamp: time.Date(2026, time.April, 5, 13, 0, 4, 0, time.UTC), Source: "devmon", Level: "info", Message: mustScorePayload(t, scorePayload{Kind: "score", SessionID: "sess_a", Target: "web", MetricsAvailable: []string{"fcp", "cls"}, Performance: 82})},
	}

	for _, entry := range entries {
		if err := store.Append(entry); err != nil {
			t.Fatalf("append entry: %v", err)
		}
	}

	result, err := ReadLatestScore(dir, "sess_a", "web")
	if err != nil {
		t.Fatalf("ReadLatestScore: %v", err)
	}
	if result == nil {
		t.Fatalf("expected score result, got nil")
	}
	if result.Performance != 82 {
		t.Fatalf("unexpected scoped performance: %v", result.Performance)
	}
	if result.Target != "web" {
		t.Fatalf("unexpected scoped target: %s", result.Target)
	}
	if len(result.MetricsAvailable) != 2 {
		t.Fatalf("unexpected metrics available: %v", result.MetricsAvailable)
	}
}

func TestReadLatestScoreReturnsNilWhenNoMatch(t *testing.T) {
	dir := t.TempDir()
	store, err := OpenStore(dir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer func() { _ = store.Close() }()

	if err := store.Append(Entry{Timestamp: time.Now().UTC(), Source: "devmon", Level: "info", Message: `{"kind":"score","sessionId":"sess_a","target":"web","performance":80}`}); err != nil {
		t.Fatalf("append entry: %v", err)
	}

	result, err := ReadLatestScore(dir, "sess_missing", "web")
	if err != nil {
		t.Fatalf("ReadLatestScore: %v", err)
	}
	if result != nil {
		t.Fatalf("expected nil result, got %+v", result)
	}
}

func mustScorePayload(t *testing.T, payload scorePayload) string {
	t.Helper()

	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal score payload: %v", err)
	}

	return string(body)
}
