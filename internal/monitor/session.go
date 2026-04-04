package monitor

import (
	"context"
	"fmt"
	"strings"
	"time"

	clog "github.com/chromedp/cdproto/log"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"

	"github.com/ryo-morimoto/devmon/internal/logging"
)

type Session struct {
	Store *logging.Store
	Now   func() time.Time
	Ready chan struct{}
}

func (s Session) Run(ctx context.Context) error {
	if s.Store == nil {
		return fmt.Errorf("log store is required")
	}
	if s.Now == nil {
		s.Now = time.Now
	}

	chromedp.ListenTarget(ctx, func(ev any) {
		entry := s.entryFromEvent(ev)
		if entry == nil {
			return
		}
		_ = s.Store.Append(*entry)
	})

	if err := chromedp.Run(ctx,
		network.Enable(),
		runtime.Enable(),
		page.Enable(),
		clog.Enable(),
	); err != nil {
		return fmt.Errorf("enable cdp domains: %w", err)
	}

	if err := s.Store.Append(logging.Entry{
		Timestamp: s.Now().UTC(),
		Source:    "devmon",
		Level:     "info",
		Message:   "cdp monitor attached",
	}); err != nil {
		return err
	}
	if s.Ready != nil {
		close(s.Ready)
		s.Ready = nil
	}

	<-ctx.Done()

	return s.Store.Append(logging.Entry{
		Timestamp: s.Now().UTC(),
		Source:    "devmon",
		Level:     "info",
		Message:   "cdp monitor detached",
	})
}

func (s Session) entryFromEvent(event any) *logging.Entry {
	switch ev := event.(type) {
	case *runtime.EventConsoleAPICalled:
		parts := make([]string, 0, len(ev.Args))
		for _, arg := range ev.Args {
			if arg.Value != nil {
				parts = append(parts, fmt.Sprint(arg.Value))
				continue
			}
			if arg.Description != "" {
				parts = append(parts, arg.Description)
			}
		}
		if len(parts) == 0 {
			parts = append(parts, ev.Type.String())
		}
		return &logging.Entry{
			Timestamp: s.Now().UTC(),
			Source:    "browser",
			Level:     strings.ToLower(ev.Type.String()),
			Message:   strings.Join(parts, " "),
		}
	case *runtime.EventExceptionThrown:
		return &logging.Entry{
			Timestamp: s.Now().UTC(),
			Source:    "browser",
			Level:     "error",
			Message:   ev.ExceptionDetails.Text,
		}
	case *network.EventRequestWillBeSent:
		return &logging.Entry{
			Timestamp: s.Now().UTC(),
			Source:    "network",
			Level:     "info",
			Message:   fmt.Sprintf("request %s %s", ev.Request.Method, ev.Request.URL),
		}
	case *network.EventResponseReceived:
		return &logging.Entry{
			Timestamp: s.Now().UTC(),
			Source:    "network",
			Level:     responseLevel(int(ev.Response.Status)),
			Message:   fmt.Sprintf("response %d %s", int(ev.Response.Status), ev.Response.URL),
		}
	case *network.EventLoadingFailed:
		return &logging.Entry{
			Timestamp: s.Now().UTC(),
			Source:    "network",
			Level:     "error",
			Message:   fmt.Sprintf("request failed: %s", ev.ErrorText),
		}
	case *clog.EventEntryAdded:
		return &logging.Entry{
			Timestamp: s.Now().UTC(),
			Source:    "browser",
			Level:     strings.ToLower(string(ev.Entry.Level)),
			Message:   ev.Entry.Text,
		}
	default:
		return nil
	}
}

func responseLevel(status int) string {
	if status >= 400 {
		return "error"
	}
	return "info"
}
