// Command launchbench measures what an example app costs to start and to
// keep open: wall time and CPU time to the first frame, peak memory and
// binary size, and, with -idle, the CPU an untouched window uses.
//
// It runs each app binary with -probe-launch (or -probe-idle) and reads the
// JSON line the app prints; see [github.com/0xdsqr/gesso/perf.Probe].
//
//	launchbench [flags] [app binary ...]
//
// With no binaries it measures hello, rows and gallery from its own
// directory.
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
	"strings"
	"time"

	"github.com/0xdsqr/gesso/perf"
)

type probe struct {
	Probe  string             `json:"probe"`
	Kernel bool               `json:"kernel_start"`
	Marks  map[string]float64 `json:"marks_ms"`
	CPU    *float64           `json:"cpu_ms"`
	RSS    int64              `json:"rss_bytes"`
	Heap   int64              `json:"go_heap_bytes"`
	GoSys  int64              `json:"go_sys_bytes"`
	IdleMS float64            `json:"idle_ms"`
	Draws  int64              `json:"draws"`
}

type run struct {
	wall  time.Duration
	probe probe
	proc  perf.Usage
}

type summary struct {
	name, size string
	cols       []string
}

func main() {
	bin := flag.String("bin", "", "app binary to measure (default: hello, rows and gallery beside launchbench); more may follow as arguments")
	n := flag.Int("n", 20, "measured launches per app")
	warmup := flag.Int("warmup", 1, "unmeasured runs first (the first exec of a new binary pays for code-signature checks)")
	budget := flag.Duration("budget", 500*time.Millisecond, "fail if any app's p90 wall time to first frame exceeds this")
	idle := flag.Duration("idle", 0, "instead of launches, measure CPU while each app sits idle this long after its first frame (e.g. 10s)")
	idleRuns := flag.Int("idle-runs", 3, "idle runs per app")
	flag.Parse()

	bins := flag.Args()
	if *bin != "" {
		bins = append([]string{*bin}, bins...)
	}
	if len(bins) == 0 {
		bins = defaultBins()
	}

	var rows []summary
	failed := false
	for _, b := range bins {
		var s summary
		var ok bool
		if *idle > 0 {
			s = measureIdle(b, *idle, *idleRuns, *warmup)
			ok = true
		} else {
			s, ok = measureLaunch(b, *n, *warmup, *budget)
		}
		rows = append(rows, s)
		failed = failed || !ok
		fmt.Println()
	}

	if *idle > 0 {
		fmt.Printf("idle %s after a %s settle, median of %d runs\n\n", *idle, perf.IdleSettle, *idleRuns)
		table([]string{"App", "Binary", "CPU while idle", "CPU %", "Draws", "CPU per draw", "Peak RSS", "Go heap"}, rows)
	} else {
		fmt.Printf("%d launches each, median (p90)\n\n", *n)
		table([]string{"App", "Binary", "Wall to first frame", "CPU to first frame", "CPU, whole run", "Peak RSS", "Go heap"}, rows)
		fmt.Printf("\nbudget %s on p90 wall: ", ms(*budget))
		if failed {
			fmt.Println("FAIL")
			os.Exit(1)
		}
		fmt.Println("ok")
	}
}

