package theme

import "testing"

var sink *Theme

func BenchmarkFor(b *testing.B) {
	f := Fallback()
	dark := false
	for b.Loop() {
		sink = For(dark, f)
		dark = !dark
	}
}

func BenchmarkWithAccent(b *testing.B) {
	t := Dark(Fallback())
	for b.Loop() {
		sink = t.WithAccent(t.Color.Success)
	}
}
