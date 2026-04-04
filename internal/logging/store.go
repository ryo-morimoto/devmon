package logging

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

const fileName = "events.jsonl"

type Store struct {
	path   string
	file   *os.File
	writer *bufio.Writer
	mu     sync.Mutex
}

func DefaultDir(override string) (string, error) {
	if override != "" {
		return override, nil
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve home dir: %w", err)
	}

	wd, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("resolve working dir: %w", err)
	}

	project := filepath.Base(wd)
	return filepath.Join(home, ".devmon", project), nil
}

func OpenStore(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, fmt.Errorf("create log dir: %w", err)
	}

	path := filepath.Join(dir, fileName)
	// #nosec G304 -- path stays within the configured devmon log directory.
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open log file: %w", err)
	}

	return &Store{
		path:   path,
		file:   file,
		writer: bufio.NewWriter(file),
	}, nil
}

func (s *Store) Path() string {
	return s.path
}

func (s *Store) Append(entry Entry) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	payload, err := json.Marshal(entry)
	if err != nil {
		return fmt.Errorf("marshal log entry: %w", err)
	}

	if _, err := s.writer.Write(payload); err != nil {
		return fmt.Errorf("write log entry: %w", err)
	}
	if err := s.writer.WriteByte('\n'); err != nil {
		return fmt.Errorf("write log newline: %w", err)
	}
	if err := s.writer.Flush(); err != nil {
		return fmt.Errorf("flush log writer: %w", err)
	}

	return nil
}

func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	var flushErr error
	if s.writer != nil {
		flushErr = s.writer.Flush()
	}

	var closeErr error
	if s.file != nil {
		closeErr = s.file.Close()
	}

	return errors.Join(flushErr, closeErr)
}

func ReadAll(dir string) ([]Entry, error) {
	path := filepath.Join(dir, fileName)
	// #nosec G304 -- path stays within the configured devmon log directory.
	file, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("open log file: %w", err)
	}
	defer func() { _ = file.Close() }()

	entries, err := decodeEntries(file)
	if err != nil {
		return nil, err
	}

	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Timestamp.Before(entries[j].Timestamp)
	})

	return entries, nil
}

func ReadErrors(dir string, limit int) ([]Entry, error) {
	entries, err := ReadAll(dir)
	if err != nil {
		return nil, err
	}

	errorsOnly := make([]Entry, 0, len(entries))
	for _, entry := range entries {
		if entry.IsError() {
			errorsOnly = append(errorsOnly, entry)
		}
	}

	if limit > 0 && len(errorsOnly) > limit {
		return errorsOnly[len(errorsOnly)-limit:], nil
	}

	return errorsOnly, nil
}

func decodeEntries(reader io.Reader) ([]Entry, error) {
	scanner := bufio.NewScanner(reader)
	entries := []Entry{}
	line := 0

	for scanner.Scan() {
		line++
		text := strings.TrimSpace(scanner.Text())
		if text == "" {
			continue
		}

		var entry Entry
		if err := json.Unmarshal([]byte(text), &entry); err != nil {
			return nil, fmt.Errorf("decode log line %d: %w", line, err)
		}
		entries = append(entries, entry)
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("scan log file: %w", err)
	}

	return entries, nil
}
