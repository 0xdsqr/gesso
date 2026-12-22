// Command diff shows a code review of one Go file with [widget.Diff]:
// unified or side by side, with syntax colours, word highlights and hidden
// unchanged lines that expand on click.
//
//	go run ./examples/diff
//	GESSO_PNG=diff.png GESSO_APPEARANCE=dark go run ./examples/diff -split
package main

import (
	"flag"
	"fmt"
	"os"
	"strconv"

	"github.com/0xdsqr/gesso/app"
	"github.com/0xdsqr/gesso/diff"
	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/theme"
	"github.com/0xdsqr/gesso/ui"
	"github.com/0xdsqr/gesso/widget"
)

type state struct {
	file   *diff.File
	split  bool
	syntax [2]palette
}

func (s *state) view(cx *ui.Ctx) *ui.Node {
	t := cx.Theme()
	c := t.Color
	mode := 0
	if s.split {
		mode = 1
	}
	title := ui.Row(
		ui.Label("Review changes", t.Type.Title, c.Text),
		ui.Label("1 file", t.Type.Body, c.TextSubtle),
		ui.Spacer(),
		widget.Segmented{Options: []string{"Unified", "Split"}, Selected: mode}.Node(cx, "mode", func(i int) { s.split = i == 1 }).AccessLabel("Layout"),
	).H(52).Gap(t.Space.S).Align(ui.Center).Pad(geom.Insets{Left: 92, Right: t.Space.L}).DragWindow()

	f := s.file
	muted := c.TextMuted
	header := ui.Row(
		ui.Icon(fileIcon, 15, muted),
		ui.Label(f.NewName, t.Type.Strong, c.Text),
		ui.Label(strconv.Itoa(len(f.Hunks))+" changes", t.Type.Small, c.TextSubtle),
		ui.Spacer(),
		ui.Label("+"+strconv.Itoa(f.Added), t.Type.SmallStrong, c.Success),
		ui.Label("−"+strconv.Itoa(f.Removed), t.Type.SmallStrong, c.Danger),
		statBar(t, f.Added, f.Removed),
	).H(40).Gap(t.Space.S).Align(ui.Center).Pad(geom.Sym(0, t.Space.L)).Bg(c.Surface)

	look := 0
	if t.Dark {
		look = 1
	}
	return ui.Col(
		title,
		ui.Col().H(1).Bg(c.Border),
		header,
		ui.Col().H(1).Bg(c.Divider),
		widget.Diff{File: f, Split: s.split, Highlight: s.syntax[look].highlight, HighlightKey: uint64(look)}.Node(cx, "diff").Grow(1),
	)
}

// statBar draws five blocks split between added and removed lines, as
// GitHub does.
func statBar(t *theme.Theme, added, removed int) *ui.Node {
	c := t.Color
	cols := [5]gfx.Color{}
	g := 0
	if total := added + removed; total > 0 {
		g = (added*5 + total/2) / total
	}
	for i := range cols {
		switch {
		case i < g:
			cols[i] = c.Success
		case added+removed > 0:
			cols[i] = c.Danger
		default:
			cols[i] = c.Border
		}
	}
	return ui.Draw(func(cv *gfx.Canvas, r geom.Rect) {
		for i, col := range cols {
			cv.FillRoundRect(geom.Rect{X: r.X + float32(i)*10, Y: r.Y + (r.H-8)/2, W: 8, H: 8}, 2, col)
		}
	}).W(48).H(14).Version(ui.MixColor(ui.MixColor(0, cols[0]), cols[4]) + uint64(g))
}

func main() {
	split := flag.Bool("split", false, "start in side-by-side mode")
	flag.Parse()

	f := diff.Compare(before, after, diff.DefaultContext)
	f.OldName, f.NewName = "internal/cache/cache.go", "internal/cache/cache.go"
	s := &state{file: f, split: *split, syntax: [2]palette{lightSyntax, darkSyntax}}
	err := app.Run(ui.NewRoot(s.view), app.Options{
		Title: "Diff", Width: 1100, Height: 720, MinWidth: 560, MinHeight: 360, TallTitleBar: true,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "diff:", err)
		os.Exit(1)
	}
}
