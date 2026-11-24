{
  mkShell,
  go,
  gopls,
  treefmt,
  benchstat,
}:
mkShell {
  packages = [
    go
    gopls
    treefmt
    benchstat
  ];

  env = {
    CGO_ENABLED = "0";
    GOTOOLCHAIN = "local";
  };
}
