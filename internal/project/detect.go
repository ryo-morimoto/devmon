package project

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
)

type PackageManager string

const (
	PackageManagerNPM  PackageManager = "npm"
	PackageManagerPNPM PackageManager = "pnpm"
	PackageManagerYarn PackageManager = "yarn"
	PackageManagerBun  PackageManager = "bun"
)

type Target struct {
	Name      string
	RouteName string
	Dir       string
	Command   string
}

type Detection struct {
	RootDir        string
	PackageManager PackageManager
	Targets        []Target
}

type packageJSON struct {
	Name    string            `json:"name"`
	Scripts map[string]string `json:"scripts"`
}

func Detect(rootDir string) (*Detection, error) {
	absRoot, err := filepath.Abs(rootDir)
	if err != nil {
		return nil, fmt.Errorf("resolve project root: %w", err)
	}

	packageManager := detectPackageManager(absRoot)
	packageJSONPaths, err := discoverPackageJSONPaths(absRoot)
	if err != nil {
		return nil, err
	}

	targets := make([]Target, 0, len(packageJSONPaths))
	for _, packagePath := range packageJSONPaths {
		// #nosec G304 -- packagePath values are discovered from a controlled repository walk.
		payload, err := os.ReadFile(packagePath)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", packagePath, err)
		}

		var manifest packageJSON
		if err := json.Unmarshal(payload, &manifest); err != nil {
			return nil, fmt.Errorf("parse %s: %w", packagePath, err)
		}

		devScript := strings.TrimSpace(manifest.Scripts["dev"])
		if devScript == "" {
			continue
		}

		packageDir := filepath.Dir(packagePath)
		name := targetName(absRoot, packageDir, manifest.Name)
		targets = append(targets, Target{
			Name:      name,
			RouteName: sanitizeRouteName(name),
			Dir:       packageDir,
			Command:   packageManagerDevCommand(packageManager),
		})
	}

	if len(targets) == 0 {
		return nil, fmt.Errorf("no package.json with scripts.dev found under %s", absRoot)
	}

	sort.Slice(targets, func(i, j int) bool {
		return targets[i].Dir < targets[j].Dir
	})

	dedupeRouteNames(targets)

	return &Detection{
		RootDir:        absRoot,
		PackageManager: packageManager,
		Targets:        targets,
	}, nil
}

func detectPackageManager(rootDir string) PackageManager {
	if exists(filepath.Join(rootDir, "pnpm-lock.yaml")) || exists(filepath.Join(rootDir, "pnpm-workspace.yaml")) {
		return PackageManagerPNPM
	}
	if exists(filepath.Join(rootDir, "bun.lock")) || exists(filepath.Join(rootDir, "bun.lockb")) {
		return PackageManagerBun
	}
	if exists(filepath.Join(rootDir, "yarn.lock")) {
		return PackageManagerYarn
	}
	if exists(filepath.Join(rootDir, "package-lock.json")) {
		return PackageManagerNPM
	}

	return PackageManagerNPM
}

func packageManagerDevCommand(packageManager PackageManager) string {
	switch packageManager {
	case PackageManagerPNPM:
		return "pnpm run dev"
	case PackageManagerYarn:
		return "yarn run dev"
	case PackageManagerBun:
		return "bun run dev"
	default:
		return "npm run dev"
	}
}

func discoverPackageJSONPaths(rootDir string) ([]string, error) {
	paths := make([]string, 0, 16)

	err := filepath.WalkDir(rootDir, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}

		if entry.IsDir() {
			if shouldSkipDir(entry.Name()) {
				return filepath.SkipDir
			}
			return nil
		}

		if entry.Name() == "package.json" {
			paths = append(paths, path)
		}

		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("walk package manifests: %w", err)
	}

	return paths, nil
}

func shouldSkipDir(name string) bool {
	switch name {
	case ".git", "node_modules", ".next", "dist", "build", "coverage", ".turbo", ".pnpm":
		return true
	default:
		return false
	}
}

func targetName(rootDir, packageDir, packageName string) string {
	packageName = strings.TrimSpace(packageName)
	if packageName != "" {
		return packageName
	}

	if samePath(rootDir, packageDir) {
		return filepath.Base(rootDir)
	}

	rel, err := filepath.Rel(rootDir, packageDir)
	if err != nil {
		return filepath.Base(packageDir)
	}

	rel = filepath.ToSlash(rel)
	if strings.TrimSpace(rel) == "" || rel == "." {
		return filepath.Base(rootDir)
	}

	return rel
}

func sanitizeRouteName(name string) string {
	name = strings.TrimSpace(strings.ToLower(name))
	name = strings.TrimPrefix(name, "@")

	builder := strings.Builder{}
	lastDash := false
	for _, r := range name {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '.' {
			builder.WriteRune(r)
			lastDash = false
			continue
		}
		if lastDash {
			continue
		}
		builder.WriteRune('-')
		lastDash = true
	}

	route := strings.Trim(builder.String(), "-.")
	if route == "" {
		return "app"
	}

	return route
}

func dedupeRouteNames(targets []Target) {
	counts := map[string]int{}
	for idx := range targets {
		base := targets[idx].RouteName
		counts[base]++
		if counts[base] == 1 {
			continue
		}
		targets[idx].RouteName = fmt.Sprintf("%s-%d", base, counts[base])
	}
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func samePath(left, right string) bool {
	cleanLeft := filepath.Clean(left)
	cleanRight := filepath.Clean(right)
	return cleanLeft == cleanRight
}
