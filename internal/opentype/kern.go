package opentype

import (
	"math/bits"
	"slices"
)

// kerning is a font's table of adjustments to the space between pairs of
// glyphs.
type kerning struct {
	// lookups are the pair adjustments of the GPOS table. Each is a list of
	// subtables, of which the first to cover a pair decides; the results of
	// all the lookups add up.
	lookups [][]table
	// pairs are the subtables of the older kern table, used without GPOS
	// ones: sorted lists of records, each of two glyphs and a distance.
	pairs []table
	// classes are the kern table's other subtables: matrices of classes.
	classes []table
	header  int // the size of the kern subtables' headers
}

func findKerning(gpos, kern table) (k kerning) {
	k.lookups = pairLookups(gpos)
	if len(k.lookups) > 0 {
		return k
	}
	// Microsoft's and Apple's kern tables differ in their headers.
	apple := kern.u16(0) == 1
	t, n := kern.from(4), kern.u16(2)
	if apple {
		t, n = kern.from(8), kern.u32(4)
	}
	for range min(n, 64) {
		var length, format, header int
		var ok bool
		if apple {
			const vertical, crossStream, variation = 0x8000, 0x4000, 0x2000
			length, header = t.u32(0), 8
			format = t.u16(4) & 0xFF
			ok = t.u16(4)&(vertical|crossStream|variation) == 0
		} else {
			const horizontal, minimum, crossStream = 1, 2, 4
			length, header = t.u16(2), 6
			format = t.u16(4) >> 8
			ok = t.u16(4)&(horizontal|minimum|crossStream) == horizontal
		}
		k.header = header
		switch {
		case ok && format == 2:
			k.classes = append(k.classes, t)
		case ok && format == 0:
			// The count is trusted over the length, which is too small a
			// number to hold the length of a large table.
			s := t.from(header)
			k.pairs = append(k.pairs, s.slice(8, 6*s.u16(0)))
		}
		if length == 0 {
			break
		}
		t = t.from(length)
	}
	return k
}

// maxSubtables is about the most kerning subtables a font can have, far more
// than any does. The parts of a damaged table can all point at each other,
// and come to more than there is memory for.
const maxSubtables = 1 << 12

// pairLookups returns the subtables of the lookups that kern Latin text, or
// text of any script.
func pairLookups(gpos table) (lookups [][]table) {
	script := findScript(gpos.from(gpos.u16(4)))
	if len(script) == 0 {
		return nil
	}
	lang := script.from(script.u16(0)) // the default language's features
	features, list := gpos.from(gpos.u16(6)), gpos.from(gpos.u16(8))
	var kerns, picked []int
	for i := range lang.count(lang.u16(4), 6, 2) {
		kerns = append(kerns, lang.u16(6+2*i))
	}
	slices.Sort(kerns)
	for _, i := range slices.Compact(kerns) {
		rec := features.from(2 + 6*i)
		if string(rec.slice(0, 4)) != "kern" {
			continue
		}
		feature := features.from(rec.u16(4))
		if len(picked) > maxSubtables {
			break
		}
		for j := range feature.count(feature.u16(2), 4, 2) {
			picked = append(picked, feature.u16(4+2*j))
		}
	}
	slices.Sort(picked)
	total := 0
	for _, i := range slices.Compact(picked) {
		if i >= list.u16(0) || total > maxSubtables {
			continue
		}
		const pair, extension = 2, 9
		lookup := list.from(list.u16(2 + 2*i))
		var subs []table
		for j := range lookup.count(lookup.u16(4), 6, 2) {
			kind, sub := lookup.u16(0), lookup.from(lookup.u16(6+2*j))
			if kind == extension { // a pointer wide enough for a large table
				kind, sub = sub.u16(2), sub.from(sub.u32(4))
			}
			if kind == pair && total <= maxSubtables {
				subs = append(subs, sub)
				total++
			}
		}
		if len(subs) > 0 {
			lookups = append(lookups, subs)
		}
	}
	return lookups
}

func findScript(scripts table) table {
	var best table
	for i := range scripts.count(scripts.u16(0), 2, 6) {
		rec := scripts.from(2 + 6*i)
		s := scripts.from(rec.u16(4))
		switch string(rec.slice(0, 4)) {
		case "latn":
			return s
		case "DFLT":
			best = s
		}
	}
	return best
}

