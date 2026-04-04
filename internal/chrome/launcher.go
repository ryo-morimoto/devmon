package chrome

import (
	"context"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/chromedp/chromedp"
)

const wsURLReadTimeout = 60 * time.Second

func Launch(
	ctx context.Context,
	headless bool,
	output io.Writer,
	contextOptions []chromedp.ContextOption,
	browserOptions []chromedp.BrowserOption,
) (context.Context, context.CancelFunc, error) {
	chromePath, err := ResolvePath()
	if err != nil {
		return nil, nil, err
	}

	options := append(chromedp.DefaultExecAllocatorOptions[:],
		chromedp.ExecPath(chromePath),
		chromedp.CombinedOutput(output),
		chromedp.DisableGPU,
		chromedp.WSURLReadTimeout(wsURLReadTimeout),
	)

	disableDevShmOverride, err := disableDevShmOverrideFromEnv()
	if err != nil {
		return nil, nil, err
	}
	if disableDevShmOverride != nil {
		options = append(options, chromedp.Flag("disable-dev-shm-usage", *disableDevShmOverride))
	}

	if !headless {
		options = append(options, chromedp.Flag("headless", false))
	}

	for _, flag := range extraFlagsFromEnv() {
		options = append(options, chromedp.Flag(flag, true))
	}

	allocatorCtx, cancelAllocator := chromedp.NewExecAllocator(ctx, options...)
	targetCtx, cancelTarget := chromedp.NewContext(allocatorCtx, append(contextOptions, chromedp.WithBrowserOption(browserOptions...))...)

	cancel := func() {
		cancelTarget()
		cancelAllocator()
	}

	return targetCtx, cancel, nil
}

func extraFlagsFromEnv() []string {
	raw := strings.TrimSpace(os.Getenv("DEVMON_CHROME_FLAGS"))
	if raw == "" {
		return nil
	}

	parts := strings.Split(raw, ",")
	flags := make([]string, 0, len(parts))
	for _, part := range parts {
		flag := strings.TrimSpace(part)
		if flag == "" {
			continue
		}
		flags = append(flags, flag)
	}

	return flags
}

func disableDevShmOverrideFromEnv() (*bool, error) {
	raw := strings.TrimSpace(os.Getenv("DEVMON_CHROME_DISABLE_DEV_SHM"))
	if raw == "" {
		return nil, nil
	}

	value, err := strconv.ParseBool(raw)
	if err != nil {
		return nil, fmt.Errorf("parse DEVMON_CHROME_DISABLE_DEV_SHM: %w", err)
	}
	if value {
		return nil, nil
	}

	return &value, nil
}
