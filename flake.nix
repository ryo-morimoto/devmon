{
  description = "devmon: agent-readable dev server monitor";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";
  };

  outputs =
    { self, nixpkgs }:
    let
      systems = [
        "x86_64-linux"
        "aarch64-linux"
        "x86_64-darwin"
        "aarch64-darwin"
      ];

      forAllSystems =
        f:
        nixpkgs.lib.genAttrs systems (
          system:
          f system (
            import nixpkgs {
              inherit system;
            }
          )
        );
    in
    {
      formatter = forAllSystems (_: pkgs: pkgs.nixfmt-tree);

      packages = forAllSystems (
        system: pkgs:
        let
          inherit (pkgs) lib;
        in
        {
          default = pkgs.buildGoModule {
            pname = "devmon";
            version = "0.1.0-dev";
            src = ./.;
            vendorHash = "sha256-JjGNaKkDTb1Sf/cKwrzqvunEyEGBmMVWR/q7TJ4G84A=";
            doCheck = false;

            ldflags = [
              "-s"
              "-w"
            ];

            meta = with lib; {
              description = "Agent-readable dev server monitor";
              homepage = "https://github.com/ryo-morimoto/devmon";
              license = licenses.mit;
              mainProgram = "devmon";
              platforms = platforms.linux ++ platforms.darwin;
            };
          };
        }
      );

      apps = forAllSystems (
        system: _: {
          default = {
            type = "app";
            program = "${self.packages.${system}.default}/bin/devmon";
            inherit (self.packages.${system}.default) meta;
          };
        }
      );

      checks = forAllSystems (
        system: pkgs: {
          package = self.packages.${system}.default;

          nixfmt =
            pkgs.runCommand "devmon-nixfmt-check"
              {
                nativeBuildInputs = [ self.formatter.${pkgs.stdenv.hostPlatform.system} ];
              }
              ''
                cd ${self}
                treefmt --ci flake.nix
                touch $out
              '';

          statix = pkgs.runCommand "devmon-statix-check" { nativeBuildInputs = [ pkgs.statix ]; } ''
            cd ${self}
            statix check .
            touch $out
          '';

          prek =
            pkgs.runCommand "devmon-prek-check"
              {
                nativeBuildInputs = [ pkgs.prek ];
                src = ./.;
              }
              ''
                cd $src
                export XDG_CACHE_HOME="$TMPDIR"
                ${pkgs.just}/bin/just check-hooks
                touch $out
              '';

          cliContract =
            pkgs.runCommand "devmon-cli-contract-check"
              {
                nativeBuildInputs = [ pkgs.gnugrep ];
              }
              ''
                bin="${self.packages.${system}.default}/bin/devmon"

                "$bin" --help > "$TMPDIR/root-help.txt"
                if ! grep -q "score" "$TMPDIR/root-help.txt"; then
                  echo "score command missing from root help" >&2
                  exit 1
                fi
                if grep -Eq "^[[:space:]]+measure[[:space:]]" "$TMPDIR/root-help.txt"; then
                  echo "measure should not appear as a top-level command" >&2
                  exit 1
                fi

                "$bin" score --help > "$TMPDIR/score-help.txt"
                if ! grep -q "Aliases:" "$TMPDIR/score-help.txt"; then
                  echo "score aliases section missing" >&2
                  exit 1
                fi
                if ! grep -q "score, measure" "$TMPDIR/score-help.txt"; then
                  echo "score alias should include measure" >&2
                  exit 1
                fi

                touch $out
              '';
        }
      );

      devShells = forAllSystems (
        _: pkgs: {
          default = pkgs.mkShell {
            packages = with pkgs; [
              cocogitto
              gh
              gitleaks
              go
              golangci-lint
              gopls
              just
              prek
              nixfmt-tree
              statix
            ];
          };
        }
      );
    };
}
