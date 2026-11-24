{
  writeShellApplication,
  go,
  benchstat,
}:
writeShellApplication {
  name = "bench";
  runtimeInputs = [
    go
    benchstat
  ];
  runtimeEnv = {
    CGO_ENABLED = "0";
    GOTOOLCHAIN = "local";
  };
  text = ''
    count="''${BENCH_COUNT:-6}"
    save=false
    for arg in "$@"; do
      case "$arg" in
        --save) save=true ;;
        *) echo "usage: bench [--save]" >&2; exit 2 ;;
      esac
    done

    mkdir -p bench
    if [ -z "$(go list ./... 2>/dev/null)" ]; then
      echo "No packages to benchmark yet."
      exit 0
    fi

    go test -run='^$' -bench=. -benchmem -count="$count" ./... | tee bench/latest.txt

    if [ "$save" = true ]; then
      cp bench/latest.txt bench/baseline.txt
      echo "Saved bench/baseline.txt"
    elif [ -s bench/baseline.txt ]; then
      benchstat bench/baseline.txt bench/latest.txt
    else
      benchstat bench/latest.txt
    fi
  '';
}
