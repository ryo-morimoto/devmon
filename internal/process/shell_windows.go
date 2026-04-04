//go:build windows

package process

import (
	"context"
	"os"
	"os/exec"
	"strings"
)

func shellCommand(ctx context.Context, command string) *exec.Cmd {
	comspec := strings.TrimSpace(os.Getenv("COMSPEC"))
	if comspec == "" {
		comspec = "cmd.exe"
	}

	// #nosec G204 -- devmon intentionally runs the user-provided dev server command via the platform shell.
	return exec.CommandContext(ctx, comspec, "/d", "/s", "/c", command)
}
