package perf

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestRecordAndMarks(t *testing.T) {
	a := Record("test:a")
	b := Record("test:b")
	if a.Name != "test:a" || b.Since < a.Since {
		t.Fatalf("marks out of order: %v, %v", a, b)
	}
	ms := Marks()
	if len(ms) < 2 || ms[len(ms)-2] != a || ms[len(ms)-1] != b {
		t.Fatalf("Marks() = %v", ms)
	}
	ms[0].Name = "changed"
	if Marks()[0].Name == "changed" {
		t.Error("Marks returned shared storage")
	}
}

func TestWriteProbe(t *testing.T) {
	Record("test:probe")
	var buf bytes.Buffer
	if err := WriteProbe(&buf, map[string]any{"font": "x"}); err != nil {
		t.Fatal(err)
	}
	var out struct {
		Probe string             `json:"probe"`
		Marks map[string]float64 `json:"marks_ms"`
		Font  string             `json:"font"`
	}
	if err := json.Unmarshal(buf.Bytes(), &out); err != nil {
		t.Fatalf("probe is not JSON: %v\n%s", err, buf.String())
	}
	if out.Probe != "launch" || out.Font != "x" {
		t.Errorf("probe = %+v", out)
	}
	if _, ok := out.Marks["test:probe"]; !ok {
		t.Errorf("marks_ms missing test:probe: %v", out.Marks)
	}
}

func TestStartIsStable(t *testing.T) {
	t1, ok1 := Start()
	t2, ok2 := Start()
	if !t1.Equal(t2) || ok1 != ok2 {
		t.Errorf("Start changed between calls: %v %v, %v %v", t1, ok1, t2, ok2)
	}
}
