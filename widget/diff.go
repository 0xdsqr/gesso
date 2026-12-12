package widget

import (
	"math"
	"strconv"
	"unicode/utf8"
	"unsafe"

	"github.com/0xdsqr/gesso/diff"
	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/text"
	"github.com/0xdsqr/gesso/theme"
	"github.com/0xdsqr/gesso/ui"
)

// Diff shows a [diff.File] as a scrolling list of its lines, interleaved or
// side by side, with line numbers, + and − markers, tinted added and removed
// lines, and the words that changed within them highlighted more strongly.
// Each hunk starts with its @@ line; clicking it, or the row after the last
// hunk, shows more of the unchanged lines hidden there when the file's old
// text is known.
//
// The list is virtualized: only the rows on screen are built and drawn, so
// a diff of fifty thousand lines costs the same per frame as a short one.
// Long lines are cut off at the edge rather than wrapped. Clicking the list
// gives it focus, and the arrow keys, Page Up, Page Down, Home and End then
// scroll it.
type Diff struct {
	// File is the diff to show.
	File *diff.File
	// Split shows the old text on the left and the new on the right,
	// instead of removed lines above added ones.
	Split bool
	// Face is the monospaced face lines are drawn in. Nil uses the theme's
	// Mono face, or Go Mono at 12 points when the theme has none.
	Face *text.Face
	// Highlight, if set, colours the text of a line for syntax
	// highlighting. It is called with each line on screen every frame, so it
	// should be quick, and returns spans in order; text outside them takes
	// the theme's text colour.
	Highlight func(line string) []Span
}

// Span colours the bytes Start to End of a line, for [Diff.Highlight].
type Span struct {
	// Start and End are byte offsets into the line.
	Start, End int
	// Color is the text colour of the span.
	Color gfx.Color
}

// expandStep is how many hidden lines one click on a hunk header shows.
const expandStep = 20

// tabWidth is how many columns a tab advances to.
const tabWidth = 4

type rowKind uint8

const (
	rowLine rowKind = iota
	rowGap
)

// diffRow is one row of the list: a line (both sides of one in split mode)
// or the header of the hidden lines before hunk gap (or after the last).
type diffRow struct {
	kind rowKind
	gap  int32
	l, r *diff.Line
}

// diffView is what a Diff remembers between frames: the rows, rebuilt only
// when the file, mode or expanded gaps change.
type diffView struct {
	file    *diff.File
	split   bool
	dirty   bool
	gen     uint64
	gaps    []diff.Gap
	shown   []int
	heads   []string
	labels  []string
	rows    []diffRow
	extra   [][]diff.Line
	digits  int
	hasRows bool
}

func (v *diffView) sync(f *diff.File, split bool) {
	if f != v.file {
		v.file, v.shown, v.dirty = f, nil, true
	}
	if split != v.split || !v.hasRows {
		v.split, v.dirty = split, true
	}
	if !v.dirty {
		return
	}
	v.dirty, v.hasRows = false, true
	v.gen++
	v.rebuild()
}

// expand shows up to expandStep more lines of gap g, or all of them when
// only a few more would be left.
func (v *diffView) expand(g int) {
	if g >= len(v.shown) {
		return
	}
	n := v.shown[g] + expandStep
	if v.gaps[g].Count-n < expandStep/2 {
		n = v.gaps[g].Count
	}
	v.shown[g] = min(n, v.gaps[g].Count)
	v.dirty = true
}

