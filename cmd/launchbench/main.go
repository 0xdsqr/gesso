package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"time"
)

type probe struct {
	Kernel bool               `json:"kernel_start"`
	Marks  map[string]float64 `json:"marks_ms"`
}

type run struct {
	wall  time.Duration
	probe probe
}

func main() {
	bin := flag.String("bin", defaultBin(), "path to the app binary; it must support -probe-launch")
	n := flag.Int("n", 20, "measured runs")
	warmup := flag.Int("warmup", 1, "unmeasured runs first (the first exec of a new binary pays for code-signature checks)")
	budget := flag.Duration("budget", 500*time.Millisecond, "fail if p90 wall time exceeds this")
	flag.Parse()

	fmt.Printf("binary: %s\n", *bin)
	for i := range *warmup {
		r, err := launch(*bin)
		if err != nil {
			fail(err)
		}
		fmt.Printf("warmup %d: wall %s, in-app first-frame %.1fms\n", i+1, ms(r.wall), r.probe.Marks["first-frame"])
	}

	runs := make([]run, 0, *n)
	for range *n {
		r, err := launch(*bin)
		if err != nil {
			fail(err)
		}
		runs = append(runs, r)
	}

	walls := make([]float64, len(runs))
	for i, r := range runs {
		walls[i] = float64(r.wall.Microseconds()) / 1000
	}
	fmt.Printf("\n%d runs (ms)          median     p90     min     max\n", len(runs))
	row("wall: exec → frame", walls)
	for _, name := range []string{"main", "font", "platform:frameworks", "platform:launched", "platform:window", "first-draw", "first-frame"} {
		vals := make([]float64, 0, len(runs))
		for _, r := range runs {
			if v, ok := r.probe.Marks[name]; ok {
				vals = append(vals, v)
			}
		}
		if len(vals) > 0 {
			row("in-app: "+name, vals)
		}
	}
	if !runs[0].probe.Kernel {
		fmt.Println("note: kernel start time unavailable; in-app marks start at first perf call")
	}

	p90 := quantile(walls, 0.9)
	fmt.Printf("\nbudget %s: p90 wall %.1fms ", ms(*budget), p90)
	if p90 > float64(budget.Microseconds())/1000 {
		fmt.Println("FAIL")
		os.Exit(1)
	}
	fmt.Println("ok")
}

func launch(bin string) (run, error) {
	cmd := exec.Command(bin, "-probe-launch")
	cmd.Stderr = os.Stderr
	out, err := cmd.StdoutPipe()
	if err != nil {
		return run{}, err
	}
	start := time.Now()
	if err := cmd.Start(); err != nil {
		return run{}, err
	}
	timer := time.AfterFunc(15*time.Second, func() { _ = cmd.Process.Kill() })
	defer timer.Stop()

	sc := bufio.NewScanner(out)
	var r run
	for sc.Scan() {
		var p probe
		if json.Unmarshal(sc.Bytes(), &p) == nil && p.Marks != nil {
			r = run{wall: time.Since(start), probe: p}
			break
		}
	}
	_, _ = bufio.NewReader(out).WriteTo(discard{})
	if err := cmd.Wait(); err != nil {
		return run{}, fmt.Errorf("app exited: %w", err)
	}
	if r.probe.Marks == nil {
		return run{}, fmt.Errorf("no probe line from %s", bin)
	}
	return r, nil
}

func row(label string, v []float64) {
	fmt.Printf("%-34s %7.1f %7.1f %7.1f %7.1f\n", label,
		quantile(v, 0.5), quantile(v, 0.9), slices.Min(v), slices.Max(v))
}

func quantile(v []float64, q float64) float64 {
	s := slices.Clone(v)
	slices.Sort(s)
	i := int(float64(len(s))*q+0.999999) - 1
	return s[min(max(i, 0), len(s)-1)]
}

func defaultBin() string {
	if exe, err := os.Executable(); err == nil {
		p := filepath.Join(filepath.Dir(exe), "hello")
		if st, err := os.Stat(p); err == nil && st.Mode().IsRegular() {
			return p
		}
	}
	return "hello"
}

func ms(d time.Duration) string { return fmt.Sprintf("%.1fms", float64(d.Microseconds())/1000) }

type discard struct{}

func (discard) Write(p []byte) (int, error) { return len(p), nil }

func fail(err error) {
	fmt.Fprintln(os.Stderr, "launchbench:", err)
	os.Exit(1)
}
