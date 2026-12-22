package text

import (
	"unicode/utf8"

	"github.com/0xdsqr/gesso/internal/opentype"
	"github.com/0xdsqr/gesso/internal/shape"
)

// Most text needs no shaping: each character is one glyph, moved at most by
// kerning. [Face.scan] finds out whether that is so, and [Face.walk] lays such
// a string out without looking at it twice. Any other goes through a line,
// which is kept, since shaping takes several times as long.

// shaping is what a font needs to tell whether text is plain, and to shape it.
type shaping struct {
	shaper *shape.Shaper
	ascii  [128]asciiRow
	pairs  []pairSlot
}

// asciiRow has a bit for each ASCII character that is not plain, or not so
// after the character the row is for. Row 0 is for the start of a string.
type asciiRow struct {
	known bool
	bits  [2]uint64
}

// pairSlot is a pair of glyphs and whether they react, like [kernPair].
type pairSlot struct {
	pair   uint64
	reacts bool
}

func (f *Font) shape() *shape.Shaper {
	if f.shaper == nil {
		f.shaper = shape.NewShaper(f.ot)
	}
	return f.shaper
}

// plainRune reports whether r, which has glyph g in the font, looks the same
// whatever is next to it, except for the glyphs it reacts to.
func (f *Font) plainRune(r rune, g opentype.GlyphID) bool {
	switch {
	case shape.RightToLeft([]rune{r}), r >= 0x1100 && r <= 0x11FF: // jamo make syllables
		return false
	case g == 0 || shape.Ignorable(r) || f.color != nil:
		return true
	}
	return f.shape().Simple(shape.ScriptOf(r), r, g)
}

func (f *Font) asciiRow(a byte) *asciiRow {
	row := &f.ascii[a]
	if row.known {
		return row
	}
	row.known = true
	latin := shape.ScriptOf('a')
	ga := f.ot.Glyph(rune(a))
	for b := byte(' '); b < 0x7F; b++ {
		g := f.ot.Glyph(rune(b))
		if g == 0 || !f.plainRune(rune(b), g) || a >= ' ' && ga != 0 && f.shape().Reacts(latin, ga, g) {
			row.bits[b>>6] |= 1 << (b & 63)
		}
	}
	return row
}

func (f *Font) reacts(script shape.Script, a, b opentype.GlyphID) bool {
	if a == 0 || b == 0 || f.color != nil {
		return false
	}
	if f.pairs == nil {
		f.pairs = make([]pairSlot, kernSlots)
	}
	pair := uint64(script)<<32 | uint64(a)<<16 | uint64(b) + 1
	p := &f.pairs[(uint32(a)*31+uint32(b))%kernSlots]
	if p.pair != pair {
		*p = pairSlot{pair, f.shape().Reacts(script, a, b)}
	}
	return p.reacts
}

// plain reports whether s needs no shaping. ASCII is quicker to look at again
// than to look up.
func (fc *Face) plain(s string) bool {
	ascii, plain := fc.font.plainASCII(s)
	if plain && ascii < len(s) {
		return fc.width(s).plain
	}
	return plain
}

// plainASCII returns how much of s before the first character that is not
// ASCII it looked at, and whether that is plain.
func (f *Font) plainASCII(s string) (n int, plain bool) {
	row := &f.ascii[0]
	if !row.known {
		f.asciiRow(0)
	}
	for i := range len(s) {
		c := s[i]
		if c >= utf8.RuneSelf {
			return i, true
		}
		if row.bits[c>>6]>>(c&63)&1 != 0 {
			return i, false
		}
		if row = &f.ascii[c]; !row.known {
			f.asciiRow(c)
		}
	}
	return len(s), true
}

// scan is [Face.plain] without remembering the answer.
func (fc *Face) scan(s string) bool {
	i, plain := fc.font.plainASCII(s)
	if !plain || i == len(s) {
		return plain
	}
	var last glyphRef
	if i > 0 {
		last = fc.plainRef(rune(s[i-1]))
	}
	for _, r := range s[i:] {
		g := fc.plainRef(r)
		if !g.plain {
			return false
		}
		if g.face == last.face && g.face.font.reacts(max(g.script, last.script), last.idx, g.idx) {
			return false
		}
		last = g
	}
	return true
}

// plainRef is [Face.ref] for a character that may be ASCII.
func (fc *Face) plainRef(r rune) glyphRef {
	if r < 0 || r >= utf8.RuneSelf {
		return fc.ref(r)
	}
	f, g := fc.lookup(r)
	plain := g == 0 || f == fc && fc.font.asciiRow(0).bits[r>>6]&(1<<(r&63)) == 0
	return glyphRef{face: f, idx: g, script: shape.ScriptOf('a'), plain: plain}
}

