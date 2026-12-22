{
  lib,
  buildGoModule,
  go-tools,
}:
buildGoModule {
  pname = "gesso";
  version = "0.0.0";

  src = lib.fileset.toSource {
    root = ../.;
    fileset = lib.fileset.fileFilter (
      file: file.hasExt "go" || file.hasExt "s" || file.name == "go.mod" || file.name == "bidi.txt"
    ) ../.;
  };

  # There is nothing to fetch: gesso has no dependencies.
  vendorHash = null;
  subPackages = [
    "cmd/bundle"
    "cmd/launchbench"
    "examples/diff"
    "examples/gallery"
    "examples/hello"
    "examples/rows"
  ];
  ldflags = [
    "-s"
    "-w"
  ];
  env = {
    CGO_ENABLED = "0";
    GOTOOLCHAIN = "local";
  };

  nativeCheckInputs = [ go-tools ];

  # The check CI runs: that there are still no dependencies, vet, staticcheck,
  # and the tests in random order. Benchmarks run on demand with
  # `nix run .#bench`, not here.
  checkPhase = ''
    runHook preCheck
    export STATICCHECK_CACHE="$TMPDIR/staticcheck"
    if go mod edit -json | grep -E '"(Require|Replace|Tool)": \['; then
      echo "gesso has no dependencies, and go.mod must not gain any:" >&2
      cat go.mod >&2
      exit 1
    fi
    go vet ./...
    staticcheck ./...
    go test -count=1 -shuffle=on ./...
    runHook postCheck
  '';
}
