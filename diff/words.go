package diff

// Range is the bytes Start to End of a line's text.
type Range struct{ Start, End int }

// minShared is the share of a changed line's non-space text that must be
// unchanged for word highlights to be worth showing; below it the lines are
// simply different and highlighting every word only adds noise.
const minShared = 0.35

// Words compares two versions of a line word by word and returns the ranges
// of a and of b that changed, in order and not touching. Words are runs of
// letters, digits and underscores, runs of spaces, and single punctuation
// marks; changed words separated only by spaces are joined into one range.
// Spaces at the ends of ranges, and ranges of nothing but spaces, are left
// out. Both results are nil when the lines have too little in common for
// the highlights to help.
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
			if !space(a[t.Start]) {
				shared += t.End - t.Start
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
		for r.Start < r.End && space(s[r.Start]) {
			r.Start++
		}
		for r.End > r.Start && space(s[r.End-1]) {
			r.End--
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
		gap := s[rs[n].End:r.Start]
		blank := true
		for i := 0; i < len(gap); i++ {
			if !space(gap[i]) {
				blank = false
				break
			}
		}
		if blank {
			rs[n].End = r.End
			return rs
		}
	}
	return append(rs, r)
}

// tokens appends the words of s to dst.
func tokens(s string, dst []Range) []Range {
	for i := 0; i < len(s); {
		j := i + 1
		switch c := s[i]; {
		case wordByte(c):
			for j < len(s) && wordByte(s[j]) {
				j++
			}
		case space(c):
			for j < len(s) && space(s[j]) {
				j++
			}
		}
		dst = append(dst, Range{i, j})
		i = j
	}
	return dst
}

// solid counts the bytes of s that are not spaces.
func solid(s string) int {
	n := 0
	for i := 0; i < len(s); i++ {
		if !space(s[i]) {
			n++
		}
	}
	return n
}

func space(c byte) bool { return c == ' ' || c == '\t' }

// wordByte reports whether c belongs in a word. Bytes of multi-byte UTF-8
// sequences count as word bytes, so letters outside ASCII stay whole.
func wordByte(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80
}
