package ui

import (
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/input"
	"github.com/0xdsqr/gesso/text"
)

const (
	maxUndo     = 200
	coalesceFor = time.Second
)

type editKind uint8

const (
	editNone editKind = iota
	editType
	editDelete
)

type TextField struct {
	Multiline bool

	NoCopy bool

	text   []rune
	cursor int
	anchor int
	rev    uint32

	undo     []change
	redo     []change
	coalesce editKind
	editAt   time.Time

	goal    float32
	hasGoal bool
	scrollX float32
	rect    geom.Rect

	face      *text.Face
	mask      rune
	shownRev  uint32
	shown     string
	carets    []float32
	wrapW     float32
	wrapRev   uint32
	wrapFace  *text.Face
	lines     []span
	lineBytes []span
	lineH     float32
	unit      int
	dragLo    int
	dragHi    int
	hasCarets bool
	markAt    int
	markLen   int
	caret     geom.Rect
}

type span struct{ start, end int }

type change struct {
	at       int
	old, ins []rune
	before   [2]int
	after    [2]int
}

type Clipboard struct {
	Get func() string
	Set func(string)
}

func (f *TextField) Text() string {
	if f.markLen > 0 {
		return string(f.text[:f.markAt]) + string(f.text[f.markAt+f.markLen:])
	}
	return string(f.text)
}

func (f *TextField) Composing() bool { return f.markLen > 0 }

func (f *TextField) compose(s string) {
	if f.markLen == 0 {
		if lo, hi := f.Selection(); lo != hi {
			f.coalesce = editNone
			f.edit(editNone, lo, hi, nil)
		}
		f.markAt = f.cursor
	} else {
		f.text = slices.Delete(f.text, f.markAt, f.markAt+f.markLen)
	}
	r := []rune(f.clean(s))
	f.text = slices.Insert(f.text, f.markAt, r...)
	f.markLen = len(r)
	f.cursor = f.markAt + len(r)
	f.anchor = f.cursor
	f.rev++
}

func (f *TextField) unmark() {
	if f.markLen == 0 {
		return
	}
	f.text = slices.Delete(f.text, f.markAt, f.markAt+f.markLen)
	f.cursor, f.anchor, f.markLen = f.markAt, f.markAt, 0
	f.rev++
}

func (f *TextField) SetText(s string) {
	f.markLen = 0
	f.text = []rune(s)
	f.cursor, f.anchor = len(f.text), len(f.text)
	f.undo, f.redo = f.undo[:0], f.redo[:0]
	f.coalesce, f.scrollX = editNone, 0
	f.rev++
}

func (f *TextField) Selection() (start, end int) {
	return min(f.cursor, f.anchor), max(f.cursor, f.anchor)
}

func (f *TextField) Select(anchor, cursor int) {
	f.anchor = min(max(anchor, 0), len(f.text))
	f.cursor = min(max(cursor, 0), len(f.text))
	f.coalesce = editNone
}

func (f *TextField) SelectAll() { f.Select(0, len(f.text)) }

func (f *TextField) SelectedText() string {
	lo, hi := f.Selection()
	return string(f.text[lo:hi])
}

func (f *TextField) CanUndo() bool { return len(f.undo) > 0 }

func (f *TextField) CanRedo() bool { return len(f.redo) > 0 }

func (f *TextField) Undo() bool { return f.restore(&f.undo, &f.redo, true) }

func (f *TextField) Redo() bool { return f.restore(&f.redo, &f.undo, false) }

func (f *TextField) Insert(s string) bool {
	f.coalesce = editNone
	return f.replace(editNone, []rune(f.clean(s)))
}

func (f *TextField) restore(from, to *[]change, undo bool) bool {
	if len(*from) == 0 {
		return false
	}
	c := (*from)[len(*from)-1]
	*from = (*from)[:len(*from)-1]
	if undo {
		f.text = slices.Replace(f.text, c.at, c.at+len(c.ins), c.old...)
		f.anchor, f.cursor = c.before[0], c.before[1]
	} else {
		f.text = slices.Replace(f.text, c.at, c.at+len(c.old), c.ins...)
		f.anchor, f.cursor = c.after[0], c.after[1]
	}
	*to = append(*to, c)
	f.coalesce = editNone
	f.rev++
	return true
}

