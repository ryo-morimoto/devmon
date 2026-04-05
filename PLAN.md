---
title: "feat: devmon — Dev Server Monitor with Web Vitals Scoring"
type: feat
status: active
date: 2026-04-03
deepened: 2026-04-03
---

# feat: devmon — Dev Server Monitor with Web Vitals Scoring

## Overview

dev3000 (Vercel Labs) の「devサーバー起動→自動監視→構造化ログ→エージェントが読める」という中核価値を、不要機能を削ぎ落として Go で再構成する。`devmon` は agent 向けの server observability / debugging を最優先にし、`--json` でセッション状態を読める CLI を提供する。

ブラウザ操作・監視UIは agent-browser に委譲し、devmon はサーバーログ統合 + CDP Tracing による性能計測に集中する。

## Problem Frame

dev3000 は優れたコンセプトを持つが、バイナリサイズと機能過剰、NixOS パッケージング負荷、agent-browser との責務重複が課題だった。`devmon` では「サーバー起動/監視/診断」に絞り、browser 操作は agent-browser に任せる。port 競合は `portless` を主経路として解消する。

## Requirements Trace

- R1. `devmon start` で 1 つ以上の dev ターゲットを起動し、stdout/stderr を構造化ログとしてキャプチャする
- R2. Chrome に CDP 接続し、コンソール・ネットワーク・エラーを自動監視する
- R3. CDP Tracing で Web Vitals (FCP, LCP, CLS, TBT, Speed Index) を自動計測する
- R4. Lighthouse の log-normal CDF アルゴリズムで Performance Score (0-100) を算出する
- R5. `devmon start/logs/errors/score --json` でエージェントがセッション情報を読める
- R6. `devmon attach --cdp <url>` で agent-browser の既存セッションに接続して監視できる
- R7. `portless` を優先利用し、未導入環境では direct fallback できる
- R8. Nix `buildGoModule` でビルドし、dotfiles flake から消費できる

## Scope Boundaries

- TUI 不要 — エージェント向け CLI のみ
- MCP server 不要 — CLI のみ
- ブラウザ操作不要 — agent-browser に委譲
- 人間向け監視 UI 不要 — agent-browser dashboard に委譲
- portless は起動経路の主経路として統合する。ただし未導入時は direct fallback を許可
- exec で外部ツールを乱用しない。例外は `portless` の起動/URL解決のみ

## Context & Research

### Relevant Code and Patterns

- `packages/beacon.nix` — `buildGoModule` のカノニカルテンプレート
- `packages/claude-squad.nix` — `buildGoModule` + `doCheck = false` + binary rename
- flake.nix `seiren`/`banto` パターン — 自リポジトリ flake を dotfiles から消費
- `home/default.nix` line 34 — `CHROME_PATH = lib.getExe pkgs.chromium` (session variable)
- `AGENTS.md` Grepika セクション — エージェント向けツールドキュメントの構造

### External References

- chromedp: `ListenBrowser` で Tracing events 受信、`page.AddScriptToEvaluateOnNewDocument` で Observer injection
- cdproto/tracing: `Start().WithTraceConfig()`, `EventDataCollected`, `EventTracingComplete`
- Lighthouse scoring: log-normal CDF、`math.Erfc` で直接計算可能
- Lighthouse weights (desktop): TBT 30%, LCP 25%, CLS 25%, FCP 10%, Speed Index 10%
- Lighthouse scoring parameters (desktop): FCP p10=934/med=1600, LCP p10=1200/med=2400, TBT p10=150/med=350, SI p10=1311/med=2300, CLS p10=0.1/med=0.25

## Key Technical Decisions

