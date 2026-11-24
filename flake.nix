{
  description = "vellum: a fast, pure Go UI library";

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
        { pkgs, ... }:
        {
          benchstat = pkgs.callPackage ./nix/benchstat.nix { };
          vellum = pkgs.callPackage ./nix/go.nix { };
        }
      );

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
                bin = "${self.packages.${system}.vellum}/bin";
              in
              {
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
                  program = "${pkgs.writeShellScript "launchbench" ''exec ${bin}/launchbench -bin "''${LAUNCH_BIN:-${bin}/hello}" "$@"''}";
                  meta.description = "Measure launch to first frame of an example (LAUNCH_BIN picks another)";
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
          inherit (self.packages.${system}) benchstat vellum;
        }
      );
    };
}