func (f *TextField) edit(kind editKind, lo, hi int, ins []rune) bool {
	if lo == hi && len(ins) == 0 {
		return false
	}
	now := time.Now()
	removed := f.text[lo:hi]
	merged := false
	if kind != editNone && kind == f.coalesce && now.Sub(f.editAt) <= coalesceFor && len(f.undo) > 0 {
		last := &f.undo[len(f.undo)-1]
		merged = true
		switch {
		case kind == editType && lo == hi && last.at+len(last.ins) == lo:
			last.ins = append(last.ins, ins...)
		case kind == editDelete && len(ins) == 0 && len(last.ins) == 0 && hi == last.at:
			last.old = append(slices.Clone(removed), last.old...)
			last.at = lo
		case kind == editDelete && len(ins) == 0 && len(last.ins) == 0 && lo == last.at:
			last.old = append(last.old, removed...)
		default:
			merged = false
		}
	}
	if !merged {
		if len(f.undo) >= maxUndo {
			f.undo = append(f.undo[:0], f.undo[maxUndo/4:]...)
		}
		f.undo = append(f.undo, change{at: lo, old: slices.Clone(removed), ins: slices.Clone(ins), before: [2]int{f.anchor, f.cursor}})
	}
	f.redo = f.redo[:0]
	f.coalesce, f.editAt = kind, now
	f.text = slices.Replace(f.text, lo, hi, ins...)
	f.cursor = lo + len(ins)
	f.anchor = f.cursor
	f.undo[len(f.undo)-1].after = [2]int{f.anchor, f.cursor}
	f.rev++
	return true
}

func (f *TextField) replace(kind editKind, ins []rune) bool {
	lo, hi := f.Selection()
	if lo != hi {
		f.coalesce = editNone
	}
	return f.edit(kind, lo, hi, ins)
}

func (f *TextField) clean(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\r':
			return -1
		case r == '\n' && f.Multiline:
			return r
		case r == '\n' || r == '\t':
			return ' '
		}
		return r
	}, strings.ReplaceAll(s, "\r\n", "\n"))
}

func (f *TextField) Key(ev input.Event, cb Clipboard) (handled, changed bool) {
	if ev.Kind == input.Compose {
		f.compose(ev.Text)
		return true, false
	}
	if ev.Kind != input.KeyDown {
		return false, false
	}
	f.unmark()
	cmd := ev.Mods&input.Command != 0
	opt := ev.Mods&input.Option != 0
	shift := ev.Mods&input.Shift != 0
	ctrl := ev.Mods&input.Control != 0
	goal, hasGoal := f.goal, f.hasGoal
	f.hasGoal = false
	switch {
	case cmd && ev.Key == 'z' && shift:
		return true, f.Redo()
	case cmd && ev.Key == 'z':
		return true, f.Undo()
	case cmd && ev.Key == 'a':
		f.SelectAll()
		return true, false
	case cmd && (ev.Key == 'c' || ev.Key == 'x'):
		lo, hi := f.Selection()
		if f.NoCopy || lo == hi {
			return true, false
		}
		if cb.Set != nil {
			cb.Set(string(f.text[lo:hi]))
		}
		if ev.Key == 'x' {
			f.coalesce = editNone
			return true, f.edit(editNone, lo, hi, nil)
		}
		return true, false
	case cmd && ev.Key == 'v':
		if cb.Get == nil {
			return true, false
		}
		return true, f.Insert(cb.Get())
	case ev.Key == input.KeyEnter && f.Multiline && !cmd:
		return true, f.replace(editType, []rune{'\n'})
	case ev.Key == input.KeyEnter || ev.Key == input.KeyEscape || ev.Key == input.KeyTab:
		return false, false
	case ev.Key == input.KeyBackspace || ctrl && ev.Key == 'h':
		lo, hi := f.Selection()
		if lo == hi {
			switch {
			case cmd:
				lo = f.lineStart(f.cursor)
			case opt:
				lo = f.wordLeft(f.cursor)
			default:
				lo = max(f.cursor-1, 0)
			}
		}
		return true, f.edit(editDelete, lo, hi, nil)
	case ev.Key == input.KeyDelete || ctrl && (ev.Key == 'd' || ev.Key == 'k'):
		lo, hi := f.Selection()
		if lo == hi {
			switch {
			case cmd || ctrl && ev.Key == 'k':
				hi = f.lineEnd(f.cursor)
			case opt:
				hi = f.wordRight(f.cursor)
			default:
				hi = min(f.cursor+1, len(f.text))
			}
		}
		return true, f.edit(editDelete, lo, hi, nil)
	case ctrl && emacsKey(ev.Key) != 0:
		k := emacsKey(ev.Key)
		f.move(k, k == input.KeyHome || k == input.KeyEnd, false, shift, goal, hasGoal)
		return true, false
	case ev.Key >= input.KeyArrowUp && ev.Key <= input.KeyEnd:
		f.move(ev.Key, cmd, opt, shift, goal, hasGoal)
		return true, false
	case ev.Text != "" && !cmd && !ctrl:
		return true, f.replace(editType, []rune(f.clean(ev.Text)))
	}
	return false, false
}

