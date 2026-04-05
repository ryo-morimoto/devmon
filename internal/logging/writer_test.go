package logging

import (
	"testing"
	"time"
)

func TestLineWriterHandlesChunkedLinesWithoutPanic(t *testing.T) {
	dir := t.TempDir()
	store, err := OpenStore(dir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer func() { _ = store.Close() }()

	writer := &LineWriter{
		Store:  store,
		Source: "test",
		Level:  "info",
		Now: func() time.Time {
			return time.Date(2026, time.April, 5, 0, 0, 0, 0, time.UTC)
		},
	}

	if _, err := writer.Write([]byte("hello")); err != nil {
		t.Fatalf("write first chunk: %v", err)
	}
	if _, err := writer.Write([]byte(" world\nnext line")); err != nil {
		t.Fatalf("write second chunk: %v", err)
	}
	if err := writer.Flush(); err != nil {
		t.Fatalf("flush writer: %v", err)
	}

	entries, err := ReadAll(dir)
	if err != nil {
		t.Fatalf("read entries: %v", err)
	}

	if len(entries) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(entries))
	}
	if entries[0].Message != "hello world" {
		t.Fatalf("unexpected first message: %s", entries[0].Message)
	}
	if entries[1].Message != "next line" {
		t.Fatalf("unexpected second message: %s", entries[1].Message)
	}
}

func TestLineWriterNormalizesCRLF(t *testing.T) {
	dir := t.TempDir()
	store, err := OpenStore(dir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer func() { _ = store.Close() }()

	writer := &LineWriter{Store: store, Source: "test", Level: "info"}
	if _, err := writer.Write([]byte("line one\r\n")); err != nil {
		t.Fatalf("write line: %v", err)
	}

	entries, err := ReadAll(dir)
	if err != nil {
		t.Fatalf("read entries: %v", err)
	}

	if len(entries) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(entries))
	}
	if entries[0].Message != "line one" {
		t.Fatalf("unexpected message: %q", entries[0].Message)
	}
}
