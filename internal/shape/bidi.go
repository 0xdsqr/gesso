package shape

// Values of Bidi_Class, in the order ucdgen numbers them.
const (
	bL uint8 = iota
	bR
	bAL
	bEN
	bES
	bET
	bAN
	bCS
	bNSM
	bBN
	bB
	bS
	bWS
	bON
	bLRE
	bLRO
	bRLE
	bRLO
	bPDF
	bLRI
	bRLI
	bFSI
	bPDI
)

func isIsolate(c uint8) bool { return c >= bLRI && c <= bFSI }

// ignored reports whether rule X9 takes characters of the class out.
func ignored(c uint8) bool { return c == bBN || c >= bLRE && c <= bPDF }

// maxNesting is how deep directions nest, from the standard.
const maxNesting = 125

// Bidi works out in which direction each part of a line of text goes, by
// Unicode Standard Annex #9. It keeps memory for the next time.
type Bidi struct {
	// Levels has the embedding level of each character. Odd ones go from
	// right to left.
	Levels []uint8
	// Base is the level of the line as a whole.
	Base uint8

	classes []uint8 // as the rules change them
	given   []uint8 // as the characters have them
	set     []uint8 // the levels before letters and numbers change them
	match   []int   // for an isolate, where it ends, and the other way round
	next    []int   // the character after this one in the same sequence
	started []uint8 // 1 for those after another in a sequence
	seq     []int
	opens   []opening
	found   [][2]int
}

type opening struct {
	at    int // in seq
	close rune
}

// RightToLeft reports whether any of the characters could make text go from
// right to left. If none does, all of it is at level 0.
func RightToLeft(rs []rune) bool {
	for _, r := range rs {
		if r < 0x590 {
			continue
		}
		switch lookup(bidiRuns[:], r) {
		case bR, bAL, bAN, bRLE, bRLO, bRLI:
			return true
		}
	}
	return false
}

// Resolve sets the levels for a paragraph. Its own direction is that of its
// first letter that has one, unless base is 0 or 1.
func (b *Bidi) Resolve(rs []rune, base int) {
	b.given = b.given[:0]
	for _, r := range rs {
		b.given = append(b.given, lookup(bidiRuns[:], r))
	}
	b.resolve(rs, base)
}

func grow(s []uint8, n int) []uint8 {
	if cap(s) < n {
		return make([]uint8, n)
	}
	return s[:n]
}

func growInts(s []int, n int) []int {
	if cap(s) < n {
		return make([]int, n)
	}
	return s[:n]
}

func (b *Bidi) resolve(rs []rune, base int) {
	n := len(b.given)
	b.classes = append(b.classes[:0], b.given...)
	b.Levels = grow(b.Levels, n)
	b.match, b.next = growInts(b.match, n), growInts(b.next, n)

	// Pair isolates with their ends (BD9).
	open := b.seq[:0]
	for i, c := range b.given {
		b.match[i] = -1
		switch {
		case isIsolate(c):
			open = append(open, i)
		case c == bPDI && len(open) > 0:
			o := open[len(open)-1]
			open = open[:len(open)-1]
			b.match[o], b.match[i] = i, o
		case c == bB:
			open = open[:0]
		}
	}
	b.seq = open

	if base >= 0 {
		b.Base = uint8(base)
	} else {
		b.Base = b.first(0, n)
	}
	b.explicit()
	b.set = append(b.set[:0], b.Levels...)

	// Go through each sequence of runs of one level that isolates cut out of
	// each other (BD13).
	for i := range b.next {
		b.next[i] = -1
	}
	prev := -1
	for i, c := range b.given {
		if ignored(c) {
			continue
		}
		// An isolate goes on after its end, and what is inside starts anew.
		if prev >= 0 && b.Levels[prev] == b.Levels[i] && !(isIsolate(b.given[prev]) && b.match[prev] >= 0) && !(c == bPDI && b.match[i] >= 0) && !isIsolate(b.given[prev]) {
			b.next[prev] = i
		}
		if isIsolate(c) && b.match[i] >= 0 {
			b.next[i] = b.match[i]
		}
		prev = i
	}
	b.started = grow(b.started, n)
	clear(b.started)
	for _, j := range b.next {
		if j >= 0 {
			b.started[j] = 1
		}
	}
	for i, c := range b.given {
		if b.started[i] != 0 || ignored(c) {
			continue
		}
		b.seq = b.seq[:0]
		for j := i; j >= 0; j = b.next[j] {
			b.seq = append(b.seq, j)
		}
		b.sequence(rs)
	}

	// What was taken out goes with what is before it.
	level := b.Base
	for i, c := range b.given {
		if ignored(c) {
			b.Levels[i] = level
		}
		level = b.Levels[i]
	}
	// White space before a break or at the end goes with the line (L1).
	reset := true
	for i := n - 1; i >= 0; i-- {
		switch c := b.given[i]; {
		case c == bB || c == bS:
			reset = true
			b.Levels[i] = b.Base
		case c == bWS || isIsolate(c) || c == bPDI || ignored(c):
			if reset {
				b.Levels[i] = b.Base
			}
		default:
			reset = false
		}
	}
}

