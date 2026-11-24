package ui

import (
	"strings"
	"unicode"

	"github.com/0xdsqr/vellum/geom"
	"github.com/0xdsqr/vellum/gfx"
	"github.com/0xdsqr/vellum/input"
	"github.com/0xdsqr/vellum/text"
)

type TextField struct {
	Multiline bool

	NoCopy bool

	text      []rune
	cursor    int
	selectAll bool

	area     []span
	areaFace *text.Face
}

type span struct{ start, end int }

func (f *TextField) Text() string { return string(f.text) }

func (f *TextField) SetText(s string) {
	f.text = []rune(s)
	f.cursor = len(f.text)
	f.selectAll = false
}

type Clipboard struct {
	Get func() string
	Set func(string)
}

func (f *TextField) Key(ev input.Event, cb Clipboard) (handled, changed bool) {
	if ev.Kind != input.KeyDown {
		return false, false
	}
	cmd, opt := ev.Mods&input.Command != 0, ev.Mods&input.Option != 0
	all := f.selectAll
	f.selectAll = false
	switch {
	case cmd && ev.Key == 'a':
		f.selectAll = true
		return true, false
	case cmd && ev.Key == 'c' && f.NoCopy:
		return true, false
	case cmd && ev.Key == 'c':
		if cb.Set != nil {
			cb.Set(string(f.text))
		}
		return true, false
	case cmd && ev.Key == 'v':
		if cb.Get == nil {
			return true, false
		}
		paste := strings.Map(func(r rune) rune {
			switch {
			case r == '\r':
				return -1
			case r == '\n' && f.Multiline:
				return r
			case r == '\n' || r == '\t':
				return ' '
			}
			return r
		}, strings.ReplaceAll(cb.Get(), "\r\n", "\n"))
		if all {
			f.text, f.cursor = nil, 0
		}
		return true, f.insert(paste)
	case ev.Key == input.KeyEnter && f.Multiline && !cmd:
		if all {
			f.text, f.cursor = nil, 0
		}
		return true, f.insert("\n")
	case ev.Key == input.KeyEnter || ev.Key == input.KeyEscape || ev.Key == input.KeyTab:
		return false, false
	case f.Multiline && (ev.Key == input.KeyArrowUp || ev.Key == input.KeyArrowDown) && !cmd:
		dir := -1
		if ev.Key == input.KeyArrowDown {
			dir = 1
		}
		f.cursor = f.lineMove(dir)
		return true, false
	case ev.Key == input.KeyBackspace:
		if all {
			had := len(f.text) > 0
			f.text, f.cursor = nil, 0
			return true, had
		}
		from := f.cursor - 1
		switch {
		case cmd:
			from = 0
		case opt:
			from = f.wordLeft()
		}
		return true, f.delete(max(from, 0), f.cursor)
	case ev.Key == input.KeyDelete:
		to := f.cursor + 1
		if opt {
			to = f.wordRight()
		}
		return true, f.delete(f.cursor, min(to, len(f.text)))
	case ev.Key == input.KeyArrowLeft:
		switch {
		case cmd:
			f.cursor = 0
		case opt:
			f.cursor = f.wordLeft()
		default:
			f.cursor = max(f.cursor-1, 0)
		}
		return true, false
	case ev.Key == input.KeyArrowRight:
		switch {
		case cmd:
			f.cursor = len(f.text)
		case opt:
			f.cursor = f.wordRight()
		default:
			f.cursor = min(f.cursor+1, len(f.text))
		}
		return true, false
	case ev.Key == input.KeyHome || ev.Key == input.KeyArrowUp:
		f.cursor = 0
		return true, false
	case ev.Key == input.KeyEnd || ev.Key == input.KeyArrowDown:
		f.cursor = len(f.text)
		return true, false
	case ev.Text != "":
		if all {
			f.text, f.cursor = nil, 0
		}
		return true, f.insert(ev.Text)
	}
	return false, false
}

func (f *TextField) insert(s string) bool {
	r := []rune(s)
	if len(r) == 0 {
		return false
	}
	f.text = append(f.text[:f.cursor], append(r, f.text[f.cursor:]...)...)
	f.cursor += len(r)
	return true
}

func (f *TextField) delete(from, to int) bool {
	if from >= to {
		return false
	}
	f.text = append(f.text[:from], f.text[to:]...)
	f.cursor = from
	return true
}

func (f *TextField) wordLeft() int {
	i := f.cursor
	for i > 0 && !isWord(f.text[i-1]) {
		i--
	}
	for i > 0 && isWord(f.text[i-1]) {
		i--
	}
	return i
}

func (f *TextField) wordRight() int {
	i := f.cursor
	for i < len(f.text) && !isWord(f.text[i]) {
		i++
	}
	for i < len(f.text) && isWord(f.text[i]) {
		i++
	}
	return i
}

