{
  description = "gesso: a fast, pure Go UI library";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixpkgs-unstable";
    treefmt-nix = {
      url = "github:numtide/treefmt-nix";
      inputs.nixpkgs.follows = "nixpkgs";
    };
  };

  outputs =
    {
      self,
      nixpkgs,
      treefmt-nix,
    }:
    let
      darwinSystems = [ "aarch64-darwin" ];
      systems = darwinSystems ++ [
        "aarch64-linux"
        "x86_64-linux"
      ];
      eachSystem =
        list: f:
        nixpkgs.lib.genAttrs list (
          system:
          f {
            inherit system;
            pkgs = nixpkgs.legacyPackages.${system};
          }
        );
      forAllSystems = eachSystem systems;
      forDarwin = eachSystem darwinSystems;
      treefmtFor = pkgs: treefmt-nix.lib.evalModule pkgs ./nix/treefmt.nix;
    in
    {
      packages = forAllSystems (
        { pkgs, system }:
        {
          benchstat = pkgs.callPackage ./nix/benchstat.nix { };
          gesso = pkgs.callPackage ./nix/go.nix { };
        }
        // nixpkgs.lib.optionalAttrs pkgs.stdenv.hostPlatform.isDarwin {
          gallery-app = self.lib.macApp pkgs {
            name = "Gesso Gallery";
            id = "dev.gesso.gallery";
            icon = ./docs/assets/logo.svg;
            programs = [ "${self.packages.${system}.gesso}/bin/gallery" ];
          };
        }
      );

      # macApp pkgs { name, id, programs, ... } packages a program as a macOS
      # application; nix/mac-app.nix lists its arguments.
      lib.macApp =
        pkgs:
        pkgs.callPackage ./nix/mac-app.nix {
          inherit (self.packages.${pkgs.stdenv.hostPlatform.system}) gesso;
        };

      apps =
        nixpkgs.lib.recursiveUpdate
          (forAllSystems (
            { pkgs, system }:
            {
              bench = {
                type = "app";
                program = pkgs.lib.getExe (
                  pkgs.callPackage ./nix/bench.nix { inherit (self.packages.${system}) benchstat; }
                );
                meta.description = "Run the benchmarks and compare them with bench/baseline.txt";
              };
            }
          ))
          (
            forDarwin (
              { pkgs, system }:
              let
                bin = "${self.packages.${system}.gesso}/bin";
              in
              {
                diff = {
                  type = "app";
                  program = "${bin}/diff";
                  meta.description = "Run the code diff example";
                };
                gallery = {
                  type = "app";
                  program = "${bin}/gallery";
                  meta.description = "Run the widget gallery";
                };
                hello = {
                  type = "app";
                  program = "${bin}/hello";
                  meta.description = "Run the hello example";
                };
                rows = {
                  type = "app";
                  program = "${bin}/rows";
                  meta.description = "Run the 1,000-row list example";
                };
                launchbench = {
                  type = "app";
                  program = "${pkgs.writeShellScript "launchbench" ''
                    if [ -n "''${LAUNCH_BIN:-}" ]; then set -- -bin "$LAUNCH_BIN" "$@"; fi
                    exec ${bin}/launchbench "$@"
                  ''}";
                  meta.description = "Measure wall time, CPU time, memory and size to first frame of hello, rows and gallery (LAUNCH_BIN picks one)";
                };
                idlebench = {
                  type = "app";
                  program = "${pkgs.writeShellScript "idlebench" ''
                    if [ -n "''${LAUNCH_BIN:-}" ]; then set -- -bin "$LAUNCH_BIN" "$@"; fi
                    exec ${bin}/launchbench -idle "''${IDLE:-10s}" "$@"
                  ''}";
                  meta.description = "Measure the CPU an untouched window of hello, rows and gallery uses (IDLE sets how long, LAUNCH_BIN picks one)";
                };
              }
            )
          );

      devShells = forAllSystems (
        { pkgs, system }:
        {
          default = pkgs.callPackage ./nix/devshell.nix {
            treefmt = (treefmtFor pkgs).config.build.wrapper;
            inherit (self.packages.${system}) benchstat;
          };
        }
      );

      formatter = forAllSystems ({ pkgs, ... }: (treefmtFor pkgs).config.build.wrapper);

      checks = forAllSystems (
        { pkgs, system }:
        {
          formatting = (treefmtFor pkgs).config.build.check self;
          inherit (self.packages.${system}) benchstat gesso;
        }
        // nixpkgs.lib.optionalAttrs pkgs.stdenv.hostPlatform.isDarwin {
          inherit (self.packages.${system}) gallery-app;
        }
      );
    };
}
