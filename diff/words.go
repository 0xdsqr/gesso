package diff

import (
	"unicode"
	"unicode/utf8"
)

// Range is the bytes Start to End of a line's text.
type Range struct{ Start, End int }

// minShared is the share of a changed line's non-space text that must be
// unchanged for word highlights to be worth showing; below it the lines are
// simply different and highlighting every word only adds noise.
const minShared = 0.35

// Words compares two versions of a line word by word and returns the ranges
// of a and of b that changed, in order and not touching. Words are runs of
// letters, digits, underscores and combining marks, and runs of spaces;
// punctuation, symbols, emoji and each Chinese, Japanese or Korean
// character are words of their own, so text without spaces between its
// words still compares word by word. Ranges never split a character made
// of several code points, such as an emoji sequence. Changed words
// separated only by spaces are joined into one range. Spaces at the ends of
// ranges, and ranges of nothing but spaces, are left out. Both results are
// nil when the lines have too little in common for the highlights to help.
func Words(a, b string) (ra, rb []Range) {
	ta, tb := tokens(a, nil), tokens(b, nil)
	ids := make(map[string]int32, len(ta)+len(tb))
	id := func(s string, toks []Range) []int32 {
		out := make([]int32, len(toks))
		for i, t := range toks {
			w := s[t.Start:t.End]
			v, ok := ids[w]
			if !ok {
				v = int32(len(ids))
				ids[w] = v
			}
			out[i] = v
		}
		return out
	}
	es := script(id(a, ta), id(b, tb))
	shared := 0
	for _, e := range es {
		if e.Op != Equal {
			continue
		}
		for _, t := range ta[e.A : e.A+e.N] {
			if sp, _ := spaceAt(a, t.Start); !sp {
				shared += utf8.RuneCountInString(a[t.Start:t.End])
			}
		}
	}
	if total := max(solid(a), solid(b)); total > 0 && float32(shared) < minShared*float32(total) {
		return nil, nil
	}
	for _, e := range es {
		switch e.Op {
		case Delete:
			ra = join(a, ra, Range{ta[e.A].Start, ta[e.A+e.N-1].End})
		case Insert:
			rb = join(b, rb, Range{tb[e.B].Start, tb[e.B+e.N-1].End})
		}
	}
	return solidRanges(a, ra), solidRanges(b, rb)
}

