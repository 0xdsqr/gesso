package main

import (
	"flag"
	"fmt"
	"os"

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
	foreground = gfx.Hex(0xededef)
	muted      = gfx.Hex(0xa1a1a8)
	accent     = gfx.Hex(0x8b6cf6)
)

func main() {
	perf.Record("main")
	probe := flag.Bool("probe-launch", false, "print launch timing as JSON after the first frame, then quit")
	flag.Parse()

	font := text.SystemUI()
	perf.Record("font")
	title, body := font.Bold(28), font.Face(14)
	clicks := 0

	var win *platform.Window
	root := ui.NewRoot(func(cx *ui.Ctx) *ui.Node {
		button := accent
		if cx.Hovered("button") {
			button = gfx.Lerp(accent, foreground, 0.15)
		}
		return ui.Col(
			ui.Row().H(52).DragWindow(),
			ui.Col(
				ui.Label("Hello, vellum", title, foreground),
				ui.Label(fmt.Sprintf("Clicked %d times", clicks), body, muted),
				ui.Row(ui.Label("Click me", body, foreground)).Key("button").H(34).Pad(geom.Sym(0, 16)).Align(ui.Center).Radius(9).Bg(button).
					OnClick(func() { clicks++ }),
			).Gap(14).Align(ui.Center).Pad(geom.All(32)).Bg(panel).Radius(14),
			ui.Spacer(),
		).Align(ui.Center).Gap(40)
	})

	err := platform.Run(platform.Options{
		Name: "Hello",
		Ready: func() {
			first := true
			win = platform.OpenWindow(platform.WindowOptions{
				Title:        "Hello",
				Width:        640,
				Height:       420,
				MinWidth:     420,
				MinHeight:    320,
				TallTitleBar: true,
				Background:   background,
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
						_ = perf.WriteProbe(os.Stdout, map[string]any{"font": font.Name()})
						platform.Quit()
					}
				},
				Closed: platform.Quit,
			})
		},
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "hello:", err)
		os.Exit(1)
	}
}