// line is a string laid out on one line.
type line struct {
	glyphs []lineGlyph
	// Where each character is seen, from its left edge to its right one. All
	// of what makes one user-perceived character counts as the first of its
	// runes. The others have no width and are where that one starts.
	edges []edge
	width fixed
}

type lineGlyph struct {
	face *Face
	id   opentype.GlyphID
	x, y fixed // y goes up
}

type edge struct {
	lo, hi fixed
	right  bool // to left
	first  bool // of a user-perceived character
}

func (e edge) start() fixed {
	if e.right {
		return e.hi
	}
	return e.lo
}

func (e edge) end() fixed {
	if e.right {
		return e.lo
	}
	return e.hi
}

type lineKey struct {
	s    string
	ppem fixed
}

const maxCachedLine = 1 << 17

func (fc *Face) line(s string, ppem fixed) *line {
	k := lineKey{s, ppem}
	if l, ok := fc.lines[k]; ok {
		return l
	}
	if fc.lineLen += len(s) + 16; fc.lineLen > maxCachedLine {
		clear(fc.lines)
		fc.lineLen = len(s) + 16
	}
	l := fc.shapeLine(s, ppem)
	fc.lines[k] = l
	return l
}

// piece is part of a string in one font, script and direction.
type piece struct {
	face   *Face
	script shape.Script
	lo, hi int
	kind   pieceKind
	glyph  opentype.GlyphID // for a single one
	half   opentype.GlyphID // drawn over it, or 0
}

type pieceKind uint8

const (
	pieceText pieceKind = iota
	pieceGlyph
	pieceApart // each character by itself
	pieceTab
	pieceNothing
)

func (fc *Face) shapeLine(s string, ppem fixed) *line {
	rs := fc.runeBuf[:0]
	for _, r := range s {
		rs = append(rs, r)
	}
	fc.runeBuf = rs
	l := &line{edges: make([]edge, len(rs))}
	for i := range rs {
		l.edges[i].first = Boundary(rs, i)
	}
	var levels []uint8
	if shape.RightToLeft(rs) {
		var b shape.Bidi
		b.Resolve(rs, -1)
		levels = b.Levels
	} else {
		levels = make([]uint8, len(rs))
	}
	pieces := fc.pieces(s, rs, levels, l.edges)
	var pen fixed
	at := 0
	order := make([]int, len(pieces))
	for i := range order {
		order[i] = i
	}
	if len(pieces) > 1 {
		// Order gives runs of characters; put the pieces in each in place.
		first := make([]int, len(rs)+1)
		for i, p := range pieces {
			first[p.lo] = i
		}
		first[len(rs)] = len(pieces)
		for _, r := range shape.Order(levels) {
			a, z := first[r[0]], first[r[1]]
			for k := range z - a {
				if levels[r[0]]&1 != 0 {
					order[at] = z - 1 - k
				} else {
					order[at] = a + k
				}
				at++
			}
		}
	}
	for _, i := range order {
		pen = fc.place(l, rs, pieces[i], levels[pieces[i].lo]&1 != 0, pen, ppem)
	}
	l.width = pen
	return l
}

// pieces splits a string into parts that can be shaped at once. No part is of
// more than one level.
func (fc *Face) pieces(s string, rs []rune, levels []uint8, edges []edge) []piece {
	scripts := shape.Scripts(rs, nil)
	var out []piece
	at := 0 // in s
	for i := 0; i < len(rs); {
		j, end := i, at
		for j == i || j < len(rs) && !edges[j].first {
			_, n := utf8.DecodeRuneInString(s[end:])
			end += n
			j++
		}
		p := fc.pick(s[at:], rs[i:j], scripts[i])
		p.lo, p.hi = i, j
		at = end
		// Marks take the level of their letter, but a mark that follows
		// nothing it could be on may not.
		for k := i + 1; k < j; k++ {
			levels[k] = levels[i]
		}
		i = j
		if n := len(out); n > 0 && p.kind == pieceText && levels[p.lo] == levels[out[n-1].lo] {
			if q := &out[n-1]; q.kind == pieceText && q.face == p.face && q.script == p.script {
				q.hi = p.hi
				continue
			}
		}
		out = append(out, p)
	}
	return out
}

