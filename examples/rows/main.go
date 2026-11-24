package main

import (
	"flag"
	"fmt"
	"os"
	"strconv"

	"github.com/0xdsqr/vellum/geom"
	"github.com/0xdsqr/vellum/gfx"
	"github.com/0xdsqr/vellum/input"
	"github.com/0xdsqr/vellum/perf"
	"github.com/0xdsqr/vellum/platform"
	"github.com/0xdsqr/vellum/text"
	"github.com/0xdsqr/vellum/ui"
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
		rows := ui.Col().Key("list").ScrollY().Grow(1).Gap(2).Pad(geom.Insets{Left: 8, Right: 8, Bottom: 8})
		for i := range titles {
			key := "row:" + strconv.Itoa(i)
			bg := gfx.Color{}
			switch {
			case i == pick:
				bg = selected
			case cx.Hovered(key):
				bg = hover
			}
			rows.Add(ui.Row(
				ui.Draw(func(c *gfx.Canvas, r geom.Rect) { c.FillRoundRect(r, r.W/2, accent) }).W(10).H(10),
				ui.Col(ui.Label(titles[i], title, foreground), ui.Label(metas[i], meta, muted)).Gap(4).Grow(1),
			).Key(key).H(52).Gap(12).Align(ui.Center).Pad(geom.Insets{Left: 14, Right: 8}).Radius(8).Bg(bg).
				OnClick(func() { pick = i }))
		}
		return ui.Col(
			ui.Row(ui.Label(fmt.Sprintf("%d rows", len(titles)), heading, foreground)).H(52).Align(ui.Center).Pad(geom.Insets{Left: 92}).DragWindow(),
			rows,
		).Bg(panel)
	})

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
					c.Clear(background)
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
