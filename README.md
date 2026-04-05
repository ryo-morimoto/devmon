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
  - starts one or more dev targets and persists JSONL logs under `~/.devmon/<project>/events.jsonl`
  - supports explicit command mode (`--command`) and auto-detect mode (`scripts.dev` only)
  - supports multi-target selection (`--target`, `--all`) with required `--primary` for multi-target sessions
  - supports routing modes: `auto`, `portless`, `direct`
  - startup policy is all-or-nothing with no retry; if any target exits before the startup window, the whole startup fails
  - runtime observability failures (CDP attach/monitoring) are surfaced to stderr and logs without immediate process exit
  - auto-detects CDP environment in this order: `--cdp`, `--cdp-port`, then owned browser launch
  - runs low-frequency auto-measurement only after startup settles (initial delay + quiet window + cooldown + max-run cap)
  - skips auto-measurement under system pressure (`/proc/loadavg`, `MemAvailable`) and retries later
  - auto-measure behavior is tunable via `--auto-measure-profile` (`conservative`, `balanced`, `responsive`)
- `attach`
  - requires `--cdp` with an existing browser WebSocket URL
  - attaches to an existing browser session and records browser, network, and runtime events into the log store
- `doctor chrome`
  - launches the browser directly without `chromedp`
  - records raw browser stdout/stderr and whether `DevTools listening on ...` was emitted
  - when available, includes `/json/version` metadata (`browser`, `protocolVersion`, `userAgent`, `webSocketDebuggerURL`)
  - surfaces non-fatal metadata failures in `versionFetchError`
  - optionally includes `/json/protocol` with `--include-protocol` and surfaces non-fatal failures in `protocolFetchError`
- `doctor chromedp`
  - runs a minimal `chromedp.NewExecAllocator` reproducer
  - records `chrome`, `cdp`, and `cdp-browser` debug logs
  - reports whether `chromedp.Run` and CDP domain enablement succeeded
  - when available, includes `/json/version` metadata (`browser`, `protocolVersion`, `userAgent`, `webSocketDebuggerURL`)
  - surfaces non-fatal metadata failures in `versionFetchError`
  - optionally includes `/json/protocol` with `--include-protocol` and surfaces non-fatal failures in `protocolFetchError`
- `logs`
  - reads the persisted log snapshot in text or JSON form
  - supports `--tail` to stream newly appended entries without replaying previously printed history
- `errors`
  - filters persisted error entries from the same log store
- `score`
  - reads session metadata from `~/.devmon/<project>/session.json`
  - reads the latest score entry for the active session from `events.jsonl`
  - can run ad hoc measurement with `--url` (observer-based `fcp`, `lcp`, `cls`) and append `kind=score` to JSONL
  - defaults to the primary target scope and supports override with `--target`
  - returns `available=false` with a reason when no score entry exists yet

## Agent Usage Model

`devmon` is designed as a pull-based contract for coding agents.

Recommended agent loop:

1. Bootstrap a session:
   - run `devmon start ... --format json`
   - cache `sessionId`, `logDir`, `primaryTarget`, and `appURL`
2. Observe runtime signals:
   - stream `devmon logs --tail --format json --log-dir <logDir>`
   - route by `source` + `level` (`server/error` for app failures, `browser/network/cdp` for runtime/CDP failures)
3. Triage quickly:
   - run `devmon errors --format json --limit 50 --log-dir <logDir>` before and after code edits
   - compare newest error timestamps and sources
4. Read or trigger performance scores:
   - read current score via `devmon score --format json --log-dir <logDir>`
   - if `available=false`, trigger ad hoc measurement with `devmon score --url <appURL> --format json --log-dir <logDir>`

Machine-readable artifacts:

- `session.json` (single object): session scope and primary target routing
- `events.jsonl` (append-only): full timeline of log and score events

Entry shape used by `logs --format json`:

```json
{
  "timestamp": "2026-04-05T12:00:00Z",
  "source": "server",
  "level": "error",
  "message": "[app] build failed"
}
```

Score shape used by `score --format json`:

```json
{
  "sessionId": "sess_...",
  "scopeTarget": "app",
  "available": true,
  "metrics": { "fcp": 1200, "lcp": 1800, "cls": 0.03 },
  "scores": { "fcp": 0.79, "lcp": 0.86, "cls": 0.98 },
  "performance": 88
}
```

Partially wired today:

- root `--verbose` exists but does not currently change behavior
- `start --port` is only used to synthesize `app_url` in direct mode when URL cannot be inferred
- auto-measurement requires `app_url`; when direct routing is used without `--port`, auto-measurement is disabled
- load/memory pressure gates currently rely on Linux `/proc` data and degrade gracefully on other platforms

Current startup contract:

- single target without `--primary` is allowed
- multi-target startup requires `--primary`
- startup retry is disabled by design
- startup failure is all-or-nothing
- runtime target failures degrade the session while any target remains alive

Not implemented yet:

- trace-based metrics (`tbt`/`si`) in measure/scoring output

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
go run . start --command "npm run dev" --routing auto --format json
go run . start --target @acme/web --target @acme/api --primary @acme/web --routing auto --format json
go run . start --all --primary @acme/web --routing auto --format json
go run . start --command "npm run dev" --routing direct --startup-timeout 10s
go run . start --command "npm run dev" --routing direct --port 3000 --auto-measure-profile responsive
DEVMON_CHROME_FLAGS="no-sandbox,disable-setuid-sandbox" go run . start --command "npm run dev" --routing portless
DEVMON_CHROME_DISABLE_DEV_SHM=false go run . doctor chromedp --format json
go run . doctor chrome --format json
go run . doctor chromedp --format json
go run . doctor chromedp --include-protocol --format json
go run . attach --cdp ws://127.0.0.1:9222/devtools/browser/...
go run . logs
go run . logs --tail
go run . errors
go run . score --format json
go run . score --url http://127.0.0.1:3000 --format json
go run . score --target @acme/web --format json
go run . logs --format json
```

## Linux And Containers

- `start` and `doctor chromedp` launch with `chromedp.DisableGPU`; do not remove that casually for Linux CI or container environments
- `DEVMON_CHROME_FLAGS="no-sandbox,disable-setuid-sandbox"` is a compatibility fallback for restricted environments and is independent from `/dev/shm` tuning
- `DEVMON_CHROME_DISABLE_DEV_SHM=false` is only for environments where `/dev/shm` is memory-backed and intentionally sized for Chromium
- GPU, sandbox, and `/dev/shm` are separate knobs; evaluate them independently when debugging Linux or container startup issues
- `headless=true` remains the default for CI, servers, and containers
- with `--routing auto`, missing `portless` falls back to direct mode and surfaces a warning

## Quality Gates

- `prek` runs format, lint, commit message validation, and pre-push verification
- `justfile` is the single source of truth for local and CI verification commands
- `nix flake check` validates packaging and Nix-side checks
- flake checks include a CLI contract assertion (`score` top-level, `measure` alias only)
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
