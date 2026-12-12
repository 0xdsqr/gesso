package ui_test

import (
	"fmt"

	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/text"
	"github.com/0xdsqr/gesso/theme"
	"github.com/0xdsqr/gesso/ui"
)

// A view is a function from the current state to a tree of nodes. Here it is
// drawn offscreen; in an app, the window's Draw and Event callbacks call
// Root.Draw and Root.Dispatch.
func ExampleNewRoot() {
	count := 0
	root := ui.NewRoot(func(cx *ui.Ctx) *ui.Node {
		t := cx.Theme()
		return ui.Col(
			ui.Label(fmt.Sprintf("Clicked %d times", count), t.Type.Body, t.Color.Text),
			ui.Row(ui.Label("Click me", t.Type.Strong, t.Color.TextOnAccent)).
				Key("button").H(32).Pad(geom.Sym(0, t.Space.L)).Align(ui.Center).
				Radius(t.Radius.M).Bg(t.Color.Accent).OnClick(func() { count++ }),
		).Gap(t.Space.M).Pad(geom.All(t.Space.L))
	})
	root.SetTheme(theme.Light(theme.Fallback()))

	canvas := gfx.NewCanvas(320, 200, 1)
	root.Draw(canvas)
	b := root.Find("button").Frame()
	fmt.Printf("button is %.0f by %.0f points\n", b.W, b.H)
	// Output: button is 288 by 32 points
}

// Rows share free space between children that grow, in proportion to their
// grow factors.
func ExampleNode_Grow() {
	side, main := ui.Col().Grow(1), ui.Col().Grow(3)
	ui.Row(ui.Col().W(40), side, main).Layout(geom.Size{W: 440, H: 100})
	fmt.Println(side.Frame().W, main.Frame().W)
	// Output: 100 300
}

// Text wraps to the width layout gives it.
func ExampleText() {
	face := text.Fallback().Face(13)
	para := ui.Text("The quick brown fox jumps over the lazy dog", face, gfx.Hex(0x000000)).Leading(18)
	ui.Col(para).Layout(geom.Size{W: 120, H: 400})
	fmt.Println(para.Frame().H / 18)
	// Output: 3
}
