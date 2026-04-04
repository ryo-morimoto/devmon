//go:build !windows

package process

import (
	"context"
	"os/exec"
)

func shellCommand(ctx context.Context, command string) *exec.Cmd {
	// #nosec G204 -- devmon intentionally runs the user-provided dev server command via the platform shell.
	return exec.CommandContext(ctx, "sh", "-c", command)
}
