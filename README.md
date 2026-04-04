# devmon

Agent-readable dev server monitor for Go + CDP workflows.

This repository is currently in bootstrap mode. The intended product and technical decisions live in [PLAN.md](./PLAN.md), while this repo provides the minimum executable scaffold, reproducible environment, and deterministic quality gates needed to start implementation safely.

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

## Current Commands

The CLI is a scaffold and intentionally returns "not implemented yet" for feature commands.

```bash
go run . --help
go run . start --help
go run . attach --help
go run . logs --help
go run . errors --help
go run . score --help
```

## Quality Gates

- `prek` runs format, lint, commit message validation, and pre-push verification
- `justfile` is the single source of truth for local and CI verification commands
- `nix flake check` validates packaging and Nix-side checks
- GitHub Actions runs verification, secret scanning, and lockfile refresh automation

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