func emacsKey(k input.Key) input.Key {
	switch k {
	case 'a':
		return input.KeyHome
	case 'e':
		return input.KeyEnd
	case 'b':
		return input.KeyArrowLeft
	case 'f':
		return input.KeyArrowRight
	case 'p':
		return input.KeyArrowUp
	case 'n':
		return input.KeyArrowDown
	}
	return 0
}

func (f *TextField) move(k input.Key, cmd, opt, shift bool, goal float32, hasGoal bool) {
	lo, hi := f.Selection()
	collapse := lo != hi && !shift
	to := f.cursor
	switch k {
	case input.KeyArrowLeft:
		switch {
		case cmd:
			to = f.lineStart(f.cursor)
		case opt:
			to = f.wordLeft(f.cursor)
		case collapse:
			to = lo
		default:
			to = max(f.cursor-1, 0)
		}
	case input.KeyArrowRight:
		switch {
		case cmd:
			to = f.lineEnd(f.cursor)
		case opt:
			to = f.wordRight(f.cursor)
		case collapse:
			to = hi
		default:
			to = min(f.cursor+1, len(f.text))
		}
	case input.KeyArrowUp, input.KeyArrowDown:
		dir := 1
		if k == input.KeyArrowUp {
			dir = -1
		}
		switch {
		case f.Multiline && !cmd:
			from := f.cursor
			if collapse {
				from = lo
				if dir > 0 {
					from = hi
				}
			}
			to, f.goal = f.vertical(from, dir, goal, hasGoal)
			f.hasGoal = true
		case dir < 0:
			to = 0
		default:
			to = len(f.text)
		}
	case input.KeyHome:
		to = 0
		if cmd {
			to = f.lineStart(f.cursor)
		}
	case input.KeyEnd:
		to = len(f.text)
		if cmd {
			to = f.lineEnd(f.cursor)
		}
	}
	f.cursor = to
	if !shift {
		f.anchor = to
	}
	f.coalesce = editNone
}

func (f *TextField) wordLeft(i int) int {
	for i > 0 && !isWord(f.text[i-1]) {
		i--
	}
	for i > 0 && isWord(f.text[i-1]) {
		i--
	}
	return i
}

func (f *TextField) wordRight(i int) int {
	for i < len(f.text) && !isWord(f.text[i]) {
		i++
	}
	for i < len(f.text) && isWord(f.text[i]) {
		i++
	}
	return i
}

func (f *TextField) wordAt(i int) (int, int) {
	n := len(f.text)
	switch {
	case i < n && isWord(f.text[i]), i > 0 && isWord(f.text[i-1]):
		lo, hi := i, i
		for lo > 0 && isWord(f.text[lo-1]) {
			lo--
		}
		for hi < n && isWord(f.text[hi]) {
			hi++
		}
		return lo, hi
	case i < n:
		return i, i + 1
	}
	return i, i
}