// first returns the level that the first letter with a direction from i to
// end asks for (P2, P3).
func (b *Bidi) first(i, end int) uint8 {
	for ; i < end; i++ {
		switch c := b.given[i]; {
		case c == bL:
			return 0
		case c == bR || c == bAL:
			return 1
		case c == bB:
			return 0
		case isIsolate(c):
			if b.match[i] < 0 {
				return 0
			}
			i = b.match[i]
		}
	}
	return 0
}

// explicit applies the characters that set a direction (X1 to X8).
func (b *Bidi) explicit() {
	type entry struct {
		level    uint8
		override uint8 // a class, or bON for none
		isolate  bool
	}
	var stack [maxNesting + 2]entry
	stack[0] = entry{b.Base, bON, false}
	top := 0
	overIsolates, overEmbeddings, isolates := 0, 0, 0
	for i, c := range b.given {
		now := stack[top]
		b.Levels[i] = now.level
		if now.override != bON && !ignored(c) && c != bB && c != bPDI {
			b.classes[i] = now.override
		}
		switch c {
		case bRLE, bLRE, bRLO, bLRO, bRLI, bLRI, bFSI:
			right := c == bRLE || c == bRLO || c == bRLI
			if c == bFSI {
				end := b.match[i]
				if end < 0 {
					end = len(b.given)
				}
				right = b.first(i+1, end) == 1
			}
			level := (now.level + 2) &^ 1
			if right {
				level = (now.level + 1) | 1
			}
			isolate := isIsolate(c)
			if level > maxNesting || overIsolates > 0 || overEmbeddings > 0 {
				if isolate {
					overIsolates++
				} else if overIsolates == 0 {
					overEmbeddings++
				}
				continue
			}
			e := entry{level, bON, isolate}
			switch c {
			case bRLO:
				e.override = bR
			case bLRO:
				e.override = bL
			}
			if isolate {
				isolates++
			}
			top++
			stack[top] = e
		case bPDI:
			switch {
			case overIsolates > 0:
				overIsolates--
			case isolates > 0:
				overEmbeddings = 0
				for !stack[top].isolate {
					top--
				}
				top--
				isolates--
			}
			b.Levels[i] = stack[top].level
			if o := stack[top].override; o != bON {
				b.classes[i] = o
			}
		case bPDF:
			switch {
			case overIsolates > 0:
			case overEmbeddings > 0:
				overEmbeddings--
			case !stack[top].isolate && top > 0:
				top--
			}
		case bB:
			b.Levels[i] = b.Base
			stack[0] = entry{b.Base, bON, false}
			top, overIsolates, overEmbeddings, isolates = 0, 0, 0, 0
		}
	}
}

// strong turns a class into the direction it has for its neighbours, or bON.
func strong(c uint8) uint8 {
	switch c {
	case bL:
		return bL
	case bR, bAL, bEN, bAN:
		return bR
	}
	return bON
}

// neutral reports whether a character of the class goes with its neighbours.
func neutral(c uint8) bool { return c == bB || c == bS || c == bWS || c == bON || c >= bLRI }

