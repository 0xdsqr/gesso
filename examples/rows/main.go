package main

import (
	"flag"
	"fmt"
	"os"
	"strconv"

	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/input"
	"github.com/0xdsqr/gesso/perf"
	"github.com/0xdsqr/gesso/platform"
	"github.com/0xdsqr/gesso/text"
	"github.com/0xdsqr/gesso/ui"
)

var (
	background = gfx.Hex(0x0b0b0c)
	panel      = gfx.Hex(0x18181a)
	selected   = gfx.Hex(0x2a2440)
	hover      = gfx.Hex(0x222226)
	foreground = gfx.Hex(0xededef)
	muted      = gfx.Hex(0xa1a1a8)
	accent     = gfx.Hex(0x8b6cf6)
)

func main() {
	perf.Record("main")
	probe := flag.Bool("probe-launch", false, "print launch timing as JSON after the first frame, then quit")
	n := flag.Int("n", 1000, "rows")
	flag.Parse()

	font := text.SystemUI()
	perf.Record("font")
	heading, title, meta := font.Bold(15), font.Face(13), font.Face(11)
	titles, metas := make([]string, *n), make([]string, *n)
	for i := range *n {
		titles[i] = "Row " + strconv.Itoa(i+1) + ": cache rendered glyph masks per face"
		metas[i] = "acme/render #" + strconv.Itoa(400+i) + " · mira"
	}
	pick := 0

	var win *platform.Window
	root := ui.NewRoot(func(cx *ui.Ctx) *ui.Node {
		rows := ui.List(len(titles), 52, func(i int) *ui.Node {
			key := "row:" + strconv.Itoa(i)
			bg := gfx.Color{}
			switch {
			case i == pick:
				bg = selected
			case cx.Hovered(key):
				bg = hover
			}
			return ui.Row(
				ui.Draw(func(c *gfx.Canvas, r geom.Rect) { c.FillRoundRect(r, r.W/2, accent) }).W(10).H(10).Version(1),
				ui.Col(ui.Label(titles[i], title, foreground), ui.Label(metas[i], meta, muted)).Gap(4).Grow(1),
			).Key(key).Gap(12).Align(ui.Center).Pad(geom.Insets{Left: 14, Right: 8}).Radius(8).Bg(bg).
				OnClick(func() { pick = i })
		}).Key("list").Grow(1).Gap(2).Pad(geom.Insets{Left: 8, Right: 8, Bottom: 8})
		return ui.Col(
			ui.Row(ui.Label(fmt.Sprintf("%d rows", len(titles)), heading, foreground)).H(52).Align(ui.Center).Pad(geom.Insets{Left: 92}).DragWindow(),
			rows,
		).Bg(panel)
	})
	root.SetBackground(background)

	err := platform.Run(platform.Options{
		Name: "Rows",
		Ready: func() {
			first := true
			win = platform.OpenWindow(platform.WindowOptions{
				Title:        "Rows",
				Width:        560,
				Height:       760,
				MinWidth:     360,
				MinHeight:    300,
				TallTitleBar: true,
				Background:   panel,
				Draw: func(c *gfx.Canvas) {
					root.Draw(c)
					if first {
						first = false
						perf.Record("first-draw")
					}
				},
				Event: func(ev input.Event) bool { return root.Dispatch(ev, win) },
				FirstFrame: func() {
					perf.Record("first-frame")
					if *probe {
						_ = perf.WriteProbe(os.Stdout, map[string]any{"rows": len(titles)})
						platform.Quit()
					}
				},
				Closed: platform.Quit,
			})
		},
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "rows:", err)
		os.Exit(1)
	}
}