func (v *diffView) rebuild() {
	v.rows, v.extra = v.rows[:0], v.extra[:0]
	v.heads, v.labels = v.heads[:0], v.labels[:0]
	if v.file == nil {
		v.gaps = nil
		return
	}
	f := v.file
	v.gaps = f.Gaps()
	if len(v.shown) != len(v.gaps) {
		v.shown = make([]int, len(v.gaps))
	}
	top := 0
	for i, g := range v.gaps {
		shown := v.shown[i]
		last := i == len(f.Hunks)
		hidden := g.Count - shown
		label := ""
		if hidden > 0 {
			label = strconv.Itoa(hidden) + " unchanged line"
			if hidden != 1 {
				label += "s"
			}
		}
		if !last {
			h := &f.Hunks[i]
			v.heads = append(v.heads, hunkHeader(h, shown))
		} else {
			v.heads = append(v.heads, "")
		}
		v.labels = append(v.labels, label)
		if last {
			v.lines(f.Unchanged(diff.Gap{Old: g.Old, New: g.New, Count: shown}), true)
			if hidden > 0 {
				v.rows = append(v.rows, diffRow{kind: rowGap, gap: int32(i)})
			}
			top = max(top, g.Old+g.Count, g.New+g.Count)
			continue
		}
		if hidden > 0 || shown == 0 {
			v.rows = append(v.rows, diffRow{kind: rowGap, gap: int32(i)})
		}
		v.lines(f.Unchanged(diff.Gap{Old: g.Old + hidden, New: g.New + hidden, Count: shown}), true)
		h := &f.Hunks[i]
		v.lines(h.Lines, false)
		top = max(top, h.OldStart+h.OldCount, h.NewStart+h.NewCount)
	}
	v.digits = max(len(strconv.Itoa(top)), 2)
}

// hunkHeader is the @@ line of h with shown hidden lines above it revealed.
func hunkHeader(h *diff.Hunk, shown int) string {
	c := *h
	c.Lines, c.Section = nil, ""
	if shown > 0 {
		c.OldStart, c.NewStart = c.OldStart-shown, c.NewStart-shown
		c.OldCount, c.NewCount = c.OldCount+shown, c.NewCount+shown
		if h.OldCount == 0 {
			c.OldStart++
		}
		if h.NewCount == 0 {
			c.NewStart++
		}
	}
	return c.Header()
}

// lines appends rows for ls. Lines the view made itself are kept in extra
// so the rows' pointers stay valid.
func (v *diffView) lines(ls []diff.Line, own bool) {
	if len(ls) == 0 {
		return
	}
	if own {
		v.extra = append(v.extra, ls)
	}
	if !v.split {
		for k := range ls {
			v.rows = append(v.rows, diffRow{l: &ls[k]})
		}
		return
	}
	for i := 0; i < len(ls); {
		if ls[i].Kind == diff.Context {
			v.rows = append(v.rows, diffRow{l: &ls[i], r: &ls[i]})
			i++
			continue
		}
		j := i
		for j < len(ls) && ls[j].Kind != diff.Context {
			j++
		}
		start := len(v.rows)
		nr, na := 0, 0
		for k := i; k < j; k++ {
			p := &ls[k]
			if p.Kind == diff.Removed {
				if start+nr == len(v.rows) {
					v.rows = append(v.rows, diffRow{})
				}
				v.rows[start+nr].l = p
				nr++
			} else {
				if start+na == len(v.rows) {
					v.rows = append(v.rows, diffRow{})
				}
				v.rows[start+na].r = p
				na++
			}
		}
		i = j
	}
}

// diffLook is the diff's palette, derived from the theme.
type diffLook struct {
	base, text, num, divider, empty gfx.Color
	hunkBg, hunkHover, hunkText     gfx.Color
	hunkMuted, icon                 gfx.Color
	add, del                        diffTint
}

// diffTint colours one kind of changed line.
type diffTint struct{ line, gutter, word, num, mark gfx.Color }

