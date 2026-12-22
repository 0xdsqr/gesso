package text

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/0xdsqr/gesso/internal/opentype"
)

func (t *sbixTable) sequences(f *Font) map[string]opentype.GlyphID {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.seqs != nil {
		return t.seqs
	}
	t.seqs = map[string]opentype.GlyphID{}
	f.ot.CustomNames(func(g opentype.GlyphID, name string) bool {
		if !strings.HasPrefix(name, "u") {
			return true
		}
		head, suffix, _ := strings.Cut(name, ".")
		codes := strings.Split(head, "_")
		ok := true
		for k, c := range codes {
			c = strings.TrimPrefix(c, "u")
			if _, err := strconv.ParseUint(c, 16, 32); err != nil {
				ok = false
				break
			}
			codes[k] = strings.ToUpper(c)
		}
		if !ok {
			return true
		}
		key := strings.Join(codes, "_")
		if suffix != "" {
			key += "." + suffix
		}
		t.seqs[key] = g
		return true
	})
	return t.seqs
}

func clusterStart(s string, r rune, size int) bool {
	if regional(r) {
		return true
	}
	if size >= len(s) {
		return false
	}
	n := s[size:]
	switch {
	case len(n) >= 3 && n[0] == 0xEF && n[1] == 0xB8 && n[2] == 0x8F:
		return true
	case len(n) >= 3 && n[0] == 0xE2 && (n[1] == 0x80 && n[2] == 0x8D || n[1] == 0x83 && n[2] == 0xA3):
		return true
	case len(n) >= 4 && n[0] == 0xF3 && n[1] == 0xA0: // the tags of a flag
		return true
	case len(n) >= 4 && n[0] == 0xF0 && n[1] == 0x9F && n[2] == 0x8F && n[3] >= 0xBB && n[3] <= 0xBF:
		return true
	}
	return false
}

func regional(r rune) bool { return r >= 0x1F1E6 && r <= 0x1F1FF }

func tone(r rune) bool { return r >= 0x1F3FB && r <= 0x1F3FF }

func (fc *Face) emoji() *Face {
	// The font is listed last, and there is no need to load the others.
	for i := len(fallbackPaths) - 1; i >= 0; i-- {
		if f := fallbackFont(i); f != nil && f.color != nil {
			return fc.sub(i, f)
		}
	}
	return nil
}

// emojiRef is the picture for a sequence of characters. A couple is in two
// halves, drawn in the same place.
type emojiRef struct {
	left, right opentype.GlyphID
}

const maxCachedEmoji = 1024

// cluster looks at the emoji sequence s begins with, and returns its picture
// and how many bytes it takes. That is 0 if there is no one picture for it.
func (fc *Face) cluster(s string) (*Face, emojiRef, int) {
	if fc.font.fallback {
		return nil, emojiRef{}, 0
	}
	n := sequenceLen(s)
	ref, ok := fc.emojis[s[:n]]
	if !ok {
		if e := fc.emoji(); e != nil {
			ref = findEmoji(e.font, s[:n])
		}
		if len(fc.emojis) >= maxCachedEmoji || fc.emojis == nil {
			fc.emojis = map[string]emojiRef{}
		}
		fc.emojis[s[:n]] = ref
	}
	if ref.left == 0 {
		return nil, ref, 0
	}
	return fc.emoji(), ref, n
}

const (
	joiner  = 0x200D
	picture = 0xFE0F // asks for the character before as an emoji
	keycap  = 0x20E3
)

// sequenceLen returns the length of the emoji sequence s begins with.
func sequenceLen(s string) int {
	first, n := utf8.DecodeRuneInString(s)
	if regional(first) {
		if r, m := utf8.DecodeRuneInString(s[n:]); regional(r) {
			n += m
		}
		return n
	}
	for n < len(s) {
		r, m := utf8.DecodeRuneInString(s[n:])
		switch {
		case r == picture, r == keycap, tone(r), r >= 0xE0020 && r <= 0xE007F:
		case r == joiner:
			c, k := utf8.DecodeRuneInString(s[n+m:])
			if c == utf8.RuneError {
				return n
			}
			m += k
		default:
			return n
		}
		n += m
	}
	return n
}

const (
	man, woman, person = 0x1F468, 0x1F469, 0x1F9D1
	boy, girl, child   = 0x1F466, 0x1F467, 0x1F9D2
	family             = 0x1F46A
	heart, kiss, hands = 0x2764, 0x1F48B, 0x1F91D
)