- **Go + chromedp (CDP 直接接続)**: browser 監視と計測は chromedp で完結させる。browser 操作は agent-browser に委譲する。理由: 責務分離と実装の単純化
- **CDP Tracing ベースの TBT/Speed Index**: PerformanceObserver (Long Task API) は 1ms 精度・TTI 不在・バッファ 200 件制限で不正確。Tracing の RunTask イベントなら Lighthouse 同等精度を実現
- **Lighthouse スコアリングの自前実装**: `math.Erfc` + 定数テーブル (~30行)。外部依存不要
- **Speed Index は Phase 2 で検討**: 重み 10% に対してヒストグラム移植 (~200行) + JPEG デコード性能リスクが見合わない。Phase 1 では 4 メトリクス (FCP/LCP/CLS/TBT) で重みを再正規化してスコアリングする
- **リポジトリ構成**: `github.com/ryo-morimoto/devmon` に flake.nix を持たせ、dotfiles から flake input として消費。banto/seiren パターン
- **Cobra CLI**: subcommand パターン (`start`, `attach`, `logs`, `errors`, `score`)
- **`CHROME_PATH` 環境変数**: NixOS の Home Manager session variables に既に設定済み。chromedp の ExecAllocator に渡す。wrapper不要
- **portless-first routing**: `start` は `routing=auto` を既定とし、portless があれば優先利用する。見つからない場合は direct fallback して警告を出す
- **IPC はファイルベース**: `devmon start` が JSONL を書き出し、`devmon logs/errors/score` が読む。別プロセス間でメモリ共有しない。`--tail` は `fsnotify` で実装
- **起動失敗ポリシー**: startup retry はしない。startup window 内に任意ターゲットが落ちたら all-or-nothing でセッション失敗にする
- **監視階層の分離**: devサーバー (critical) と observability パイプライン (non-critical) を分離。runtime の監視失敗は stderr+JSONL に記録するが即終了しない
- **トレースのストリーミング処理**: `EventDataCollected` チャンクを逐次パースし、RunTask 構造体とヒストグラムのみ保持。生の trace JSON は即座に破棄。メモリ上限 256MB + タイムアウト 30秒
- **CLS は windowed 方式**: Lighthouse v8+ の "maximum session window with 1s gap, 5s cap" を採用。raw sum ではなく windowed CLS でスコアリングパラメータ (p10=0.1, med=0.25) と整合させる

## Agent Retrieval Contract (v0)

`devmon` の重要インターフェースは「agent がいつ、何を、どの順番で読むか」を固定すること。

- Session bootstrap: `devmon start --format json` の結果から `sessionId`, `logDir`, `primaryTarget`, `appURL` を取得して保持
- Runtime stream: `devmon logs --tail --format json --log-dir <logDir>` を長寿命購読し、`source`+`level` でイベントを分類
- Error snapshot: `devmon errors --format json --log-dir <logDir>` を編集前後で比較し、回帰判定に使う
- Score read: `devmon score --format json --log-dir <logDir>` で最新スコアを読む
- Ad hoc score trigger: `available=false` かつ `appURL` が既知なら `devmon score --url <appURL> --format json --log-dir <logDir>` を実行して追記

設計意図:

- stdout を直接パースせず、`session.json` と `events.jsonl` の JSON 契約を一次データにする
- score 未計測をエラーではなく状態 (`available=false`) として扱い、agent loop を止めない
- 自動測定は補助、確定取得は `score --url` で能動トリガーできるようにする

## Open Questions

### Resolved During Planning

- **TBT の TTI 計算**: quiet window algorithm (5秒間のネットワーク/CPU静穏検出) が必要。CDP Tracing の RunTask + Network events から実装する (~100行)
- **Speed Index の Fast Mode**: speedline-core の binary search 最適化。初期実装ではスキップし、全フレーム比較で正確性を優先。パフォーマンス問題が出たら追加

### Deferred to Implementation

- **chromedp の Tracing.dataCollected の Value 型**: cdproto の型が `[]jsontext.Value` か `[]string` か — 実際にビルドして確認
- **multi-target の default 選択**: 自動検出で複数候補がある場合、`--target`/`--all` と `--primary` を必須化する
- **ページ読み込み完了の判定**: adaptive settling — `Page.loadEventFired` 後に 500ms 間隔で PerformanceObserver メトリクスをポーリングし、LCP/CLS が2連続で安定したら完了。最大 10秒キャップ
- **runtime のターゲット停止ポリシー**: 一部ターゲット停止時は degraded 継続、全ターゲット停止時のみ最終失敗扱いにする

## High-Level Technical Design

> *This illustrates the intended approach and is directional guidance for review, not implementation specification. The implementing agent should treat it as context, not code to reproduce.*

