# TODO

This file is the execution-order work queue for browser/CDP work.

Rules for using this file:

- Work from top to bottom in `Open Work`.
- Do not reopen items in `Locked Decisions` unless a named repro contradicts them.
- When a task changes a CLI contract or JSON output, update `README.md` in the same change.
- When a task completes, move it to `Completed Work` and keep the decision rule if it should remain stable.
- Each task below is intentionally concrete so implementation can proceed without re-deciding scope.

## Open Work

### 1. Add `/json/version` metadata to both doctor commands

- Status: pending
- Priority: highest
- Why: the running browser is the canonical source for `Browser`, `Protocol-Version`, `User-Agent`, and browser target `webSocketDebuggerUrl`. Cross-browser and cross-OS debugging should use browser metadata instead of assumptions.
- Source:
  - `internal/chrome/doctor.go`
  - `cmd/doctor.go`
  - `https://chromedevtools.github.io/devtools-protocol/`
  - `https://learn.microsoft.com/en-us/microsoft-edge/devtools/protocol/`
  - `github.com/chromedp/chromedp/allocate.go`
- Files to change:
  - `internal/chrome/doctor.go`
  - `cmd/doctor.go`
  - `README.md`
- Exact data contract:
  - Add `BrowserVersion` to `internal/chrome/doctor.go` with these JSON fields:
    - `browser`
    - `protocolVersion`
    - `userAgent`
    - `webSocketDebuggerURL`
  - Add a `Version *BrowserVersion` field with JSON tag `json:"version,omitempty"` to both `DoctorResult` and `ChromedpDoctorResult`.
  - Add a `VersionFetchError string` field with JSON tag `json:"versionFetchError,omitempty"` to both result types.
- Exact implementation rule:
  - For `doctor chrome`, use `DoctorResult.WebSocketURL` as the source browser websocket URL.
  - For `doctor chromedp`, capture the first `DevTools listening on ...` line from browser output and use that browser websocket URL. Do not depend on private `chromedp` internals for this.
  - Convert `ws://host:port/...` to `http://host:port/json/version` and `wss://host:port/...` to `https://host:port/json/version`.
  - Fetch `/json/version` only after a browser websocket URL is known.
  - If the HTTP fetch or JSON decode fails, keep the command successful and fill `versionFetchError`.
- Acceptance criteria:
  - WHEN `go run . doctor chrome --format json` succeeds and emits a browser websocket URL THEN the JSON output contains `version.browser` and `version.protocolVersion`.
  - WHEN `go run . doctor chromedp --format json` succeeds THEN the JSON output contains the same `version.*` fields.
  - WHEN `/json/version` cannot be fetched THEN the command still returns the existing doctor result and fills `versionFetchError`.
- Decision rule:
  - `/json/version` fetch failure is diagnostic-only and must not make doctor fail.
  - Use browser target websocket URLs, not page target URLs.

### 2. Add optional `/json/protocol` capture for protocol-drift debugging

- Status: pending
- Priority: high
- Why: CDP `tot` changes over time, while the running browser exposes the exact protocol surface it supports. The tool should be able to capture that on demand without bloating default output.
- Source:
  - `https://chromedevtools.github.io/devtools-protocol/`
  - `https://learn.microsoft.com/en-us/microsoft-edge/devtools/protocol/`
  - `internal/chrome/doctor.go`
  - `cmd/doctor.go`
- Files to change:
  - `internal/chrome/doctor.go`
  - `cmd/doctor.go`
  - `README.md`
- Exact CLI contract:
  - Add `--include-protocol` to both `doctor chrome` and `doctor chromedp`.
  - Default is `false`.
- Exact data contract:
  - Add a `Protocol json.RawMessage` field with JSON tag `json:"protocol,omitempty"` to both doctor result types.
  - Add a `ProtocolFetchError string` field with JSON tag `json:"protocolFetchError,omitempty"` to both doctor result types.
- Exact implementation rule:
  - Fetch `/json/protocol` only when `--include-protocol=true`.
  - Reuse the same browser HTTP base derived for `/json/version`.
  - Store the raw response body in `protocol` without reshaping it.
  - If `/json/protocol` fetch fails, keep the command successful and fill `protocolFetchError`.
  - If `/json/version` could not be derived, skip `/json/protocol` and set `protocolFetchError`.
- Acceptance criteria:
  - WHEN `go run . doctor chrome --include-protocol --format json` succeeds THEN the output contains a `protocol` field with raw JSON.
  - WHEN `go run . doctor chromedp --include-protocol --format json` succeeds THEN the output contains a `protocol` field with raw JSON.
  - WHEN `--include-protocol` is omitted THEN the output must not contain a `protocol` field.
