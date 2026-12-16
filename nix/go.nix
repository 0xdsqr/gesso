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
      file: file.hasExt "go" || file.hasExt "s" || file.name == "go.mod" || file.name == "go.sum"
    ) ../.;
  };

  vendorHash = "sha256-Ev+AfYBqW7tU8JZghk0AhlG3t2Gl4aLk2qaaU50OrsI=";
  subPackages = [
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

  # The check CI runs: vet, staticcheck, and the tests in random order.
  # Benchmarks run on demand with `nix run .#bench`, not here.
  checkPhase = ''
    runHook preCheck
    export STATICCHECK_CACHE="$TMPDIR/staticcheck"
    go vet ./...
    staticcheck ./...
    go test -count=1 -shuffle=on ./...
    runHook postCheck
  '';
}