// sequence resolves the levels of the characters in b.seq.
func (b *Bidi) sequence(rs []rune) {
	seq, cl := b.seq, b.classes
	level := b.Levels[seq[0]]
	dir := bL
	if level&1 != 0 {
		dir = bR
	}
	// The directions at either end are those of the higher of the levels
	// that meet there (X10).
	side := func(i, step int) uint8 {
		other := b.Base
		for i += step; i >= 0 && i < len(b.given); i += step {
			if !ignored(b.given[i]) {
				other = b.set[i]
				break
			}
		}
		if max(other, level)&1 != 0 {
			return bR
		}
		return bL
	}
	sos := side(seq[0], -1)
	last := seq[len(seq)-1]
	var eos uint8
	if isIsolate(b.given[last]) {
		eos = bL
		if max(b.Base, level)&1 != 0 {
			eos = bR
		}
	} else {
		eos = side(last, 1)
	}

	// Weak types (W1 to W7).
	prev, letter := sos, sos
	for _, i := range seq {
		c := cl[i]
		if c == bNSM { // W1
			c = prev
			if isIsolate(prev) || prev == bPDI {
				c = bON
			}
		}
		prev = c
		if isIsolate(b.given[i]) || b.given[i] == bPDI {
			prev = b.given[i]
			if cl[i] != b.given[i] {
				prev = cl[i] // it was overridden
			}
		}
		switch c {
		case bL, bR, bAL:
			letter = c
		case bEN: // W2
			if letter == bAL {
				c = bAN
			}
		}
		cl[i] = c
	}
	for k, i := range seq {
		if cl[i] == bAL { // W3
			cl[i] = bR
		}
		if k == 0 || k == len(seq)-1 { // W4
			continue
		}
		a, z := cl[seq[k-1]], cl[seq[k+1]]
		if z == bAL {
			z = bR
		}
		if cl[i] == bES && a == bEN && z == bEN {
			cl[i] = bEN
		} else if cl[i] == bCS && a == z && (a == bEN || a == bAN) {
			cl[i] = a
		}
	}
	for k := 0; k < len(seq); k++ { // W5, W6
		c := cl[seq[k]]
		if c == bES || c == bCS {
			cl[seq[k]] = bON
		}
		if c != bET {
			continue
		}
		end := k
		for end < len(seq) && cl[seq[end]] == bET {
			end++
		}
		to := bON
		if k > 0 && cl[seq[k-1]] == bEN || end < len(seq) && cl[seq[end]] == bEN {
			to = bEN
		}
		for ; k < end; k++ {
			cl[seq[k]] = to
		}
		k--
	}
	letter = sos
	for _, i := range seq { // W7
		switch cl[i] {
		case bL, bR:
			letter = cl[i]
		case bEN:
			if letter == bL {
				cl[i] = bL
			}
		}
	}

	b.pairBrackets(rs, dir, sos)

	// Neutrals go with both neighbours if those agree, or with the level
	// (N1, N2).
	before := sos
	for k := 0; k < len(seq); k++ {
		if c := cl[seq[k]]; !neutral(c) {
			before = strong(c)
			continue
		}
		end := k
		for end < len(seq) && neutral(cl[seq[end]]) {
			end++
		}
		after := eos
		if end < len(seq) {
			after = strong(cl[seq[end]])
		}
		to := dir
		if before == after {
			to = before
		}
		for ; k < end; k++ {
			cl[seq[k]] = to
		}
		k--
	}

	for _, i := range seq { // I1, I2
		switch c := cl[i]; {
		case level&1 == 0 && c == bR:
			b.Levels[i] = level + 1
		case level&1 == 0 && (c == bAN || c == bEN):
			b.Levels[i] = level + 2
		case level&1 != 0 && c != bR:
			b.Levels[i] = level + 1
		}
	}
}

// pairBrackets gives both brackets of a pair one direction, that of what they
// are around (N0).
func (b *Bidi) pairBrackets(rs []rune, dir, sos uint8) {
	if rs == nil {
		return // only classes are known
	}
	seq, cl := b.seq, b.classes
	const maxOpen = 63
	b.opens, b.found = b.opens[:0], b.found[:0]
	// Two pairs of angle brackets are the same characters.
	same := func(r rune) rune {
		switch r {
		case 0x2329:
			return 0x3008
		case 0x232A:
			return 0x3009
		}
		return r
	}
scan:
	for k, i := range seq {
		if cl[i] != bON {
			continue
		}
		r := same(rs[i])
		if c := other(brackets[:], r); c != 0 {
			if len(b.opens) == maxOpen {
				b.found = b.found[:0]
				break scan
			}
			b.opens = append(b.opens, opening{k, same(c)})
			continue
		}
		for j := len(b.opens) - 1; j >= 0; j-- {
			if b.opens[j].close == r {
				b.found = append(b.found, [2]int{b.opens[j].at, k})
				b.opens = b.opens[:j]
				break
			}
		}
	}
	// In the order of the opening brackets.
	for i := 1; i < len(b.found); i++ {
		for j := i; j > 0 && b.found[j][0] < b.found[j-1][0]; j-- {
			b.found[j], b.found[j-1] = b.found[j-1], b.found[j]
		}
	}
	for _, f := range b.found {
		var some, own bool
		for _, i := range seq[f[0]+1 : f[1]] {
			if s := strong(cl[i]); s == dir {
				own = true
				break
			} else if s != bON {
				some = true
			}
		}
		to := dir
		switch {
		case own:
		case some:
			before := sos
			for k := f[0] - 1; k >= 0; k-- {
				if s := strong(cl[seq[k]]); s != bON {
					before = s
					break
				}
			}
			if before != dir {
				to = before
			}
		default:
			continue
		}
		for _, k := range f {
			cl[seq[k]] = to
			// Marks on a bracket go with it.
			for k++; k < len(seq) && b.given[seq[k]] == bNSM; k++ {
				cl[seq[k]] = to
			}
		}
	}
}

// Order returns the runs of equal level in levels in the order they are seen
// from left to right (L2). Each is where it starts and ends.
func Order(levels []uint8) [][2]int {
	var runs [][2]int
	high, low := uint8(0), uint8(255)
	for i := 0; i < len(levels); {
		j := i
		for j < len(levels) && levels[j] == levels[i] {
			j++
		}
		runs = append(runs, [2]int{i, j})
		high = max(high, levels[i])
		if levels[i]&1 != 0 {
			low = min(low, levels[i])
		}
		i = j
	}
	for l := high; l >= low && l > 0; l-- {
		for i := 0; i < len(runs); {
			j := i
			for j < len(runs) && levels[runs[j][0]] >= l {
				j++
			}
			for a, z := i, j-1; a < z; a, z = a+1, z-1 {
				runs[a], runs[z] = runs[z], runs[a]
			}
			i = max(j, i+1)
		}
	}
	return runs
}