// pick chooses how to draw one user-perceived character, rs, which s starts
// with.
func (fc *Face) pick(s string, rs []rune, script shape.Script) piece {
	r := rs[0]
	if r == '\t' {
		return piece{kind: pieceTab}
	}
	if clusterStart(s, r, utf8.RuneLen(r)) {
		if f, g, n := fc.cluster(s); n > 0 {
			return piece{face: f, glyph: g.left, half: g.right, kind: pieceGlyph}
		}
	}
	g := fc.plainRef(r)
	if g.idx == 0 && len(rs) == 1 {
		return piece{kind: pieceNothing}
	}
	if g.face.font.color != nil {
		return piece{kind: pieceApart}
	}
	known := g.face.font.ot.Glyph(r) != 0
	if len(rs) > 1 && (!known || !g.face.font.shape().Covers(rs, script)) && !fc.font.fallback {
		// Another font may have all of it.
		if fc.font.shape().Covers(rs, script) {
			return piece{face: fc, script: script}
		}
		for i := range len(fallbackPaths) {
			if f := fallbackFont(i); f != nil && f.color == nil && f.shape().Covers(rs, script) {
				return piece{face: fc.sub(i, f), script: script}
			}
		}
	}
	if !known {
		return piece{face: g.face, glyph: g.idx, kind: pieceGlyph} // a question mark
	}
	return piece{face: g.face, script: script}
}

// place adds the glyphs of a piece to the line, starting at pen, and returns
// where they end.
func (fc *Face) place(l *line, rs []rune, p piece, right bool, pen, ppem fixed) fixed {
	extra := fixed(float32(ppem) * fc.bold)
	from := pen
	switch p.kind {
	case pieceTab:
		pen = fc.tabStop(pen, ppem, extra)
	case pieceGlyph:
		if p.glyph != 0 {
			l.glyphs = append(l.glyphs, lineGlyph{face: p.face, id: p.glyph, x: pen})
			if p.half != 0 {
				l.glyphs = append(l.glyphs, lineGlyph{face: p.face, id: p.half, x: pen})
			}
			pen += p.face.advance(p.face.advances(ppem), p.glyph, ppem) + extra
		}
	case pieceApart:
		for _, r := range rs[p.lo:p.hi] {
			if f, g := fc.lookup(r); g != 0 {
				l.glyphs = append(l.glyphs, lineGlyph{face: f, id: g, x: pen})
				pen += f.advance(f.advances(ppem), g, ppem) + extra
			}
		}
	case pieceText:
		return fc.placeText(l, rs, p, right, pen, ppem, extra)
	}
	l.split(p.lo, p.hi, from, pen, right)
	return pen
}

// group is the glyphs that stand for some characters together.
type group struct {
	start  int
	lo, hi fixed
}

func (fc *Face) placeText(l *line, rs []rune, p piece, right bool, pen, ppem, extra fixed) fixed {
	ot := p.face.font.ot
	glyphs := p.face.font.shape().Shape(rs, p.lo, p.hi, p.script, right)
	var groups []group
	add := func(g *opentype.ShapedGlyph) (lo, hi fixed) {
		lo = pen
		if g.Joiner == opentype.Visible || g.Changed {
			if g.ID != 0 {
				l.glyphs = append(l.glyphs, lineGlyph{p.face, g.ID, pen + scale(ot, int(g.X), ppem), scale(ot, int(g.Y), ppem)})
			}
			if g.Advance != 0 {
				pen += scale(ot, int(g.Advance), ppem) + extra
			}
		}
		return min(lo, pen), max(lo, pen)
	}
	// Glyphs that swapped places, or that are part of a character, belong
	// together.
	note := func(at int, lo, hi fixed) {
		at = min(max(at, p.lo), p.hi-1)
		n := len(groups)
		if n > 0 && (at <= groups[n-1].start || !l.edges[at].first) {
			for n > 1 && at < groups[n-1].start {
				groups[n-2].lo, groups[n-2].hi = min(groups[n-2].lo, groups[n-1].lo), max(groups[n-2].hi, groups[n-1].hi)
				n--
			}
			groups = groups[:n]
			g := &groups[n-1]
			g.lo, g.hi = min(g.lo, lo), max(g.hi, hi)
			return
		}
		groups = append(groups, group{at, lo, hi})
	}
	start := pen
	if !right {
		for i := range glyphs {
			lo, hi := add(&glyphs[i])
			note(int(glyphs[i].Cluster), lo, hi)
		}
	} else {
		at := make([][2]fixed, len(glyphs))
		for i := len(glyphs) - 1; i >= 0; i-- {
			at[i][0], at[i][1] = add(&glyphs[i])
		}
		for i := range glyphs {
			note(int(glyphs[i].Cluster), at[i][0], at[i][1])
		}
	}
	if len(groups) == 0 {
		groups = append(groups, group{lo: start, hi: start})
	}
	groups[0].start = p.lo
	for i, g := range groups {
		end := p.hi
		if i+1 < len(groups) {
			end = groups[i+1].start
		}
		l.split(g.start, end, g.lo, g.hi, right)
	}
	return pen
}

