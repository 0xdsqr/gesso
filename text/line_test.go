//lint:file-ignore ST1018 the joiners are part of the samples

package text

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/0xdsqr/gesso/internal/opentype"
)

// samples has text that needs shaping, and some that does not.
var samples = []string{
	"The quick brown fox, AVATAR To Wa 12:30 A:B",
	"office cafe\u0301 fi\u200Cfi",
	"שלום עולם",
	"abc שלום def (אבג) 123",
	"مرحبا بالعالم 123 abc",
	"السَّلَامُ عَلَيْكُمْ",
	"हिन्दी क्षत्रिय कर्म",
	"বাংলা ਪੰਜਾਬੀ ગુજરાતી தமிழ் తెలుగు ಕನ್ನಡ മലയാളം",
	"น้ำ ที่ ผู้ใหญ่",
	"日本語 か\u3099 한국어 \u1112\u1161\u11AB",
	"👩‍👩‍👧 👍🏽 🇺🇸 ❤️ x",
	"tab\tשלום\tend",
	"\u202Eabc\u202C \x00\x01 \xff\xfe",
	"",
}

// A string that needs no shaping comes out the same either way.
func TestLineMatchesWalk(t *testing.T) {
	for _, f := range []*Font{SystemUI(), SystemMono(), Fallback()} {
		for _, fc := range []*Face{f.Face(13), f.Bold(16.5)} {
			for _, s := range []string{
				"The quick brown fox AVATAR To Wa", "a\tb\t\tc", "Ünïcödé Việt", "日本語 text 한국어",
				"Привет, мир", "👍🏽🇺🇸 ok 😀", "…—“quoted”", "a\r\x01b",
			} {
				if strings.Contains(s, "😀") && fc.emoji() == nil {
					if fc.plain(s) {
						t.Errorf("%s: %q is plain without its pictures", f.Name(), s)
					}
					continue
				}
				if !fc.plain(s) {
					t.Errorf("%s: %q is not plain", f.Name(), s)
					continue
				}
				for _, scale := range []float32{1, 2, 1.7} {
					ppem := toFixed(fc.size * scale)
					var want []lineGlyph
					var at []float32
					w := fc.walk(s, ppem, func(_ int, f *Face, g opentype.GlyphID, x float32) bool {
						if g != 0 {
							want = append(want, lineGlyph{face: f, id: g, x: toFixed(x)})
						}
						at = append(at, x)
						return true
					})
					at = append(at, w)
					l := fc.shapeLine(s, ppem)
					// A walk rounds a glyph's width and its kerning one by one.
					if !slices.EqualFunc(l.glyphs, want, func(a, b lineGlyph) bool {
						return a.face == b.face && a.id == b.id && a.y == b.y && a.x-b.x <= 4 && b.x-a.x <= 4
					}) {
						t.Errorf("%s: %q: the glyphs differ", f.Name(), s)
					}
					if got := l.carets(nil); !slices.EqualFunc(got, at, func(a, b float32) bool { return a-b < 0.07 && b-a < 0.07 }) {
						t.Errorf("%s: %q: carets %v, want %v", f.Name(), s, got, at)
					}
				}
			}
		}
	}
}

func checkLine(t *testing.T, fc *Face, s string) {
	t.Helper()
	n := utf8.RuneCountInString(s)
	w := fc.Measure(s)
	carets, adv := fc.Carets(s, nil), fc.Advances(s, nil)
	if len(carets) != n+1 || len(adv) != n+1 {
		t.Fatalf("%q: %d carets and %d advances for %d runes", s, len(carets), len(adv), n)
	}
	if !slices.IsSorted(adv) || adv[0] != 0 {
		t.Errorf("%q: advances %v go down", s, adv)
	}
	if d := adv[n] - w; d > 0.01 || d < -0.01 {
		t.Errorf("%q: the characters are %v wide and the line %v", s, adv[n], w)
	}
	for _, x := range carets {
		if x < 0 || x > w+0.01 {
			t.Errorf("%q: a caret at %v is outside the line, which is %v wide", s, x, w)
		}
	}
	all := fc.Spans(s, 0, n, nil)
	// Spans always shapes, even plain text, which then comes out slightly
	// different: TestLineMatchesWalk.
	if fc.plain(s) {
		w = fromFixed(fc.line(s, toFixed(fc.size)).width)
	}
	if w > 0 && (len(all) != 1 || all[0].X0 != 0 || all[0].X1 != w) {
		t.Errorf("%q: all of it is at %v, not 0 to %v", s, all, w)
	}
	lines := fc.WrapPre(s, max(w/3, 1))
	if got := joined(lines); got != joined([]string{s}) {
		t.Errorf("%q: wrapped into %q", s, lines)
	}
	fc.Wrap(s, w/2)
	fc.Truncate(s, w/2, "…")
}

