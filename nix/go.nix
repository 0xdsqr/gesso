{ lib, buildGoModule }:
buildGoModule {
  pname = "gesso";
  version = "0.0.0";

  src = lib.fileset.toSource {
    root = ../.;
    fileset = lib.fileset.fileFilter (
      file: file.hasExt "go" || file.name == "go.mod" || file.name == "go.sum"
    ) ../.;
  };

  vendorHash = "sha256-KStge0dgkhiH3VyG97CYMGRbLj6mBBzGcFgUvfU0vTw=";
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

  checkPhase = ''
    runHook preCheck
    go vet ./...
    go test ./...
    go test -run='^$' -bench=. -benchtime=1x ./...
    runHook postCheck
  '';
}