func lookFor(t *theme.Theme) diffLook {
	c := t.Color
	base := c.Surface
	tint := func(hue gfx.Color) diffTint {
		line, gutter, word := float32(0.10), float32(0.17), float32(0.27)
		if t.Dark {
			line, gutter, word = 0.13, 0.20, 0.32
		}
		return diffTint{
			line:   gfx.Lerp(base, hue, line),
			gutter: gfx.Lerp(base, hue, gutter),
			word:   gfx.Lerp(base, hue, word),
			num:    gfx.Lerp(c.TextMuted, hue, 0.75),
			mark:   hue,
		}
	}
	hunk := float32(0.07)
	empty := float32(0.025)
	if t.Dark {
		hunk, empty = 0.12, 0.03
	}
	hunkBg := gfx.Lerp(base, c.Accent, hunk)
	return diffLook{
		base:      base,
		text:      c.Text,
		num:       c.TextSubtle,
		divider:   c.Divider,
		empty:     gfx.Lerp(base, c.Text, empty),
		hunkBg:    hunkBg,
		hunkHover: over(hunkBg, c.Hover),
		hunkText:  gfx.Lerp(c.TextMuted, c.Accent, 0.55),
		hunkMuted: c.TextMuted,
		icon:      gfx.Lerp(c.TextMuted, c.Accent, 0.4),
		add:       tint(c.Success),
		del:       tint(c.Danger),
	}
}

func (lk *diffLook) hash() uint64 {
	return colors(0, lk.base, lk.text, lk.num, lk.divider, lk.empty, lk.hunkBg, lk.hunkHover, lk.hunkText, lk.hunkMuted, lk.icon,
		lk.add.line, lk.add.gutter, lk.add.word, lk.add.num, lk.add.mark,
		lk.del.line, lk.del.gutter, lk.del.word, lk.del.num, lk.del.mark)
}

// diffMetrics are the sizes rows are laid out with.
type diffMetrics struct {
	face     *text.Face
	cw       float32
	rowH     float32
	baseline float32
	numW     float32
	markW    float32
}

const (
	numPad  = 10
	markPad = 8
)

func metricsFor(face *text.Face, digits int) diffMetrics {
	m := face.Metrics()
	cw := face.Measure("0")
	rowH := float32(math.Round(float64(face.Size() * 5 / 3)))
	rowH = max(rowH, float32(math.Ceil(float64(m.LineHeight)))+2)
	return diffMetrics{
		face:     face,
		cw:       cw,
		rowH:     rowH,
		baseline: (rowH-m.LineHeight)/2 + m.Ascent,
		numW:     float32(digits)*cw + 2*numPad,
		markW:    cw + 2*markPad,
	}
}

var monoFallback *text.Face

func monoFace(d *Diff, t *theme.Theme) *text.Face {
	switch {
	case d.Face != nil:
		return d.Face
	case t.Type.Mono != nil:
		return t.Type.Mono
	}
	if monoFallback == nil {
		monoFallback = text.FallbackMono().Face(12)
	}
	return monoFallback
}

// Node returns the diff as a list that fills the space it is given; give it
// a height with [ui.Node.H] or [ui.Node.Grow]. The key names the list, whose
// scroll position and expanded hunks are remembered under it.
func (d Diff) Node(cx *ui.Ctx, key string) *ui.Node {
	t := cx.Theme()
	v := ui.State[diffView](cx, key)
	v.sync(d.File, d.Split)
	face := monoFace(&d, t)
	lk := lookFor(t)
	m := metricsFor(face, v.digits)
	seed := ui.Mix(ui.Mix(ui.Mix(lk.hash(), uint64(uintptr(unsafe.Pointer(face)))), uint64(v.digits)), boolBits(d.Split))
	seed = ui.Mix(seed, v.gen)
	hl := d.Highlight
	p := &diffPaint{lk: lk, m: m, split: d.Split}
	return ui.List(len(v.rows), m.rowH, func(i int) *ui.Node {
		row := v.rows[i]
		if row.kind == rowGap {
			return p.gapRow(cx, key, v, int(row.gap), seed)
		}
		var sl, sr []Span
		if hl != nil {
			if row.l != nil {
				sl = hl(row.l.Text)
			}
			switch {
			case row.r == row.l:
				sr = sl
			case row.r != nil:
				sr = hl(row.r.Text)
			}
		}
		ver := ui.Mix(ui.Mix(seed, uint64(uintptr(unsafe.Pointer(row.l)))), uint64(uintptr(unsafe.Pointer(row.r))))
		ver = spansHash(spansHash(ver, sl), sr)
		return ui.Draw(func(c *gfx.Canvas, r geom.Rect) { p.line(c, r, row, sl, sr) }).Version(ver)
	}).Key(key).Focusable().Bg(lk.base)
}