// Kern returns how much to add to the space between glyph a and glyph b
// after it.
func (f *Font) Kern(a, b GlyphID) int {
	sum := 0
	for _, subs := range f.kern.lookups {
		for _, t := range subs {
			if v, ok := pairAdjust(t, int(a), int(b)); ok {
				sum += v
				break
			}
		}
	}
	key := int(a)<<16 | int(b)
	for _, t := range f.kern.pairs {
		n := len(t) / 6
		if i := search(n, func(i int) bool { return t.u32(6*i) >= key }); i < n && t.u32(6*i) == key {
			sum += t.i16(6*i + 4)
		}
	}
	for _, t := range f.kern.classes {
		// The classes are given as the offset of the first glyph's row in
		// the subtable and of the second one's column in the row, in fields
		// that follow the header and the row's width.
		h := f.kern.header
		row, ok1 := kernClass(t.from(t.u16(h+2)), int(a))
		column, ok2 := kernClass(t.from(t.u16(h+4)), int(b))
		if ok1 && ok2 {
			sum += t.i16(row + column)
		}
	}
	return sum
}

// kernClass returns the class of glyph g in a class table of a kern table,
// and whether it has one.
func kernClass(t table, g int) (int, bool) {
	i := g - t.u16(0)
	return t.u16(4 + 2*i), i >= 0 && i < t.u16(2)
}

// pairAdjust looks the pair up in a GPOS pair adjustment subtable and reports
// whether it is covered.
func pairAdjust(t table, a, b int) (int, bool) {
	index := coverage(t.from(t.u16(2)), a)
	if index < 0 {
		return 0, false
	}
	rec, format, _, ok := pairRecord(t, index, a, b)
	// A value record holds the fields its format has bits for, in order; the
	// one for the advance of the first glyph is the third.
	const xAdvance = 1 << 2
	if !ok || format&xAdvance == 0 {
		return 0, ok
	}
	return rec.i16(2 * bits.OnesCount(uint(format&(xAdvance-1)))), true
}

// pairRecord finds the value records for glyphs a, whose place in the
// subtable's coverage is index, and b, and their formats.
func pairRecord(t table, index, a, b int) (rec table, format1, format2 int, ok bool) {
	format1, format2 = t.u16(4), t.u16(6)
	size1, size2 := 2*bits.OnesCount(uint(format1)), 2*bits.OnesCount(uint(format2))
	switch t.u16(0) {
	case 1: // a list of second glyphs for each first one
		if index >= t.u16(8) {
			break
		}
		set := t.from(t.u16(10 + 2*index))
		size := 2 + size1 + size2
		n := set.count(set.u16(0), 2, size)
		i := search(n, func(i int) bool { return set.u16(2+size*i) >= b })
		if i < n && set.u16(2+size*i) == b {
			return set.from(2 + size*i + 2), format1, format2, true
		}
	case 2: // a matrix of classes of glyphs
		n1, n2 := t.u16(12), t.u16(14)
		c1, c2 := class(t.from(t.u16(8)), a), class(t.from(t.u16(10)), b)
		if c1 < n1 && c2 < n2 {
			return t.from(16 + (c1*n2+c2)*(size1+size2)), format1, format2, true
		}
	}
	return nil, 0, 0, false
}

// coverage returns the place of glyph g in a coverage table, or -1.
func coverage(t table, g int) int {
	switch t.u16(0) {
	case 1:
		n := t.count(t.u16(2), 4, 2)
		if i := search(n, func(i int) bool { return t.u16(4+2*i) >= g }); i < n && t.u16(4+2*i) == g {
			return i
		}
	case 2:
		if r := rangeOf(t.from(2), g); r != nil {
			return r.u16(4) + g - r.u16(0)
		}
	}
	return -1
}

// class returns the class of glyph g in a class definition table, 0 if it is
// not listed.
func class(t table, g int) int {
	switch t.u16(0) {
	case 1:
		if i := g - t.u16(2); i >= 0 && i < t.u16(4) {
			return t.u16(6 + 2*i)
		}
	case 2:
		if r := rangeOf(t.from(2), g); r != nil {
			return r.u16(4)
		}
	}
	return 0
}

// rangeOf returns the record for g in a count followed by that many records
// of a first glyph, a last glyph and a value, or nil.
func rangeOf(t table, g int) table {
	n := t.count(t.u16(0), 2, 6)
	i := search(n, func(i int) bool { return t.u16(2+6*i+2) >= g })
	if i < n && t.u16(2+6*i) <= g {
		return t.from(2 + 6*i)
	}
	return nil
}
