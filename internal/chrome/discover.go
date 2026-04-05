package chrome

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

type VersionMetadata struct {
	Browser              string `json:"Browser"`
	ProtocolVersion      string `json:"Protocol-Version"`
	UserAgent            string `json:"User-Agent"`
	WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
}

func DiscoverWebSocketURL(ctx context.Context, port int) (string, error) {
	metadata, err := DiscoverVersionMetadata(ctx, port)
	if err != nil {
		return "", err
	}
	if metadata.WebSocketDebuggerURL == "" {
		return "", fmt.Errorf("devtools endpoint did not return websocket debugger url")
	}
	return metadata.WebSocketDebuggerURL, nil
}

func DiscoverVersionMetadata(ctx context.Context, port int) (*VersionMetadata, error) {
	if port <= 0 {
		return nil, fmt.Errorf("cdp port must be positive")
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("http://127.0.0.1:%d/json/version", port), nil)
	if err != nil {
		return nil, fmt.Errorf("build cdp version request: %w", err)
	}

	client := &http.Client{Timeout: 2 * time.Second}
	response, err := client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("fetch cdp version metadata: %w", err)
	}
	defer func() { _ = response.Body.Close() }()

	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, fmt.Errorf("fetch cdp version metadata: unexpected status %d", response.StatusCode)
	}

	var metadata VersionMetadata
	if err := json.NewDecoder(response.Body).Decode(&metadata); err != nil {
		return nil, fmt.Errorf("decode cdp version metadata: %w", err)
	}

	return &metadata, nil
}
