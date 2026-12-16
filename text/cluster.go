package text

import (
	"unicode/utf8"
)

//go:generate go run ./internal/graphemegen

// Grapheme properties of a code point: the low four bits are its
// Grapheme_Cluster_Break value, then a bit for Extended_Pictographic and two
// for Indic_Conjunct_Break. text/internal/graphemegen writes the same values
// into the tables in graphemes_table.go.
const (
	gOther = iota
	gCR
	gLF
	gControl
	gExtend
	gZWJ
	gRI
	gPrepend
	gSpacingMark
	gL
	gV
	gT
	gLV
	gLVT
	gHangul // table only: an LV or LVT syllable, told apart by code point

	gExtPict       = 1 << 4
	incbConsonant  = 1 << 5
	incbLinker     = 2 << 5
	incbExtend     = 3 << 5
	incbMask       = 3 << 5
	gcbMask        = 15
	hangulBase     = 0xAC00
	hangulTCount   = 28
	ruleBreak      = 0
	ruleNoBreak    = 1
	ruleConjunct   = 2 // GB9c: look back for consonant, linker
	ruleEmoji      = 3 // GB11: look back for pictograph, extends
	ruleRegionalRI = 4 // GB12, GB13: count the flag letters before
)

// graphemeProps returns r's grapheme properties.
func graphemeProps(r rune) uint8 {
	if r >= 0x20 && r < 0x7F {
		return gOther
	}
	var p uint8
	if uint32(r) < 0x10000 {
		p = graphemeBlocks[int(graphemeIndex[uint16(r)>>5])<<5|int(r&31)]
	} else {
		if uint32(r) > utf8.MaxRune {
			return gOther
		}
		// The last run starting at or before r; the first starts at U+10000.
		lo, hi := 1, len(graphemeTable)
		for lo < hi {
			m := int(uint(lo+hi) >> 1)
			if rune(graphemeTable[m]>>8) <= r {
				lo = m + 1
			} else {
				hi = m
			}
		}
		p = uint8(graphemeTable[lo-1])
	}
	if p == gHangul {
		if (r-hangulBase)%hangulTCount == 0 {
			return gLV
		}
		return gLVT
	}
	return p
}

// pairRule applies the rules of UAX #29 that need only the code points
// either side of a position, with properties p before and q after. It
// returns ruleBreak, ruleNoBreak, or which rule needs to look further back.
func pairRule(p, q uint8) int {
	gp, gq := p&gcbMask, q&gcbMask
	switch {
	case gp == gCR && gq == gLF: // GB3
		return ruleNoBreak
	case gp-gCR <= gControl-gCR || gq-gCR <= gControl-gCR: // GB4, GB5
		return ruleBreak
	case gp == gL && (gq == gL || gq == gV || gq == gLV || gq == gLVT), // GB6
		(gp == gLV || gp == gV) && (gq == gV || gq == gT), // GB7
		(gp == gLVT || gp == gT) && gq == gT,              // GB8
		gq == gExtend || gq == gZWJ || gq == gSpacingMark, // GB9, GB9a
		gp == gPrepend: // GB9b
		return ruleNoBreak
	case q&incbMask == incbConsonant && p&incbMask >= incbLinker:
		return ruleConjunct
	case gp == gZWJ && q&gExtPict != 0:
		return ruleEmoji
	case gp == gRI && gq == gRI:
		return ruleRegionalRI
	}
	return ruleBreak // GB999
}

// Boundary reports whether a caret may sit before rs[i]: whether rs[i]
// starts a new user-perceived character, an extended grapheme cluster as
// Unicode Standard Annex #29 defines it, rather than continuing the one
// before it. So CR LF, Hangul syllables spelt with jamo, a letter with its
// combining or spacing marks, an emoji sequence joined by zero-width joiners
// and a pair of flag letters each make one character, while a mark after a
// control character or line break stands alone. The start and end of rs are
// always boundaries.
func Boundary(rs []rune, i int) bool {
	if i <= 0 || i >= len(rs) {
		return true
	}
	p, q := graphemeProps(rs[i-1]), graphemeProps(rs[i])
	if p|q == 0 {
		return true
	}
	switch pairRule(p, q) {
	case ruleNoBreak:
		return false
	case ruleConjunct:
		linked := false
		for j := i - 1; j >= 0; j-- {
			switch graphemeProps(rs[j]) & incbMask {
			case incbLinker:
				linked = true
			case incbExtend:
			case incbConsonant:
				return !linked
			default:
				return true
			}
		}
	case ruleEmoji:
		j := i - 2
		for j >= 0 && graphemeProps(rs[j])&gcbMask == gExtend {
			j--
		}
		return j < 0 || graphemeProps(rs[j])&gExtPict == 0
	case ruleRegionalRI:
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
	a, n := utf8.DecodeLastRuneInString(s[:i])
	b, _ := utf8.DecodeRuneInString(s[i:])
	p, q := graphemeProps(a), graphemeProps(b)
	if p|q == 0 {
		return true
	}
	switch pairRule(p, q) {
	case ruleNoBreak:
		return false
	case ruleConjunct:
		linked := false
		for j := i; j > 0; j -= n {
			a, n = utf8.DecodeLastRuneInString(s[:j])
			switch graphemeProps(a) & incbMask {
			case incbLinker:
				linked = true
			case incbExtend:
			case incbConsonant:
				return !linked
			default:
				return true
			}
		}
	case ruleEmoji:
		for j := i - n; j > 0; j -= n {
			a, n = utf8.DecodeLastRuneInString(s[:j])
			if p := graphemeProps(a); p&gcbMask != gExtend {
				return p&gExtPict == 0
			}
		}
	case ruleRegionalRI:
		count := 0
		for j := i; j > 0; j -= n {
			a, n = utf8.DecodeLastRuneInString(s[:j])
			if !regional(a) {
				break
			}
			count++
		}
		return count%2 == 0
	}
	return true
}
