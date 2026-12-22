//lint:file-ignore ST1018 the joiners are part of the samples

package text

import (
	"strings"
	"testing"

	"github.com/0xdsqr/gesso/internal/opentype"
)

// The pictures macOS picks for the same sequences.
func TestEmojiSequences(t *testing.T) {
	e := SystemUI().Face(14).emoji()
	if e == nil {
		t.Skip("no emoji font")
	}
	names := map[opentype.GlyphID]string{}
	e.font.ot.CustomNames(func(g opentype.GlyphID, name string) bool {
		names[g] = strings.ReplaceAll(name, "u", "")
		return true
	})
	for _, q := range [][2]string{
		{"👩‍👩‍👧", "1F46A"},
		{"👨‍👩‍👧‍👦", "1F9D1_1F9D1_1F9D2_1F9D2"},
		{"👩‍👦", "1F9D1_1F9D2"},
		{"👨‍👧‍👧", "1F9D1_1F9D2_1F9D2"},
		{"🧑‍🧑‍🧒", "1F46A"},
		{"👩‍❤️‍👩", "1F469.0.2764.L 1F469.0.2764.R"},
		{"👨‍❤️‍👩", "1F468.0.2764.L 1F469.0.2764.R"},
		{"👩‍❤️‍💋‍👨", "1F469.0.1F48B.L 1F468.0.1F48B.R"},
		{"👩🏽‍❤️‍💋‍👨🏿", "1F469.3.1F48B.L 1F468.5.1F48B.R"},
		{"🧑🏽‍❤️‍🧑🏿", "1F9D1.3.2764.L 1F9D1.5.2764.R"},
		{"👭🏽", "1F469_1F91D_1F469.33"},
		{"👩🏽‍🤝‍👩🏿", "1F469.3.L 1F469.5.R"},
		{"👩‍🤝‍👨", "1F46B"},
		{"🤝🏽", "1F91D.3"},
		{"🫱🏽‍🫲🏿", "1FAF1.3.L 1FAF2.5.R"},
		{"🏴󠁧󠁢󠁳󠁣󠁴󠁿", "1F3F4_E0067_E0062_E0073_E0063_E0074_E007F"},
		{"🏳️‍🌈", "1F3F3_1F308"},
		{"❤️‍🔥", "2764_1F525"},
		{"👯‍♀️", "1F46F.0.W"},
		{"1️⃣", "0031_20E3"},
		{"🧑‍⚕️", "1F9D1_2695.0"},
		{"👩🏽‍⚕️", "1F469_2695.3"},
		{"🏃🏽‍♀️‍➡️", "1F3C3.3.W.27A1"},
		{"🧔🏽‍♂️", "1F9D4.3.M"},
		{"🙂‍↔️", "1F642_2194"},
		{"©️", "00A9"},
		{"🇺🇸", "1F1FA_1F1F8"},
		{"👩‍👩‍👩", ""},
		{"☺", ""},
	} {
		_, ref, n := SystemUI().Face(14).cluster(q[0])
		got := names[ref.left]
		if ref.right != 0 {
			got += " " + names[ref.right]
		}
		if n == 0 {
			got = ""
		} else if n != len(q[0]) {
			t.Errorf("%s: took %d bytes of %d", q[0], n, len(q[0]))
		}
		if got == "1F46F.W" {
			got = "1F46F.0.W" // its name in older versions of the font
		}
		if got != q[1] {
			t.Errorf("%s is %q, want %q", q[0], got, q[1])
		}
	}
}
