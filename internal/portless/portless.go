package portless

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
)

type RoutingMode string

const (
	RoutingModeAuto     RoutingMode = "auto"
	RoutingModePortless RoutingMode = "portless"
	RoutingModeDirect   RoutingMode = "direct"
)

func ParseRoutingMode(value string) (RoutingMode, error) {
	switch RoutingMode(strings.ToLower(strings.TrimSpace(value))) {
	case RoutingModeAuto:
		return RoutingModeAuto, nil
	case RoutingModePortless:
		return RoutingModePortless, nil
	case RoutingModeDirect:
		return RoutingModeDirect, nil
	default:
		return "", fmt.Errorf("unsupported routing mode %q (expected: auto, portless, direct)", value)
	}
}

func IsAvailable() bool {
	_, err := exec.LookPath("portless")
	return err == nil
}

func WrapRunCommand(routeName, baseCommand string) string {
	return fmt.Sprintf("portless run --name %s %s", routeName, baseCommand)
}

func GetURL(ctx context.Context, routeName string) (string, error) {
	// #nosec G204 -- command and args are fixed except routeName generated from sanitized target names.
	out, err := exec.CommandContext(ctx, "portless", "get", routeName).Output()
	if err != nil {
		return "", fmt.Errorf("portless get %s: %w", routeName, err)
	}

	url := strings.TrimSpace(string(out))
	if url == "" {
		return "", fmt.Errorf("portless get %s returned empty url", routeName)
	}

	return url, nil
}
