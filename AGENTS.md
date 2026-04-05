# devmon

Go + Nix で dev server monitor を育てるリポジトリ。現時点では `PLAN.md` が設計の一次ソースで、実装は bootstrap 段階。

## 目的

`devmon` は dev server の起動、ログ収集、CDP ベースの監視、Web Vitals の計測結果をエージェントが読める形で出す CLI を目指す。設計判断や要求は `PLAN.md` を優先して読むこと。

## 現在の構成

- Go CLI の骨格は `main.go` と `cmd/`
- Nix の開発環境と packaging は `flake.nix`
- ローカル品質ゲートは `prek.toml`
- CI と自動更新は `.github/workflows/`

## 開発コマンド

```bash
nix develop
nix develop --command prek install
just verify
nix flake check
```

## 実装時のルール

1. 判断に使うソースは `PLAN.md` と実装コードを先に読む
2. CLI 契約を変えるときは `cmd/` と `README.md` を一緒に更新する
3. 品質ゲートを増やすときは hook と CI の両方に反映する
4. Nix packaging を壊さないことを優先し、`nix flake check` を通してから閉じる

## 選好ログ（L）

- bootstrap/tooling: Go CLI は Cobra、開発環境は Nix Flakes、hooks は Prek、静的解析は golangci-lint、secret scan は Gitleaks、依存更新は Dependabot と `update-flake-lock` を使う
- commits: Conventional Commits を hook で強制し、手元の補助ツールとして Cocogitto を devShell に入れる
- release: `main` から maintainer が手動で `cog bump --auto` を実行して release し、tag は `v0.1.0` 形式、`0.x` の breaking change は minor 扱い、release note は `feat` / `fix` / `perf` を主表示して他は `<details>` に畳む
- packaging: `buildGoModule` を使い、`ldflags = ["-s" "-w"]` の軽量バイナリを優先する
- platform/runtime: NixOS を主開発環境にしつつ、CLI と CI は Linux/macOS/Windows で動くことを優先し、`CHROME_PATH` の明示指定を優先しながら主要ブラウザ実行ファイルへの fallback も持つ
- startup/ux: `start` は portless 優先 (`routing=auto`)・startup retry なし・startup all-or-nothing・multi-target 時の `--primary` 必須を前提にし、runtime の観測エラーは stderr+JSONL に記録して即終了しない。auto-measure は `--auto-measure-profile` (`conservative`/`balanced`/`responsive`) で調整可能にする
- score/ux: `score --json` は active session を読む。未計測時はエラー終了ではなく `available=false` を返し、multi-target では primary target を既定スコープにする
- measure/ux: ad hoc 計測は `score --url` で行い、observer-based (`fcp`,`lcp`,`cls`) の fallback score を `kind=score` として JSONL に追記し、session metadata が無ければ `session.json` を作る
- auto-measure/ux: `start` 実行中の自動測定は initial delay + quiet window + cooldown + run cap で間引き、CPU/load や MemAvailable 圧迫時は skip して後で再試行する
- agent-loop/ux: agent は `start --format json` で `logDir` を取得し、`logs --tail --format json` と `errors --format json` で観測、`score --format json` を既定参照、必要時のみ `score --url` で能動計測する

## 未確定ドメイン（U）

- カバレッジ閾値と mutation testing の導入基準
- Web Vitals 計測フェーズで追加する quality gate