```mermaid
sequenceDiagram
    participant User as User/Agent
    participant CLI as devmon CLI
    participant PM as Process Manager
    participant CDP as CDP Monitor
    participant Trace as Trace Collector
    participant Score as Scorer
    participant Log as Log Store

    User->>CLI: devmon start "npm run dev"
    CLI->>PM: spawn dev server
    PM-->>Log: server stdout/stderr → structured log
    CLI->>CDP: launch Chrome + connect CDP
    CDP->>CDP: enable Network, Runtime, Page, Log domains
    CDP-->>Log: console/network/errors → structured log
    CLI->>Trace: start CDP Tracing
    CDP->>CDP: navigate to localhost:PORT
    Note over Trace: collect RunTask + Screenshot events
    Trace->>Trace: stop tracing on load complete
    Trace->>Score: raw metrics (FCP/LCP/CLS/TBT/SI)
    Score->>Score: log-normal CDF scoring
    Score-->>Log: metrics + score → structured log

    User->>CLI: devmon logs --json
    CLI->>Log: read unified log
    Log-->>User: JSON stream

    User->>CLI: devmon score --json
    CLI->>Log: read latest score
    Log-->>User: { metrics, score }
```

```mermaid
sequenceDiagram
    participant User as User/Agent
    participant CLI as devmon CLI
    participant CDP as CDP Monitor
    participant AB as agent-browser (external)

    AB->>AB: agent-browser open http://localhost:3000
    Note over AB: Chrome running with CDP port
    User->>CLI: devmon attach --cdp ws://127.0.0.1:XXXX
    CLI->>CDP: NewRemoteAllocator(cdpURL)
    CDP->>CDP: enable domains + start tracing
    CDP-->>CLI: monitoring active
    Note over AB,CDP: agent-browser operates, devmon monitors
```

## Phased Delivery

### Phase 1: Core Monitoring (Units 1-4, 9, 10, 11)
Dev server lifecycle + CDP 監視 + 構造化ログ + エージェント向け CLI。これだけで R1, R2, R5, R6, R7 を達成し、エージェントがdevサーバーの状態を読めるようになる。

### Phase 2: Web Vitals Scoring (Units 5, 6, 8)
PerformanceObserver + CDP Tracing で FCP/LCP/CLS/TBT を計測し、Lighthouse 互換スコアを算出。R3, R4 を達成。

### Future: Speed Index
重み 10% に対してヒストグラム移植コストが見合わない。Phase 2 の 4 メトリクスで十分な精度が確認できた後に検討。

## Implementation Units

### Phase 1: Core Monitoring

- [ ] **Unit 1: Project Scaffold + CLI Structure**

**Goal:** Go module初期化、Cobra CLI骨格、flake.nix

**Requirements:** R7

**Dependencies:** None

**Files:**
- Create: `main.go`, `cmd/root.go`, `cmd/start.go`, `cmd/attach.go`, `cmd/logs.go`, `cmd/errors.go`, `cmd/score.go`
- Create: `go.mod`, `go.sum`
- Create: `flake.nix` (buildGoModule, wrapper不要 — CHROME_PATH はセッション変数で設定済み)
- Test: N/A (scaffold)

**Approach:**
- `main.go` は `cmd.Execute()` を呼ぶだけ
- `cmd/root.go` に PersistentFlags: `--format` (json/text), `--verbose`, `--log-dir`
- `cmd/start.go` に Flags: `--port`, `--command`, `--headless` (default true), `--cdp-port`, `--startup-timeout`
- `cmd/attach.go` に Flags: `--cdp` (WebSocket URL)
- flake.nix: `buildGoModule` + `doCheck = false` + `ldflags = ["-s" "-w"]`。Home Manager の `CHROME_PATH` をランタイムで読むため wrapper 不要

**Patterns to follow:**
- beacon.nix の `buildGoModule` 構造
- seiren/banto の flake input パターン (dotfiles連携用)
- Cobra subcommand パターン (RunE, Args validator)

**Test expectation:** none — scaffold

**Verification:**
- `go build` が成功する
- `devmon --help` が全サブコマンドを表示する
- `nix build` が成功する

---

- [ ] **Unit 2: Process Manager — Dev Server Lifecycle**

**Goal:** devサーバーをchild processとして起動・監視・シャットダウンし、stdout/stderrを構造化ログに変換する

**Requirements:** R1

**Dependencies:** Unit 1

**Files:**
- Create: `internal/process/manager.go`
- Create: `internal/log/store.go`, `internal/log/entry.go`
- Test: `internal/process/manager_test.go`, `internal/log/store_test.go`