func spansHash(h uint64, ss []Span) uint64 {
	h = ui.Mix(h, uint64(len(ss)))
	for _, s := range ss {
		h = ui.MixColor(ui.Mix(ui.Mix(h, uint64(s.Start)), uint64(s.End)), s.Color)
	}
	return h
}

// diffPaint draws rows with one frame's palette and metrics.
type diffPaint struct {
	lk    diffLook
	m     diffMetrics
	split bool
}

func (p *diffPaint) gapRow(cx *ui.Ctx, key string, v *diffView, g int, seed uint64) *ui.Node {
	head, label := v.heads[g], v.labels[g]
	section := ""
	if g < len(v.file.Hunks) {
		section = v.file.Hunks[g].Section
	}
	expandable := v.file.Expandable() && v.gaps[g].Count > v.shown[g]
	k := key + ":gap:" + strconv.Itoa(g)
	hover := expandable && cx.Hovered(k)
	n := ui.Draw(func(c *gfx.Canvas, r geom.Rect) { p.gap(c, r, head, section, label, expandable, hover) })
	n.Version(ui.Mix(ui.Mix(ui.MixString(ui.MixString(ui.MixString(seed, head), section), label), boolBits(expandable)), boolBits(hover)))
	if expandable {
		n.Key(k).OnClick(func() { v.expand(g) })
	}
	return n
}

func (p *diffPaint) gutterW() float32 {
	if p.split {
		return p.m.numW
	}
	return 2 * p.m.numW
}

func (p *diffPaint) gap(c *gfx.Canvas, r geom.Rect, head, section, label string, expandable, hover bool) {
	lk, m := &p.lk, &p.m
	bg := lk.hunkBg
	if hover {
		bg = lk.hunkHover
	}
	c.FillRect(r, bg)
	gw := p.gutterW()
	if expandable {
		gutter := geom.Rect{X: r.X, Y: r.Y, W: gw, H: r.H}
		c.FillRect(gutter, gfx.Lerp(bg, lk.icon, 0.12))
		unfoldIcon(c, geom.Rect{X: gutter.X + (gutter.W-12)/2, Y: r.Y + (r.H-12)/2, W: 12, H: 12}, lk.icon)
	}
	y := r.Y + m.baseline
	x := r.X + gw + m.markW
	c.PushClip(geom.Rect{X: x, Y: r.Y, W: max(r.MaxX()-x, 0), H: r.H})
	end := r.MaxX() - markPad
	if label != "" {
		lw := m.face.Measure(label)
		end -= lw
		m.face.Draw(c, label, geom.Point{X: end, Y: y}, lk.hunkMuted)
		end -= 2 * markPad
	}
	if head != "" {
		c.PushClip(geom.Rect{X: x, Y: r.Y, W: max(end-x, 0), H: r.H})
		m.face.Draw(c, head, geom.Point{X: x, Y: y}, lk.hunkText)
		if section != "" {
			sx := x + m.face.Measure(head) + m.cw
			m.face.Draw(c, section, geom.Point{X: sx, Y: y}, lk.hunkMuted)
		}
		c.PopClip()
	}
	c.PopClip()
}

// unfoldIcon draws a chevron pointing up over one pointing down, filling r.
func unfoldIcon(c *gfx.Canvas, r geom.Rect, col gfx.Color) {
	var p gfx.Path
	p.MoveTo(r.X+r.W*0.25, r.Y+r.H*0.38)
	p.LineTo(r.X+r.W*0.5, r.Y+r.H*0.14)
	p.LineTo(r.X+r.W*0.75, r.Y+r.H*0.38)
	p.MoveTo(r.X+r.W*0.25, r.Y+r.H*0.62)
	p.LineTo(r.X+r.W*0.5, r.Y+r.H*0.86)
	p.LineTo(r.X+r.W*0.75, r.Y+r.H*0.62)
	c.StrokePath(&p, 1.4, col)
}