func (f *TextField) lineAt(i int) (int, int) {
	if !f.Multiline {
		return 0, len(f.text)
	}
	lo, hi := i, i
	for lo > 0 && f.text[lo-1] != '\n' {
		lo--
	}
	for hi < len(f.text) && f.text[hi] != '\n' {
		hi++
	}
	if hi < len(f.text) {
		hi++
	}
	return lo, hi
}

func (f *TextField) line(i int) int {
	l := 0
	for j, sp := range f.lines {
		if sp.start > i {
			break
		}
		l = j
	}
	return l
}

func (f *TextField) lineStart(i int) int {
	if !f.Multiline || len(f.lines) == 0 {
		return 0
	}
	return f.lines[f.line(i)].start
}

func (f *TextField) lineEnd(i int) int {
	if !f.Multiline || len(f.lines) == 0 {
		return len(f.text)
	}
	return f.lineLast(f.line(i))
}

func (f *TextField) lineLast(l int) int {
	sp := f.lines[l]
	if l+1 < len(f.lines) && f.lines[l+1].start == sp.end && sp.end > sp.start {
		return sp.end - 1
	}
	return sp.end
}

func (f *TextField) vertical(from, dir int, goal float32, hasGoal bool) (int, float32) {
	if len(f.lines) == 0 || !f.hasCarets {
		if dir < 0 {
			return 0, 0
		}
		return len(f.text), 0
	}
	l := f.line(from)
	if !hasGoal {
		goal = f.carets[from] - f.carets[f.lines[l].start]
	}
	to := l + dir
	switch {
	case to < 0:
		return 0, goal
	case to >= len(f.lines):
		return len(f.text), goal
	}
	sp := f.lines[to]
	return nearest(f.carets, sp.start, f.lineLast(to), f.carets[sp.start]+goal), goal
}

func nearest(carets []float32, lo, hi int, x float32) int {
	a, b := lo, hi
	for a < b {
		m := (a + b) / 2
		if carets[m] < x {
			a = m + 1
		} else {
			b = m
		}
	}
	if a > lo && x-carets[a-1] < carets[a]-x {
		return a - 1
	}
	return a
}

func (f *TextField) indexAt(p geom.Point) int {
	if !f.hasCarets {
		return f.cursor
	}
	if !f.Multiline {
		return nearest(f.carets, 0, len(f.text), p.X-f.rect.X+f.scrollX)
	}
	if len(f.lines) == 0 || f.lineH <= 0 {
		return 0
	}
	l := min(max(int((p.Y-f.rect.Y)/f.lineH), 0), len(f.lines)-1)
	if p.Y < f.rect.Y {
		return 0
	}
	sp := f.lines[l]
	return nearest(f.carets, sp.start, f.lineLast(l), p.X-f.rect.X+f.carets[sp.start])
}

func (f *TextField) Pointer(ev input.Event) bool {
	switch ev.Kind {
	case input.MouseDown:
		i := f.indexAt(ev.Pos)
		f.hasGoal, f.coalesce = false, editNone
		switch {
		case ev.Mods&input.Shift != 0:
			f.unit, f.dragLo, f.dragHi = 1, f.anchor, f.anchor
			f.cursor = i
		case ev.Clicks == 2:
			lo, hi := f.wordAt(i)
			f.unit, f.dragLo, f.dragHi = 2, lo, hi
			f.anchor, f.cursor = lo, hi
		case ev.Clicks >= 3:
			lo, hi := f.lineAt(i)
			f.unit, f.dragLo, f.dragHi = 3, lo, hi
			f.anchor, f.cursor = lo, hi
		default:
			f.unit, f.dragLo, f.dragHi = 1, i, i
			f.anchor, f.cursor = i, i
		}
		return true
	case input.MouseMove:
		i := f.indexAt(ev.Pos)
		lo, hi := i, i
		switch f.unit {
		case 2:
			lo, hi = f.wordAt(i)
		case 3:
			lo, hi = f.lineAt(i)
		}
		if lo < f.dragLo {
			f.anchor, f.cursor = f.dragHi, lo
		} else {
			f.anchor, f.cursor = f.dragLo, max(hi, f.dragHi)
		}
		return true
	}
	return false
}