// solidRanges trims spaces from the ends of ranges and drops ranges that
// hold only spaces, such as the padding gofmt adds when it realigns a
// block, which are noise to highlight.
func solidRanges(s string, rs []Range) []Range {
	out := rs[:0]
	for _, r := range rs {
		for r.Start < r.End {
			sp, n := spaceAt(s, r.Start)
			if !sp {
				break
			}
			r.Start += n
		}
		for r.End > r.Start {
			sp, n := spaceBefore(s, r.End)
			if !sp {
				break
			}
			r.End -= n
		}
		if r.Start < r.End {
			out = append(out, r)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// join appends r to rs, merging it into the last range when only spaces lie
// between them.
func join(s string, rs []Range, r Range) []Range {
	if n := len(rs) - 1; n >= 0 {
		blank := true
		for i := rs[n].End; i < r.Start; {
			sp, w := spaceAt(s, i)
			if !sp {
				blank = false
				break
			}
			i += w
		}
		if blank {
			rs[n].End = r.End
			return rs
		}
	}
	return append(rs, r)
}

// Classes of the characters words are made of.
const (
	// classWord characters join into runs: letters, digits, underscores.
	classWord = iota
	// classSpace characters join into runs of their own.
	classSpace
	// classOne characters are words on their own: punctuation, symbols,
	// emoji and the ideographs and syllables of Chinese, Japanese and
	// Korean, which are written without spaces between words.
	classOne
)

// tokens appends the words of s to dst.
func tokens(s string, dst []Range) []Range {
	for i := 0; i < len(s); {
		cls, j := cluster(s, i)
		if cls != classOne {
			for j < len(s) {
				if cls == classWord && wordByte(s[j]) && (j+1 == len(s) || s[j+1] < utf8.RuneSelf) {
					j++
					continue
				}
				c, k := cluster(s, j)
				if c != cls {
					break
				}
				j = k
			}
		}
		dst = append(dst, Range{i, j})
		i = j
	}
	return dst
}

// cluster returns the class of the character starting at byte i of s and
// the byte after it, taking in the combining marks, variation selectors,
// skin tones, tags and zero-width-joined emoji that continue it and the
// second of a pair of flag letters.
func cluster(s string, i int) (cls int, end int) {
	c := s[i]
	if c < utf8.RuneSelf {
		switch {
		case wordByte(c):
			cls = classWord
		case c == ' ' || c == '\t':
			cls = classSpace
		default:
			cls = classOne
		}
		if i+1 == len(s) || s[i+1] < utf8.RuneSelf {
			return cls, i + 1
		}
		return cls, extend(s, i+1, rune(c))
	}
	r, n := utf8.DecodeRuneInString(s[i:])
	switch {
	case unicode.IsSpace(r):
		cls = classSpace
	case unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul):
		cls = classOne
	case unicode.IsLetter(r), unicode.IsDigit(r), unicode.IsMark(r):
		cls = classWord
	default:
		cls = classOne
	}
	end = extend(s, i+n, r)
	if regional(r) && end < len(s) {
		if r2, n2 := utf8.DecodeRuneInString(s[end:]); regional(r2) && end == i+n {
			end = extend(s, end+n2, r2)
		}
	}
	return cls, end
}

// extend returns the end of the character whose last code point so far,
// prev, ends at byte i of s.
func extend(s string, i int, prev rune) int {
	for i < len(s) {
		if s[i] < utf8.RuneSelf && prev != zwj {
			return i
		}
		r, n := utf8.DecodeRuneInString(s[i:])
		if prev != zwj && !continues(r) {
			return i
		}
		i += n
		prev = r
	}
	return i
}

// zwj is the zero-width joiner, which joins emoji into one.
const zwj = 0x200D

// continues reports whether r continues the character before it rather
// than starting one.
func continues(r rune) bool {
	switch {
	case r == zwj, r >= 0xFE00 && r <= 0xFE0F, r >= 0x1F3FB && r <= 0x1F3FF,
		r >= 0xE0020 && r <= 0xE007F, r >= 0xE0100 && r <= 0xE01EF:
		return true
	}
	return unicode.IsMark(r)
}

// regional reports whether r is a regional indicator, two of which make a
// flag.
func regional(r rune) bool { return r >= 0x1F1E6 && r <= 0x1F1FF }

// solid counts the code points of s that are not spaces, which weighs a
// word the same in any script.
func solid(s string) int {
	n := 0
	for i := 0; i < len(s); {
		if c := s[i]; c < utf8.RuneSelf {
			if c != ' ' && c != '\t' {
				n++
			}
			i++
			continue
		}
		sp, w := spaceAt(s, i)
		if !sp {
			n++
		}
		i += w
	}
	return n
}

// spaceAt reports whether the character at byte i of s is a space, and
// its length in bytes.
func spaceAt(s string, i int) (bool, int) {
	if c := s[i]; c < utf8.RuneSelf {
		return c == ' ' || c == '\t', 1
	}
	r, n := utf8.DecodeRuneInString(s[i:])
	return unicode.IsSpace(r), n
}

// spaceBefore is [spaceAt] for the character that ends at byte i of s.
func spaceBefore(s string, i int) (bool, int) {
	if c := s[i-1]; c < utf8.RuneSelf {
		return c == ' ' || c == '\t', 1
	}
	r, n := utf8.DecodeLastRuneInString(s[:i])
	return unicode.IsSpace(r), n
}

// wordByte reports whether the ASCII byte c belongs in a word.
func wordByte(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}
