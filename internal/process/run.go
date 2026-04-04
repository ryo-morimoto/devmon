package process

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/ryo-morimoto/devmon/internal/logging"
)

type Runner struct {
	Store *logging.Store
	Now   func() time.Time
}

func (r Runner) Run(ctx context.Context, command string) error {
	if strings.TrimSpace(command) == "" {
		return fmt.Errorf("start command is required")
	}
	if r.Store == nil {
		return fmt.Errorf("log store is required")
	}
	if r.Now == nil {
		r.Now = time.Now
	}

	cmd := shellCommand(ctx, command)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("open stdout pipe: %w", err)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return fmt.Errorf("open stderr pipe: %w", err)
	}

	if err := r.Store.Append(logging.Entry{
		Timestamp: r.Now().UTC(),
		Source:    "devmon",
		Level:     "info",
		Message:   fmt.Sprintf("starting command: %s", command),
	}); err != nil {
		return err
	}

	if err := cmd.Start(); err != nil {
		appendErr := r.Store.Append(logging.Entry{
			Timestamp: r.Now().UTC(),
			Source:    "devmon",
			Level:     "error",
			Message:   fmt.Sprintf("failed to start command: %v", err),
		})
		return join(err, appendErr)
	}

	resultCh := make(chan error, 2)
	go func() { resultCh <- r.capture(ctx, stdout, "stdout") }()
	go func() { resultCh <- r.capture(ctx, stderr, "stderr") }()

	waitErr := cmd.Wait()
	readErr := join(<-resultCh, <-resultCh)

	if waitErr != nil {
		appendErr := r.Store.Append(logging.Entry{
			Timestamp: r.Now().UTC(),
			Source:    "devmon",
			Level:     "error",
			Message:   fmt.Sprintf("process exited with error: %v", waitErr),
		})
		return join(waitErr, readErr, appendErr)
	}

	appendErr := r.Store.Append(logging.Entry{
		Timestamp: r.Now().UTC(),
		Source:    "devmon",
		Level:     "info",
		Message:   "process exited successfully",
	})

	return join(readErr, appendErr)
}

func (r Runner) capture(ctx context.Context, reader io.Reader, stream string) error {
	scanner := bufio.NewScanner(reader)

	for scanner.Scan() {
		select {
		case <-ctx.Done():
			return nil
		default:
		}

		level := "info"
		if stream == "stderr" {
			level = "error"
		}

		if err := r.Store.Append(logging.Entry{
			Timestamp: r.Now().UTC(),
			Source:    "server",
			Level:     level,
			Message:   scanner.Text(),
		}); err != nil {
			return err
		}
	}

	if err := scanner.Err(); err != nil {
		return fmt.Errorf("scan %s: %w", stream, err)
	}

	return nil
}

func join(errs ...error) error {
	var kept []error
	for _, err := range errs {
		if err != nil {
			kept = append(kept, err)
		}
	}
	if len(kept) == 0 {
		return nil
	}
	if len(kept) == 1 {
		return kept[0]
	}
	return errors.Join(kept...)
}
