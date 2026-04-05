package cmd

import (
	"slices"
	"testing"
)

func TestNewRootCmdRegistersPlannedSubcommands(t *testing.T) {
	t.Parallel()

	root := NewRootCmd()
	got := make([]string, 0, len(root.Commands()))
	for _, subcommand := range root.Commands() {
		got = append(got, subcommand.Name())
	}

	want := []string{"attach", "doctor", "errors", "logs", "score", "start"}
	if !slices.Equal(got, want) {
		t.Fatalf("unexpected command tree: got %v want %v", got, want)
	}
}

func TestStartCommandHasExpectedFlags(t *testing.T) {
	t.Parallel()

	start := newStartCmd()
	for _, flagName := range []string{
		"port",
		"command",
		"target",
		"all",
		"primary",
		"routing",
		"headless",
		"cdp",
		"cdp-port",
		"startup-timeout",
		"auto-measure",
		"auto-measure-profile",
	} {
		if start.Flags().Lookup(flagName) == nil {
			t.Fatalf("missing start flag %q", flagName)
		}
	}
}