func joined(lines []string) (s string) {
	for _, l := range lines {
		s += noBreaks(l)
	}
	// The marks that lines may be given.
	return strings.NewReplacer("\u200E", "", "\u200F", "").Replace(s)
}

func noBreaks(s string) string {
	b := []byte{}
	for i := range len(s) {
		if s[i] != '\n' && s[i] != '\r' {
			b = append(b, s[i])
		}
	}
	return string(b)
}

func TestLines(t *testing.T) {
	fc := SystemUI().Face(14)
	for _, s := range samples {
		checkLine(t, fc, s)
	}
	// Any characters at all, mixed up.
	var pool []rune
	for _, s := range samples {
		pool = append(pool, []rune(s)...)
	}
	r := rand.New(rand.NewPCG(1, 2))
	for range 3000 {
		rs := make([]rune, r.IntN(20))
		for i := range rs {
			rs[i] = pool[r.IntN(len(pool))]
		}
		checkLine(t, fc, string(rs))
	}
}

func needs(t *testing.T, fc *Face, r rune) {
	t.Helper()
	if f, g := fc.lookup(r); g == 0 || f.font.ot.Glyph(r) == 0 {
		t.Skipf("no font on this system has %c", r)
	}
}

func TestRightToLeftText(t *testing.T) {
	fc := SystemUI().Face(20)
	needs(t, fc, 'ש')
	const s = "ab אבג c"
	c := fc.Carets(s, nil)
	if !(c[0] < c[1] && c[1] < c[2] && c[2] < c[3]) {
		t.Errorf("Latin carets go down: %v", c)
	}
	if !(c[3] > c[4] && c[4] > c[5]) {
		t.Errorf("Hebrew carets do not: %v", c)
	}
	// One letter on each side of where the directions meet.
	if got := fc.Spans(s, 1, 4, nil); len(got) != 2 || got[0].X1 >= got[1].X0 {
		t.Errorf("spans %v, want two apart", got)
	}
	if got := fc.Spans(s, 3, 6, nil); len(got) != 1 || got[0].X1 != c[3] {
		t.Errorf("the Hebrew word is at %v, want one place that ends at %v", got, c[3])
	}
	for _, q := range []struct {
		s           string
		some, whole bool
	}{{"abc", false, false}, {"日本", false, false}, {"אב", true, true}, {"1 אב c", true, true}, {"c אב", true, false}} {
		if some, whole := RightToLeft(q.s); some != q.some || whole != q.whole {
			t.Errorf("RightToLeft(%q) is %v, %v", q.s, some, whole)
		}
	}
}

// Lines go in the direction of their paragraph, whatever they start with.
func TestWrapKeepsDirection(t *testing.T) {
	fc := SystemUI().Face(20)
	needs(t, fc, 'ש')
	for _, s := range []string{"שלום latin עולם latin again", "latin שלום word עולם"} {
		_, want := RightToLeft(s)
		for _, l := range append(fc.Wrap(s, fc.Measure("latin aga")), fc.Truncate(s, fc.Measure(s)*0.8, "…")) {
			if _, whole := RightToLeft(l); whole != want {
				t.Errorf("%q: the line %q runs the other way", s, l)
			}
		}
	}
}

func TestShapedText(t *testing.T) {
	fc := SystemUI().Face(20)
	needs(t, fc, 'ب')
	apart := fc.Measure("ب") * 3
	if w := fc.Measure("ببب"); w >= apart {
		t.Errorf("three joined letters are %v wide, and apart %v", w, apart)
	}
	if w := fc.Measure("cafe\u0301"); w != fc.Measure("café") {
		t.Errorf("an accent apart from its letter makes it %v wide, not %v", w, fc.Measure("café"))
	}
	if n := len(fc.line("\u1112\u1161\u11AB", 640).glyphs); n != 1 {
		t.Errorf("a syllable spelt out in jamo is %d glyphs", n)
	}
}

func FuzzLine(f *testing.F) {
	for _, s := range samples {
		f.Add(s)
	}
	fc := SystemUI().Face(14)
	f.Fuzz(func(t *testing.T, s string) {
		if len(s) < 200 {
			checkLine(t, fc, s)
		}
	})
}

func BenchmarkShapeArabic(b *testing.B) {
	fc := SystemUI().Face(14)
	b.ReportAllocs()
	for b.Loop() {
		fc.shapeLine("مرحبا بالعالم 123 abc", toFixed(14))
	}
}

func BenchmarkPlain(b *testing.B) {
	fc := SystemUI().Face(14)
	for b.Loop() {
		fc.plain("The quick brown fox jumps over the lazy dog")
	}
}
