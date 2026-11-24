# Development shell: `nix develop`.
{
  mkShell,
  go,
  gopls,
}:
mkShell {
  packages = [
    go
    gopls
  ];

  env = {
    # Pure Go everywhere: platform APIs are reached at runtime through
    # purego, so builds need no C toolchain or SDK.
    CGO_ENABLED = "0";
    # Use the Go from this shell; never download another toolchain.
    GOTOOLCHAIN = "local";
  };
}