**Approach:**
- `exec.CommandContext` でdevサーバーを起動。stdout/stderr を pipe で取得
- `signal.NotifyContext` で SIGINT/SIGTERM をハンドル
- `cmd.Cancel` を override して SIGTERM → Wait → SIGKILL のグレースフルシャットダウン
- stdout/stderr の各行を `LogEntry{Timestamp, Source:"server", Level, Message}` に変換
- ログは `~/.devmon/<project>/logs/` に JSONL で永続化 + メモリバッファで最新N件保持
- project名はCWDのディレクトリ名をデフォルトに
- JSONL ファイルへの書き込みは `sync.Mutex` + バッファ付き `bufio.Writer` で排他制御
- `devmon logs` 等の読み取りプロセスはファイルロックなしで JSONL を読む (append-only なので安全)
- `--tail` モードは `fsnotify` でファイル変更を監視し、新規行をストリーミング出力
- ログローテーション: 50MB 超過で `.1`, `.2` にローテート、最大3ファイル保持 (150MB/project)
- 孤児プロセス防止: Linux で `prctl(PR_SET_PDEATHSIG, SIGTERM)` を設定し、devmon が異常終了してもdevサーバーに SIGTERM が送られる

**Patterns to follow:**
- `signal.NotifyContext` + `errgroup.WithContext` パターン
- Go 1.20+ の `cmd.Cancel` override

**Test scenarios:**
- Happy path: devサーバー起動 → stdout が LogEntry に変換される → SIGINT でグレースフルシャットダウン
- Happy path: stderr 出力がLevel:error のLogEntryになる
- Edge case: devサーバーが即座にexit code 1で終了 → エラーがログに記録される
- Edge case: devサーバーが起動しない（コマンド不在）→ 適切なエラーメッセージ
- Error path: SIGTERM後にプロセスが応答しない → タイムアウト後にSIGKILL

**Verification:**
- `devmon start "echo hello"` がログを記録して正常終了する
- Ctrl+C でクリーンにシャットダウンする

---

- [ ] **Unit 3: Chrome Launcher + CDP Connection**

**Goal:** Chrome を起動して CDP 接続を確立する。既存 Chrome への attach もサポート

**Requirements:** R2, R6

**Dependencies:** Unit 1

**Files:**
- Create: `internal/chrome/launcher.go`, `internal/chrome/remote.go`
- Test: `internal/chrome/launcher_test.go`

**Approach:**
- `start` コマンド: `chromedp.NewExecAllocator` で Chrome 起動。`CHROME_PATH` から実行パスを取得
- `attach` コマンド: `chromedp.NewRemoteAllocator(ctx, cdpURL)` で既存 Chrome に接続
- Chrome 起動オプション: `--remote-debugging-port=0` (OS が空きポートを選択), `--headless=new`, `--disable-gpu`, `--no-first-run`
- 起動後に `/json/version` から WebSocket URL を取得して接続

**Patterns to follow:**
- chromedp `NewExecAllocator` / `NewRemoteAllocator`
- `CHROME_PATH` 環境変数参照 (home/default.nix で設定済み)

**Test scenarios:**
- Happy path: Chrome 起動 → CDP 接続確立 → `chromedp.Run` が成功する
- Happy path: `--cdp ws://...` で既存 Chrome に接続 → domains enable が成功する
- Error path: `CHROME_PATH` が無効 → 適切なエラーメッセージ
- Error path: CDP URL が接続不可 → タイムアウトとエラーメッセージ

**Verification:**
- `devmon start` でChromeが起動し、CDP接続が確立する
- `devmon attach --cdp <url>` でagent-browserのセッションに接続できる

---

- [ ] **Unit 4: CDP Domain Monitor — Console, Network, Errors**

**Goal:** CDP domains を有効化し、コンソール・ネットワーク・エラーを構造化ログに記録する

**Requirements:** R2

**Dependencies:** Unit 2, Unit 3

**Files:**
- Create: `internal/monitor/console.go`, `internal/monitor/network.go`, `internal/monitor/errors.go`
- Modify: `internal/log/entry.go` (Source types 追加)
- Test: `internal/monitor/console_test.go`, `internal/monitor/network_test.go`

**Approach:**
- Navigate 前に `network.Enable()`, `runtime.Enable()`, `page.Enable()`, `log.Enable()` を呼ぶ
- `chromedp.ListenTarget` でイベントハンドラを登録 (callback 内ブロック禁止)
- `runtime.EventConsoleAPICalled` → `LogEntry{Source:"browser", Level:type, Message:args}`
- `network.EventRequestWillBeSent` / `EventResponseReceived` → `LogEntry{Source:"network", ...}`
- `log.EventEntryAdded` → `LogEntry{Source:"browser", Level:entry.Level, ...}`
- エラー系イベント (console.error, network failure, JS exception) は別途 errors リストにも蓄積

