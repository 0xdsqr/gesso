{ lib, buildGoModule }:
buildGoModule {
  pname = "vellum";
  version = "0.0.0";

  src = lib.fileset.toSource {
    root = ../.;
    fileset = lib.fileset.fileFilter (
      file: file.hasExt "go" || file.name == "go.mod" || file.name == "go.sum"
    ) ../.;
  };

  vendorHash = "sha256-Tvz0AYdS8TjbowSYQRAQLNkOrwZi4is34n8okIoApFs=";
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
