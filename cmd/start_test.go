package cmd

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/ryo-morimoto/devmon/internal/portless"
)

func TestStartAutoDetectSingleTargetSucceeds(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("start integration tests currently target unix shell fixtures")
	}

	fixture := fixtureDir(t, "single")
	prependFakeNPM(t)

	_, err := runRootFromDir(t, fixture,
		"start",
		"--routing", "direct",
		"--startup-timeout", "100ms",
		"--port", "3010",
		"--cdp", "ws://127.0.0.1:9/devtools/browser/test",
		"--format", "json",
	)
	if err != nil {
		t.Fatalf("start failed: %v", err)
	}
}

func TestStartMultiTargetWithoutPrimaryFails(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("start integration tests currently target unix shell fixtures")
	}

	fixture := fixtureDir(t, "multi")

	_, err := runRootFromDir(t, fixture,
		"start",
		"--routing", "direct",
		"--all",
		"--startup-timeout", "100ms",
	)
	if err == nil {
		t.Fatalf("expected start failure")
	}
	if !strings.Contains(err.Error(), "--primary is required") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestStartTargetAndPrimarySucceeds(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("start integration tests currently target unix shell fixtures")
	}

	fixture := fixtureDir(t, "multi")
	prependFakeNPM(t)

	_, err := runRootFromDir(t, fixture,
		"start",
		"--routing", "direct",
		"--target", "@acme/web",
		"--target", "@acme/api",
		"--primary", "@acme/web",
		"--startup-timeout", "100ms",
		"--port", "3030",
		"--cdp", "ws://127.0.0.1:9/devtools/browser/test",
		"--format", "json",
	)
	if err != nil {
		t.Fatalf("start failed: %v", err)
	}
}

func TestStartAllOrNothingFailsWhenTargetExitsDuringStartup(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("start integration tests currently target unix shell fixtures")
	}

	fixture := fixtureDir(t, "multi-fail")
	prependFakeNPM(t)

	_, err := runRootFromDir(t, fixture,
		"start",
		"--routing", "direct",
		"--all",
		"--primary", "@acme/web",
		"--startup-timeout", "500ms",
	)
	if err == nil {
		t.Fatalf("expected startup failure")
	}
	if !strings.Contains(err.Error(), "startup failed: target") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestStartRoutingAutoFallsBackWithoutPortless(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("start integration tests currently target unix shell fixtures")
	}

	shellPath, err := exec.LookPath("sh")
	if err != nil {
		t.Fatalf("lookup sh: %v", err)
	}
	sleepPath, err := exec.LookPath("sleep")
	if err != nil {
		t.Fatalf("lookup sleep: %v", err)
	}

	isolatedBin := t.TempDir()
	if err := os.Symlink(shellPath, filepath.Join(isolatedBin, "sh")); err != nil {
		t.Fatalf("symlink sh: %v", err)
	}
	t.Setenv("PATH", isolatedBin)

	mode, warnings, modeErr := resolveRoutingMode(portless.RoutingModeAuto)
	if modeErr != nil {
		t.Fatalf("resolve routing mode: %v", modeErr)
	}
	if mode != portless.RoutingModeDirect {
		t.Fatalf("unexpected routing mode: %s", mode)
	}
	if !containsWarning(warnings, "portless not found; falling back to direct routing") {
		t.Fatalf("missing fallback warning: %v", warnings)
	}

	_, execErr := runRootFromDir(t, t.TempDir(),
		"start",
		"--command", sleepPath+" 0.2",
		"--routing", "auto",
		"--startup-timeout", "80ms",
		"--port", "3040",
		"--cdp", "ws://127.0.0.1:9/devtools/browser/test",
		"--format", "json",
	)
	if execErr != nil {
		t.Fatalf("start failed: %v", execErr)
	}
}

func prependFakeNPM(t *testing.T) {
	t.Helper()

	script := "#!/bin/sh\nif [ \"$1\" = \"run\" ] && [ \"$2\" = \"dev\" ]; then\n  exec sh ./dev.sh\nfi\necho \"unexpected npm args: $*\" >&2\nexit 1\n"
	binDir := t.TempDir()
	npmPath := filepath.Join(binDir, "npm")
	if err := os.WriteFile(npmPath, []byte(script), 0o600); err != nil {
		t.Fatalf("write fake npm: %v", err)
	}
	// #nosec G302 -- test helper script needs execute permission for PATH resolution.
	if err := os.Chmod(npmPath, 0o700); err != nil {
		t.Fatalf("chmod fake npm: %v", err)
	}

	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func runRootFromDir(t *testing.T, dir string, args ...string) (string, error) {
	t.Helper()

	previousWD, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatalf("chdir %s: %v", dir, err)
	}
	t.Cleanup(func() {
		_ = os.Chdir(previousWD)
	})

	root := NewRootCmd()
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	root.SetOut(&stdout)
	root.SetErr(&stderr)
	for _, subcommand := range root.Commands() {
		subcommand.SetOut(&stdout)
		subcommand.SetErr(&stderr)
	}
	root.SetArgs(args)

	return stdout.String(), root.Execute()
}

func fixtureDir(t *testing.T, name string) string {
	t.Helper()

	path, err := filepath.Abs(filepath.Join("testdata", "start", name))
	if err != nil {
		t.Fatalf("resolve fixture dir: %v", err)
	}
	return path
}

func containsWarning(warnings []string, needle string) bool {
	for _, warning := range warnings {
		if strings.Contains(warning, needle) {
			return true
		}
	}
	return false
}
