package process

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/ryo-morimoto/devmon/internal/logging"
)

type CommandSpec struct {
	Name    string
	Command string
	Dir     string
	Env     map[string]string
}

type ManagedProcess struct {
	spec  CommandSpec
	cmd   *exec.Cmd
	now   func() time.Time
	store *logging.Store

	done chan struct{}
	err  error
	mu   sync.RWMutex
}

type Runner struct {
	Store *logging.Store
	Now   func() time.Time
}

func (r Runner) Run(ctx context.Context, command string) error {
	process, err := r.Start(ctx, CommandSpec{Command: command})
	if err != nil {
		return err
	}

	return process.Wait()
}

func (r Runner) Start(ctx context.Context, spec CommandSpec) (*ManagedProcess, error) {
	if strings.TrimSpace(spec.Command) == "" {
		return nil, fmt.Errorf("start command is required")
	}
	if r.Store == nil {
		return nil, fmt.Errorf("log store is required")
	}
	if r.Now == nil {
		r.Now = time.Now
	}

	cmd := shellCommand(ctx, spec.Command)
	if strings.TrimSpace(spec.Dir) != "" {
		cmd.Dir = spec.Dir
	}
	if len(spec.Env) > 0 {
		env := os.Environ()
		for key, value := range spec.Env {
			env = append(env, fmt.Sprintf("%s=%s", key, value))
		}
		cmd.Env = env
	}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("open stdout pipe: %w", err)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return nil, fmt.Errorf("open stderr pipe: %w", err)
	}

	if err := r.Store.Append(logging.Entry{
		Timestamp: r.Now().UTC(),
		Source:    "devmon",
		Level:     "info",
		Message:   startMessage(spec),
	}); err != nil {
		return nil, err
	}

	if err = cmd.Start(); err != nil {
		appendErr := r.Store.Append(logging.Entry{
			Timestamp: r.Now().UTC(),
			Source:    "devmon",
			Level:     "error",
			Message:   fmt.Sprintf("failed to start command (%s): %v", targetName(spec), err),
		})
		return nil, join(err, appendErr)
	}

	process := &ManagedProcess{
		spec:  spec,
		cmd:   cmd,
		now:   r.Now,
		store: r.Store,
		done:  make(chan struct{}),
	}

	resultCh := make(chan error, 2)
	go func() { resultCh <- r.capture(ctx, stdout, "stdout", spec.Name) }()
	go func() { resultCh <- r.capture(ctx, stderr, "stderr", spec.Name) }()

	go func() {
		waitErr := cmd.Wait()
		readErr := join(<-resultCh, <-resultCh)
		var finalErr error

		if waitErr != nil {
			appendErr := r.Store.Append(logging.Entry{
				Timestamp: r.Now().UTC(),
				Source:    "devmon",
				Level:     "error",
				Message:   fmt.Sprintf("target %s exited with error: %v", targetName(spec), waitErr),
			})
			finalErr = join(waitErr, readErr, appendErr)
		} else {
			appendErr := r.Store.Append(logging.Entry{
				Timestamp: r.Now().UTC(),
				Source:    "devmon",
				Level:     "info",
				Message:   fmt.Sprintf("target %s exited successfully", targetName(spec)),
			})
			finalErr = join(readErr, appendErr)
		}

		process.mu.Lock()
		process.err = finalErr
		process.mu.Unlock()
		close(process.done)
	}()

	return process, nil
}

func (m *ManagedProcess) Name() string {
	return targetName(m.spec)
}

func (m *ManagedProcess) Command() string {
	return m.spec.Command
}

func (m *ManagedProcess) PID() int {
	if m.cmd == nil || m.cmd.Process == nil {
		return 0
	}
	return m.cmd.Process.Pid
}

func (m *ManagedProcess) Done() <-chan struct{} {
	return m.done
}

func (m *ManagedProcess) Wait() error {
	<-m.done
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.err
}

func (m *ManagedProcess) Stop() error {
	if m.cmd == nil || m.cmd.Process == nil {
		return nil
	}

	err := m.cmd.Process.Kill()
	if err == nil || errors.Is(err, os.ErrProcessDone) {
		return nil
	}

	return fmt.Errorf("stop target %s: %w", targetName(m.spec), err)
}

func (r Runner) capture(ctx context.Context, reader io.Reader, stream, target string) error {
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

		message := scanner.Text()
		if strings.TrimSpace(target) != "" {
			message = fmt.Sprintf("[%s] %s", target, message)
		}

		if err := r.Store.Append(logging.Entry{
			Timestamp: r.Now().UTC(),
			Source:    "server",
			Level:     level,
			Message:   message,
		}); err != nil {
			return err
		}
	}

	if err := scanner.Err(); err != nil {
		return fmt.Errorf("scan %s: %w", stream, err)
	}

	return nil
}

func startMessage(spec CommandSpec) string {
	message := fmt.Sprintf("starting target %s: %s", targetName(spec), spec.Command)
	if strings.TrimSpace(spec.Dir) != "" {
		message = fmt.Sprintf("%s (dir=%s)", message, spec.Dir)
	}
	return message
}

func targetName(spec CommandSpec) string {
	if strings.TrimSpace(spec.Name) != "" {
		return spec.Name
	}
	return "app"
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
