package perf

import (
	"encoding/json"
	"io"
)

func WriteProbe(w io.Writer, extra map[string]any) error {
	_, kernel := Start()
	marks := map[string]float64{}
	for _, m := range Marks() {
		marks[m.Name] = float64(m.Since.Microseconds()) / 1000
	}
	out := map[string]any{"probe": "launch", "kernel_start": kernel, "marks_ms": marks}
	for k, v := range extra {
		out[k] = v
	}
	return json.NewEncoder(w).Encode(out)
}
