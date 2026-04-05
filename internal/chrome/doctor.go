package chrome

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os/exec"
	"strings"
	"sync"
	"time"

	clog "github.com/chromedp/cdproto/log"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"

	"github.com/ryo-morimoto/devmon/internal/logging"
)

type DoctorResult struct {
	CommandLine        []string        `json:"commandLine"`
	WebSocketURL       string          `json:"webSocketURL,omitempty"`
	Version            *DoctorVersion  `json:"version,omitempty"`
	VersionFetchError  string          `json:"versionFetchError,omitempty"`
	Protocol           json.RawMessage `json:"protocol,omitempty"`
	ProtocolFetchError string          `json:"protocolFetchError,omitempty"`
	ExitCode           int             `json:"exitCode"`
	TimedOut           bool            `json:"timedOut"`
	FoundDevToolsWS    bool            `json:"foundDevToolsWS"`
}

type DoctorVersion struct {
	Browser              string `json:"browser,omitempty"`
	ProtocolVersion      string `json:"protocolVersion,omitempty"`
	UserAgent            string `json:"userAgent,omitempty"`
	WebSocketDebuggerURL string `json:"webSocketDebuggerURL,omitempty"`
}

type ChromedpDoctorResult struct {
	Headless           bool            `json:"headless"`
	RunSucceeded       bool            `json:"runSucceeded"`
	DomainsEnabled     bool            `json:"domainsEnabled"`
	Version            *DoctorVersion  `json:"version,omitempty"`
	VersionFetchError  string          `json:"versionFetchError,omitempty"`
	Protocol           json.RawMessage `json:"protocol,omitempty"`
	ProtocolFetchError string          `json:"protocolFetchError,omitempty"`
	FailureStage       string          `json:"failureStage,omitempty"`
	Error              string          `json:"error,omitempty"`
}

func Diagnose(ctx context.Context, store *logging.Store, headless bool, timeout time.Duration, includeProtocol bool) (*DoctorResult, error) {
	if store == nil {
		return nil, fmt.Errorf("log store is required")
	}

	chromePath, err := ResolvePath()
	if err != nil {
		return nil, err
	}

	args := buildDoctorArgs(headless)
	result := &DoctorResult{CommandLine: append([]string{chromePath}, args...), ExitCode: -1}

	childCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	// #nosec G204 -- chromePath is resolved from CHROME_PATH or known browser executables.
	cmd := exec.CommandContext(childCtx, chromePath, args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("open chrome stdout: %w", err)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return nil, fmt.Errorf("open chrome stderr: %w", err)
	}

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start chrome doctor process: %w", err)
	}

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		captureDoctorStream(store, stdout, "chrome", result)
	}()
	go func() {
		defer wg.Done()
		captureDoctorStream(store, stderr, "chrome", result)
	}()

	waitErr := cmd.Wait()
	wg.Wait()

	if childCtx.Err() == context.DeadlineExceeded {
		result.TimedOut = true
	}

	if cmd.ProcessState != nil {
		result.ExitCode = cmd.ProcessState.ExitCode()
	}

	if waitErr != nil && !result.TimedOut {
		return result, fmt.Errorf("chrome doctor process exited: %w", waitErr)
	}

	if result.WebSocketURL != "" {
		version, versionErr := discoverVersionFromWebSocketURL(childCtx, result.WebSocketURL)
		if versionErr != nil {
			result.VersionFetchError = versionErr.Error()
		} else {
			result.Version = version
		}

		if includeProtocol {
			protocol, protocolErr := discoverProtocolFromWebSocketURL(childCtx, result.WebSocketURL)
			if protocolErr != nil {
				result.ProtocolFetchError = protocolErr.Error()
			} else {
				result.Protocol = protocol
			}
		}
	} else if includeProtocol {
		result.ProtocolFetchError = "devtools websocket url was not detected"
	}

	return result, nil
}

func DiagnoseChromedp(ctx context.Context, store *logging.Store, headless bool, timeout time.Duration, includeProtocol bool) (*ChromedpDoctorResult, error) {
	if store == nil {
		return nil, fmt.Errorf("log store is required")
	}

	browserOutput := &logging.LineWriter{Store: store, Source: "chrome", Level: "info"}
	wsDetector := &devToolsWSDetector{}
	browserStream := io.MultiWriter(browserOutput, wsDetector)
	cdpOutput := &logging.LineWriter{Store: store, Source: "cdp", Level: "debug"}
	cdpBrowserOutput := &logging.LineWriter{Store: store, Source: "cdp-browser", Level: "debug"}
	defer func() { _ = browserOutput.Flush() }()
	defer func() { _ = cdpOutput.Flush() }()
	defer func() { _ = cdpBrowserOutput.Flush() }()

	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	result := &ChromedpDoctorResult{Headless: headless}

	browserCtx, cancelBrowser, err := Launch(
		runCtx,
		headless,
		browserStream,
		[]chromedp.ContextOption{
			chromedp.WithDebugf(func(format string, args ...any) {
				_, _ = fmt.Fprintf(cdpOutput, format+"\n", args...)
			}),
		},
		[]chromedp.BrowserOption{
			chromedp.WithBrowserDebugf(func(format string, args ...any) {
				_, _ = fmt.Fprintf(cdpBrowserOutput, format+"\n", args...)
			}),
		},
	)
	if err != nil {
		result.FailureStage = "launch"
		result.Error = err.Error()
		return result, err
	}
	defer cancelBrowser()

	if err := chromedp.Run(browserCtx); err != nil {
		result.FailureStage = "run"
		result.Error = err.Error()
		return result, err
	}
	result.RunSucceeded = true

	if err := chromedp.Run(browserCtx,
		runtime.Enable(),
		page.Enable(),
		network.Enable(),
		clog.Enable(),
	); err != nil {
		result.FailureStage = "enable_domains"
		result.Error = err.Error()
		return result, err
	}
	result.DomainsEnabled = true

	wsURL := wsDetector.WebSocketURL()
	if wsURL == "" {
		result.VersionFetchError = "devtools websocket url not found in browser output"
		if includeProtocol {
			result.ProtocolFetchError = "devtools websocket url not found in browser output"
		}
		return result, nil
	}

	version, versionErr := discoverVersionFromWebSocketURL(runCtx, wsURL)
	if versionErr != nil {
		result.VersionFetchError = versionErr.Error()
		return result, nil
	}
	result.Version = version

	if includeProtocol {
		protocol, protocolErr := discoverProtocolFromWebSocketURL(runCtx, wsURL)
		if protocolErr != nil {
			result.ProtocolFetchError = protocolErr.Error()
			return result, nil
		}
		result.Protocol = protocol
	}

	return result, nil
}