func isWord(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' }

type TextFieldStyle struct {
	Face                     *text.Face
	Text, Placeholder, Caret gfx.Color
	Selection                gfx.Color
	Mask                     rune
}

func (f *TextField) prepare(face *text.Face, mask rune) {
	if f.hasCarets && f.shownRev == f.rev && f.face == face && f.mask == mask {
		return
	}
	f.face, f.mask, f.shownRev, f.hasCarets = face, mask, f.rev, true
	f.shown = string(f.text)
	if mask != 0 {
		f.shown = strings.Repeat(string(mask), len(f.text))
	}
	f.carets = face.Carets(f.shown, f.carets)
	f.cursor, f.anchor = min(f.cursor, len(f.text)), min(f.anchor, len(f.text))
}

func (f *TextField) version(st TextFieldStyle, placeholder string, focused bool) uint64 {
	h := Mix(uint64(f.rev), uint64(f.cursor)<<32|uint64(f.anchor))
	h = Mix(h, uint64(f.markAt)<<32|uint64(f.markLen))
	h = Mix(h, uint64(uintptrOf(st.Face))|uint64(st.Mask)<<48)
	if focused {
		h = Mix(h, 1)
	}
	h = MixFloat(h, f.scrollX)
	for _, c := range [...]gfx.Color{st.Text, st.Placeholder, st.Caret, st.Selection} {
		h = MixColor(h, c)
	}
	return MixString(h, placeholder)
}

func (f *TextField) Node(st TextFieldStyle, placeholder string, focused bool) *Node {
	f.prepare(st.Face, st.Mask)
	m := st.Face.Metrics()
	ver := f.version(st, placeholder, focused)
	return Draw(func(c *gfx.Canvas, r geom.Rect) {
		f.rect = r
		y := r.Y + (r.H-m.LineHeight)/2
		n := len(f.text)
		if n == 0 {
			st.Face.Draw(c, placeholder, geom.Point{X: r.X, Y: y + m.Ascent}, st.Placeholder)
		}
		if focused {
			cx := f.carets[f.cursor]
			if cx-f.scrollX > r.W-2 {
				f.scrollX = cx - r.W + 2
			}
			if cx < f.scrollX {
				f.scrollX = cx
			}
		}
		f.scrollX = min(max(f.scrollX, 0), max(f.carets[n]-r.W+2, 0))
		x0 := r.X - f.scrollX
		c.PushClip(geom.Rect{X: r.X - 1, Y: r.Y, W: r.W + 2, H: r.H})
		lo, hi := f.Selection()
		if focused && lo != hi {
			c.FillRect(geom.Rect{X: x0 + f.carets[lo], Y: y, W: f.carets[hi] - f.carets[lo], H: m.LineHeight}, st.Selection)
		}
		if n > 0 {
			st.Face.Draw(c, f.shown, geom.Point{X: x0, Y: y + m.Ascent}, st.Text)
		}
		if f.markLen > 0 {
			a, b := f.carets[f.markAt], f.carets[f.markAt+f.markLen]
			c.FillRect(geom.Rect{X: x0 + a, Y: y + m.Ascent + 2, W: b - a, H: 1}, st.Text)
		}
		f.caret = geom.Rect{X: x0 + f.carets[f.cursor], Y: y, W: 1.5, H: m.LineHeight}
		if focused && lo == hi {
			c.FillRect(geom.Rect{X: x0 + f.carets[f.cursor], Y: y + 1, W: 1.5, H: m.LineHeight - 2}, st.Caret)
		}
		c.PopClip()
	}).H(m.LineHeight).Cursor(input.CursorText).Version(ver).textInput(f)
}

func (f *TextField) wrap(face *text.Face, width float32) {
	f.prepare(face, 0)
	if f.wrapRev == f.rev && f.wrapFace == face && f.wrapW == width && f.lines != nil {
		return
	}
	f.wrapRev, f.wrapFace, f.wrapW = f.rev, face, width
	f.lines = wrapArea(f.text, f.carets, width, f.lines[:0])
	f.lineBytes = f.lineBytes[:0]
	r, b := 0, 0
	for _, sp := range f.lines {
		for ; r < sp.start; r++ {
			b += utf8.RuneLen(f.text[r])
		}
		bs := b
		for ; r < sp.end; r++ {
			b += utf8.RuneLen(f.text[r])
		}
		f.lineBytes = append(f.lineBytes, span{bs, b})
	}
}

func wrapArea(txt []rune, carets []float32, width float32, out []span) []span {
	start, lastSpace := 0, -1
	for i, r := range txt {
		if r == '\n' {
			out = append(out, span{start, i})
			start, lastSpace = i+1, -1
			continue
		}
		if carets[i+1]-carets[start] > width && i > start {
			brk := i
			if lastSpace >= start {
				brk = lastSpace + 1
			}
			out = append(out, span{start, brk})
			start, lastSpace = brk, -1
		}
		if r == ' ' {
			lastSpace = i
		}
	}
	return append(out, span{start, len(txt)})
}

func (f *TextField) AreaNode(st TextFieldStyle, placeholder string, focused bool, width, lineHeight float32, minLines int) *Node {
	f.lineH = lineHeight
	ver := MixFloat(Mix(f.version(st, placeholder, focused), uint64(minLines)), lineHeight)
	node := Draw(func(c *gfx.Canvas, r geom.Rect) {
		f.rect = r
		f.wrap(st.Face, r.W)
		m := st.Face.Metrics()
		off := (lineHeight - m.LineHeight) / 2
		if len(f.text) == 0 {
			st.Face.Draw(c, placeholder, geom.Point{X: r.X, Y: r.Y + off + m.Ascent}, st.Placeholder)
		}
		lo, hi := f.Selection()
		caret := f.line(f.cursor)
		clip := c.ClipRect()
		for i, sp := range f.lines {
			y := r.Y + float32(i)*lineHeight
			if y+lineHeight < clip.Y || y > clip.MaxY() {
				continue
			}
			base := f.carets[sp.start]
			if focused && lo != hi && lo <= sp.end && hi >= sp.start {
				a, b := max(lo, sp.start), min(hi, sp.end)
				w := f.carets[b] - f.carets[a]
				if hi > sp.end && i+1 < len(f.lines) {
					w += 4
				}
				if w > 0 {
					c.FillRect(geom.Rect{X: r.X + f.carets[a] - base, Y: y + off, W: w, H: m.LineHeight}, st.Selection)
				}
			}
			if lb := f.lineBytes[i]; lb.end > lb.start {
				st.Face.Draw(c, f.shown[lb.start:lb.end], geom.Point{X: r.X, Y: y + off + m.Ascent}, st.Text)
			}
			if f.markLen > 0 {
				if a, b := max(f.markAt, sp.start), min(f.markAt+f.markLen, sp.end); a < b {
					c.FillRect(geom.Rect{X: r.X + f.carets[a] - base, Y: y + off + m.Ascent + 2, W: f.carets[b] - f.carets[a], H: 1}, st.Text)
				}
			}
			if i == caret {
				f.caret = geom.Rect{X: r.X + f.carets[f.cursor] - base, Y: y + off, W: 1.5, H: m.LineHeight}
			}
			if focused && lo == hi && i == caret {
				c.FillRect(geom.Rect{X: r.X + f.carets[f.cursor] - base, Y: y + off + 1, W: 1.5, H: m.LineHeight - 2}, st.Caret)
			}
		}
	}).Cursor(input.CursorText).Version(ver).textInput(f)
	height := func(w float32) float32 {
		f.wrap(st.Face, w)
		return float32(max(len(f.lines), minLines)) * lineHeight
	}
	if width > 0 {
		return node.W(width).H(height(width))
	}
	return node.HeightFor(height)
}

func (n *Node) textInput(f *TextField) *Node {
	n.extra().field = f
	return n
}

func (n *Node) field() *TextField {
	if n.ext != nil && n.ext.field != nil {
		return n.ext.field
	}
	for _, c := range n.children {
		if f := c.field(); f != nil {
			return f
		}
	}
	return nil
}

func (r *Root) TextInput() (active bool, caret geom.Rect) {
	if r.focus == "" || r.tree == nil {
		return false, geom.Rect{}
	}
	n := r.find(r.focus)
	if n == nil {
		return false, geom.Rect{}
	}
	f := n.field()
	if f == nil {
		return false, geom.Rect{}
	}
	return true, f.caret
}
