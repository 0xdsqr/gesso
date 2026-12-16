package diff

// Op is what an [Edit] does.
type Op uint8

const (
	// Equal keeps lines that are in both texts.
	Equal Op = iota
	// Delete removes lines of the old text.
	Delete
	// Insert adds lines of the new text.
	Insert
)

// Edit is one run of an edit script: N lines starting at index A of the old
// text and index B of the new text (both from 0) that are kept, deleted or
// inserted. A Delete consumes old lines only and an Insert new lines only,
// but both carry the position on the other side too.
type Edit struct {
	// Op is what the run does.
	Op Op
	// A and B are where the run starts in the old and new texts.
	A, B int
	// N is the number of lines in the run.
	N int
}

// Edits returns a shortest edit script that turns a into b, as runs in
// order. Lines are compared exactly. Changes are slid down past runs of equal
// lines so that blank lines and closing brackets stay where a reader expects
// them, and very different inputs fall back to a good rather than a minimal
// script so the cost stays near linear.
func Edits(a, b []string) []Edit {
	ia, ib, _ := intern(a, b)
	return script(ia, ib)
}

// intern maps each distinct line to a small integer, so the search compares
// integers instead of strings. It also returns the number of distinct
// lines, the first id not used.
func intern(a, b []string) ([]int32, []int32, int32) {
	ids := make(map[string]int32, len(a))
	ia, ib := make([]int32, len(a)), make([]int32, len(b))
	for i, s := range a {
		id, ok := ids[s]
		if !ok {
			id = int32(len(ids))
			ids[s] = id
		}
		ia[i] = id
	}
	for i, s := range b {
		id, ok := ids[s]
		if !ok {
			id = int32(len(ids))
			ids[s] = id
		}
		ib[i] = id
	}
	return ia, ib, int32(len(ids))
}

// script diffs two sequences of ids and returns the edit runs.
func script(a, b []int32) []Edit {
	m := myers{a: a, b: b, ra: make([]bool, len(a)), rb: make([]bool, len(b))}
	m.compare(0, len(a), 0, len(b))
	return slide(a, b, runs(m.ra, m.rb))
}

// myers holds the inputs and the change marks: ra[i] is true when a[i] is
// deleted and rb[j] when b[j] is inserted.
type myers struct {
	a, b   []int32
	ra, rb []bool
	v1, v2 []int
}

// costLimit bounds how many edit steps the middle-snake search takes before
// it settles for the furthest point reached, as git's xdiff does, so that
// unrelated texts cost O(n·limit) rather than O(n²).
func costLimit(n int) int {
	l := 1
	for l*l < n {
		l++
	}
	return max(l, 256)
}

func (m *myers) compare(aLo, aHi, bLo, bHi int) {
	for aLo < aHi && bLo < bHi && m.a[aLo] == m.b[bLo] {
		aLo++
		bLo++
	}
	for aLo < aHi && bLo < bHi && m.a[aHi-1] == m.b[bHi-1] {
		aHi--
		bHi--
	}
	switch {
	case aLo == aHi:
		for j := bLo; j < bHi; j++ {
			m.rb[j] = true
		}
		return
	case bLo == bHi:
		for i := aLo; i < aHi; i++ {
			m.ra[i] = true
		}
		return
	}
	x, y, ok := m.bisect(aLo, aHi, bLo, bHi)
	if !ok {
		for i := aLo; i < aHi; i++ {
			m.ra[i] = true
		}
		for j := bLo; j < bHi; j++ {
			m.rb[j] = true
		}
		return
	}
	m.compare(aLo, x, bLo, y)
	m.compare(x, aHi, y, bHi)
}

