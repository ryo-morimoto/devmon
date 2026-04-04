package logging

import (
	"bufio"
	"bytes"
	"time"
)

type LineWriter struct {
	Store  *Store
	Source string
	Level  string
	Now    func() time.Time
	buf    bytes.Buffer
}

func (w *LineWriter) Write(p []byte) (int, error) {
	if w.Now == nil {
		w.Now = time.Now
	}

	written, err := w.buf.Write(p)
	if err != nil {
		return written, err
	}

	if err := w.flushCompleteLines(); err != nil {
		return written, err
	}

	return written, nil
}

func (w *LineWriter) Flush() error {
	if w.buf.Len() == 0 {
		return nil
	}

	line := w.buf.String()
	w.buf.Reset()
	if line == "" {
		return nil
	}

	return w.Store.Append(Entry{
		Timestamp: w.Now().UTC(),
		Source:    w.Source,
		Level:     w.Level,
		Message:   line,
	})
}

func (w *LineWriter) flushCompleteLines() error {
	scanner := bufio.NewScanner(bytes.NewReader(w.buf.Bytes()))
	consumed := 0

	for scanner.Scan() {
		consumed += len(scanner.Bytes()) + 1
		if err := w.Store.Append(Entry{
			Timestamp: w.Now().UTC(),
			Source:    w.Source,
			Level:     w.Level,
			Message:   scanner.Text(),
		}); err != nil {
			return err
		}
	}

	remaining := append([]byte(nil), w.buf.Bytes()[consumed:]...)
	w.buf.Reset()
	_, err := w.buf.Write(remaining)
	return err
}
