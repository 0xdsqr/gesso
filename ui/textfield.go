package ui

import (
	"slices"
	"strings"
	"sync/atomic"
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

// TextField holds the state of an editable text: its contents, caret,
// selection, undo history and input method composition. Keep one per field
// across frames, feed it keys with [TextField.Key] and pointer events with
// [TextField.Pointer], and draw it with [TextField.Node] or
// [TextField.AreaNode]. The widget package wraps all of this in a ready-made
// input.
//
// Positions are rune indexes into the text. The zero value is an empty
// single-line field.
type TextField struct {
	// Multiline lets the text hold newlines: Return inserts one, and the arrow
	// keys move between lines.
	Multiline bool

	// NoCopy stops copy and cut, as for password fields.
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

	face        *text.Face
	mask        rune
	shownRev    uint32
	shown       string
	buf         []byte    // for encode
	carets      []float32 // how wide the text before each rune is
	mixed       bool      // some of the text runs from right to left
	seen        []seenLine
	wrapW       float32
	wrapRev     uint32
	wrapFace    *text.Face
	wrapMask    rune
	lines       []span
	lineBytes   []span
	lineH       float32
	unit        int
	dragLo      int
	dragHi      int
	hasCarets   bool
	markAt      int
	markLen     int
	caret       geom.Rect
	placeholder string
	id          uint64 // tells fields apart for partial repaint

	// A caret between two lines a long word is broken over is at the end of
	// the first if it was sent there, which endAt, one more than its place,
	// and endRev remember.
	endAt  int
	endRev uint32

	// The same for a caret where the direction changes. It is seen before the
	// character after it, or if trailAt is one more than its place, after the
	// one before it.
	trailAt  int
	trailRev uint32
}

var fieldIDs atomic.Uint64

type span struct{ start, end int }

type change struct {
	at       int
	old, ins []rune
	before   [2]int
	after    [2]int
}

// Clipboard is how text fields reach the system clipboard. Either function
// may be nil.
type Clipboard struct {
	// Get returns the clipboard's text.
	Get func() string
	// Set replaces the clipboard's text.
	Set func(string)
}

// Text returns the field's contents, without any text still being composed.
func (f *TextField) Text() string {
	if f.markLen > 0 {
		return f.encode(f.text[:f.markAt]) + f.encode(f.text[f.markAt+f.markLen:])
	}
	return f.encode(f.text)
}

// encode is string(rs), which for a long text takes several times as long.
func (f *TextField) encode(rs []rune) string {
	b := slices.Grow(f.buf[:0], len(rs))
	for _, r := range rs {
		if r >= 0 && r < utf8.RuneSelf {
			b = append(b, byte(r))
		} else {
			b = utf8.AppendRune(b, r)
		}
	}
	f.buf = b
	return string(b)
}

// Composing reports whether an input method is part way through composing
// text in the field.
func (f *TextField) Composing() bool { return f.markLen > 0 }

// compose shows s as text being composed, in place of what was before, and
// reports whether that removed a selection.
func (f *TextField) compose(s string) (changed bool) {
	if s == "" && f.markLen == 0 {
		return false
	}
	if f.markLen == 0 {
		if lo, hi := f.Selection(); lo != hi {
			f.coalesce = editNone
			changed = f.edit(editNone, lo, hi, nil)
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
	return changed
}

func (f *TextField) unmark() {
	if f.markLen == 0 {
		return
	}
	f.text = slices.Delete(f.text, f.markAt, f.markAt+f.markLen)
	f.cursor, f.anchor, f.markLen = f.markAt, f.markAt, 0
	f.rev++
}

// SetText replaces the contents with s, puts the caret at the end, and
// clears the undo history.
func (f *TextField) SetText(s string) {
	f.markLen = 0
	f.text = []rune(s)
	f.cursor, f.anchor = len(f.text), len(f.text)
	f.undo, f.redo = f.undo[:0], f.redo[:0]
	f.coalesce, f.scrollX = editNone, 0
	f.rev++
}

// Selection returns the selected range, start <= end. They are equal when
// nothing is selected, and are then the caret position.
func (f *TextField) Selection() (start, end int) {
	return min(f.cursor, f.anchor), max(f.cursor, f.anchor)
}

// Select selects from anchor to cursor, leaving the caret at cursor. Both are
// clamped to the text.
func (f *TextField) Select(anchor, cursor int) {
	f.unmark()
	f.anchor = min(max(anchor, 0), len(f.text))
	f.cursor = min(max(cursor, 0), len(f.text))
	f.coalesce = editNone
}

// SelectAll selects the whole text.
func (f *TextField) SelectAll() { f.Select(0, len(f.text)) }

// SelectedText returns the selected text.
func (f *TextField) SelectedText() string {
	lo, hi := f.Selection()
	return string(f.text[lo:hi])
}

// CanUndo reports whether there is an edit to undo.
func (f *TextField) CanUndo() bool { return len(f.undo) > 0 }

// CanRedo reports whether there is an undone edit to redo.
func (f *TextField) CanRedo() bool { return len(f.redo) > 0 }

// Undo reverts the last edit and reports whether there was one. A run of
// typing, or of deleting, in quick succession undoes as one step.
func (f *TextField) Undo() bool { return f.restore(&f.undo, &f.redo, true) }

// Redo reapplies the last undone edit and reports whether there was one.
func (f *TextField) Redo() bool { return f.restore(&f.redo, &f.undo, false) }

// Insert replaces the selection with s, as a paste does, and reports whether
// the text changed. Tabs become spaces, and so do newlines in a single-line
// field.
func (f *TextField) Insert(s string) bool {
	f.unmark()
	f.coalesce = editNone
	return f.replace(editNone, []rune(f.clean(s)))
}

func (f *TextField) restore(from, to *[]change, undo bool) bool {
	f.unmark()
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
	t := now()
	removed := f.text[lo:hi]
	merged := false
	if kind != editNone && kind == f.coalesce && t.Sub(f.editAt) <= coalesceFor && len(f.undo) > 0 {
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
	f.coalesce, f.editAt = kind, t
	f.text = slices.Replace(f.text, lo, hi, ins...)
	f.cursor = lo + len(ins)
	f.anchor = f.cursor
	if len(ins) > 0 {
		f.trailAt, f.trailRev = f.cursor+1, f.rev+1
	}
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

// Key applies a KeyDown or Compose event: typing, deleting, moving and
// selecting by character, word and line, clipboard shortcuts, and undo and
// redo. It reports whether the event was used and whether the text changed.
func (f *TextField) Key(ev input.Event, cb Clipboard) (handled, changed bool) {
	if ev.Kind == input.Compose {
		return true, f.compose(ev.Text)
	}
	if ev.Kind != input.KeyDown {
		return false, false
	}
	f.unmark()
	f.sync()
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
		if f.NoCopy || f.mask != 0 || lo == hi {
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
				lo = f.prevChar(f.cursor)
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
				hi = f.nextChar(f.cursor)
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
	trail := false
	if f.mixed && f.hasCarets && (k == input.KeyArrowLeft || k == input.KeyArrowRight) {
		if !cmd && !opt {
			to, trail = f.sideways(k == input.KeyArrowRight, collapse)
			f.trailAt = 0
			if trail {
				f.trailAt, f.trailRev = to+1, f.rev
			}
			f.cursor = to
			if !shift {
				f.anchor = to
			}
			f.coalesce = editNone
			return
		}
		if f.look(f.caretLine(f.cursor)).right {
			// Lines start on the right.
			k = input.KeyArrowLeft + input.KeyArrowRight - k
		}
	}
	f.trailAt = 0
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
			to = f.prevChar(f.cursor)
		}
	case input.KeyArrowRight:
		switch {
		case cmd:
			to = f.lineEnd(f.cursor)
			f.endAt, f.endRev = to+1, f.rev
		case opt:
			to = f.wordRight(f.cursor)
		case collapse:
			to = hi
		default:
			to = f.nextChar(f.cursor)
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
			f.endAt, f.endRev = to+1, f.rev
		}
	}
	f.cursor = to
	if !shift {
		f.anchor = to
	}
	f.coalesce = editNone
}

// sync brings the caret positions and line breaks up to date with the text,
// for events that arrive before the next frame has drawn the field.
func (f *TextField) sync() {
	if !f.hasCarets || f.face == nil {
		return
	}
	f.prepare(f.face, f.mask)
	if f.wrapFace != nil {
		f.wrap(f.wrapFace, f.mask, f.wrapW)
	}
}

// prevChar and nextChar step over whole characters, so a caret never lands
// inside an emoji sequence or between a letter and its accent.
func (f *TextField) prevChar(i int) int {
	i = max(i-1, 0)
	for !text.Boundary(f.text, i) {
		i--
	}
	return i
}

func (f *TextField) nextChar(i int) int {
	i = min(i+1, len(f.text))
	for !text.Boundary(f.text, i) {
		i++
	}
	return i
}

// snapUp moves i forward to the end of the character it falls in.
func (f *TextField) snapUp(i int) int {
	i = min(max(i, 0), len(f.text))
	for !text.Boundary(f.text, i) {
		i++
	}
	return i
}

// snap moves i back to the start of the character it falls in.
func (f *TextField) snap(i int) int {
	i = min(max(i, 0), len(f.text))
	for !text.Boundary(f.text, i) {
		i--
	}
	return i
}

func (f *TextField) wordLeft(i int) int {
	for i > 0 && !isWord(f.text[i-1]) {
		i--
	}
	for i > 0 && isWord(f.text[i-1]) {
		i--
	}
	return f.snap(i)
}

func (f *TextField) wordRight(i int) int {
	for i < len(f.text) && !isWord(f.text[i]) {
		i++
	}
	for i < len(f.text) && isWord(f.text[i]) {
		i++
	}
	return f.snapUp(i)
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
		return f.snap(lo), f.snapUp(hi)
	case i < n:
		return f.snap(i), f.nextChar(f.snap(i))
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

// caretLine returns the line a caret at i is on.
func (f *TextField) caretLine(i int) int {
	l := f.line(i)
	if l > 0 && f.endAt == i+1 && f.endRev == f.rev && f.lines[l-1].end == i {
		return l - 1
	}
	return l
}

func (f *TextField) lineStart(i int) int {
	if !f.Multiline || len(f.lines) == 0 {
		return 0
	}
	return f.lines[f.caretLine(i)].start
}

func (f *TextField) lineEnd(i int) int {
	if !f.Multiline || len(f.lines) == 0 {
		return len(f.text)
	}
	l := f.caretLine(i)
	if end := f.lines[l].end; end > 0 && end < len(f.text) && f.text[end] != '\n' && f.text[end-1] != ' ' {
		return end // inside a long word
	}
	return f.lineLast(l)
}

func (f *TextField) lineLast(l int) int {
	sp := f.lines[l]
	if l+1 < len(f.lines) && f.lines[l+1].start == sp.end && sp.end > sp.start {
		return f.snap(sp.end - 1)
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
	l := f.caretLine(from)
	if !hasGoal {
		goal = f.caretX(l, from)
	}
	to := l + dir
	switch {
	case to < 0:
		return 0, goal
	case to >= len(f.lines):
		return len(f.text), goal
	}
	i, _ := f.hit(to, goal)
	return i, goal
}

// indexAt returns the place of the caret nearest to p, and whether it belongs to
// the character before it.
func (f *TextField) indexAt(p geom.Point) (i int, trail bool) {
	if !f.hasCarets {
		return f.cursor, false
	}
	if !f.Multiline {
		return f.hit(0, p.X-f.rect.X+f.scrollX)
	}
	if len(f.lines) == 0 || f.lineH <= 0 {
		return 0, false
	}
	l := min(max(int((p.Y-f.rect.Y)/f.lineH), 0), len(f.lines)-1)
	if p.Y < f.rect.Y {
		return 0, false
	}
	return f.hit(l, p.X-f.rect.X)
}

// Pointer applies a press, drag or release: a click places the caret, a drag
// selects, a double click selects a word, a triple click a line, and Shift
// extends the selection. It reports whether the field needs redrawing.
func (f *TextField) Pointer(ev input.Event) bool {
	f.sync()
	switch ev.Kind {
	case input.MouseDown:
		i, trail := f.indexAt(ev.Pos)
		f.trailAt = 0
		if trail {
			f.trailAt, f.trailRev = i+1, f.rev
		}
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
		i, _ := f.indexAt(ev.Pos)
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

func isWord(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.Is(unicode.M, r) || r == '_'
}

// TextFieldStyle is how a text field is drawn.
type TextFieldStyle struct {
	// Face is the font the text is drawn in.
	Face *text.Face
	// Text, Placeholder and Caret are the colours of the text, the placeholder
	// shown when the field is empty, and the caret.
	Text, Placeholder, Caret gfx.Color
	// Selection is the background of selected text.
	Selection gfx.Color
	// Mask, when not zero, is drawn in place of every character, as for
	// passwords. Masked text cannot be copied or cut.
	Mask rune
}

func (f *TextField) prepare(face *text.Face, mask rune) {
	if f.hasCarets && f.shownRev == f.rev && f.face == face && f.mask == mask {
		return
	}
	f.face, f.mask, f.shownRev, f.hasCarets = face, mask, f.rev, true
	f.shown = f.encode(f.text)
	if mask != 0 {
		f.shown = strings.Repeat(string(mask), len(f.text))
	}
	f.carets = face.Advances(f.shown, f.carets)
	f.mixed, _ = text.RightToLeft(f.shown)
	f.seen = f.seen[:0]
	f.cursor, f.anchor = min(f.cursor, len(f.text)), min(f.anchor, len(f.text))
}

func (f *TextField) version(st TextFieldStyle, placeholder string, focused bool) uint64 {
	h := Mix(uint64(f.rev), uint64(f.cursor)<<32|uint64(f.anchor))
	h = Mix(h, uint64(f.markAt)<<32|uint64(f.markLen))
	h = Mix(h, uint64(f.trailAt))
	return Mix(h, f.styleVersion(st, placeholder, focused))
}

// styleVersion is the part of version that is not about the text.
func (f *TextField) styleVersion(st TextFieldStyle, placeholder string, focused bool) uint64 {
	if f.id == 0 {
		f.id = fieldIDs.Add(1)
	}
	h := Mix(f.id, uint64(uintptrOf(st.Face))|uint64(st.Mask)<<48)
	if focused {
		h = Mix(h, 1)
	}
	h = MixFloat(h, f.scrollX)
	for _, c := range [...]gfx.Color{st.Text, st.Placeholder, st.Caret, st.Selection} {
		h = MixColor(h, c)
	}
	return MixString(h, placeholder)
}

// Node returns a single-line drawing of the field that scrolls sideways to
// keep the caret in view. The caret and selection show only when focused.
// Size the node yourself; the text is centred vertically in it.
func (f *TextField) Node(st TextFieldStyle, placeholder string, focused bool) *Node {
	f.placeholder = placeholder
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
			cx := f.cursorX(0)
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
			for _, s := range f.spans(0, lo, hi) {
				c.FillRect(geom.Rect{X: x0 + s.X0, Y: y, W: s.X1 - s.X0, H: m.LineHeight}, st.Selection)
			}
		}
		if n > 0 {
			st.Face.Draw(c, f.shown, geom.Point{X: x0, Y: y + m.Ascent}, st.Text)
		}
		if f.markLen > 0 {
			for _, s := range f.spans(0, f.markAt, f.markAt+f.markLen) {
				c.FillRect(geom.Rect{X: x0 + s.X0, Y: y + m.Ascent + 2, W: s.X1 - s.X0, H: 1}, st.Text)
			}
		}
		cx := f.cursorX(0)
		f.caret = geom.Rect{X: x0 + cx, Y: y, W: 1.5, H: m.LineHeight}
		if focused && lo == hi {
			c.FillRect(geom.Rect{X: x0 + cx, Y: y + 1, W: 1.5, H: m.LineHeight - 2}, st.Caret)
		}
		c.PopClip()
	}).H(m.LineHeight).Cursor(input.CursorText).Version(ver).textInput(f)
}

func (f *TextField) wrap(face *text.Face, mask rune, width float32) {
	f.prepare(face, mask)
	if f.wrapRev == f.rev && f.wrapFace == face && f.wrapMask == mask && f.wrapW == width && f.lines != nil {
		return
	}
	f.wrapRev, f.wrapFace, f.wrapMask, f.wrapW = f.rev, face, mask, width
	f.lines = wrapArea(f.text, f.carets, width, f.lines[:0])
	f.seen = f.seen[:0]
	f.lineBytes = f.lineBytes[:0]
	size := func(r rune) int {
		if mask != 0 {
			r = mask
		}
		return utf8.RuneLen(r)
	}
	r, b := 0, 0
	for _, sp := range f.lines {
		for ; r < sp.start; r++ {
			b += size(f.text[r])
		}
		bs := b
		for ; r < sp.end; r++ {
			b += size(f.text[r])
		}
		f.lineBytes = append(f.lineBytes, span{bs, b})
	}
}

func wrapArea(txt []rune, carets []float32, width float32, out []span) []span {
	start, lastSpace, soft := 0, -1, false
	for i, r := range txt {
		if r == '\n' {
			out = append(out, span{start, i})
			start, lastSpace, soft = i+1, -1, false
			continue
		}
		if carets[i+1]-carets[start] > width && i > start {
			brk := i
			if lastSpace >= start {
				brk = lastSpace + 1
			} else {
				// Break between characters, never inside one; a character
				// wider than the line gets a line to itself.
				for brk > start && !text.Boundary(txt, brk) {
					brk--
				}
				if brk == start {
					brk = start + 1
					for !text.Boundary(txt, brk) {
						brk++
					}
				}
			}
			out = append(out, span{start, brk})
			start, lastSpace, soft = brk, -1, true
		}
		if r == ' ' {
			lastSpace = i
		}
	}
	if soft && start == len(txt) {
		return out
	}
	return append(out, span{start, len(txt)})
}

// AreaNode returns a multi-line drawing of the field that wraps at spaces
// and grows to fit its lines, never shorter than minLines. A width of zero
// or less takes the width from layout.
func (f *TextField) AreaNode(st TextFieldStyle, placeholder string, focused bool, width, lineHeight float32, minLines int) *Node {
	f.lineH, f.placeholder = lineHeight, placeholder
	f.prepare(st.Face, st.Mask)
	ver := MixFloat(Mix(f.styleVersion(st, placeholder, focused), uint64(minLines)), lineHeight)
	node := Draw(func(c *gfx.Canvas, r geom.Rect) {
		f.rect = r
		f.wrap(st.Face, st.Mask, r.W)
		m := st.Face.Metrics()
		off := (lineHeight - m.LineHeight) / 2
		if len(f.text) == 0 {
			st.Face.Draw(c, placeholder, geom.Point{X: r.X, Y: r.Y + off + m.Ascent}, st.Placeholder)
		}
		lo, hi := f.Selection()
		caret := f.caretLine(f.cursor)
		clip := c.ClipRect()
		for i, sp := range f.lines {
			y := r.Y + float32(i)*lineHeight
			if y+lineHeight < clip.Y || y > clip.MaxY() {
				continue
			}
			if focused && lo != hi && lo <= sp.end && hi >= sp.start {
				spans := f.spans(i, max(lo, sp.start), min(hi, sp.end))
				if hi > sp.end && i+1 < len(f.lines) {
					spans = f.withBreak(i, spans)
				}
				for _, s := range spans {
					c.FillRect(geom.Rect{X: r.X + s.X0, Y: y + off, W: s.X1 - s.X0, H: m.LineHeight}, st.Selection)
				}
			}
			if s := f.lineText(i); s != "" {
				st.Face.Draw(c, s, geom.Point{X: r.X, Y: y + off + m.Ascent}, st.Text)
			}
			if f.markLen > 0 {
				if a, b := max(f.markAt, sp.start), min(f.markAt+f.markLen, sp.end); a < b {
					for _, s := range f.spans(i, a, b) {
						c.FillRect(geom.Rect{X: r.X + s.X0, Y: y + off + m.Ascent + 2, W: s.X1 - s.X0, H: 1}, st.Text)
					}
				}
			}
			if i != caret {
				continue
			}
			cx := f.cursorX(i)
			f.caret = geom.Rect{X: r.X + cx, Y: y + off, W: 1.5, H: m.LineHeight}
			if focused && lo == hi {
				c.FillRect(geom.Rect{X: r.X + cx, Y: y + off + 1, W: 1.5, H: m.LineHeight - 2}, st.Caret)
			}
		}
	}).Cursor(input.CursorText).Version(ver).textInput(f)
	node.extra().parts = func(out []mark, frame, clip geom.Rect) []mark {
		return f.lineMarks(out, st, frame, clip, focused)
	}
	height := func(w float32) float32 {
		f.wrap(st.Face, st.Mask, w)
		return float32(max(len(f.lines), minLines)) * lineHeight
	}
	if width > 0 {
		return node.W(width).H(height(width))
	}
	return node.HeightFor(height)
}

// lineMarks adds a mark for each line of an area in view, so that an edit
// repaints the lines it changed and not the whole text.
func (f *TextField) lineMarks(out []mark, st TextFieldStyle, frame, clip geom.Rect, focused bool) []mark {
	f.wrap(st.Face, st.Mask, frame.W)
	if !(f.lineH >= 1) {
		h := Mix(uint64(f.rev), uint64(f.cursor)<<32|uint64(f.anchor))
		h = Mix(h, uint64(f.endAt)<<32|uint64(f.endRev))
		return append(out, mark{r: frame.Intersect(clip), h: Mix(h, uint64(f.markLen))})
	}
	lo, hi := f.Selection()
	caret := f.caretLine(f.cursor)
	// Tall letters may reach into the lines above and below.
	over := f.lineH/2 + damageMargin
	first := max(int((clip.Y-over-frame.Y)/f.lineH), 0)
	for i := first; i < len(f.lines); i++ {
		sp := f.lines[i]
		r := geom.Rect{X: frame.X, Y: frame.Y + float32(i)*f.lineH, W: frame.W, H: f.lineH}
		r = r.Inset(geom.Sym(-over, -damageMargin))
		if r.Y > clip.MaxY() {
			break
		}
		h := MixString(Mix(fnvOffset, uint64(i)), f.lineText(i))
		if focused && lo != hi && lo <= sp.end && hi >= sp.start {
			h = Mix(h, 1)
			for _, s := range f.spans(i, max(lo, sp.start), min(hi, sp.end)) {
				h = MixFloat(MixFloat(h, s.X0), s.X1)
			}
			if hi > sp.end {
				h = Mix(h, 2)
			}
		}
		if f.markLen > 0 {
			if a, b := max(f.markAt, sp.start), min(f.markAt+f.markLen, sp.end); a < b {
				h = Mix(h, 3)
				for _, s := range f.spans(i, a, b) {
					h = MixFloat(MixFloat(h, s.X0), s.X1)
				}
			}
		}
		if i == caret {
			h = MixFloat(Mix(h, 4), f.cursorX(i))
		}
		out = append(out, mark{r: r.Intersect(clip), h: h})
	}
	return out
}

func (n *Node) textInput(f *TextField) *Node {
	n.extra().field = f
	return n
}

func (n *Node) field() *TextField {
	if n = n.fieldNode(); n != nil {
		return n.ext.field
	}
	return nil
}

// fieldNode returns the first node under n that draws a text field, or nil.
func (n *Node) fieldNode() *Node {
	if n.ext != nil && n.ext.field != nil {
		return n
	}
	for _, c := range n.children {
		if f := c.fieldNode(); f != nil {
			return f
		}
	}
	return nil
}

// caretIn returns where the caret is in a field drawn at r, as far as is known
// before drawing it.
func (f *TextField) caretIn(r geom.Rect) geom.Rect {
	if !f.Multiline || f.lineH <= 0 {
		return r
	}
	f.sync()
	if len(f.lines) == 0 {
		return r
	}
	return geom.Rect{X: r.X, Y: r.Y + float32(f.caretLine(f.cursor))*f.lineH, W: r.W, H: f.lineH}
}

// caretSpot is caretIn, but as narrow as the caret.
func (f *TextField) caretSpot(r geom.Rect) geom.Rect {
	c := f.caretIn(r)
	f.sync()
	if !f.hasCarets || f.Multiline && len(f.lines) == 0 {
		return c
	}
	x := f.cursorX(0) - f.scrollX
	if f.Multiline {
		x = f.cursorX(f.caretLine(f.cursor))
	}
	c.X += min(max(x, 0), max(r.W, 0))
	c.W = 2
	return c
}

// TextInput reports whether a text field has focus, and where its caret is.
// Pass it as the window's TextInput callback so input methods work.
func (r *Root) TextInput() (active bool, caret geom.Rect) {
	if r.focus == "" || r.tree == nil {
		return false, geom.Rect{}
	}
	if r.focusPath(); len(r.path) == 0 {
		return false, geom.Rect{}
	}
	f := r.path[len(r.path)-1].field()
	if f == nil {
		return false, geom.Rect{}
	}
	r.composing = f
	return true, r.path[len(r.path)-1].fieldNode().outer(f.caret)
}