**Patterns to follow:**
- `chromedp.ListenTarget` の同期コールバックパターン
- `cdproto/log` の import alias (`clog`) で標準 log パッケージとの衝突回避

**Test scenarios:**
- Happy path: `console.log("hello")` → Source:browser, Level:log の LogEntry
- Happy path: fetch リクエスト → Source:network の request/response LogEntry ペア
- Happy path: `console.error("fail")` → errors リストに蓄積される
- Edge case: ネットワークリクエスト失敗 (net::ERR_CONNECTION_REFUSED) → Source:network, Level:error
- Integration: Navigate → JS実行 → console/network イベントがログに統合される

**Verification:**
- `devmon logs --json` でサーバーログ + ブラウザログ + ネットワークログが統合されて出力される
- `devmon errors` でエラーのみ抽出される

---

### Phase 2: Web Vitals Scoring

- [ ] **Unit 5: PerformanceObserver Injection — FCP, LCP, CLS**

**Goal:** ページに PerformanceObserver を injection し、FCP/LCP/CLS をリアルタイムに取得する

**Requirements:** R3

**Dependencies:** Unit 3

**Files:**
- Create: `internal/metrics/observer.go`
- Test: `internal/metrics/observer_test.go`

**Approach:**
- `page.AddScriptToEvaluateOnNewDocument` で Navigate 前に Observer を injection
- 3つの PerformanceObserver: `paint` (FCP), `largest-contentful-paint` (LCP), `layout-shift` (CLS)
- CLS: `!entry.hadRecentInput` でフィルタし、累積スコアを計算
- 結果は `window.__devmon_metrics__` に格納し、`runtime.Evaluate` で後から取得
- load イベント + settling time (3秒) 後にメトリクスを収集

**Patterns to follow:**
- `page.AddScriptToEvaluateOnNewDocument` — ナビゲーション前injection
- Lighthouse v8+ の windowed CLS: maximum session window with 1s gap, 5s cap (Key Technical Decisions と整合)

**Test scenarios:**
- Happy path: 通常ページ → FCP/LCP が正の値で取得される
- Happy path: レイアウトシフトが発生するページ → CLS > 0 で取得される
- Happy path: シフトなしのページ → CLS = 0
- Edge case: FCP 前の layout-shift → CLS に含まれるが FCP のタイミングには影響しない
- Edge case: ユーザー入力によるシフト → hadRecentInput=true でフィルタされ CLS に含まれない

**Verification:**
- 実際のWebページで FCP, LCP, CLS の値が取得できる
- 値が妥当な範囲内にある (FCP < LCP, CLS >= 0)

---

- [ ] **Unit 6: CDP Tracing — TBT Calculation**

**Goal:** CDP Tracing から RunTask イベントを抽出し、TBT を Lighthouse 同等精度で計算する

**Requirements:** R3

**Dependencies:** Unit 3, Unit 4 (TTI の quiet window algorithm が Network events を参照するため)

**Files:**
- Create: `internal/tracing/collector.go`, `internal/tracing/parser.go`
- Create: `internal/metrics/tbt.go`, `internal/metrics/tti.go`
- Test: `internal/metrics/tbt_test.go`, `internal/metrics/tti_test.go`

**Approach:**
- `tracing.Start` with categories: `devtools.timeline`, `disabled-by-default-lighthouse` (screenshot カテゴリは Speed Index 省略のため不要)
- `ListenBrowser` (not ListenTarget) で `EventDataCollected` を蓄積、`EventTracingComplete` で完了
- RunTask イベントを抽出: name が `RunTask`, `ThreadControllerImpl::RunTask`, `ThreadControllerImpl::DoWork`, `TaskQueueManager::ProcessTaskFromWorkQueue` のいずれか
- TTI 計算: quiet window algorithm — FCP 後に 5 秒間のネットワーク静穏 (≤2 in-flight) + CPU 静穏 (no long tasks) を検出
- TBT 計算: [FCP, TTI] 区間の各 RunTask をクリップし、`max(0, clipped_duration - 50ms)` を合算
- データ単位: trace event の `ts` / `dur` はマイクロ秒、最終結果はミリ秒に変換

**Patterns to follow:**
- Lighthouse `TBTUtils.js` のクリッピングロジック (task を [FCP, TTI] 区間にクリップ)
- `sync.Mutex` で `EventDataCollected` チャンク蓄積の排他制御
- `ListenBrowser` + channel で `EventTracingComplete` 完了待ち

