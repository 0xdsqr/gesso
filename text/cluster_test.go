package text

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

// TestBoundaryConformance runs the Unicode test cases for extended grapheme
// clusters through Boundary and boundaryAt.
func TestBoundaryConformance(t *testing.T) {
	failed := 0
	for _, tc := range graphemeBreakTests {
		var rs []rune
		var want []bool
		for _, f := range strings.Fields(tc) {
			switch f {
			case "÷":
				want = append(want, true)
			case "×":
				want = append(want, false)
			default:
				v, err := strconv.ParseUint(f, 16, 32)
				if err != nil {
					t.Fatalf("%q: %v", tc, err)
				}
				rs = append(rs, rune(v))
			}
		}
		s := string(rs)
		at := 0
		for i := 0; i <= len(rs); i++ {
			if got := Boundary(rs, i); got != want[i] {
				t.Errorf("%s: Boundary at %d = %v", tc, i, got)
				failed++
			}
			if got := boundaryAt(s, at); got != want[i] {
				t.Errorf("%s: boundaryAt byte %d = %v", tc, at, got)
				failed++
			}
			if i < len(rs) {
				at += utf8.RuneLen(rs[i])
			}
		}
		if failed > 20 {
			t.Fatal("too many failures")
		}
	}
}

func TestBoundaryClusters(t *testing.T) {
	for _, c := range []struct {
		name, s string
		want    []string
	}{
		{"CRLF", "a\r\nb", []string{"a", "\r\n", "b"}},
		{"Hangul jamo", "\u1112\u1161\u11ab\u1100\u1173\u11af", []string{"\u1112\u1161\u11ab", "\u1100\u1173\u11af"}},
		{"Hangul LV+T", "\uac00\u11a8\uac01\u11a8", []string{"\uac00\u11a8", "\uac01\u11a8"}},
		{"Thai sara am", "\u0e01\u0e33", []string{"\u0e01\u0e33"}},
		{"Devanagari spacing mark", "\u0915\u093f", []string{"\u0915\u093f"}},
		{"Devanagari conjunct", "\u0915\u094d\u0937", []string{"\u0915\u094d\u0937"}},
		{"Prepend", "\u0600\u0661", []string{"\u0600\u0661"}},
		{"halfwidth voiced mark", "\uff76\uff9e", []string{"\uff76\uff9e"}},
		{"ZWJ between letters", "a\u200db", []string{"a\u200d", "b"}},
		{"family", "\U0001f468\u200d\U0001f469\u200d\U0001f467", []string{"\U0001f468\u200d\U0001f469\u200d\U0001f467"}},
		{"three flag letters", "\U0001f1fa\U0001f1f8\U0001f1ec\U0001f1e7\U0001f1eb", []string{"\U0001f1fa\U0001f1f8", "\U0001f1ec\U0001f1e7", "\U0001f1eb"}},
		{"tag flag", "\U0001f3f4\U000e0067\U000e0062\U000e0073\U000e0063\U000e0074\U000e007f", []string{"\U0001f3f4\U000e0067\U000e0062\U000e0073\U000e0063\U000e0074\U000e007f"}},
		{"keycap", "1\ufe0f\u20e3", []string{"1\ufe0f\u20e3"}},
		{"mark after tab", "\t\u0301", []string{"\t", "\u0301"}},
		{"mark after newline", "\n\u0301", []string{"\n", "\u0301"}},
	} {
		rs := []rune(c.s)
		var got []string
		start := 0
		for i := 1; i <= len(rs); i++ {
			if Boundary(rs, i) {
				got = append(got, string(rs[start:i]))
				start = i
			}
		}
		if fmt.Sprintf("%q", got) != fmt.Sprintf("%q", c.want) {
			t.Errorf("%s: clusters %q, want %q", c.name, got, c.want)
		}
	}
}

func TestGraphemePropsLatin(t *testing.T) {
	for r := rune(-1); r < 0x300; r++ {
		want := uint8(gOther)
		switch {
		case r == '\r':
			want = gCR
		case r == '\n':
			want = gLF
		case r >= 0 && (r < 0x20 || r >= 0x7F && r < 0xA0 || r == 0xAD):
			want = gControl
		case r == 0xA9 || r == 0xAE:
			want = gExtPict
		}
		if r < 0 {
			want = gOther
		}
		if got := graphemeProps(r); got != want {
			t.Errorf("U+%04X: props %#x, want %#x", r, got, want)
		}
	}
	if graphemeProps(utf8.MaxRune+1) != gOther || graphemeProps(utf8.RuneError) != gOther {
		t.Error("invalid runes are not Other")
	}
	if graphemeProps(0xAC00) != gLV || graphemeProps(0xAC01) != gLVT || graphemeProps(0xD7A3) != gLVT {
		t.Error("Hangul syllables misclassified")
	}
}
