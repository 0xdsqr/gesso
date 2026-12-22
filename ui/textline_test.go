package ui

import (
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/input"
	"github.com/0xdsqr/gesso/text"
)

func hebrewFace(t *testing.T) *text.Face {
	fc := text.SystemUI().Face(16)
	c := fc.Carets("אב", nil)
	if c[0] <= c[1] {
		t.Skip("no font on this system has Hebrew letters")
	}
	return fc
}

func laidOut(fc *text.Face, s string, multiline bool, width float32) *TextField {
	f := &TextField{Multiline: multiline}
	f.SetText(s)
	st := TextFieldStyle{Face: fc, Text: gfx.Color{A: 255}, Selection: gfx.Color{B: 255, A: 255}, Caret: gfx.Color{R: 255, A: 255}}
	n := f.Node(st, "", true)
	if multiline {
		n = f.AreaNode(st, "", true, width, 24, 1)
	}
	paintOnly(n, width)
	return f
}

// paintOnly draws a node on a canvas of its own.
func paintOnly(n *Node, width float32) {
	c := gfx.NewCanvas(int(width), 400, 1)
	n.Layout(geom.Size{W: width, H: 400})
	n.Paint(c)
}

func (f *TextField) arrow(k input.Key, m input.Modifiers) {
	f.Key(input.Event{Kind: input.KeyDown, Key: k, Mods: m}, Clipboard{})
}

// An arrow moves the caret the way it points, through text in either
// direction, until the end of the line.
func TestArrowsMoveTheWayTheyPoint(t *testing.T) {
	fc := hebrewFace(t)
	for _, s := range []string{"ab אבג cd", "אבג ab דה", "אבג", "א1ב2", "a(אב)b", "שָׁלוֹם abc"} {
		f := laidOut(fc, s, false, 400)
		f.Select(0, 0)
		// Go to the left edge, then all the way right and back.
		for range 40 {
			f.arrow(input.KeyArrowLeft, 0)
		}
		if x := f.cursorX(0); x > 0.01 {
			t.Errorf("%q: the left arrow stopped at %v", s, x)
		}
		w := fc.Measure(s)
		steps := 0
		for x := float32(0); x < w-0.01; steps++ {
			f.arrow(input.KeyArrowRight, 0)
			now := f.cursorX(0)
			if now <= x {
				t.Fatalf("%q: the right arrow went from %v to %v", s, x, now)
			}
			x = now
		}
		for x := w; x > 0.01; steps-- {
			f.arrow(input.KeyArrowLeft, 0)
			now := f.cursorX(0)
			if now >= x {
				t.Fatalf("%q: the left arrow went from %v to %v", s, x, now)
			}
			x = now
		}
		if steps != 0 {
			t.Errorf("%q: %d more steps one way than the other", s, steps)
		}
	}
}

// Clicking puts the caret where the click was, next to the character there.
func TestClickInMixedText(t *testing.T) {
	fc := hebrewFace(t)
	f := laidOut(fc, "ab אבג cd", false, 400)
	w := fc.Measure("ab אבג cd")
	for x := float32(0.5); x < w; x++ {
		f.Pointer(input.Event{Kind: input.MouseDown, Pos: geom.Point{X: x, Y: 5}, Clicks: 1})
		if d := f.cursorX(0) - x; d > 8 || d < -8 {
			t.Errorf("a click at %v put the caret at %v", x, f.cursorX(0))
		}
	}
	// The Hebrew word, dragged over from its left to its right.
	c := fc.Carets("ab אבג cd", nil)
	f.Pointer(input.Event{Kind: input.MouseDown, Pos: geom.Point{X: c[4] - 1, Y: 5}, Clicks: 2})
	if got := f.SelectedText(); got != "אבג" {
		t.Errorf("a double click selected %q", got)
	}
}

func TestLinesOfRightToLeftParagraph(t *testing.T) {
	fc := hebrewFace(t)
	const s = "אבג דהו latin words here זחט\nplain\nאב"
	f := laidOut(fc, s, true, 110)
	if len(f.lines) < 4 {
		t.Fatalf("%d lines", len(f.lines))
	}
	for l, sp := range f.lines {
		want := f.text[sp.start] != 'p'
		if f.look(l).right != want {
			t.Errorf("line %d: right to left is %v", l, !want)
		}
	}
	// Command and an arrow go to the edge it points to.
	f.Select(1, 1)
	f.arrow(input.KeyArrowLeft, input.Command)
	if x := f.cursorX(0); f.cursor == 0 || x > 6 {
		t.Errorf("Command-Left went to rune %d at %v", f.cursor, x)
	}
	f.arrow(input.KeyArrowRight, input.Command)
	if f.cursor != 0 {
		t.Errorf("Command-Right went to rune %d", f.cursor)
	}
}

// Nothing the keyboard and mouse do gets a field into a state it cannot draw,
// and arrows get through any text.
func TestMixedTextAtRandom(t *testing.T) {
	fc := hebrewFace(t)
	letters := []rune("ab אב1(ג) \nשָ👍é،ب-")
	r := rand.New(rand.NewPCG(3, 4))
	keys := []input.Key{input.KeyArrowLeft, input.KeyArrowRight, input.KeyArrowUp, input.KeyArrowDown, input.KeyBackspace, input.KeyDelete, input.KeyHome, input.KeyEnd}
	mods := []input.Modifiers{0, 0, 0, input.Shift, input.Command, input.Option, input.Shift | input.Command}
	st := TextFieldStyle{Face: fc, Text: gfx.Color{A: 255}, Selection: gfx.Color{B: 255, A: 255}, Caret: gfx.Color{R: 255, A: 255}}
	for range 150 {
		f := &TextField{Multiline: r.IntN(3) > 0}
		for range 80 {
			switch r.IntN(4) {
			case 0:
				f.arrow(keys[r.IntN(len(keys))], mods[r.IntN(len(mods))])
			case 1:
				f.Pointer(input.Event{Kind: input.MouseDown, Clicks: 1 + r.IntN(3), Pos: geom.Point{X: r.Float32() * 100, Y: r.Float32() * 90}})
			default:
				f.Insert(string(letters[r.IntN(len(letters))]))
			}
			n := f.Node(st, "", true)
			if f.Multiline {
				n = f.AreaNode(st, "", true, 80, 24, 1)
			}
			paintOnly(n, 80)
		}
		// From the very start, one arrow reaches the very end, unless there are
		// paragraphs in which it goes back.
		f.Select(0, 0)
		if f.mixed && slices.ContainsFunc(f.lines, func(s span) bool { return f.look(f.line(s.start)).right != f.look(0).right }) {
			continue
		}
		k := input.KeyArrowRight
		if f.mixed && f.look(0).right {
			k = input.KeyArrowLeft
		}
		for range 3 * (len(f.text) + 2) {
			f.arrow(k, 0)
		}
		if l := f.caretLine(f.cursor); f.Multiline && l != len(f.lines)-1 {
			t.Errorf("%q: the arrow is stuck on line %d of %d at rune %d", f.Text(), l, len(f.lines), f.cursor)
		}
	}
}
