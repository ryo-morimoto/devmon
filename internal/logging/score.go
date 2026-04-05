package logging

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

type ScoreResult struct {
	Timestamp        time.Time          `json:"timestamp"`
	SessionID        string             `json:"sessionId"`
	Target           string             `json:"target,omitempty"`
	URL              string             `json:"url,omitempty"`
	Metrics          map[string]float64 `json:"metrics,omitempty"`
	Scores           map[string]float64 `json:"scores,omitempty"`
	MetricsAvailable []string           `json:"metricsAvailable,omitempty"`
	Performance      float64            `json:"performance"`
}

type scorePayload struct {
	Kind             string             `json:"kind,omitempty"`
	SessionID        string             `json:"sessionId"`
	Target           string             `json:"target,omitempty"`
	URL              string             `json:"url,omitempty"`
	Metrics          map[string]float64 `json:"metrics,omitempty"`
	Scores           map[string]float64 `json:"scores,omitempty"`
	MetricsAvailable []string           `json:"metricsAvailable,omitempty"`
	Performance      float64            `json:"performance"`
}

func ReadLatestScore(dir, sessionID, target string) (*ScoreResult, error) {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return nil, fmt.Errorf("session id is required")
	}
	requestedTarget := strings.TrimSpace(target)

	entries, err := ReadAll(dir)
	if err != nil {
		return nil, err
	}

	var latest *ScoreResult
	for _, entry := range entries {
		candidate, ok := parseScoreEntry(entry)
		if !ok {
			continue
		}
		if candidate.SessionID != sessionID {
			continue
		}
		if requestedTarget != "" && candidate.Target != "" && candidate.Target != requestedTarget {
			continue
		}

		latest = candidate
	}

	return latest, nil
}

func parseScoreEntry(entry Entry) (*ScoreResult, bool) {
	if strings.TrimSpace(entry.Message) == "" {
		return nil, false
	}

	var payload scorePayload
	if err := json.Unmarshal([]byte(entry.Message), &payload); err != nil {
		return nil, false
	}

	payload.Kind = strings.TrimSpace(payload.Kind)
	if payload.Kind != "" && payload.Kind != "score" {
		return nil, false
	}

	payload.SessionID = strings.TrimSpace(payload.SessionID)
	if payload.SessionID == "" {
		return nil, false
	}

	return &ScoreResult{
		Timestamp:        entry.Timestamp,
		SessionID:        payload.SessionID,
		Target:           strings.TrimSpace(payload.Target),
		URL:              strings.TrimSpace(payload.URL),
		Metrics:          payload.Metrics,
		Scores:           payload.Scores,
		MetricsAvailable: payload.MetricsAvailable,
		Performance:      payload.Performance,
	}, true
}
