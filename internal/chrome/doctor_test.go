package chrome

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDiscoverDevToolsHTTPBaseURLConvertsScheme(t *testing.T) {
	httpBase, err := discoverDevToolsHTTPBaseURL("ws://127.0.0.1:9222/devtools/browser/test")
	if err != nil {
		t.Fatalf("discoverDevToolsHTTPBaseURL ws: %v", err)
	}
	if httpBase != "http://127.0.0.1:9222" {
		t.Fatalf("unexpected http base: %s", httpBase)
	}

	httpsBase, err := discoverDevToolsHTTPBaseURL("wss://localhost:443/devtools/browser/test")
	if err != nil {
		t.Fatalf("discoverDevToolsHTTPBaseURL wss: %v", err)
	}
	if httpsBase != "https://localhost:443" {
		t.Fatalf("unexpected https base: %s", httpsBase)
	}
}

func TestDiscoverProtocolFromWebSocketURL(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/json/protocol":
			_, _ = writer.Write([]byte(`{"version":"1.3","domains":[{"name":"Page"}]}`))
		case "/json/version":
			_, _ = writer.Write([]byte(`{"Browser":"Chrome/1","Protocol-Version":"1.3","User-Agent":"UA","webSocketDebuggerUrl":"ws://127.0.0.1:9222/devtools/browser/test"}`))
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	wsURL := strings.Replace(server.URL, "http://", "ws://", 1) + "/devtools/browser/test"
	protocol, err := discoverProtocolFromWebSocketURL(context.Background(), wsURL)
	if err != nil {
		t.Fatalf("discoverProtocolFromWebSocketURL: %v", err)
	}
	if !strings.Contains(string(protocol), `"domains"`) {
		t.Fatalf("protocol payload missing domains: %s", string(protocol))
	}

	version, err := discoverVersionFromWebSocketURL(context.Background(), wsURL)
	if err != nil {
		t.Fatalf("discoverVersionFromWebSocketURL: %v", err)
	}
	if version.ProtocolVersion != "1.3" {
		t.Fatalf("unexpected protocol version: %s", version.ProtocolVersion)
	}
}
