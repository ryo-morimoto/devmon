package chrome

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

func ResolvePath() (string, error) {
	if explicit := strings.TrimSpace(os.Getenv("CHROME_PATH")); explicit != "" {
		return explicit, nil
	}

	for _, candidate := range executableCandidates() {
		resolved, err := exec.LookPath(candidate)
		if err == nil {
			return resolved, nil
		}
	}

	for _, candidate := range absolutePathCandidates() {
		if _, err := os.Stat(candidate); err == nil {
			return candidate, nil
		}
	}

	return "", fmt.Errorf("could not resolve Chrome/Chromium path; set CHROME_PATH or install Chrome, Chromium, or Edge")
}

func executableCandidates() []string {
	switch runtime.GOOS {
	case "windows":
		return []string{"chrome.exe", "msedge.exe", "chromium.exe"}
	case "darwin":
		return []string{"Google Chrome", "Chromium", "Microsoft Edge"}
	default:
		return []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "microsoft-edge", "microsoft-edge-stable"}
	}
}

func absolutePathCandidates() []string {
	switch runtime.GOOS {
	case "windows":
		return windowsPathCandidates()
	case "darwin":
		return darwinPathCandidates()
	default:
		return nil
	}
}

func windowsPathCandidates() []string {
	var candidates []string

	roots := []string{
		strings.TrimSpace(os.Getenv("ProgramFiles")),
		strings.TrimSpace(os.Getenv("ProgramFiles(x86)")),
		strings.TrimSpace(os.Getenv("LocalAppData")),
	}

	for _, root := range roots {
		if root == "" {
			continue
		}
		candidates = append(candidates,
			filepath.Join(root, "Google", "Chrome", "Application", "chrome.exe"),
			filepath.Join(root, "Chromium", "Application", "chrome.exe"),
			filepath.Join(root, "Microsoft", "Edge", "Application", "msedge.exe"),
		)
	}

	return candidates
}

func darwinPathCandidates() []string {
	candidates := []string{
		"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
		"/Applications/Chromium.app/Contents/MacOS/Chromium",
		"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
	}

	home, err := os.UserHomeDir()
	if err == nil {
		candidates = append(candidates,
			filepath.Join(home, "Applications", "Google Chrome.app", "Contents", "MacOS", "Google Chrome"),
			filepath.Join(home, "Applications", "Chromium.app", "Contents", "MacOS", "Chromium"),
			filepath.Join(home, "Applications", "Microsoft Edge.app", "Contents", "MacOS", "Microsoft Edge"),
		)
	}

	return candidates
}
