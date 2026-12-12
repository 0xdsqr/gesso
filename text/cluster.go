package text

import (
	"unicode"
	"unicode/utf8"
)

// Boundary reports whether a caret may sit before rs[i]: whether rs[i]
// starts a new user-perceived character rather than continuing the one
// before it. Combining marks, variation selectors, emoji skin tones, keycaps
// and tags continue a character; so does anything after a zero-width joiner,
// and the second of a pair of flag letters. The start and end of rs are
// always boundaries.
func Boundary(rs []rune, i int) bool {
	if i <= 0 || i >= len(rs) {
		return true
	}
	if joins(rs[i-1], rs[i]) {
		return false
	}
	if regional(rs[i]) && regional(rs[i-1]) {
		n := 0
		for j := i - 1; j >= 0 && regional(rs[j]); j-- {
			n++
		}
		return n%2 == 0
	}
	return true
}

// boundaryAt is [Boundary] for byte offset i of s, which must fall between
// runes.
func boundaryAt(s string, i int) bool {
	if i <= 0 || i >= len(s) {
		return true
	}
	prev, n := utf8.DecodeLastRuneInString(s[:i])
	r, _ := utf8.DecodeRuneInString(s[i:])
	if joins(prev, r) {
		return false
	}
	if regional(r) && regional(prev) {
		count := 0
		for j := i; j > 0; j -= n {
			var p rune
			p, n = utf8.DecodeLastRuneInString(s[:j])
			if !regional(p) {
				break
			}
			count++
		}
		return count%2 == 0
	}
	return true
}

// joins reports whether r continues the character that prev is part of.
func joins(prev, r rune) bool {
	switch {
	case prev == '\n' || r == '\n' || prev == '\r' || r == '\r':
		return false
	case prev == 0x200D:
		return true
	case r == 0x200D, r >= 0xFE00 && r <= 0xFE0F, tone(r), r >= 0xE0020 && r <= 0xE007F:
		return true
	}
	return unicode.Is(unicode.M, r)
}