- Decision rule:
  - Do not fetch `/json/protocol` by default.
  - Protocol fetch failure is diagnostic-only and must not make doctor fail.

## Locked Decisions

These are already implemented or intentionally deferred. Do not reopen them by default.

### 1. `WSURLReadTimeout` stays at 60 seconds

- Status: locked
- Source:
  - `internal/chrome/launcher.go`
  - `github.com/chromedp/chromedp/allocate.go`
  - PR `chromedp/chromedp#1036`
- Decision rule:
  - Keep `chromedp.WSURLReadTimeout(60 * time.Second)`.
  - Only reduce it after a reproduced run proves a smaller timeout is reliable.

### 2. `disable-dev-shm-usage` override contract is fixed

- Status: locked
- Source:
  - `internal/chrome/launcher.go`
  - issue `chromedp/chromedp#1627`
- Decision rule:
  - Unset `DEVMON_CHROME_DISABLE_DEV_SHM` means keep `chromedp` default behavior.
  - `DEVMON_CHROME_DISABLE_DEV_SHM=true` also means keep default behavior.
  - `DEVMON_CHROME_DISABLE_DEV_SHM=false` means append `chromedp.Flag("disable-dev-shm-usage", false)`.

### 3. CDP logging source names are fixed

- Status: locked
- Source:
  - `cmd/start.go`
  - `internal/chrome/doctor.go`
- Decision rule:
  - `source=chrome` for raw browser stdout/stderr
  - `source=cdp` for protocol/client debug lines
  - `source=cdp-browser` for browser-side debug lines

### 4. Chrome monitoring failure must be visible but must not abort server log capture

- Status: locked
- Source:
  - `cmd/start.go`
- Decision rule:
  - Keep server logging alive when Chrome monitoring fails.
  - Surface the failure in both stderr and JSONL.

### 5. Short-lived command race fix stays in place

- Status: locked
- Source:
  - `cmd/start.go`
  - `internal/monitor/session.go`
  - `cmd/doctor.go`
- Decision rule:
  - Do not cancel browser startup immediately when the monitored command exits.
  - Use `startup-timeout` as the grace-period upper bound.

### 6. Browser ownership model is fixed

- Status: locked
- Source:
  - `internal/chrome/launcher.go`
  - `internal/chrome/remote.go`
  - `https://raw.githubusercontent.com/chromedp/chromedp/master/README.md`
- Decision rule:
  - `start` owns the browser process.
  - `attach` connects to an existing browser session.
  - Long-lived shared browsers must use `attach` and `RemoteAllocator`, not `start`.

### 7. Browser path resolution contract is fixed

- Status: locked
- Source:
  - `internal/chrome/path.go`
  - `github.com/chromedp/chromedp/allocate.go`
- Decision rule:
  - `CHROME_PATH` is the primary contract.
  - PATH lookup and OS-specific absolute-path fallback are convenience only.

### 8. Headless stays the default

- Status: locked
- Source:
  - `https://developer.chrome.com/docs/chromium/headless`
  - issue `chromedp/chromedp#845`
- Decision rule:
  - Default remains `headless=true`.
  - Headful mode is only for targeted local debugging or a named repro.

### 9. Fetch domain guardrail is fixed

- Status: locked
- Source:
  - issue `chromedp/chromedp#904`
- Decision rule:
  - Do not merge `fetch.Enable()` without a complete `requestPaused` handling path in the same change.

## Deferred Experiments

### 1. Re-test `headless=false` only for a named repro

- Status: intentionally deferred
- Source:
  - issue `chromedp/chromedp#845`
- Decision rule:
  - Do not switch the default away from `headless=true`.
  - Only test `headless=false` for a named repro and record the result in knowledge.

## Completed Work

Completed items are kept here only as stable implementation history.

- Added `chromedp.WSURLReadTimeout(60 * time.Second)` in `internal/chrome/launcher.go`.
- Added `DEVMON_CHROME_DISABLE_DEV_SHM` override in `internal/chrome/launcher.go`.
- Added JSONL logging for `chrome`, `cdp`, and `cdp-browser` channels.
- Made Chrome monitoring failure visible without aborting server log capture.
- Fixed the short-lived command race that could cancel browser startup before CDP attach completed.
- Added explicit Linux/container runtime guidance to `README.md` for GPU, sandbox, `/dev/shm`, and headless defaults.
