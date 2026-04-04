package chrome

import (
	"bufio"
	"context"
	"fmt"
	"io"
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
	CommandLine     []string `json:"commandLine"`
	WebSocketURL    string   `json:"webSocketURL,omitempty"`
	ExitCode        int      `json:"exitCode"`
	TimedOut        bool     `json:"timedOut"`
	FoundDevToolsWS bool     `json:"foundDevToolsWS"`
}

type ChromedpDoctorResult struct {
	Headless       bool   `json:"headless"`
	RunSucceeded   bool   `json:"runSucceeded"`
	DomainsEnabled bool   `json:"domainsEnabled"`
	FailureStage   string `json:"failureStage,omitempty"`
	Error          string `json:"error,omitempty"`
}

func Diagnose(ctx context.Context, store *logging.Store, headless bool, timeout time.Duration) (*DoctorResult, error) {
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

	return result, nil
}

func DiagnoseChromedp(ctx context.Context, store *logging.Store, headless bool, timeout time.Duration) (*ChromedpDoctorResult, error) {
	if store == nil {
		return nil, fmt.Errorf("log store is required")
	}

	browserOutput := &logging.LineWriter{Store: store, Source: "chrome", Level: "info"}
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
		browserOutput,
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

	return result, nil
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