func (p *diffPaint) line(c *gfx.Canvas, r geom.Rect, row diffRow, sl, sr []Span) {
	if !p.split {
		p.side(c, r, row.l, sl, true, true)
		return
	}
	half := float32(math.Floor(float64((r.W - 1) / 2)))
	left := geom.Rect{X: r.X, Y: r.Y, W: half, H: r.H}
	right := geom.Rect{X: r.X + half + 1, Y: r.Y, W: r.W - half - 1, H: r.H}
	p.side(c, left, row.l, sl, true, false)
	p.side(c, right, row.r, sr, false, true)
	c.FillRect(geom.Rect{X: r.X + half, Y: r.Y, W: 1, H: r.H}, p.lk.divider)
}

// side draws one line into r: its gutter, marker and text. In unified mode
// it is called once with both old and new set and shows both numbers.
func (p *diffPaint) side(c *gfx.Canvas, r geom.Rect, l *diff.Line, spans []Span, old, new bool) {
	lk, m := &p.lk, &p.m
	if l == nil {
		c.FillRect(r, lk.empty)
		return
	}
	bg, word, num, mark, marker := lk.base, gfx.Color{}, lk.num, gfx.Color{}, ""
	var tint *diffTint
	switch l.Kind {
	case diff.Added:
		tint, marker = &lk.add, "+"
	case diff.Removed:
		tint, marker = &lk.del, "−"
	}
	if tint != nil {
		bg, word, num, mark = tint.line, tint.word, tint.num, tint.mark
	}
	if bg != lk.base {
		// The list's own background already shows unchanged lines.
		c.FillRect(r, bg)
	}
	gw := m.numW
	if old && new {
		gw = 2 * m.numW
	}
	if tint != nil {
		c.FillRect(geom.Rect{X: r.X, Y: r.Y, W: gw, H: r.H}, tint.gutter)
	}
	y := r.Y + m.baseline
	x := r.X
	if old {
		p.number(c, l.Old, x+m.numW-numPad, y, num)
		x += m.numW
	}
	if new {
		p.number(c, l.New, x+m.numW-numPad, y, num)
		x += m.numW
	}
	if marker != "" {
		m.face.Draw(c, marker, geom.Point{X: x + markPad, Y: y}, mark)
	}
	x += m.markW
	textR := geom.Rect{X: x, Y: r.Y, W: max(r.MaxX()-x-4, 0), H: r.H}
	c.PushClip(textR)
	maxCols := int(textR.W/m.cw) + 2
	if word.A > 0 && len(l.Changed) > 0 {
		p.words(c, textR, l, maxCols, word)
	}
	if p.text(c, x, y, l.Text, spans, maxCols) {
		fade := geom.Rect{X: textR.MaxX() - fadeW, Y: r.Y, W: fadeW, H: r.H}
		var path gfx.Path
		path.MoveTo(fade.X, fade.Y)
		path.LineTo(fade.MaxX(), fade.Y)
		path.LineTo(fade.MaxX(), fade.MaxY())
		path.LineTo(fade.X, fade.MaxY())
		path.Close()
		c.FillPathLinear(&path, geom.Point{X: fade.X, Y: fade.Y}, geom.Point{X: fade.MaxX(), Y: fade.Y}, bg.WithAlpha(0), bg)
	}
	c.PopClip()
}

// fadeW is the width of the fade over the end of a line cut off at the edge.
const fadeW = 32

var digitStrings = [10]string{"0", "1", "2", "3", "4", "5", "6", "7", "8", "9"}