**Test scenarios:**
- Happy path: 100ms の RunTask が1つ → blocking_time = 50ms, TBT = 50ms
- Happy path: 30ms の RunTask が1つ → blocking_time = 0, TBT = 0
- Edge case: FCP 前の RunTask → TBT に含まれない
- Edge case: TTI 後の RunTask → TBT に含まれない
- Edge case: [FCP, TTI] 区間にまたがる RunTask → クリップ後の duration で blocking time 計算
- Happy path: 複数の RunTask → 各 blocking time の合算が TBT

**Verification:**
- テストデータ (既知の RunTask 列) から期待通りの TBT が算出される
- Lighthouse CLI の TBT 値と比較して妥当な範囲 (±20ms) に収まる

---

- [ ] **Unit 8: Lighthouse Performance Scoring**

**Goal:** 4メトリクス (FCP/LCP/CLS/TBT) から Lighthouse 互換の Performance Score (0-100) を算出する（Speed Index は Future scope）

**Requirements:** R4

**Dependencies:** Unit 5, Unit 6

**Files:**
- Create: `internal/scoring/lighthouse.go`, `internal/scoring/params.go`
- Test: `internal/scoring/lighthouse_test.go`

**Approach:**
- log-normal CDF: `score = erfc(ln(value/median) * INVERSE_ERFC / (-ln(p10/median))) / 2`
- `INVERSE_ERFC_ONE_FIFTH = 0.9061938024368232`
- Go の `math.Erfc` を直接使用 (Abramowitz & Stegun 近似は不要)
- Desktop scoring parameters を使用（dev server monitoring はローカルデスクトップブラウザが対象）
- 4メトリクス重み再正規化: TBT:33, LCP:28, CLS:28, FCP:11 (Speed Index 10% を除外して比例配分)
- Score > 0.9 のブースト: per-metric に適用 (`percentile += 0.05 * (percentile - 0.9)`)、最終加重平均の前に各メトリクスのスコアをブーストする（Lighthouse の実装と一致）
- 結果を 0-100 整数にフロア丸め

**Patterns to follow:**
- Lighthouse `shared/statistics.js` の scoring 関数
- パラメータテーブルは `params.go` に定数として定義

**Test scenarios:**
- Happy path: 全メトリクスが p10 以下 → score >= 90
- Happy path: 全メトリクスが median → score ≈ 50
- Happy path: 全メトリクスが median の2倍 → score < 50
- Edge case: FCP = 0 → score = 100 (完璧なスコア)
- Edge case: CLS = 0 → CLS score = 100
- Happy path: 既知のメトリクス値セットから Lighthouse Web UI と同一のスコアが算出される
- Happy path: 4メトリクス再正規化重み (33+28+28+11=100) で正しく加重平均される

**Verification:**
- Lighthouse CLI で計測した同一ページのスコアと ±5 ポイント以内で一致する（Speed Index 省略分の誤差を許容）
- 全メトリクス完璧 → 100, 全メトリクス最悪 → ≈0

---

- [ ] **Unit 9: CLI Output — logs, errors, score**

**Goal:** エージェントが読める構造化 JSON 出力を提供する

**Requirements:** R5

**Dependencies:** Unit 2, Unit 4, Unit 8

**Files:**
- Modify: `cmd/logs.go`, `cmd/errors.go`, `cmd/score.go`
- Create: `internal/output/formatter.go`
- Test: `internal/output/formatter_test.go`

**Approach:**
- `devmon logs --json`: ログストアから全エントリを JSON 配列で出力。`--tail` でストリーミング、`--limit N` で件数制限、`--source server|browser|network` でフィルタ
- `devmon errors`: エラーレベルのログのみ抽出。`--json` でJSON、デフォルトはtext
- `devmon score --json`: 最新の計測結果を出力:
  ```json
  {
    "url": "http://localhost:3000",
    "timestamp": "2026-04-03T10:00:00Z",
    "metrics": { "fcp": 934, "lcp": 1200, "cls": 0.05, "tbt": 150, "si": 1311 },
    "scores": { "fcp": 0.9, "lcp": 0.9, "cls": 0.96, "tbt": 0.9, "si": 0.9 },
    "performance": 91
  }
  ```
- text 出力時はカラー付きスコア表示 (green >= 90, orange >= 50, red < 50)

**Patterns to follow:**
- Grepika CLI の `--json` / `--pretty` パターン
- `encoding/json.Encoder` with `SetIndent` for pretty output