// bisect finds a point on an optimal (or, past the cost limit, a good) path
// through a[aLo:aHi] and b[bLo:bHi], searching from both ends at once. The
// ranges are non-empty and share no common prefix or suffix. It reports
// false when no useful split exists.
func (m *myers) bisect(aLo, aHi, bLo, bHi int) (int, int, bool) {
	a, b := m.a[aLo:aHi], m.b[bLo:bHi]
	n, mm := len(a), len(b)
	maxD := (n + mm + 1) / 2
	off := maxD
	size := 2*maxD + 2
	if cap(m.v1) < size {
		m.v1, m.v2 = make([]int, size), make([]int, size)
	}
	v1, v2 := m.v1[:size], m.v2[:size]
	for i := range v1 {
		v1[i], v2[i] = -1, -1
	}
	v1[off+1], v2[off+1] = 0, 0
	delta := n - mm
	front := delta&1 != 0
	limit := costLimit(n + mm)
	k1start, k1end, k2start, k2end := 0, 0, 0, 0
	for d := 0; d < maxD; d++ {
		bestX, bestY := -1, -1
		for k1 := -d + k1start; k1 <= d-k1end; k1 += 2 {
			i := off + k1
			var x1 int
			if k1 == -d || (k1 != d && v1[i-1] < v1[i+1]) {
				x1 = v1[i+1]
			} else {
				x1 = v1[i-1] + 1
			}
			y1 := x1 - k1
			for x1 < n && y1 < mm && a[x1] == b[y1] {
				x1++
				y1++
			}
			v1[i] = x1
			switch {
			case x1 > n:
				k1end += 2
			case y1 > mm:
				k1start += 2
			default:
				if x1+y1 > bestX+bestY && x1+y1 < n+mm {
					bestX, bestY = x1, y1
				}
				if front {
					if j := off + delta - k1; j >= 0 && j < size && v2[j] != -1 && x1 >= n-v2[j] {
						return aLo + x1, bLo + y1, true
					}
				}
			}
		}
		for k2 := -d + k2start; k2 <= d-k2end; k2 += 2 {
			i := off + k2
			var x2 int
			if k2 == -d || (k2 != d && v2[i-1] < v2[i+1]) {
				x2 = v2[i+1]
			} else {
				x2 = v2[i-1] + 1
			}
			y2 := x2 - k2
			for x2 < n && y2 < mm && a[n-x2-1] == b[mm-y2-1] {
				x2++
				y2++
			}
			v2[i] = x2
			switch {
			case x2 > n:
				k2end += 2
			case y2 > mm:
				k2start += 2
			case !front:
				if j := off + delta - k2; j >= 0 && j < size && v1[j] != -1 {
					x1 := v1[j]
					y1 := off + x1 - j
					if x1 >= n-x2 {
						return aLo + x1, bLo + y1, true
					}
				}
			}
		}
		if d >= limit && bestX+bestY > 0 {
			return aLo + bestX, bLo + bestY, true
		}
	}
	return 0, 0, false
}

// runs turns change marks into edit runs.
func runs(ra, rb []bool) []Edit {
	var out []Edit
	add := func(op Op, i, j, n int) {
		if n == 0 {
			return
		}
		if k := len(out) - 1; k >= 0 && out[k].Op == op {
			out[k].N += n
			return
		}
		out = append(out, Edit{Op: op, A: i, B: j, N: n})
	}
	i, j := 0, 0
	for i < len(ra) || j < len(rb) {
		switch {
		case i < len(ra) && ra[i]:
			s := i
			for i < len(ra) && ra[i] {
				i++
			}
			add(Delete, s, j, i-s)
		case j < len(rb) && rb[j]:
			s := j
			for j < len(rb) && rb[j] {
				j++
			}
			add(Insert, i, s, j-s)
		default:
			s := i
			for i < len(ra) && j < len(rb) && !ra[i] && !rb[j] {
				i++
				j++
			}
			add(Equal, s, j-(i-s), i-s)
		}
	}
	return out
}

// slide moves each lone deletion or insertion down while the line after it
// equals its first line, which keeps the script valid and lines up changes
// the way people write them: a new function is added before the blank line
// that follows it, not after the one before. A change is slid into the last
// line only at the end of the text, where it cannot meet another change.
func slide(a, b []int32, es []Edit) []Edit {
	for i := 1; i+1 < len(es); i++ {
		e, next := &es[i], &es[i+1]
		if e.Op == Equal || next.Op != Equal || es[i-1].Op != Equal {
			continue
		}
		prev := &es[i-1]
		seq, start := a, e.A
		if e.Op == Insert {
			seq, start = b, e.B
		}
		last := i+2 == len(es)
		for (next.N > 1 || last && next.N > 0) && seq[start] == seq[start+e.N] {
			start++
			e.A++
			e.B++
			prev.N++
			next.A++
			next.B++
			next.N--
		}
	}
	out := es[:0]
	for _, e := range es {
		if e.N > 0 {
			out = append(out, e)
		}
	}
	return out
}