func isWord(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

type TextFieldStyle struct {
	Face                     *text.Face
	Text, Placeholder, Caret gfx.Color
	Selection                gfx.Color
	Mask                     rune
}

func (f *TextField) Node(st TextFieldStyle, placeholder string, focused bool) *Node {
	txt := f.text
	if st.Mask != 0 {
		txt = []rune(strings.Repeat(string(st.Mask), len(f.text)))
	}
	value, col := string(txt), st.Text
	if len(f.text) == 0 {
		value, col = placeholder, st.Placeholder
	}
	cursor, all := f.cursor, f.selectAll
	return Stack(
		Row(Label(value, st.Face, col)).Align(Center),
		Draw(func(c *gfx.Canvas, r geom.Rect) {
			if !focused {
				return
			}
			m := st.Face.Metrics()
			y := r.Y + (r.H-m.LineHeight)/2
			if all && len(txt) > 0 {
				c.FillRoundRect(geom.Rect{X: r.X, Y: y, W: st.Face.Measure(string(txt)), H: m.LineHeight}, 2, st.Selection)
			}
			x := r.X + st.Face.Measure(string(txt[:cursor]))
			c.FillRect(geom.Rect{X: x, Y: y + 1, W: 1.5, H: m.LineHeight - 2}, st.Caret)
		}),
	).Cursor(input.CursorText)
}

func wrapArea(txt []rune, face *text.Face, width float32) []span {
	var out []span
	start, lastSpace := 0, -1
	var w float32
	for i := 0; i < len(txt); i++ {
		r := txt[i]
		if r == '\n' {
			out = append(out, span{start, i})
			start, lastSpace, w = i+1, -1, 0
			continue
		}
		rw := face.Measure(string(r))
		if w+rw > width && i > start {
			brk := i
			if lastSpace >= start {
				brk = lastSpace + 1
			}
			out = append(out, span{start, brk})
			start, lastSpace = brk, -1
			w = face.Measure(string(txt[start:i]))
		}
		if r == ' ' {
			lastSpace = i
		}
		w += rw
	}
	return append(out, span{start, len(txt)})
}

func (f *TextField) caretLine() int {
	l := 0
	for i, sp := range f.area {
		if sp.start <= f.cursor {
			l = i
		}
	}
	return l
}

func (f *TextField) lineMove(dir int) int {
	if len(f.area) == 0 || f.areaFace == nil {
		if dir < 0 {
			return 0
		}
		return len(f.text)
	}
	l := f.caretLine()
	to := l + dir
	switch {
	case to < 0:
		return 0
	case to >= len(f.area):
		return len(f.text)
	}
	cur := f.area[l]
	x := f.areaFace.Measure(string(f.text[cur.start:min(f.cursor, len(f.text))]))
	sp := f.area[to]
	best, bestD := sp.start, float32(-1)
	for i := sp.start; i <= sp.end; i++ {
		d := f.areaFace.Measure(string(f.text[sp.start:i])) - x
		if d < 0 {
			d = -d
		}
		if bestD < 0 || d < bestD {
			best, bestD = i, d
		}
	}
	return best
}

func (f *TextField) AreaNode(st TextFieldStyle, placeholder string, focused bool, width, lineHeight float32, minLines int) *Node {
	f.area, f.areaFace = wrapArea(f.text, st.Face, width), st.Face
	lines, txt, cursor, all := f.area, f.text, f.cursor, f.selectAll
	n := max(len(lines), minLines)
	caret := f.caretLine()
	return Draw(func(c *gfx.Canvas, r geom.Rect) {
		m := st.Face.Metrics()
		off := (lineHeight - m.LineHeight) / 2
		if len(txt) == 0 {
			st.Face.Draw(c, placeholder, geom.Point{X: r.X, Y: r.Y + off + m.Ascent}, st.Placeholder)
		}
		for i, sp := range lines {
			y := r.Y + float32(i)*lineHeight
			s := string(txt[sp.start:sp.end])
			if all && len(txt) > 0 {
				c.FillRoundRect(geom.Rect{X: r.X, Y: y + off, W: max(st.Face.Measure(s), 4), H: m.LineHeight}, 2, st.Selection)
			}
			if s != "" {
				st.Face.Draw(c, s, geom.Point{X: r.X, Y: y + off + m.Ascent}, st.Text)
			}
			if focused && i == caret {
				x := r.X + st.Face.Measure(string(txt[sp.start:max(cursor, sp.start)]))
				c.FillRect(geom.Rect{X: x, Y: y + off + 1, W: 1.5, H: m.LineHeight - 2}, st.Caret)
			}
		}
	}).W(width).H(float32(n) * lineHeight).Cursor(input.CursorText)
}
