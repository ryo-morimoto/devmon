package logging

import (
	"context"
	"sync"
	"testing"
	"time"
)

func TestStreamEmitsOnlyNewEntries(t *testing.T) {
	dir := t.TempDir()
	store, err := OpenStore(dir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer func() { _ = store.Close() }()

	first := Entry{Timestamp: time.Now().UTC(), Source: "devmon", Level: "info", Message: "first"}
	if err := store.Append(first); err != nil {
		t.Fatalf("append first: %v", err)
	}

	entries, err := ReadAll(dir)
	if err != nil {
		t.Fatalf("read all: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var (
		mu        sync.Mutex
		emitted   []Entry
		streamErr error
	)
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		streamErr = Stream(ctx, dir, len(entries), 10*time.Millisecond, func(entry Entry) error {
			mu.Lock()
			defer mu.Unlock()
			emitted = append(emitted, entry)
			return nil
		})
	}()

	second := Entry{Timestamp: time.Now().UTC(), Source: "devmon", Level: "info", Message: "second"}
	if err := store.Append(second); err != nil {
		t.Fatalf("append second: %v", err)
	}

	time.Sleep(50 * time.Millisecond)
	cancel()
	<-finished

	if streamErr != nil {
		t.Fatalf("stream returned error: %v", streamErr)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(emitted) != 1 {
		t.Fatalf("expected exactly one emitted entry, got %d", len(emitted))
	}
	if emitted[0].Message != "second" {
		t.Fatalf("unexpected emitted message: %s", emitted[0].Message)
	}
}