**Test scenarios:**
- Happy path: ログ3件 → `logs --json` が3要素の配列を出力
- Happy path: エラー1件 + info2件 → `errors` がエラー1件のみ出力
- Happy path: `score --json` が全フィールドを含む valid JSON を出力
- Edge case: ログ0件 → 空配列 `[]` を出力
- Edge case: スコア未計測 → 適切なエラーメッセージ
- Happy path: `--source server` フィルタ → server ログのみ

**Verification:**
- 出力が `jq` でパース可能
- エージェントが `devmon score --json | jq '.performance'` でスコアを取得できる

---

- [ ] **Unit 10: Integration — Orchestration Loop**

**Goal:** `devmon start` で全コンポーネントを統合し、サーバー起動→Chrome接続→計測→ログ記録を自動実行する

**Requirements:** R1, R2, R3, R4, R5

**Dependencies:** Phase 1: Unit 2, 3, 4, 9 / Phase 2: + Unit 5, 6, 8

**Files:**
- Create: `internal/orchestrator/orchestrator.go`
- Modify: `cmd/start.go` (orchestrator呼び出し)
- Test: `internal/orchestrator/orchestrator_test.go`

**Approach:**
- **2階層の監視構造:**
  - Tier 1 (critical): devサーバープロセス管理。失敗 → 全体シャットダウン
  - Tier 2 (non-critical): Chrome + CDP 計測パイプライン。失敗 → エラーログに記録、devサーバーは継続
- Tier 1 は独立 goroutine、Tier 2 は `errgroup.WithContext` で Chrome/Tracing/Monitor を束ねる
- 起動シーケンス:
  1. devサーバー起動 → TCP polling (exponential backoff 50ms→500ms) + HTTP GET で readiness 検出
  2. Chrome 起動 → CDP 接続
  3. CDP domains enable
  4. PerformanceObserver injection (`AddScriptToEvaluateOnNewDocument`)
  5. Tracing 開始
  6. Navigate to `http://localhost:{port}`
  7. Adaptive settling: 500ms 間隔で LCP/CLS ポーリング、2連続安定で完了 (最大 10秒)
  8. Tracing 停止 (30秒タイムアウト) → メトリクス収集 → スコアリング
  9. 結果をログに記録
- CDP コールバックパターン: `ListenBrowser`/`ListenTarget` 内でブロック禁止。buffered channel (cap 100+) にイベントを送り、consumer goroutine で処理
- Tracing 失敗時のフォールバック: `tracing.Start` が CDP エラー (排他セッション競合等) を返した場合、PerformanceObserver のみのメトリクス (FCP/LCP/CLS) でスコア算出。TBT は N/A、スコアは 3 メトリクスで再正規化 (LCP:38, CLS:38, FCP:24)。JSON 出力に `"metrics_available": ["fcp","lcp","cls"]` フィールドを含め partial score を明示
- **再計測メカニズム**: `devmon score --url` で ad hoc 計測を実行し、実行中の devmon セッションに対して Tracing + スコアリング結果を再追記する。エージェントのコード変更→HMR→再計測ワークフローに対応
- `devmon score --wait` フラグ: スコアエントリが JSONL に書き込まれるまで fsnotify で待機 (タイムアウト付き)。計測中に `devmon score` を呼んだときに "not yet measured" ではなくブロッキング待機できる
- SIGINT/SIGTERM → Chrome SIGTERM → devサーバー SIGTERM → Wait → SIGKILL → クリーンアップ

**Patterns to follow:**
- `errgroup.WithContext` + `signal.NotifyContext`
- Go 1.20+ `cmd.Cancel` override for graceful child process shutdown
- `prctl(PR_SET_PDEATHSIG)` for orphan process prevention on Linux

**Test scenarios:**
- Integration: `devmon start "python -m http.server 8080"` → サーバー起動 → Chrome 接続 → 計測 → score 取得可能
- Integration: 計測完了後 `devmon score --json` が valid な結果を返す
- Error path: devサーバーがポートを開かない → タイムアウトエラー
- Error path: Chrome 起動失敗 → エラーメッセージとクリーンアップ
- Happy path: Ctrl+C → devサーバーとChromeが両方クリーンに終了

**Verification:**
- end-to-end: 実際のdevサーバーで `devmon start` → `devmon score --json` が完全に動作する

---

- [ ] **Unit 11: Nix Packaging + Dotfiles Integration**

