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
            vendorHash = "sha256-7K17JaXFsjf163g5PXCb5ng2gYdotnZ2IDKk8KFjNj0=";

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
        _: pkgs: {
          package = self.packages.${pkgs.stdenv.hostPlatform.system}.default;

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
