package ui

import (
	"slices"

	"github.com/0xdsqr/gesso/text"
)

// Where the characters of a text field are on their lines. Text that runs from
// left to right is as wide up to a caret as TextField.carets says, wherever it
// is broken into lines. Any other has to be laid out line by line, and its
// carets do not go from left to right.

// seenLine is a line with text that runs from right to left, as it is seen.
type seenLine struct {
	known bool
	right bool   // the paragraph runs from right to left
	text  string // with a mark at the start if it needs one to run that way
	marks int    // how many runes of text are not of the field
	xs    []float32
}

// span returns the runes of line l. A single-line field has one.
func (f *TextField) lineSpan(l int) span {
	if !f.Multiline || l >= len(f.lines) {
		return span{0, len(f.text)}
	}
	return f.lines[l]
}

// lineText returns line l as it is drawn.
func (f *TextField) lineText(l int) string {
	switch {
	case f.mixed:
		return f.look(l).text
	case !f.Multiline:
		return f.shown
	}
	b := f.lineBytes[l]
	return f.shown[b.start:b.end]
}

// look lays out a line of mixed text, once.
func (f *TextField) look(l int) *seenLine {
	for len(f.seen) <= l {
		f.seen = append(f.seen, seenLine{})
	}
	s := &f.seen[l]
	if s.known {
		return s
	}
	sp := f.lineSpan(l)
	lo, hi := f.lineAt(sp.start)
	if hi > lo && f.text[hi-1] == '\n' {
		hi--
	}
	some, right := text.RightToLeft(string(f.text[lo:hi]))
	s.known, s.right, s.text, s.marks = true, right, string(f.text[sp.start:sp.end]), 0
	if _, line := text.RightToLeft(s.text); some && line != right {
		mark := "\u200E"
		if right {
			mark = "\u200F"
		}
		s.text, s.marks = mark+s.text, 1
	}
	s.xs = f.face.Carets(s.text, s.xs)[s.marks:]
	return s
}

// caretX returns how far from the left of line l a caret before rune i is.
func (f *TextField) caretX(l, i int) float32 {
	sp := f.lineSpan(l)
	if !f.mixed {
		return f.carets[i] - f.carets[sp.start]
	}
	xs := f.look(l).xs
	return xs[min(max(i-sp.start, 0), len(xs)-1)]
}

// cursorX is caretX for the field's own caret.
func (f *TextField) cursorX(l int) float32 {
	if f.mixed && f.trailAt == f.cursor+1 && f.trailRev == f.rev && f.cursor > f.lineSpan(l).start {
		if s, right := f.charAt(l, f.prevChar(f.cursor)); right {
			return s.X0
		} else if s.X1 > s.X0 {
			return s.X1
		}
	}
	return f.caretX(l, f.cursor)
}

// spans returns where on line l the runes from a up to b are seen.
func (f *TextField) spans(l, a, b int) []text.Span {
	if a >= b {
		return nil
	}
	if !f.mixed {
		return []text.Span{{X0: f.caretX(l, a), X1: f.caretX(l, b)}}
	}
	s, sp := f.look(l), f.lineSpan(l)
	return f.face.Spans(s.text, a-sp.start+s.marks, b-sp.start+s.marks, nil)
}

// withBreak adds something to see for a selected line break.
func (f *TextField) withBreak(l int, spans []text.Span) []text.Span {
	const w = 4
	sp := f.lineSpan(l)
	end := float32(0)
	if sp.end > sp.start {
		if f.mixed && f.look(l).right {
			return spans // it is off the left edge
		}
		if all := f.spans(l, sp.start, sp.end); len(all) > 0 {
			end = all[len(all)-1].X1
		}
	}
	if n := len(spans); n > 0 && spans[n-1].X1 == end {
		spans[n-1].X1 += w
		return spans
	}
	return append(spans, text.Span{X0: end, X1: end + w})
}

// charAt returns where the character at rune i of a line of mixed text is, and
// whether it runs from right to left.
func (f *TextField) charAt(l, i int) (s text.Span, right bool) {
	ss := f.spans(l, i, min(f.nextChar(i), f.lineSpan(l).end))
	if len(ss) == 0 {
		x := f.caretX(l, i)
		return text.Span{X0: x, X1: x}, false
	}
	s = ss[0]
	x := f.caretX(l, i)
	return s, s.X1-x < x-s.X0
}

// hit returns the place on line l of the caret nearest to x, and whether it
// belongs to the character before it.
func (f *TextField) hit(l int, x float32) (i int, trail bool) {
	sp, last := f.lineSpan(l), len(f.text)
	if f.Multiline {
		last = f.lineLast(l)
	}
	if !f.mixed {
		x += f.carets[sp.start]
		at, _ := slices.BinarySearch(f.carets[sp.start:last+1], x)
		at = min(at+sp.start, last)
		if at > sp.start && x-f.carets[at-1] < f.carets[at]-x {
			at--
		}
		return f.snap(at), false
	}
	best := float32(-1)
	i = sp.start
	for c := sp.start; c < sp.end; c = f.nextChar(c) {
		s, right := f.charAt(l, c)
		off := max(s.X0-x, x-s.X1, 0)
		if s.X0 == s.X1 || best >= 0 && off >= best {
			continue
		}
		best = off
		if i, trail = c, false; (x > (s.X0+s.X1)/2) != right {
			i, trail = f.nextChar(c), true
		}
	}
	if i > last {
		return last, false
	}
	return i, trail
}

// sideways returns where the caret goes in mixed text for the left or right
// arrow, and whether it then belongs to the character before it. It always
// moves the way the arrow points, which through text in the other direction is
// backwards.
func (f *TextField) sideways(right, collapse bool) (to int, trail bool) {
	l := f.caretLine(f.cursor)
	if collapse {
		lo, hi := f.Selection()
		a, b := f.caretLine(lo), f.caretLine(hi)
		before := f.caretX(a, lo) <= f.caretX(b, hi)
		if a != b {
			before = !f.look(l).right
		}
		if before != right {
			return lo, false
		}
		return hi, true
	}
	sp, x := f.lineSpan(l), f.cursorX(l)
	const near = 0.01
	best, found := float32(0), -1
	bestRight := false
	for c := sp.start; c < sp.end; c = f.nextChar(c) {
		s, backwards := f.charAt(l, c)
		if s.X0 == s.X1 {
			continue
		}
		d := x - s.X1
		if right {
			d = s.X0 - x
		}
		if d >= -near && (found < 0 || d < best) {
			best, found, bestRight = d, c, backwards
		}
	}
	if found >= 0 {
		if bestRight == right {
			return found, false
		}
		to = min(f.nextChar(found), sp.end)
		if to == sp.end {
			f.endAt, f.endRev = to+1, f.rev
		}
		return to, true
	}
	// Past the end of the line.
	f.endAt = 0
	if right != f.look(l).right {
		if f.Multiline && l+1 < len(f.lines) {
			return f.lines[l+1].start, false
		}
		return len(f.text), true
	}
	if f.Multiline && l > 0 {
		return f.lineLast(l - 1), true
	}
	return 0, false
}
