package text

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/internal/plainfont"
)

func face(t *testing.T) *Face {
	t.Helper()
	f, err := Parse(plainfont.Regular(), "plain")
	if err != nil {
		t.Fatal(err)
	}
	return f.Face(13)
}

func TestParse(t *testing.T) {
	f, err := Parse(plainfont.Regular(), "Go")
	if err != nil {
		t.Fatal(err)
	}
	if f.Name() != "Go" {
		t.Errorf("Name = %q", f.Name())
	}
	if a, b := f.Face(12), f.Face(12); a != b || a == f.Bold(12) || a == f.Face(13) {
		t.Error("faces are not cached per size and weight")
	}
	if _, err := Parse([]byte("not a font"), "junk"); err == nil || !strings.Contains(err.Error(), "junk") {
		t.Errorf("Parse(junk) error = %v, want one naming the font", err)
	}
}

func TestLoadAndClose(t *testing.T) {
	path := filepath.Join(t.TempDir(), "go.ttf")
	if err := os.WriteFile(path, plainfont.Regular(), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if w := f.Face(13).Measure("hello"); w <= 0 {
		t.Errorf("Measure on loaded font = %v", w)
	}
	if err := f.Close(); err != nil {
		t.Errorf("Close: %v", err)
	}
	if _, err := Load(filepath.Join(t.TempDir(), "missing.ttf")); err == nil {
		t.Error("loading a missing file succeeded")
	}
}

func TestSharedFontsCloseIsNoop(t *testing.T) {
	f := Fallback()
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if f.Face(13).Measure("still works") <= 0 {
		t.Error("closing a shared font broke it")
	}
	if Fallback() != f || FallbackMono() == f {
		t.Error("shared fonts are not shared")
	}
}

func TestMetrics(t *testing.T) {
	fc := face(t)
	m := fc.Metrics()
	if fc.Size() != 13 || m.Ascent <= 0 || m.Descent <= 0 || m.LineHeight < m.Ascent+m.Descent-0.01 {
		t.Errorf("Size %v Metrics %+v", fc.Size(), m)
	}
}

func TestMeasure(t *testing.T) {
	fc := face(t)
	if fc.Measure("") != 0 {
		t.Error("empty string has width")
	}
	a, ab := fc.Measure("a"), fc.Measure("ab")
	if a <= 0 || ab <= a {
		t.Errorf("Measure a=%v ab=%v", a, ab)
	}
	if fc.Measure("ab") != ab {
		t.Error("cached width differs")
	}
	if b := face(t).Measure("ab"); fc.font.Bold(13).Measure("ab") <= b {
		t.Error("bold is not wider")
	}
}

func TestCarets(t *testing.T) {
	fc := face(t)
	for _, s := range []string{"", "hello", "héllo wörld", "áb"} {
		cs := fc.Carets(s, nil)
		if len(cs) != utf8.RuneCountInString(s)+1 {
			t.Errorf("%q: %d carets for %d runes", s, len(cs), utf8.RuneCountInString(s))
			continue
		}
		if cs[0] != 0 || cs[len(cs)-1] != fc.Measure(s) {
			t.Errorf("%q: carets run %v..%v, want 0..%v", s, cs[0], cs[len(cs)-1], fc.Measure(s))
		}
		for i := 1; i < len(cs); i++ {
			if cs[i] < cs[i-1] {
				t.Errorf("%q: carets go backwards at %d: %v", s, i, cs)
			}
		}
	}
	buf := make([]float32, 0, 64)
	if got := fc.Carets("abc", buf); &got[0] != &buf[:1][0] {
		t.Error("Carets did not reuse dst")
	}
}

func TestWrap(t *testing.T) {
	fc := face(t)
	s := "the quick brown fox jumps over the lazy dog"
	width := fc.Measure("the quick brown")
	lines := fc.Wrap(s, width)
	if len(lines) < 3 {
		t.Fatalf("Wrap gave %d lines: %q", len(lines), lines)
	}
	for _, l := range lines {
		if fc.Measure(l) > width {
			t.Errorf("line %q is %v wide, over %v", l, fc.Measure(l), width)
		}
	}
	if got := strings.Join(lines, " "); got != s {
		t.Errorf("rejoined = %q", got)
	}

	if got := fc.Wrap("a  b\n\nc", 1000); len(got) != 3 || got[0] != "a b" || got[1] != "" || got[2] != "c" {
		t.Errorf("Wrap kept spaces or lost blank lines: %q", got)
	}

	long := strings.Repeat("x", 40)
	for _, l := range fc.Wrap(long, fc.Measure("xxxx")) {
		if fc.Measure(l) > fc.Measure("xxxx") {
			t.Errorf("long word line %q too wide", l)
		}
	}
}

func TestWrapPre(t *testing.T) {
	fc := face(t)
	lines := fc.WrapPre("  indented\nline two", 1000)
	if len(lines) != 2 || lines[0] != "  indented" {
		t.Errorf("WrapPre = %q", lines)
	}
	narrow := fc.WrapPre("abcdefghij", fc.Measure("abc"))
	if strings.Join(narrow, "") != "abcdefghij" || len(narrow) < 3 {
		t.Errorf("WrapPre narrow = %q", narrow)
	}
}

func TestTruncate(t *testing.T) {
	fc := face(t)
	s := "a fairly long label"
	if got := fc.Truncate(s, 1000, "…"); got != s {
		t.Errorf("fitting text changed to %q", got)
	}
	w := fc.Measure("a fairly")
	got := fc.Truncate(s, w, "…")
	if !strings.HasSuffix(got, "…") || fc.Measure(got) > w || !strings.HasPrefix(s, strings.TrimSuffix(got, "…")) {
		t.Errorf("Truncate = %q (%v wide, limit %v)", got, fc.Measure(got), w)
	}
	if got2 := fc.Truncate(s, w, "..."); !strings.HasSuffix(got2, "...") {
		t.Errorf("a different ellipsis reused the cached result: %q", got2)
	}
	if got := fc.Truncate(s, 1, "…"); got != "" {
		t.Errorf("no room for the ellipsis gave %q", got)
	}
}

func TestDraw(t *testing.T) {
	fc := face(t)
	c := gfx.NewCanvas(100, 30, 1)
	c.Clear(gfx.Hex(0xffffff))
	fc.Draw(c, "Hi", geom.Point{X: 2, Y: 20}, gfx.Hex(0x000000))
	dark := 0
	for i := 0; i < len(c.Pix); i += 4 {
		if c.Pix[i] < 128 {
			dark++
		}
	}
	if dark < 10 {
		t.Errorf("drawing text darkened only %d pixels", dark)
	}
	right := 0
	for y := range 30 {
		for x := 40; x < 100; x++ {
			if c.Pix[y*c.Stride+x*4] < 250 {
				right++
			}
		}
	}
	if right != 0 {
		t.Errorf("%d pixels drawn past the text", right)
	}
}

// readable reports whether any of the font files with kind in their name is
// there to be used.
func readable(paths []string, kind string) bool {
	for _, p := range paths {
		if f, err := os.Open(p); err == nil {
			_ = f.Close()
			if strings.Contains(p, kind) {
				return true
			}
		}
	}
	return false
}

// TestFallbackFontsLoad catches a font that is there but that gesso cannot
// use, which would only show as characters missing.
func TestFallbackFontsLoad(t *testing.T) {
	for i, p := range fallbackPaths {
		if readable([]string{p}, "") && fallbackFont(i) == nil {
			_, err := Load(p)
			t.Errorf("%s: %v", p, err)
		}
	}
}

func TestSystemFontFallback(t *testing.T) {
	fc := SystemUI().Face(13)
	if !readable(fallbackPaths, "") {
		t.Skip("no system fallback fonts on this machine")
	}
	cjk := fc.Measure("日本語")
	if cjk <= fc.Measure("") || cjk < 3*fc.Size()*0.8 {
		t.Errorf("CJK width %v: characters missing from the UI font are not falling back", cjk)
	}
	c := gfx.NewCanvas(80, 30, 1)
	c.Clear(gfx.Hex(0xffffff))
	fc.Draw(c, "日本", geom.Point{X: 2, Y: 20}, gfx.Hex(0x000000))
	if darkPixels(c) < 20 {
		t.Error("CJK text drew nothing")
	}
}

func TestEmoji(t *testing.T) {
	fc := SystemUI().Face(16)
	if !readable(fallbackPaths, "Emoji") {
		t.Skip("no colour emoji font on this machine")
	}
	if fc.emoji() == nil {
		t.Fatal("the system's emoji font was not loaded")
	}
	for _, s := range []string{"😀", "👍🏽", "🇯🇵", "👩‍💻", "1️⃣", "❤️"} {
		cs := fc.Carets(s, nil)
		if cs[len(cs)-1] <= 0 || cs[len(cs)-1] > 2*fc.Size() {
			t.Errorf("%q measures %v; want one emoji wide", s, cs[len(cs)-1])
		}
		for i := 1; i < len(cs)-1; i++ {
			if cs[i] != cs[0] {
				t.Errorf("%q: caret inside the cluster at %v, want all at the start", s, cs[i])
			}
		}
		c := gfx.NewCanvas(40, 40, 2)
		c.Clear(gfx.Hex(0xffffff))
		fc.Draw(c, s, geom.Point{X: 1, Y: 16}, gfx.Hex(0x000000))
		coloured := 0
		for i := 0; i < len(c.Pix); i += 4 {
			r, g, b := int(c.Pix[i]), int(c.Pix[i+1]), int(c.Pix[i+2])
			if max(r, g, b)-min(r, g, b) > 40 {
				coloured++
			}
		}
		if coloured < 10 {
			t.Errorf("%q drew %d coloured pixels", s, coloured)
		}
	}
}

func darkPixels(c *gfx.Canvas) int {
	n := 0
	for i := 0; i < len(c.Pix); i += 4 {
		if c.Pix[i] < 128 {
			n++
		}
	}
	return n
}

func TestBoundary(t *testing.T) {
	for _, c := range []struct {
		s     string
		stops []int
	}{
		{"abc", []int{0, 1, 2, 3}},
		{"naïve", []int{0, 1, 2, 4, 5, 6}},
		{"👍🏽!", []int{0, 2, 3}},
		{"👩‍💻x", []int{0, 3, 4}},
		{"🇯🇵🇺🇸", []int{0, 2, 4}},
		{"🇯🇵🇺", []int{0, 2, 3}},
		{"1️⃣", []int{0, 3}},
		{"❤️a", []int{0, 2, 3}},
	} {
		rs := []rune(c.s)
		var got []int
		for i := 0; i <= len(rs); i++ {
			if Boundary(rs, i) {
				got = append(got, i)
			}
		}
		if fmt.Sprint(got) != fmt.Sprint(c.stops) {
			t.Errorf("%q: boundaries %v, want %v", c.s, got, c.stops)
		}
		byteStops := 0
		for i := range c.s {
			if boundaryAt(c.s, i) {
				byteStops++
			}
		}
		if byteStops+1 != len(c.stops) {
			t.Errorf("%q: boundaryAt found %d, Boundary %d", c.s, byteStops+1, len(c.stops))
		}
	}
}

func TestTruncateKeepsClustersWhole(t *testing.T) {
	fc := SystemUI().Face(13)
	s := "ab👨‍👩‍👧cd éf"
	for w := float32(1); w < fc.Measure(s); w++ {
		got := strings.TrimSuffix(fc.Truncate(s, w, "…"), "…")
		if got == "" {
			continue
		}
		if !boundaryAt(s, len(got)) {
			t.Fatalf("width %v cut a character: %q", w, got)
		}
	}
	for _, l := range fc.WrapPre("👨‍👩‍👧👨‍👩‍👧👨‍👩‍👧", 10) {
		if strings.HasPrefix(l, "\u200d") || strings.HasSuffix(l, "\u200d") {
			t.Errorf("WrapPre split a joined emoji: %q", l)
		}
	}
}

func TestWrapNoBlankTail(t *testing.T) {
	fc := SystemUI().Face(13)
	for _, s := range []string{"🇺🇸", "字", "áb́", "x"} {
		for _, lines := range [][]string{fc.Wrap(s, 1), fc.WrapPre(s, 1)} {
			for i, l := range lines {
				if l == "" {
					t.Errorf("%q wrapped at width 1 to %q: blank line %d", s, lines, i)
				}
			}
		}
	}
	if got := []rune("a\ń"); !Boundary(got, 2) {
		t.Error("no boundary after a newline")
	}
}

func TestControlCharacters(t *testing.T) {
	fc := face(t)
	for _, s := range []string{"\r", "\x00", "\x01", "\x7f", "\u0085", "\n"} {
		if w := fc.Measure(s); w != 0 {
			t.Errorf("%q measures %v, want 0", s, w)
		}
	}
	if a, b := fc.Measure("a\rb"), fc.Measure("ab"); a != b {
		t.Errorf("a carriage return changed the width from %v to %v", b, a)
	}
	c := gfx.NewCanvas(60, 30, 1)
	c.Clear(gfx.Hex(0xffffff))
	fc.Draw(c, "\t\r\x01\x7f", geom.Point{X: 2, Y: 20}, gfx.Hex(0x000000))
	if n := darkPixels(c); n != 0 {
		t.Errorf("control characters drew %d pixels", n)
	}
}

func TestTabs(t *testing.T) {
	fc := face(t)
	tab := 4 * fc.Measure(" ")
	if got := fc.Measure("\t"); got != tab {
		t.Errorf("a tab measures %v, want four spaces, %v", got, tab)
	}
	if got := fc.Measure("\t\t"); got != 2*tab {
		t.Errorf("two tabs measure %v, want %v", got, 2*tab)
	}
	// A tab after text goes to the next stop, not a fixed distance on.
	x := fc.Measure("x")
	if got := fc.Measure("x\t"); got != tab || x >= tab {
		t.Errorf("x then a tab measures %v, want %v", got, tab)
	}
	cs := fc.Carets("a\tb", nil)
	if len(cs) != 4 || cs[1] != fc.Measure("a") || cs[2] != tab || cs[3] != tab+fc.Measure("b") || cs[3] != fc.Measure("a\tb") {
		t.Errorf("carets of a, tab, b = %v (tab %v)", cs, tab)
	}
	if got := fc.WrapPre("\tx", 1000); len(got) != 1 || got[0] != "\tx" {
		t.Errorf("WrapPre dropped a tab: %q", got)
	}
	if got := fc.Wrap("a\tb", 1000); len(got) != 1 || got[0] != "a b" {
		t.Errorf("Wrap with a tab = %q, want one line \"a b\"", got)
	}
}

func TestWrapLineEndings(t *testing.T) {
	fc := face(t)
	if got := fc.WrapPre("line one\r\nline two\r\n", 1000); fmt.Sprint(got) != fmt.Sprint([]string{"line one", "line two", ""}) {
		t.Errorf("WrapPre CRLF = %q", got)
	}
	if got := fc.Wrap("one\r\ntwo", 1000); fmt.Sprint(got) != fmt.Sprint([]string{"one", "two"}) {
		t.Errorf("Wrap CRLF = %q", got)
	}
}

func TestWrapKeepsNoBreakSpaces(t *testing.T) {
	fc := face(t)
	s := "price 100\u00a0km total"
	lines := fc.Wrap(s, fc.Measure("price 100")+1)
	found := false
	for _, l := range lines {
		if strings.Contains(l, "100\u00a0km") {
			found = true
		}
	}
	if !found {
		t.Errorf("Wrap broke at a no-break space: %q", lines)
	}
}