func measureLaunch(bin string, n, warmup int, budget time.Duration) (summary, bool) {
	name := filepath.Base(bin)
	size := binSize(bin)
	fmt.Printf("== %s: %s (%s)\n", name, bin, size)
	for i := range warmup {
		r, err := launch(bin, "-probe-launch")
		if err != nil {
			fail(err)
		}
		fmt.Printf("warmup %d: wall %s, in-app first-frame %.1fms\n", i+1, ms(r.wall), r.probe.Marks["first-frame"])
	}
	runs := make([]run, 0, n)
	for range n {
		r, err := launch(bin, "-probe-launch")
		if err != nil {
			fail(err)
		}
		runs = append(runs, r)
	}

	walls := collect(runs, func(r run) (float64, bool) { return float64(r.wall.Microseconds()) / 1000, true })
	cpuFrame := collect(runs, func(r run) (float64, bool) {
		if r.probe.CPU == nil {
			return 0, false
		}
		return *r.probe.CPU, true
	})
	cpuRun := collect(runs, func(r run) (float64, bool) { return msf(r.proc.CPU()), true })
	rss := collect(runs, func(r run) (float64, bool) { return mb(max(r.proc.MaxRSS, r.probe.RSS)), true })
	heap := collect(runs, func(r run) (float64, bool) { return mb(r.probe.Heap), r.probe.Heap > 0 })
	goSys := collect(runs, func(r run) (float64, bool) { return mb(r.probe.GoSys), r.probe.GoSys > 0 })

	fmt.Printf("%d runs                             median     p90     min     max\n", len(runs))
	row("wall: exec → frame (ms)", walls)
	for _, mark := range []string{"main", "font", "platform:frameworks", "platform:launched", "platform:window", "first-draw", "first-frame"} {
		row("in-app: "+mark+" (ms)", collect(runs, func(r run) (float64, bool) { v, ok := r.probe.Marks[mark]; return v, ok }))
	}
	row("cpu: exec → frame (ms)", cpuFrame)
	row("cpu: whole run, to exit (ms)", cpuRun)
	row("peak RSS (MB)", rss)
	row("Go heap in use at frame (MB)", heap)
	row("Go runtime total at frame (MB)", goSys)
	if !runs[0].probe.Kernel {
		fmt.Println("note: kernel start time unavailable; in-app marks start at first perf call")
	}

	p90 := quantile(walls, 0.9)
	ok := p90 <= float64(budget.Microseconds())/1000
	s := summary{name: name, size: size, cols: []string{
		medP90(walls, "ms"), medP90(cpuFrame, "ms"), medP90(cpuRun, "ms"), medP90(rss, "MB"), medP90(heap, "MB"),
	}}
	return s, ok
}

func measureIdle(bin string, d time.Duration, n, warmup int) summary {
	name := filepath.Base(bin)
	size := binSize(bin)
	fmt.Printf("== %s idle %s: %s (%s)\n", name, d, bin, size)
	for i := range warmup {
		if _, err := launch(bin, "-probe-launch"); err != nil {
			fail(err)
		}
		fmt.Printf("warmup %d done\n", i+1)
	}
	var cpu, pct, draws, perDraw, rss, heap []float64
	for i := range n {
		r, err := launch(bin, "-probe-idle", d.String())
		if err != nil {
			fail(err)
		}
		if r.probe.Probe != "idle" || r.probe.CPU == nil || r.probe.IdleMS <= 0 {
			fail(fmt.Errorf("%s: no idle CPU in probe (does it support -probe-idle?)", bin))
		}
		c := *r.probe.CPU
		p := c / r.probe.IdleMS * 100
		cpu, pct = append(cpu, c), append(pct, p)
		draws = append(draws, float64(r.probe.Draws))
		if r.probe.Draws > 0 {
			perDraw = append(perDraw, c/float64(r.probe.Draws))
		}
		rss = append(rss, mb(max(r.proc.MaxRSS, r.probe.RSS)))
		heap = append(heap, mb(r.probe.Heap))
		fmt.Printf("run %d: %.1fms CPU over %.0fms idle (%.2f%% of a core), %d draws, peak RSS %.1f MB\n",
			i+1, c, r.probe.IdleMS, p, r.probe.Draws, rss[len(rss)-1])
	}
	return summary{name: name, size: size, cols: []string{
		fmt.Sprintf("%.1f ms", quantile(cpu, 0.5)),
		fmt.Sprintf("%.2f%%", quantile(pct, 0.5)),
		fmt.Sprintf("%.0f", quantile(draws, 0.5)),
		perDrawCol(perDraw),
		fmt.Sprintf("%.1f MB", quantile(rss, 0.5)),
		fmt.Sprintf("%.1f MB", quantile(heap, 0.5)),
	}}
}

