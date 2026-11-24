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
	"github.com/0xdsqr/vellum/theme"
	"github.com/0xdsqr/vellum/ui"
)

func main() {
	perf.Record("main")
	probe := flag.Bool("probe-launch", false, "print launch timing as JSON after the first frame, then quit")
	flag.Parse()

	font := text.SystemUI()
	fonts := theme.Fonts{UI: font}
	perf.Record("font")
	title := font.Bold(28)
	clicks := 0

	root := ui.NewRoot(func(cx *ui.Ctx) *ui.Node {
		t := cx.Theme()
		button := t.Color.Accent
		if cx.Hovered("button") {
			button = t.Color.AccentHover
		}
		return ui.Col(
			ui.Row().H(52).DragWindow(),
			ui.Col(
				ui.Label("Hello, vellum", title, t.Color.Text),
				ui.Label(fmt.Sprintf("Clicked %d times", clicks), t.Type.Body, t.Color.TextMuted),
				ui.Row(ui.Label("Click me", t.Type.Strong, t.Color.TextOnAccent)).Key("button").H(34).Pad(geom.Sym(0, t.Space.L)).Align(ui.Center).Radius(t.Radius.L).Bg(button).
					OnClick(func() { clicks++ }),
			).Gap(t.Space.M).Align(ui.Center).Pad(geom.All(t.Space.XXL)).Bg(t.Color.Surface).Radius(14).Border(1, t.Color.Border),
			ui.Spacer(),
		).Align(ui.Center).Gap(40)
	})
	root.SetTheme(theme.For(platform.SystemDark(), fonts))

	var win *platform.Window
	err := platform.Run(platform.Options{
		Name: "Hello",
		AppearanceChanged: func() {
			t := theme.For(platform.SystemDark(), fonts)
			root.SetTheme(t)
			win.SetAppearance(t.Dark, t.Color.Window)
			win.Invalidate()
		},
		Ready: func() {
			first := true
			t := root.Theme()
			win = platform.OpenWindow(platform.WindowOptions{
				Title:        "Hello",
				Width:        640,
				Height:       420,
				MinWidth:     420,
				MinHeight:    320,
				TallTitleBar: true,
				Background:   t.Color.Window,
				Light:        !t.Dark,
				Draw: func(c *gfx.Canvas) {
					c.Clear(root.Theme().Color.Window)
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