// split shares the space from lo to hi among the characters from a to b, which
// are drawn together.
func (l *line) split(a, b int, lo, hi fixed, right bool) {
	n := fixed(0)
	for i := a; i < b; i++ {
		if i == a || l.edges[i].first {
			n++
		}
	}
	k, start := fixed(-1), lo
	for i := a; i < b; i++ {
		e := &l.edges[i]
		e.right = right
		if i > a && !e.first {
			e.lo, e.hi = start, start
			continue
		}
		k++
		if right {
			e.lo, e.hi = hi-(hi-lo)*(k+1)/n, hi-(hi-lo)*k/n
		} else {
			e.lo, e.hi = lo+(hi-lo)*k/n, lo+(hi-lo)*(k+1)/n
		}
		start = e.start()
	}
}

func (l *line) carets(dst []float32) []float32 {
	end := fixed(0)
	for _, e := range l.edges {
		dst = append(dst, fromFixed(e.start()))
		if e.first {
			end = e.end()
		}
	}
	return append(dst, fromFixed(end))
}

// Advances appends to dst[:0] how wide the text before each rune of s is, and
// then the whole of it. It is the same as [Face.Carets], except that it never
// goes down where text runs from right to left. It is for finding where to
// break lines.
func (fc *Face) Advances(s string, dst []float32) []float32 {
	if fc.plain(s) {
		return fc.Carets(s, dst)
	}
	dst = dst[:0]
	var x fixed
	for _, e := range fc.line(s, toFixed(fc.size)).edges {
		dst = append(dst, fromFixed(x))
		x += e.hi - e.lo
	}
	return append(dst, fromFixed(x))
}

// Span is part of a line, from its left edge to its right one, in points.
type Span struct{ X0, X1 float32 }

// Spans appends to dst[:0] where the runes of s from lo up to hi are seen, from
// left to right. That is in more than one place if s has text in both
// directions.
func (fc *Face) Spans(s string, lo, hi int, dst []Span) []Span {
	dst = dst[:0]
	l := fc.line(s, toFixed(fc.size))
	lo, hi = max(lo, 0), min(hi, len(l.edges))
	for i := lo; i < hi; i++ {
		e := l.edges[i]
		if e.lo == e.hi {
			continue
		}
		// Add it to those it touches.
		a, b := fromFixed(e.lo), fromFixed(e.hi)
		at := 0
		for at < len(dst) && dst[at].X1 < a {
			at++
		}
		end := at
		for end < len(dst) && dst[end].X0 <= b {
			a, b = min(a, dst[end].X0), max(b, dst[end].X1)
			end++
		}
		if end == at {
			dst = append(dst, Span{})
			copy(dst[at+1:], dst[at:])
		} else {
			dst = append(dst[:at+1], dst[end:]...)
		}
		dst[at] = Span{a, b}
	}
	return dst
}

// RightToLeft reports whether any of s could run from right to left, and
// whether s as a whole does, which its first letter decides.
func RightToLeft(s string) (some, whole bool) {
	for i := range len(s) {
		if s[i] >= 0xD6 { // nothing before U+0590 does
			rs := []rune(s)
			if !shape.RightToLeft(rs) {
				return false, false
			}
			var b shape.Bidi
			b.Resolve(rs, -1)
			return true, b.Base != 0
		}
	}
	return false, false
}

// steps calls fn with the place in s of each rune and how wide what is before
// it is, until fn returns false.
func (fc *Face) steps(s string, fn func(i int, x float32) bool) {
	ppem := toFixed(fc.size)
	if fc.plain(s) {
		fc.walk(s, ppem, func(i int, _ *Face, _ opentype.GlyphID, x float32) bool { return fn(i, x) })
		return
	}
	edges, k, x := fc.line(s, ppem).edges, 0, fixed(0)
	for i := range s {
		if !fn(i, fromFixed(x)) {
			return
		}
		x += edges[k].hi - edges[k].lo
		k++
	}
}
