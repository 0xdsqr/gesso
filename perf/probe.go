package perf

import (
	"encoding/json"
	"flag"
	"io"
	"runtime"
	"sync/atomic"
	"time"
)

// IdleSettle is how long an idle probe waits after the first frame before it
// starts measuring, so the window's opening work is not counted as idle.
const IdleSettle = time.Second

// WriteProbe writes the launch marks to w as one line of JSON, with their
// times in milliseconds, the CPU time and peak memory used so far, the Go
// heap in use, and any extra fields, for the launch benchmark to read.
func WriteProbe(w io.Writer, extra map[string]any) error {
	_, kernel := Start()
	marks := map[string]float64{}
	for _, m := range Marks() {
		marks[m.Name] = float64(m.Since.Microseconds()) / 1000
	}
	out := map[string]any{"probe": "launch", "kernel_start": kernel, "marks_ms": marks}
	if u, ok := ReadUsage(); ok {
		addUsage(out, u)
	}
	for k, v := range extra {
		out[k] = v
	}
	return json.NewEncoder(w).Encode(out)
}

func addUsage(out map[string]any, u Usage) {
	out["cpu_ms"] = ms(u.CPU())
	out["user_ms"] = ms(u.User)
	out["sys_ms"] = ms(u.System)
	out["rss_bytes"] = u.MaxRSS
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	out["go_heap_bytes"] = m.HeapInuse
	out["go_sys_bytes"] = m.Sys
}

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

// Probe runs the measuring modes an app shares with cmd/launchbench, chosen
// by two flags:
//
//	-probe-launch     print launch timing and CPU time as JSON after the first frame, then quit
//	-probe-idle d     after the first frame and a settle of [IdleSettle], leave the
//	                  window untouched for d, print the CPU time and draws it used
//	                  as JSON, then quit
//
// [ProbeFlags] registers both; an app with its own flags can fill in the
// fields instead.
type Probe struct {
	// Launch is -probe-launch.
	Launch bool
	// Idle is -probe-idle; zero means no idle probe.
	Idle time.Duration

	draws atomic.Int64
}

// Usage text for the probe flags, for apps that register them themselves.
const (
	LaunchUsage = "print launch timing and CPU time as JSON after the first frame, then quit"
	IdleUsage   = "after the first frame, sit idle this long (e.g. 10s), print the CPU time used as JSON, then quit"
)

// ProbeFlags registers -probe-launch and -probe-idle on the default flag set
// and returns the probe they configure. Call it before [flag.Parse].
func ProbeFlags() *Probe {
	p := &Probe{}
	flag.BoolVar(&p.Launch, "probe-launch", false, LaunchUsage)
	flag.DurationVar(&p.Idle, "probe-idle", 0, IdleUsage)
	return p
}

// Enabled reports whether a probe flag was given.
func (p *Probe) Enabled() bool { return p.Launch || p.Idle > 0 }

// Draw counts a call to the window's Draw callback. Call it on every draw,
// so an idle probe can report how many frames an idle window drew.
func (p *Probe) Draw() { p.draws.Add(1) }

// FirstFrame records the "first-frame" mark. Under -probe-launch it then
// writes the launch probe to w, with extra, and calls quit. Under
// -probe-idle it returns at once and later, from another goroutine, writes
// the idle probe to w and calls quit, which must therefore be safe to call
// from any goroutine.
func (p *Probe) FirstFrame(w io.Writer, extra map[string]any, quit func()) {
	Record("first-frame")
	switch {
	case p.Launch:
		_ = WriteProbe(w, extra)
		quit()
	case p.Idle > 0:
		go func() {
			_ = p.measureIdle(w, extra, time.Sleep)
			quit()
		}()
	}
}

func (p *Probe) measureIdle(w io.Writer, extra map[string]any, sleep func(time.Duration)) error {
	sleep(IdleSettle)
	u0, ok := ReadUsage()
	d0 := p.draws.Load()
	start := time.Now()
	sleep(p.Idle)
	u1, _ := ReadUsage()
	elapsed := time.Since(start)
	out := map[string]any{"probe": "idle", "idle_ms": ms(elapsed), "draws": p.draws.Load() - d0, "usage_ok": ok}
	if ok {
		addUsage(out, u1.Sub(u0))
	}
	for k, v := range extra {
		out[k] = v
	}
	return json.NewEncoder(w).Encode(out)
}