func perDrawCol(v []float64) string {
	if len(v) == 0 {
		return "-"
	}
	return fmt.Sprintf("%.1f ms", quantile(v, 0.5))
}

func launch(bin string, args ...string) (run, error) {
	cmd := exec.Command(bin, args...)
	cmd.Stderr = os.Stderr
	out, err := cmd.StdoutPipe()
	if err != nil {
		return run{}, err
	}
	start := time.Now()
	if err := cmd.Start(); err != nil {
		return run{}, err
	}
	limit := 15 * time.Second
	for i, a := range args {
		if a == "-probe-idle" && i+1 < len(args) {
			if d, err := time.ParseDuration(args[i+1]); err == nil {
				limit += d
			}
		}
	}
	timer := time.AfterFunc(limit, func() { _ = cmd.Process.Kill() })
	defer timer.Stop()

	sc := bufio.NewScanner(out)
	var r run
	found := false
	for sc.Scan() {
		var p probe
		if json.Unmarshal(sc.Bytes(), &p) == nil && p.Probe != "" {
			r, found = run{wall: time.Since(start), probe: p}, true
			break
		}
	}
	_, _ = bufio.NewReader(out).WriteTo(discard{})
	if err := cmd.Wait(); err != nil {
		return run{}, fmt.Errorf("app exited: %w", err)
	}
	if !found {
		return run{}, fmt.Errorf("no probe line from %s", bin)
	}
	r.proc = perf.ProcessUsage(cmd.ProcessState)
	return r, nil
}

func collect(runs []run, f func(run) (float64, bool)) []float64 {
	var out []float64
	for _, r := range runs {
		if v, ok := f(r); ok {
			out = append(out, v)
		}
	}
	return out
}

func row(label string, v []float64) {
	if len(v) == 0 {
		return
	}
	fmt.Printf("%-34s %7.1f %7.1f %7.1f %7.1f\n", label,
		quantile(v, 0.5), quantile(v, 0.9), slices.Min(v), slices.Max(v))
}

func medP90(v []float64, unit string) string {
	if len(v) == 0 {
		return "n/a"
	}
	return fmt.Sprintf("%.1f %s (%.1f)", quantile(v, 0.5), unit, quantile(v, 0.9))
}

func table(head []string, rows []summary) {
	fmt.Println("| " + strings.Join(head, " | ") + " |")
	fmt.Println("| --- |" + strings.Repeat(" ---: |", len(head)-1))
	for _, r := range rows {
		fmt.Printf("| %s | %s | %s |\n", r.name, r.size, strings.Join(r.cols, " | "))
	}
}

func quantile(v []float64, q float64) float64 {
	s := slices.Clone(v)
	slices.Sort(s)
	i := int(float64(len(s))*q+0.999999) - 1
	return s[min(max(i, 0), len(s)-1)]
}

func defaultBins() []string {
	exe, err := os.Executable()
	if err != nil {
		return []string{"hello"}
	}
	var bins []string
	for _, name := range []string{"hello", "rows", "gallery"} {
		p := filepath.Join(filepath.Dir(exe), name)
		if st, err := os.Stat(p); err == nil && st.Mode().IsRegular() {
			bins = append(bins, p)
		}
	}
	if len(bins) == 0 {
		return []string{"hello"}
	}
	return bins
}

func binSize(bin string) string {
	p := bin
	if !strings.ContainsRune(p, os.PathSeparator) {
		if lp, err := exec.LookPath(p); err == nil {
			p = lp
		}
	}
	st, err := os.Stat(p)
	if err != nil {
		return "?"
	}
	return fmt.Sprintf("%.1f MB", mb(st.Size()))
}

func mb(b int64) float64 { return float64(b) / (1 << 20) }

func msf(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

func ms(d time.Duration) string { return fmt.Sprintf("%.1fms", msf(d)) }

type discard struct{}

func (discard) Write(p []byte) (int, error) { return len(p), nil }

func fail(err error) {
	fmt.Fprintln(os.Stderr, "launchbench:", err)
	os.Exit(1)
}
