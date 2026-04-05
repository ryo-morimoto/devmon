package cmd

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"

	"github.com/ryo-morimoto/devmon/internal/logging"
)

func TestScoreJSONReturnsUnavailableWhenSessionMetadataMissing(t *testing.T) {
	logDir := t.TempDir()

	output, stderr, err := executeRootForScoreTest(t,
		"score",
		"--format", "json",
		"--log-dir", logDir,
	)
	if err != nil {
		t.Fatalf("score command failed: %v\nstderr=%s", err, stderr)
	}

	var result struct {
		Available bool   `json:"available"`
		Reason    string `json:"reason"`
	}
	if unmarshalErr := json.Unmarshal([]byte(output), &result); unmarshalErr != nil {
		t.Fatalf("decode score output: %v\noutput=%s", unmarshalErr, output)
	}

	if result.Available {
		t.Fatalf("expected unavailable score result")
	}
	if result.Reason == "" {
		t.Fatalf("expected unavailable reason")
	}
}

func TestMeasureAliasUsesScoreCommandBehavior(t *testing.T) {
	logDir := t.TempDir()

	output, stderr, err := executeRootForScoreTest(t,
		"measure",
		"--format", "json",
		"--log-dir", logDir,
	)
	if err != nil {
		t.Fatalf("measure alias failed: %v\nstderr=%s", err, stderr)
	}

	var result struct {
		Available bool `json:"available"`
	}
	if unmarshalErr := json.Unmarshal([]byte(output), &result); unmarshalErr != nil {
		t.Fatalf("decode measure alias output: %v\noutput=%s", unmarshalErr, output)
	}
	if result.Available {
		t.Fatalf("expected unavailable result for measure alias without session")
	}
}

func TestScoreJSONUsesPrimaryTargetByDefault(t *testing.T) {
	logDir := t.TempDir()

	if err := logging.WriteSessionState(logDir, logging.SessionState{
		SessionID:     "sess_primary",
		Status:        "ready",
		PrimaryTarget: "@acme/web",
		Targets: []logging.SessionTargetState{
			{Name: "@acme/web"},
			{Name: "@acme/api"},
		},
		UpdatedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatalf("write session state: %v", err)
	}

	store, err := logging.OpenStore(logDir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer func() { _ = store.Close() }()

	entries := []logging.Entry{
		{Timestamp: time.Date(2026, time.April, 5, 16, 0, 0, 0, time.UTC), Source: "devmon", Level: "info", Message: `{"kind":"score","sessionId":"sess_primary","target":"@acme/web","url":"http://127.0.0.1:3000","metrics":{"fcp":1000},"scores":{"fcp":0.8},"metricsAvailable":["fcp"],"performance":82}`},
		{Timestamp: time.Date(2026, time.April, 5, 16, 1, 0, 0, time.UTC), Source: "devmon", Level: "info", Message: `{"kind":"score","sessionId":"sess_primary","target":"@acme/api","url":"http://127.0.0.1:4000","metrics":{"fcp":700},"scores":{"fcp":0.9},"performance":95}`},
	}
	for _, entry := range entries {
		if appendErr := store.Append(entry); appendErr != nil {
			t.Fatalf("append entry: %v", appendErr)
		}
	}

	output, stderr, err := executeRootForScoreTest(t,
		"score",
		"--format", "json",
		"--log-dir", logDir,
	)
	if err != nil {
		t.Fatalf("score command failed: %v\nstderr=%s", err, stderr)
	}

	var result struct {
		Available        bool     `json:"available"`
		ScopeTarget      string   `json:"scopeTarget"`
		Performance      float64  `json:"performance"`
		URL              string   `json:"url"`
		MetricsAvailable []string `json:"metricsAvailable"`
	}
	if unmarshalErr := json.Unmarshal([]byte(output), &result); unmarshalErr != nil {
		t.Fatalf("decode score output: %v\noutput=%s", unmarshalErr, output)
	}

	if !result.Available {
		t.Fatalf("expected available score result")
	}
	if result.ScopeTarget != "@acme/web" {
		t.Fatalf("unexpected scope target: %s", result.ScopeTarget)
	}
	if result.Performance != 82 {
		t.Fatalf("unexpected performance: %v", result.Performance)
	}
	if result.URL != "http://127.0.0.1:3000" {
		t.Fatalf("unexpected url: %s", result.URL)
	}
	if len(result.MetricsAvailable) != 1 || result.MetricsAvailable[0] != "fcp" {
		t.Fatalf("unexpected metricsAvailable: %v", result.MetricsAvailable)
	}
}

func TestScoreJSONAllowsTargetOverride(t *testing.T) {
	logDir := t.TempDir()

	if err := logging.WriteSessionState(logDir, logging.SessionState{
		SessionID:     "sess_override",
		Status:        "ready",
		PrimaryTarget: "@acme/web",
		Targets: []logging.SessionTargetState{
			{Name: "@acme/web"},
			{Name: "@acme/api"},
		},
		UpdatedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatalf("write session state: %v", err)
	}

	store, err := logging.OpenStore(logDir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer func() { _ = store.Close() }()

	if err := store.Append(logging.Entry{
		Timestamp: time.Now().UTC(),
		Source:    "devmon",
		Level:     "info",
		Message:   `{"kind":"score","sessionId":"sess_override","target":"@acme/api","url":"http://127.0.0.1:4000","metrics":{"fcp":700},"scores":{"fcp":0.9},"performance":95}`,
	}); err != nil {
		t.Fatalf("append score entry: %v", err)
	}

	output, stderr, err := executeRootForScoreTest(t,
		"score",
		"--format", "json",
		"--log-dir", logDir,
		"--target", "@acme/api",
	)
	if err != nil {
		t.Fatalf("score command failed: %v\nstderr=%s", err, stderr)
	}

	var result struct {
		Available   bool    `json:"available"`
		ScopeTarget string  `json:"scopeTarget"`
		Performance float64 `json:"performance"`
	}
	if unmarshalErr := json.Unmarshal([]byte(output), &result); unmarshalErr != nil {
		t.Fatalf("decode score output: %v\noutput=%s", unmarshalErr, output)
	}

	if !result.Available {
		t.Fatalf("expected available score result")
	}
	if result.ScopeTarget != "@acme/api" {
		t.Fatalf("unexpected scope target: %s", result.ScopeTarget)
	}
	if result.Performance != 95 {
		t.Fatalf("unexpected performance: %v", result.Performance)
	}
}

func executeRootForScoreTest(t *testing.T, args ...string) (string, string, error) {
	t.Helper()

	root := NewRootCmd()
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	root.SetOut(&stdout)
	root.SetErr(&stderr)
	for _, subcommand := range root.Commands() {
		subcommand.SetOut(&stdout)
		subcommand.SetErr(&stderr)
	}
	root.SetArgs(args)

	err := root.Execute()
	return stdout.String(), stderr.String(), err
}
