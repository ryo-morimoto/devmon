package logging

import (
	"context"
	"fmt"
	"time"
)

func Stream(ctx context.Context, dir string, since int, interval time.Duration, emit func(Entry) error) error {
	if emit == nil {
		return fmt.Errorf("emit callback is required")
	}
	if since < 0 {
		since = 0
	}
	if interval <= 0 {
		interval = 250 * time.Millisecond
	}

	next := since
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			entries, err := ReadAll(dir)
			if err != nil {
				return err
			}

			if next > len(entries) {
				next = len(entries)
			}

			for _, entry := range entries[next:] {
				if err := emit(entry); err != nil {
					return err
				}
			}

			next = len(entries)
		}
	}
}
