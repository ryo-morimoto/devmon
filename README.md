# devmon

Agent-readable dev server monitor for Go + CDP workflows.

This repository is still under active construction. The intended product and technical decisions live in [PLAN.md](./PLAN.md). Today, the CLI already supports the minimum usable flow for starting a dev command, persisting structured logs, and reading captured errors.

## Stack

- Go CLI
- Cobra command tree
- Nix Flakes for development and packaging
- Cocogitto for Conventional Commits tooling
- Prek for local git hooks
- golangci-lint for lint and formatting checks
- Gitleaks for secret detection

## Quick Start

```bash
nix develop
nix develop --command prek install
just verify
```

## Current Status

Usable today:

- `start`
  - requires `--command`
  - runs the command via the platform shell and persists JSONL logs under `~/.devmon/<project>/events.jsonl`
  - attempts to launch Chromium via `chromedp.NewExecAllocator`
  - keeps dev-server log capture alive even when browser launch or CDP monitoring fails
  - when CDP attach succeeds, browser, network, and runtime events are written into the same log store
- `attach`
  - requires `--cdp` with an existing browser WebSocket URL
  - attaches to an existing browser session and records browser, network, and runtime events into the log store
- `doctor chrome`
  - launches the browser directly without `chromedp`
  - records raw browser stdout/stderr and whether `DevTools listening on ...` was emitted
- `doctor chromedp`
  - runs a minimal `chromedp.NewExecAllocator` reproducer
  - records `chrome`, `cdp`, and `cdp-browser` debug logs
  - reports whether `chromedp.Run` and CDP domain enablement succeeded
- `logs`
  - reads the persisted log snapshot in text or JSON form
- `errors`
  - filters persisted error entries from the same log store

Partially wired today:

- root `--verbose` exists but does not currently change behavior
- `start --port` is reserved for future readiness checks and is not used yet
- `start --cdp-port` is reserved for future explicit CDP port binding and is not used yet
- `logs --tail` is defined but the command currently returns a snapshot only
- doctor output does not yet include `/json/version` or `/json/protocol` metadata

Not implemented yet:

- `measure`
- `score`

Cross-platform behavior:

- `start` uses `sh -c` on Unix-like systems and `cmd.exe /d /s /c` on Windows
- shutdown signal handling is platform-aware so the codebase compiles on Linux, macOS, and Windows
- browser resolution prefers `CHROME_PATH`, then falls back to common Chrome, Chromium, and Edge executables on Linux, macOS, and Windows
- CI runs Ubuntu Nix verification plus Linux, macOS, and Windows Go build-test coverage

The main log sources emitted today are:

- `server` for stdout/stderr from the monitored command
- `chrome` for raw browser process output
- `cdp` for `chromedp` protocol/client debug lines
- `cdp-browser` for browser-side debug lines reported through `chromedp`
- `browser` and `network` for captured runtime and network events
- `devmon` for CLI lifecycle messages

```bash
go run . --help
go run . start --command "npm run dev"
DEVMON_CHROME_FLAGS="no-sandbox,disable-setuid-sandbox" go run . start --command "npm run dev"
DEVMON_CHROME_DISABLE_DEV_SHM=false go run . doctor chromedp --format json
go run . doctor chrome --format json
go run . doctor chromedp --format json
go run . attach --cdp ws://127.0.0.1:9222/devtools/browser/...
go run . logs
go run . errors
go run . logs --format json
```

## Linux And Containers

- `start` and `doctor chromedp` already launch with `chromedp.DisableGPU`; do not remove that casually for Linux CI or container environments
- `DEVMON_CHROME_FLAGS="no-sandbox,disable-setuid-sandbox"` is a compatibility fallback for restricted environments and is independent from `/dev/shm` tuning
- `DEVMON_CHROME_DISABLE_DEV_SHM=false` is only for environments where `/dev/shm` is memory-backed and intentionally sized for Chromium
- GPU, sandbox, and `/dev/shm` are separate knobs; evaluate them independently when debugging Linux or container startup issues
- `headless=true` remains the default for CI, servers, and containers

## Quality Gates

- `prek` runs format, lint, commit message validation, and pre-push verification
- `justfile` is the single source of truth for local and CI verification commands
- `nix flake check` validates packaging and Nix-side checks
- GitHub Actions runs Ubuntu Nix verification plus Linux/macOS/Windows Go build-test matrix coverage, secret scanning, and lockfile refresh automation

## Releases

- releases are cut manually from `main` with `cog bump --auto`
- tags use the `v0.1.0` form
- during `0.x`, breaking changes still auto-bump the minor version
- release notes highlight `feat` / `fix` / `perf` and collapse other commit types into a GitHub-flavored `<details>` summary

```bash
nix develop
cog bump --dry-run --auto
cog bump --auto
git push origin main --follow-tags
```

Pushing the release tag triggers [.github/workflows/release.yml](./.github/workflows/release.yml), which generates GitHub release notes from the Cocogitto template and publishes the GitHub Release.

## Repository Layout

```text
cmd/                  Cobra command scaffold
.github/workflows/    CI, secret scan, lockfile automation
PLAN.md               Product and implementation plan
flake.nix             Development shell, checks, package definition
prek.toml             Local git hook configuration
```

## Verification

The intended bootstrap baseline is:

- When a fresh clone enters `nix develop`, the required tools are available
- When code changes are committed or pushed, format/lint/test/secret checks run deterministically
- When CI runs on a pull request, verification and secret scanning execute without ad hoc local setup
