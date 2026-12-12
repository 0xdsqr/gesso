package perf

import (
	"bytes"
	"encoding/json"
	"os/exec"
	"runtime"
	"testing"
	"time"
)

func TestReadUsage(t *testing.T) {
	u0, ok := ReadUsage()
	if !ok {
		t.Skip("no getrusage on " + runtime.GOOS)
	}
	deadline := time.Now().Add(20 * time.Millisecond)
	for time.Now().Before(deadline) {
	}
	u1, _ := ReadUsage()
	d := u1.Sub(u0)
	if d.CPU() <= 0 || d.User < 0 || d.System < 0 {
		t.Errorf("busy loop used no CPU: %+v", d)
	}
	if u1.MaxRSS < 1<<20 {
		t.Errorf("MaxRSS = %d bytes, want at least 1 MiB", u1.MaxRSS)
	}
	if d.MaxRSS != u1.MaxRSS {
		t.Errorf("Sub changed MaxRSS: %d, want %d", d.MaxRSS, u1.MaxRSS)
	}
}

func TestProcessUsage(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no true command")
	}
	cmd := exec.Command("true")
	if err := cmd.Run(); err != nil {
		t.Skip("cannot run true:", err)
	}
	u := ProcessUsage(cmd.ProcessState)
	if u.CPU() < 0 || u.MaxRSS < 0 {
		t.Errorf("ProcessUsage = %+v", u)
	}
	if _, ok := ReadUsage(); ok && u.MaxRSS == 0 {
		t.Errorf("MaxRSS missing for a child process: %+v", u)
	}
}

func TestWriteProbeUsage(t *testing.T) {
	if _, ok := ReadUsage(); !ok {
		t.Skip("no getrusage on " + runtime.GOOS)
	}
	var buf bytes.Buffer
	if err := WriteProbe(&buf, nil); err != nil {
		t.Fatal(err)
	}
	var out struct {
		CPU float64 `json:"cpu_ms"`
		RSS int64   `json:"rss_bytes"`
	}
	if err := json.Unmarshal(buf.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.CPU <= 0 || out.RSS <= 0 {
		t.Errorf("probe usage = %+v, want positive", out)
	}
}

func TestProbeIdle(t *testing.T) {
	p := &Probe{Idle: 5 * time.Second}
	if !p.Enabled() {
		t.Fatal("idle probe not enabled")
	}
	var slept []time.Duration
	sleep := func(d time.Duration) {
		slept = append(slept, d)
		if len(slept) == 2 {
			p.Draw()
			p.Draw()
		}
	}
	p.Draw()
	var buf bytes.Buffer
	if err := p.measureIdle(&buf, map[string]any{"app": "x"}, sleep); err != nil {
		t.Fatal(err)
	}
	if len(slept) != 2 || slept[0] != IdleSettle || slept[1] != 5*time.Second {
		t.Errorf("slept %v, want [%v 5s]", slept, IdleSettle)
	}
	var out struct {
		Probe string `json:"probe"`
		Draws int64  `json:"draws"`
		App   string `json:"app"`
	}
	if err := json.Unmarshal(buf.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Probe != "idle" || out.Draws != 2 || out.App != "x" {
		t.Errorf("idle probe = %+v", out)
	}
}

func TestProbeDisabled(t *testing.T) {
	var p Probe
	if p.Enabled() {
		t.Error("zero probe is enabled")
	}
	quit := false
	p.FirstFrame(nil, nil, func() { quit = true })
	if quit {
		t.Error("FirstFrame quit without a probe flag")
	}
}