type devToolsWSDetector struct {
	mu     sync.Mutex
	buffer bytes.Buffer
	wsURL  string
}

func (d *devToolsWSDetector) Write(p []byte) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	for _, b := range p {
		if b == '\n' {
			d.consumeLineLocked(d.buffer.String())
			d.buffer.Reset()
			continue
		}
		if b == '\r' {
			continue
		}
		_ = d.buffer.WriteByte(b)
	}

	return len(p), nil
}

func (d *devToolsWSDetector) WebSocketURL() string {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.wsURL == "" && d.buffer.Len() > 0 {
		d.consumeLineLocked(d.buffer.String())
		d.buffer.Reset()
	}

	return d.wsURL
}

func (d *devToolsWSDetector) consumeLineLocked(line string) {
	if d.wsURL != "" {
		return
	}
	if wsURL, ok := strings.CutPrefix(strings.TrimSpace(line), "DevTools listening on "); ok {
		d.wsURL = strings.TrimSpace(wsURL)
	}
}

func discoverVersionFromWebSocketURL(ctx context.Context, wsURL string) (*DoctorVersion, error) {
	baseURL, err := discoverDevToolsHTTPBaseURL(wsURL)
	if err != nil {
		return nil, err
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/json/version", nil)
	if err != nil {
		return nil, fmt.Errorf("build cdp version request: %w", err)
	}

	response, err := (&http.Client{Timeout: 2 * time.Second}).Do(request)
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

	return &DoctorVersion{
		Browser:              metadata.Browser,
		ProtocolVersion:      metadata.ProtocolVersion,
		UserAgent:            metadata.UserAgent,
		WebSocketDebuggerURL: metadata.WebSocketDebuggerURL,
	}, nil
}

func discoverProtocolFromWebSocketURL(ctx context.Context, wsURL string) (json.RawMessage, error) {
	baseURL, err := discoverDevToolsHTTPBaseURL(wsURL)
	if err != nil {
		return nil, err
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/json/protocol", nil)
	if err != nil {
		return nil, fmt.Errorf("build cdp protocol request: %w", err)
	}

	response, err := (&http.Client{Timeout: 2 * time.Second}).Do(request)
	if err != nil {
		return nil, fmt.Errorf("fetch cdp protocol metadata: %w", err)
	}
	defer func() { _ = response.Body.Close() }()

	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, fmt.Errorf("fetch cdp protocol metadata: unexpected status %d", response.StatusCode)
	}

	payload, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, fmt.Errorf("read cdp protocol metadata: %w", err)
	}

	if len(bytes.TrimSpace(payload)) == 0 {
		return nil, fmt.Errorf("read cdp protocol metadata: empty response body")
	}

	return json.RawMessage(payload), nil
}

func discoverDevToolsHTTPBaseURL(wsURL string) (string, error) {
	parsed, err := url.Parse(wsURL)
	if err != nil {
		return "", fmt.Errorf("parse devtools websocket url: %w", err)
	}
	if parsed.Host == "" {
		return "", fmt.Errorf("parse devtools websocket url: host is empty")
	}

	host, portText, err := net.SplitHostPort(parsed.Host)
	if err != nil {
		return "", fmt.Errorf("parse devtools websocket url host: %w", err)
	}

	httpScheme := "http"
	if strings.EqualFold(parsed.Scheme, "wss") {
		httpScheme = "https"
	}

	return fmt.Sprintf("%s://%s:%s", httpScheme, host, portText), nil
}

func buildDoctorArgs(headless bool) []string {
	args := []string{
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-gpu",
		"--enable-unsafe-swiftshader",
		"--remote-debugging-port=0",
		"about:blank",
	}

	if headless {
		args = append(args, "--headless")
	}

	for _, flag := range extraFlagsFromEnv() {
		args = append(args, "--"+flag)
	}

	return args
}

func captureDoctorStream(store *logging.Store, reader io.Reader, source string, result *DoctorResult) {
	scanner := bufio.NewScanner(reader)
	for scanner.Scan() {
		line := scanner.Text()
		_ = store.Append(logging.Entry{
			Timestamp: time.Now().UTC(),
			Source:    source,
			Level:     "info",
			Message:   line,
		})

		if wsURL, ok := strings.CutPrefix(line, "DevTools listening on "); ok {
			result.WebSocketURL = strings.TrimSpace(wsURL)
			result.FoundDevToolsWS = true
		}
	}
}
