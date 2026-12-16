package text

import (
	"os"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/internal/plainfont"
)

const (
	short     = "Cache rendered glyph masks per face"
	paragraph = "Rasterizing glyphs dominates frame time when lists scroll. This caches each face's glyph masks keyed by glyph, size and subpixel offset, so a repeated string costs a lookup per glyph. Masks are bounded per face and dropped when full; four horizontal subpixel positions keep text crisp without blurring, and nothing changes in the output."
)

// reportGlyphs reports text drawing throughput as glyphs (runes) drawn per
// second, given the runes one op draws.
func reportGlyphs(b *testing.B, runes int) {
	b.ReportMetric(float64(runes)*float64(b.N)/b.Elapsed().Seconds()/1e6, "Mglyphs/s")
}

var (
	sinkFloat  float32
	sinkLines  []string
	sinkFont   *Font
	sinkString string
	sinkInt    int
)

func BenchmarkParseFont(b *testing.B) {
	data := plainfont.Regular()
	for b.Loop() {
		f, err := Parse(data, "plain")
		if err != nil {
			b.Fatal(err)
		}
		sinkFont = f
	}
}

func BenchmarkSystemUI(b *testing.B) {
	for b.Loop() {
		sinkFont = SystemUI()
	}
}

func BenchmarkLoadClose(b *testing.B) {
	path := SystemUI().Name()
	if _, err := os.Stat(path); err != nil {
		b.Skip("no system font file")
	}
	for b.Loop() {
		f, err := Load(path)
		if err != nil {
			b.Fatal(err)
		}
		_ = f.Close()
	}
}

func BenchmarkMeasureShort(b *testing.B) {
	fc := Fallback().Face(13)
	for b.Loop() {
		sinkFloat = fc.Measure(short)
	}
}

func BenchmarkMeasureUncached(b *testing.B) {
	fc := Fallback().Face(13)
	for b.Loop() {
		sinkFloat = fc.walk(paragraph, toFixed(fc.size), nil)
	}
}

func BenchmarkMeasureParagraph(b *testing.B) {
	fc := Fallback().Face(13)
	for b.Loop() {
		sinkFloat = fc.Measure(paragraph)
	}
}

func BenchmarkDrawShortWarm(b *testing.B) {
	c := gfx.NewCanvas(2400, 1600, 2)
	fc := Fallback().Face(13)
	fc.Draw(c, short, geom.Point{X: 20, Y: 40}, gfx.Hex(0xededef))
	for b.Loop() {
		fc.Draw(c, short, geom.Point{X: 20, Y: 40}, gfx.Hex(0xededef))
	}
	reportGlyphs(b, utf8.RuneCountInString(short))
}

func BenchmarkDrawShortCold(b *testing.B) {
	data := plainfont.Regular()
	c := gfx.NewCanvas(2400, 1600, 2)
	for b.Loop() {
		f, _ := Parse(data, "plain")
		f.Face(13).Draw(c, short, geom.Point{X: 20, Y: 40}, gfx.Hex(0xededef))
	}
}

func BenchmarkDrawBoldWarm(b *testing.B) {
	c := gfx.NewCanvas(2400, 1600, 2)
	fc := Fallback().Bold(13)
	fc.Draw(c, short, geom.Point{X: 20, Y: 40}, gfx.Hex(0xededef))
	for b.Loop() {
		fc.Draw(c, short, geom.Point{X: 20, Y: 40}, gfx.Hex(0xededef))
	}
}

func BenchmarkDrawListWarm(b *testing.B) {
	c := gfx.NewCanvas(2400, 1600, 2)
	title, meta := Fallback().Face(13), Fallback().Face(11)
	for i := range 14 {
		title.Draw(c, short, geom.Point{X: 260, Y: float32(80 + i*56)}, gfx.Hex(0xededef))
		meta.Draw(c, "acme/render #482 · mira", geom.Point{X: 260, Y: float32(98 + i*56)}, gfx.Hex(0xa1a1a8))
	}
	for b.Loop() {
		for i := range 14 {
			title.Draw(c, short, geom.Point{X: 260, Y: float32(80 + i*56)}, gfx.Hex(0xededef))
			meta.Draw(c, "acme/render #482 · mira", geom.Point{X: 260, Y: float32(98 + i*56)}, gfx.Hex(0xa1a1a8))
		}
	}
	reportGlyphs(b, 14*(utf8.RuneCountInString(short)+utf8.RuneCountInString("acme/render #482 · mira")))
}

func BenchmarkDrawParagraphWarm(b *testing.B) {
	c := gfx.NewCanvas(2400, 1600, 2)
	fc := Fallback().Face(13)
	lines := fc.Wrap(paragraph, 520)
	draw := func() {
		for i, l := range lines {
			fc.Draw(c, l, geom.Point{X: 40, Y: float32(60 + i*19)}, gfx.Hex(0xededef))
		}
	}
	draw()
	runes := 0
	for _, l := range lines {
		runes += utf8.RuneCountInString(l)
	}
	for b.Loop() {
		draw()
	}
	reportGlyphs(b, runes)
}

func BenchmarkWrapParagraph(b *testing.B) {
	fc := Fallback().Face(13)
	for b.Loop() {
		sinkLines = fc.wrap(paragraph, 360)
	}
}

func BenchmarkWrapPreLog(b *testing.B) {
	fc := FallbackMono().Face(11.5)
	log := strings.Repeat("FAIL    acme/render/text    0.188s --- FAIL: TestFallbackGlyphs (0.03s) glyph missing from fallback mask cache\n", 40)
	for b.Loop() {
		sinkLines = fc.wrapPre(log, 520)
	}
}

func BenchmarkWrapCached(b *testing.B) {
	fc := Fallback().Face(13)
	for b.Loop() {
		sinkLines = fc.Wrap(paragraph, 360)
	}
}

func BenchmarkTruncate(b *testing.B) {
	fc := Fallback().Face(13)
	for b.Loop() {
		sinkString = fc.Truncate(paragraph, 200, "…")
	}
}

func benchmarkBoundary(b *testing.B, s string) {
	rs := []rune(s)
	b.SetBytes(int64(len(rs)))
	for b.Loop() {
		n := 0
		for i := 0; i <= len(rs); i++ {
			if Boundary(rs, i) {
				n++
			}
		}
		sinkInt = n
	}
}

func BenchmarkBoundaryLatin(b *testing.B) { benchmarkBoundary(b, paragraph) }

func BenchmarkBoundaryMixed(b *testing.B) {
	benchmarkBoundary(b, "Hello 👩‍💻 world 🇯🇵🇺🇸 नमस्ते क्षत्रिय 한국어 กำลัง ｶﾞ é̈ 1️⃣ ❤️ done.")
}
