package plainfont_test

import (
	"testing"

	"github.com/0xdsqr/gesso/internal/opentype"
	"github.com/0xdsqr/gesso/internal/plainfont"
)

func TestFonts(t *testing.T) {
	const others = "ÀÉîõüçßøæŒ –—‘’“”•…€←→↑↓✓✕⌘⇧⌥⌃×·"
	for _, c := range []struct {
		name string
		data []byte
		mono bool
	}{
		{"regular", plainfont.Regular(), false},
		{"mono", plainfont.Mono(), true},
	} {
		f, err := opentype.Parse(c.data, 0)
		if err != nil {
			t.Fatal(err)
		}
		runes := []rune(others)
		for r := ' '; r <= '~'; r++ {
			runes = append(runes, r)
		}
		var o opentype.Outline
		for _, r := range runes {
			g := f.Glyph(r)
			if g == 0 {
				t.Errorf("%s has no %q", c.name, r)
				continue
			}
			if err := f.Load(&o, g); err != nil {
				t.Errorf("%s, %q: %v", c.name, r, err)
			}
			if blank := len(o.Segments) == 0; blank != (r == ' ' || r == 0xA0) {
				t.Errorf("%s, %q: blank is %v", c.name, r, blank)
			}
			lo, hi := o.Bounds()
			if hi.Y > float32(f.Ascent) || lo.Y < -float32(f.Descent) {
				t.Errorf("%s, %q goes from %v to %v, outside the line", c.name, r, lo, hi)
			}
			if c.mono && (f.Advance(g) != 600 || lo.X < 0 || hi.X > 600) {
				t.Errorf("%q goes from %v to %v in a cell of %d", r, lo, hi, f.Advance(g))
			}
		}
	}
}

func BenchmarkRegular(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		plainfont.Regular()
	}
}
