set shell := ["sh", "-cu"]

fmt-go:
  golangci-lint fmt

lint-go:
  golangci-lint run ./...

fmt-nix:
  nix fmt -- flake.nix

check-nix-format:
  nix fmt -- --ci flake.nix

lint-nix:
  statix check .

check-hooks:
  prek validate-config prek.toml

check-commits:
  cog check

test:
  go test ./...

build:
  go build ./...

verify: check-hooks check-commits test build check-nix-format lint-nix lint-go
