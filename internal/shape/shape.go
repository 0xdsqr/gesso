// Package shape turns characters into glyphs in their places: it orders text
// that runs from right to left, joins and stacks letters the way their script
// does, and puts marks on them, as the font says.
package shape

import "slices"

//go:generate go run ./ucdgen

// lookup returns the value of r in a table of runs.
func lookup(runs []uint32, r rune) uint8 {
	// The last run starting at or before r. The first starts at 0.
	lo, hi := 1, len(runs)
	for lo < hi {
		if m := int(uint(lo+hi) >> 1); rune(runs[m]>>8) <= r {
			lo = m + 1
		} else {
			hi = m
		}
	}
	return uint8(runs[lo-1])
}

// other returns what is paired with r in a sorted list of pairs, or 0.
func other(pairs []uint32, r rune) rune {
	if r < 0 || r > 0xFFFF {
		return 0
	}
	i, _ := slices.BinarySearch(pairs, uint32(r)<<16)
	if i < len(pairs) && rune(pairs[i]>>16) == r {
		return rune(pairs[i] & 0xFFFF)
	}
	return 0
}

// Mirror returns the mirror image of r, such as the closing bracket for the
// opening one, or r if it has none.
func Mirror(r rune) rune {
	if m := other(mirrors[:], r); m != 0 {
		return m
	}
	return r
}
