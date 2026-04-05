# TODO

Execution-order queue for portless-first, agent-oriented devmon UX.

Rules:

- Execute `Open Work` from top to bottom.
- Keep `Locked Decisions` unchanged unless a reproduced failure proves they are wrong.
- If a task changes CLI output contract, update `README.md` in the same change.

## Open Work

### 1. Add end-to-end tests for start session contract

- Status: completed
- Priority: highest
- Why: the new start flow now supports multi-target sessions, routing modes, and all-or-nothing startup. This needs regression coverage before adding measure/score.
- Files to change:
  - `cmd/start_test.go` (new)
  - test fixtures under `testdata/` (new)
- Exact test matrix:
  - single-target auto-detect succeeds when exactly one `scripts.dev` exists
  - multi-target without `--primary` fails
  - `--target` + `--primary` succeeds
  - startup all-or-nothing: one target exits before `--startup-timeout` and session fails
  - `--routing=auto` without portless falls back to direct mode with warning
- Acceptance criteria:
  - `go test ./...` passes with deterministic results on Linux/macOS/Windows builds

### 2. Add `/json/version` metadata to doctor outputs

- Status: completed
- Priority: high
- Why: running browser metadata must be visible for cross-browser/CDP drift debugging.
- Files to change:
  - `internal/chrome/doctor.go`
  - `cmd/doctor.go`
  - `README.md`
- Data contract:
  - add `version` object with:
    - `browser`
    - `protocolVersion`
    - `userAgent`
    - `webSocketDebuggerURL`
  - add `versionFetchError` as non-fatal diagnostic field
- Acceptance criteria:
  - `doctor chrome --format json` and `doctor chromedp --format json` include `version.*` when available
  - metadata fetch failure does not fail doctor command

### 3. Add optional `/json/protocol` capture to doctor

- Status: completed
- Priority: high
- Why: protocol drift diagnostics should be on-demand and not inflate default output.
- Files to change:
  - `internal/chrome/doctor.go`
  - `cmd/doctor.go`
  - `README.md`
- CLI contract:
  - add `--include-protocol` (default `false`) to both doctor subcommands
- Data contract:
  - add `protocol` (`json.RawMessage`) and `protocolFetchError`
- Acceptance criteria:
  - protocol is fetched only when `--include-protocol=true`
  - protocol fetch failure is non-fatal

### 4. Implement session-aware `score` output (primary target first)

- Status: completed
- Priority: medium
- Why: `start/logs/errors` are now session-shaped; score must read from the same session model.
- Files to change:
  - `cmd/score.go`
  - logging/session model files as needed
  - `README.md`
- Contract:
  - `score --json` reads the latest entry for the active session
  - in multi-target sessions, primary target is the default score scope

### 5. Implement `logs --tail`

- Status: completed
- Priority: medium
- Why: long-running agent loops need streaming diagnostics.
- Files to change:
  - `cmd/logs.go`
  - `internal/logging/*`
- Contract:
  - current snapshot behavior remains default
  - `--tail` streams appended lines without reprinting historical entries repeatedly

## Locked Decisions

- `start` has no startup retry.
- startup is all-or-nothing.
- runtime observability failures are written to stderr + JSONL and do not immediately exit.
- multi-target startup requires `--primary`.
- auto-detect command source is `scripts.dev` only.
- default routing mode is `auto` (prefer portless, fallback to direct).
- `start` and `doctor chromedp` keep `chromedp.DisableGPU`.
- `DEVMON_CHROME_DISABLE_DEV_SHM=false` is the only supported override for `disable-dev-shm-usage`.
- CDP debug source names are fixed:
  - `chrome`
  - `cdp`
  - `cdp-browser`

## Completed Work

- Added cross-platform shell and signal handling (Linux/macOS/Windows).
- Added browser path resolution with `CHROME_PATH` priority and OS fallback paths.
- Added `start`, `attach`, `doctor chrome`, `doctor chromedp`, `logs`, `errors` usable baseline.
- Added startup race fix so short-lived commands do not cancel monitor attach prematurely.
- Added startup session model in `start` with routing modes (`auto|portless|direct`) and multi-target selection.
- Added startup all-or-nothing behavior and runtime degraded behavior.
- Added auto-measure orchestration in `start` with initial delay, quiet window, cooldown, run cap, failure backoff, and Linux system-pressure skip (`loadavg`/`MemAvailable`).
- Added `start --auto-measure-profile` (`conservative`/`balanced`/`responsive`) for practical auto-measure tuning.
- Added an explicit agent retrieval contract (`start` -> `logs/errors` -> `score` -> optional `score --url`) in docs and plan.
