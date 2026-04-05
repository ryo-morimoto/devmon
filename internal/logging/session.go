package logging

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const sessionFileName = "session.json"

type SessionState struct {
	SessionID     string               `json:"sessionId"`
	Status        string               `json:"status"`
	RoutingMode   string               `json:"routingMode,omitempty"`
	PrimaryTarget string               `json:"primaryTarget,omitempty"`
	AppURL        string               `json:"appURL,omitempty"`
	Targets       []SessionTargetState `json:"targets,omitempty"`
	UpdatedAt     time.Time            `json:"updatedAt"`
}

type SessionTargetState struct {
	Name      string `json:"name"`
	RouteName string `json:"routeName,omitempty"`
	Status    string `json:"status,omitempty"`
	AppURL    string `json:"appURL,omitempty"`
}

func SessionStatePath(dir string) string {
	return filepath.Join(dir, sessionFileName)
}

func WriteSessionState(dir string, state SessionState) error {
	if state.UpdatedAt.IsZero() {
		state.UpdatedAt = time.Now().UTC()
	} else {
		state.UpdatedAt = state.UpdatedAt.UTC()
	}

	payload, err := json.Marshal(state)
	if err != nil {
		return fmt.Errorf("marshal session state: %w", err)
	}

	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("create session dir: %w", err)
	}

	tmpPath := filepath.Join(dir, sessionFileName+".tmp")
	if err := os.WriteFile(tmpPath, payload, 0o600); err != nil {
		return fmt.Errorf("write session state: %w", err)
	}

	targetPath := SessionStatePath(dir)
	if err := os.Remove(targetPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("prepare session state path: %w", err)
	}

	if err := os.Rename(tmpPath, targetPath); err != nil {
		return fmt.Errorf("persist session state: %w", err)
	}

	return nil
}

func ReadSessionState(dir string) (*SessionState, error) {
	path := SessionStatePath(dir)
	// #nosec G304 -- path stays within the configured devmon log directory.
	file, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("open session state: %w", err)
	}
	defer func() { _ = file.Close() }()

	var state SessionState
	if err := json.NewDecoder(file).Decode(&state); err != nil {
		return nil, fmt.Errorf("decode session state: %w", err)
	}

	return &state, nil
}