**Goal:** devmon リポジトリの flake.nix と dotfiles の flake input 登録

**Requirements:** R7

**Dependencies:** Unit 10

**Files:**
- Create: `flake.nix` (in devmon repo)
- Modify: `flake.nix` (in dotfiles — input + overlay)
- Modify: `home/default.nix` (add devmon to packages)
- Modify: `AGENTS.md` (devmon CLI documentation)

**Approach:**
- devmon repo の `flake.nix`: `buildGoModule` + `doCheck = false` + `ldflags = ["-s" "-w"]`
- dotfiles `flake.nix`: `devmon = { url = "github:ryo-morimoto/devmon"; inputs.nixpkgs.follows = "nixpkgs"; };`
- overlay: `devmon = devmon.packages.${final.stdenv.hostPlatform.system}.default;`
- `home/default.nix`: AI tools セクションに `devmon` 追加
- `AGENTS.md`: CLI リファレンス、agent-browser 連携、出力フォーマット

**Patterns to follow:**
- seiren/banto の flake input パターン
- Grepika の AGENTS.md セクション構造

**Test expectation:** none — packaging/documentation

**Verification:**
- `nix build github:ryo-morimoto/devmon` が成功する
- dotfiles の `nix flake check` が成功する
- `devmon --help` がインストール後に動作する

## System-Wide Impact

- **Interaction graph:** devmon は agent-browser と同じ Chrome インスタンスに CDP で同時接続する。agent-browser が操作、devmon が監視という分業。互いに影響しないが、Tracing の開始/停止は排他的（同時に1つのTracingセッションのみ）
- **Error propagation:** devサーバー crash → devmon のログに記録 → Chrome は開いたまま → ユーザー/エージェントに通知
- **State lifecycle risks:** `~/.devmon/<project>/logs/` にJSONLが蓄積する。ログローテーション or 自動クリーンアップが将来的に必要
- **Unchanged invariants:** agent-browser の動作に一切影響しない。既存の `CHROME_PATH`, `PLAYWRIGHT_BROWSERS_PATH` も変更しない

## Risks & Dependencies

| Risk | Mitigation |
|------|------------|
| CDP Tracing と agent-browser の競合 (同時に1 Tracing セッションのみ) | devmon の Tracing は計測時のみ短時間 (数秒) で開始/停止。agent-browser は通常 Tracing を使わない |
| Speed Index 省略により Lighthouse スコアと ±5pt の乖離 | 4メトリクス再正規化で対応。Phase 2 で Speed Index 追加を検討 |
| chromedp の Tracing API が不安定 | `ListenBrowser` + `EventTracingComplete` の channel パターンでタイムアウト付き待機 |
| NixOS の Chromium wrapper とCDPの相性 | `CHROME_PATH` 経由で直接実行パスを取得。dev3000と同じ問題が発生したら `--headless=new` + `--no-sandbox` で回避 |
| トレースイベントのメモリ爆発 (重い SPA で 500MB+) | ストリーミング処理で生 JSON を即破棄。メモリ上限 256MB + タイムアウト 30秒。超過時は partial data で計測 |
| Tracing.start が排他セッション競合で失敗 (attach モード) | CDP エラーを検知 → PerformanceObserver のみに fallback + partial score 明示 |
| devmon クラッシュ時に Chrome/devサーバーが孤児化 | Linux `prctl(PR_SET_PDEATHSIG, SIGTERM)` で親プロセス死亡時に子に SIGTERM 送信 |
| attach モードで Chrome がクラッシュ → CDP 切断 | CDP 接続ヘルスチェック。切断検知で cleanly exit |
| JSONL ログが無制限に膨張 (1GB+/週) | 50MB ローテーション + 3ファイル保持 (150MB/project) を初期から実装 |

## Sources & References

- dev3000 source: github.com/vercel-labs/dev3000 (architecture analysis)
- Lighthouse scoring: `lighthouse/shared/statistics.js` (log-normal CDF)
- Lighthouse weights: `lighthouse/core/config/default-config.js` (TBT:30, LCP:25, CLS:25, FCP:10, SI:10)
- speedline-core: `speedline/core/lib/speed-index.js` (histogram comparison, area integration)
- chromedp docs: pkg.go.dev/github.com/chromedp/chromedp
- cdproto tracing: pkg.go.dev/github.com/chromedp/cdproto/tracing
- CDP spec: chromedevtools.github.io/devtools-protocol/tot/Tracing/