// number draws n right-aligned at right, a digit at a time so nothing is
// allocated.
func (p *diffPaint) number(c *gfx.Canvas, n int, right, y float32, col gfx.Color) {
	for x := right; n > 0; n /= 10 {
		x -= p.m.cw
		p.m.face.Draw(c, digitStrings[n%10], geom.Point{X: x, Y: y}, col)
	}
}

// words fills the background of the changed ranges of l.
func (p *diffPaint) words(c *gfx.Canvas, r geom.Rect, l *diff.Line, maxCols int, col gfx.Color) {
	s := l.Text
	at, cols := 0, 0
	for _, w := range l.Changed {
		if cols > maxCols {
			break
		}
		at, cols = advance(s, at, w.Start, cols, maxCols)
		start := cols
		at, cols = advance(s, at, w.End, cols, maxCols)
		box := geom.Rect{X: r.X + float32(start)*p.m.cw - 1, Y: r.Y + 1, W: float32(cols-start)*p.m.cw + 2, H: r.H - 2}
		c.FillRoundRect(box, 3, col)
	}
}

// advance walks s from byte at, which is at column cols, to byte to, and
// returns where it stopped and its column. It stops early past limit.
func advance(s string, at, to, cols, limit int) (int, int) {
	to = min(to, len(s))
	for at < to && cols <= limit {
		b := s[at]
		switch {
		case b == '\t':
			cols = (cols/tabWidth + 1) * tabWidth
			at++
		case b < utf8.RuneSelf:
			cols++
			at++
		default:
			r, n := utf8.DecodeRuneInString(s[at:])
			cols += runeCols(r)
			at += n
		}
	}
	return at, cols
}

// runeCols is how many columns r takes: two for wide East Asian characters
// and emoji, one for the rest.
func runeCols(r rune) int {
	switch {
	case r >= 0x1100 && r <= 0x115f, r >= 0x2e80 && r <= 0xa4cf, r >= 0xac00 && r <= 0xd7a3,
		r >= 0xf900 && r <= 0xfaff, r >= 0xfe30 && r <= 0xfe4f, r >= 0xff00 && r <= 0xff60,
		r >= 0xffe0 && r <= 0xffe6, r >= 0x1f300 && r <= 0x1faff, r >= 0x20000 && r <= 0x3fffd:
		return 2
	}
	return 1
}

// text draws s from x on the grid of the face's character width: tabs move
// to the next tab stop, and runs of plain characters are drawn together in
// their span's colour. Drawing stops past maxCols columns, and text reports
// whether the line was cut off there.
func (p *diffPaint) text(c *gfx.Canvas, x, y float32, s string, spans []Span, maxCols int) bool {
	m := &p.m
	fg := p.lk.text
	si := 0
	colorAt := func(i int) gfx.Color {
		for si < len(spans) && spans[si].End <= i {
			si++
		}
		if si < len(spans) && spans[si].Start <= i {
			return spans[si].Color
		}
		return fg
	}
	segStart, segCol, col := 0, 0, 0
	segColor := colorAt(0)
	flush := func(end int) {
		if end > segStart {
			m.face.Draw(c, s[segStart:end], geom.Point{X: x + float32(segCol)*m.cw, Y: y}, segColor)
		}
	}
	i := 0
	for i < len(s) && col <= maxCols {
		if cc := colorAt(i); cc != segColor {
			flush(i)
			segStart, segCol, segColor = i, col, cc
		}
		b := s[i]
		switch {
		case b == '\t':
			flush(i)
			col = (col/tabWidth + 1) * tabWidth
			i++
			segStart, segCol = i, col
		case b < utf8.RuneSelf:
			col++
			i++
		default:
			flush(i)
			r, n := utf8.DecodeRuneInString(s[i:])
			m.face.Draw(c, s[i:i+n], geom.Point{X: x + float32(col)*m.cw, Y: y}, segColor)
			col += runeCols(r)
			i += n
			segStart, segCol = i, col
		}
	}
	flush(i)
	return col > maxCols-2
}
