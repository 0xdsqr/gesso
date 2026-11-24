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
      systems = [
        "aarch64-darwin"
        "aarch64-linux"
        "x86_64-linux"
      ];
      forAllSystems =
        f:
        nixpkgs.lib.genAttrs systems (
          system:
          f {
            inherit system;
            pkgs = nixpkgs.legacyPackages.${system};
          }
        );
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

      apps = forAllSystems (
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