func adult(r rune) bool { return r == man || r == woman || r == person }

// findEmoji finds the picture of a sequence by its name in the font, which
// follows rules of Apple's: the characters, then the skin tones from 1 to 5 or
// 0 for none, then M or W for a gender that is written as a sign.
func findEmoji(f *Font, s string) (ref emojiRef) {
	names := f.color.sequences(f)
	var codes []rune
	tones, signs, forced := "", "", false
	last := rune(0)
	for _, r := range s {
		switch {
		case r == picture:
			forced = true
		case tone(r):
			tones += toneName(r)
		case r == joiner:
		case last == joiner && r == 0x2640:
			signs += ".W"
		case last == joiner && r == 0x2642:
			signs += ".M"
		case signs != "":
			signs += ".u" + hex(r)
		default:
			codes = append(codes, r)
		}
		last = r
	}
	if len(codes) == 1 && tones == "" && signs == "" && !forced {
		return ref
	}
	try := func(name string) bool {
		if ref.left == 0 {
			ref.left = names[name]
		}
		return ref.left != 0
	}
	halves := func(a, b string) {
		if l, r := names[a+".L"], names[b+".R"]; ref.left == 0 && l != 0 && r != 0 {
			ref = emojiRef{l, r}
		}
	}
	base := ""
	for i, c := range codes {
		if i > 0 {
			base += "_"
		}
		base += hex(c)
	}
	if tones != "" {
		try(base + "." + tones + signs)
		if len(codes) == 1 && signs == "" {
			// Two people holding hands who are one character.
			if p, ok := map[rune][2]rune{0x1F46B: {woman, man}, 0x1F46C: {man, man}, 0x1F46D: {woman, woman}}[codes[0]]; ok {
				try(hex(p[0]) + "_" + hex(hands) + "_" + hex(p[1]) + "." + tones + tones)
			}
		}
	} else {
		try(base + ".0" + signs)
		try(base + signs)
		try(base + ".66")
	}
	if ref.left != 0 {
		return ref
	}
	if t := toneOf(s); len(t) == 2 {
		n := len(codes)
		a, b := hex(codes[0])+"."+t[0], hex(codes[n-1])+"."+t[1]
		switch {
		case n == 4 && codes[1] == heart && codes[2] == kiss, n == 3 && codes[1] == heart:
			with := ".u" + hex(codes[n-2])
			halves(a+with, b+with)
		case n == 3 && codes[1] == hands && t[0] == "0" && t[1] == "0":
			switch {
			case codes[0] == woman && codes[2] == woman:
				try("1F46D")
			case codes[0] == man && codes[2] == man:
				try("1F46C")
			default:
				try("1F46B")
			}
		case n == 3 && codes[1] == hands, n == 2:
			halves(a, b)
		}
	}
	if tones == "" && signs == "" && ref.left == 0 {
		adults, children := 0, 0
		for _, c := range codes {
			switch {
			case adult(c) && children == 0:
				adults++
			case c == boy || c == girl || c == child:
				children++
			default:
				return ref
			}
		}
		// The font has one picture for all families of a size.
		switch [2]int{adults, children} {
		case [2]int{2, 1}:
			try(hex(family))
		case [2]int{1, 1}:
			try("1F9D1_1F9D2")
		case [2]int{1, 2}:
			try("1F9D1_1F9D2_1F9D2")
		case [2]int{2, 2}:
			try("1F9D1_1F9D1_1F9D2_1F9D2")
		}
	}
	if forced && len(codes) == 1 && signs == "" {
		try(base)
		if ref.left == 0 {
			ref.left = f.ot.Glyph(codes[0])
		}
	}
	return ref
}

// toneOf returns the skin tones of the first and last of the people or hands in
// a sequence.
func toneOf(s string) (t []string) {
	for _, r := range s {
		switch {
		case tone(r) && len(t) > 0:
			t[len(t)-1] = toneName(r)
		case r != joiner && r != picture && r != heart && r != kiss && r != hands:
			t = append(t, "0")
		}
	}
	return t
}

func toneName(r rune) string { return strconv.Itoa(int(r - 0x1F3FB + 1)) }

func hex(r rune) string {
	h := strings.ToUpper(strconv.FormatInt(int64(r), 16))
	return strings.Repeat("0", max(4-len(h), 0)) + h
}
