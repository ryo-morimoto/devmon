package chrome

import (
	"context"
	"fmt"
	"net/url"

	"github.com/chromedp/chromedp"
)

func Dial(ctx context.Context, wsURL string) (context.Context, context.CancelFunc, error) {
	if _, err := url.Parse(wsURL); err != nil {
		return nil, nil, fmt.Errorf("parse cdp url: %w", err)
	}

	allocatorCtx, cancelAllocator := chromedp.NewRemoteAllocator(ctx, wsURL)
	targetCtx, cancelTarget := chromedp.NewContext(allocatorCtx)

	cancel := func() {
		cancelTarget()
		cancelAllocator()
	}

	return targetCtx, cancel, nil
}
