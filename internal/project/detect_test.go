package project

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDetectFindsRootDevScript(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "package.json"), `{"name":"my-app","scripts":{"dev":"vite"}}`)

	detection, err := Detect(root)
	if err != nil {
		t.Fatalf("detect failed: %v", err)
	}

	if detection.PackageManager != PackageManagerNPM {
		t.Fatalf("unexpected package manager: %s", detection.PackageManager)
	}
	if len(detection.Targets) != 1 {
		t.Fatalf("unexpected target count: %d", len(detection.Targets))
	}

	target := detection.Targets[0]
	if target.Name != "my-app" {
		t.Fatalf("unexpected target name: %s", target.Name)
	}
	if target.Command != "npm run dev" {
		t.Fatalf("unexpected command: %s", target.Command)
	}
	if target.RouteName != "my-app" {
		t.Fatalf("unexpected route name: %s", target.RouteName)
	}
}

func TestDetectUsesPnpmCommandAndSkipsPackagesWithoutDev(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "pnpm-lock.yaml"), "lockfileVersion: '9.0'")
	writeTestFile(t, filepath.Join(root, "package.json"), `{"name":"root","scripts":{"build":"tsc"}}`)
	writeTestFile(t, filepath.Join(root, "apps", "web", "package.json"), `{"name":"@acme/web","scripts":{"dev":"next dev"}}`)
	writeTestFile(t, filepath.Join(root, "apps", "api", "package.json"), `{"name":"@acme/api","scripts":{"test":"vitest"}}`)

	detection, err := Detect(root)
	if err != nil {
		t.Fatalf("detect failed: %v", err)
	}

	if detection.PackageManager != PackageManagerPNPM {
		t.Fatalf("unexpected package manager: %s", detection.PackageManager)
	}
	if len(detection.Targets) != 1 {
		t.Fatalf("unexpected target count: %d", len(detection.Targets))
	}

	target := detection.Targets[0]
	if target.Name != "@acme/web" {
		t.Fatalf("unexpected target name: %s", target.Name)
	}
	if target.Command != "pnpm run dev" {
		t.Fatalf("unexpected command: %s", target.Command)
	}
	if target.RouteName != "acme-web" {
		t.Fatalf("unexpected route name: %s", target.RouteName)
	}
}

func writeTestFile(t *testing.T, path string, content string) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}
