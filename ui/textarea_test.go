package ui

import (
	"bytes"
	"strings"
	"testing"

	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/input"
	"github.com/0xdsqr/gesso/text"
)

// An edit in a long text repaints little more than its line, and leaves the
// same pixels as painting everything.
func TestAreaRepaintsLines(t *testing.T) {
	face := text.Fallback().Face(13)
	var f TextField
	f.Multiline = true
	f.SetText(strings.Repeat("The quick brown fox jumps over the lazy dog. ", 60))
	st := TextFieldStyle{Face: face, Text: fg, Placeholder: muted, Caret: accent, Selection: selected}
	view := func(*Ctx) *Node {
		return Col(f.AreaNode(st, "Notes", true, 300, 18, 2)).Pad(geom.All(10))
	}
	r, whole := NewRoot(view), NewRoot(view)
	c, want := gfx.NewCanvas(640, 1800, 2), gfx.NewCanvas(640, 1800, 2)
	f.Select(200, 200)
	r.Draw(c)
	keys := []input.Event{
		{Text: "x"},
		{Key: input.KeyArrowDown},
		{Key: input.KeyArrowDown, Mods: input.Shift},
		{Key: input.KeyBackspace},
		{Text: "é"},
		{Key: input.KeyArrowLeft, Mods: input.Shift},
		{Key: input.KeyArrowUp},
		{Key: 'a', Mods: input.Command},
		{Key: input.KeyBackspace},
		{Text: "y"},
	}
	for i, ev := range keys {
		ev.Kind = input.KeyDown
		f.Key(ev, Clipboard{})
		r.Draw(c)
		if i == 0 && c.Damage.H > 4*18 {
			t.Errorf("typing a letter repainted %v", c.Damage)
		}
		whole.RepaintAll()
		whole.Draw(want)
		if !bytes.Equal(c.Pix, want.Pix) {
			t.Fatalf("after key %d the canvas differs from a full repaint", i)
		}
	}
}
