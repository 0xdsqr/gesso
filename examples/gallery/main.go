package main

import (
	"flag"
	"fmt"
	"image/png"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/input"
	"github.com/0xdsqr/gesso/perf"
	"github.com/0xdsqr/gesso/platform"
	"github.com/0xdsqr/gesso/theme"
	"github.com/0xdsqr/gesso/ui"
	"github.com/0xdsqr/gesso/widget"
)

type state struct {
	appearance int
	notify     bool
	digest     bool
	sync       bool
	sounds     bool
	period     int
	volume     float32
	name       ui.TextField
	token      ui.TextField
	notes      ui.TextField
	saved      string
	clicks     int
	pick       int
	tab        int
	busy       bool
	items      []string
	sort       int
	more       bool
	confirm    bool
	ctxAt      *geom.Point
	note       string
}

func (s *state) dark() bool {
	switch s.appearance {
	case 1:
		return false
	case 2:
		return true
	}
	return platform.SystemDark()
}

func (s *state) view(cx *ui.Ctx) *ui.Node {
	t := cx.Theme()
	c := t.Color
	section := func(title string, body ...*ui.Node) *ui.Node {
		return ui.Col(
			ui.Label(title, t.Type.SmallStrong, c.TextSubtle),
			ui.Col(body...).Gap(t.Space.M).Pad(geom.All(t.Space.L)).Bg(c.Surface).Radius(t.Radius.L).Border(1, c.Border),
		).Gap(t.Space.S)
	}
	row := func(children ...*ui.Node) *ui.Node {
		return ui.Row(children...).Gap(t.Space.S).Align(ui.Center)
	}

	buttons := section("BUTTONS",
		row(
			widget.Button{Label: "Save changes", Kind: widget.Primary}.Node(cx, "b-primary", func() { s.clicks++ }),
			widget.Button{Label: "Cancel"}.Node(cx, "b-secondary", func() {}),
			widget.Button{Label: "Learn more", Kind: widget.Ghost}.Node(cx, "b-ghost", func() {}),
			widget.Button{Label: "Delete", Kind: widget.Danger}.Node(cx, "b-danger", func() {}),
		),
		row(
			widget.Button{Label: "Small", Small: true}.Node(cx, "b-small", func() {}),
			widget.Button{Label: "Disabled", Disabled: true}.Node(cx, "b-disabled", nil),
			ui.Label("Saved "+strconv.Itoa(s.clicks)+" times", t.Type.Body, c.TextMuted),
		),
	)

	toggles := section("TOGGLES",
		row(
			widget.Checkbox{Label: "Email me about mentions", Checked: s.notify}.Node(cx, "c-notify", func(v bool) { s.notify = v }),
			ui.Spacer(),
			widget.Switch{Label: "Sync", On: s.sync}.Node(cx, "s-sync", func(v bool) { s.sync = v }),
		),
		row(
			widget.Checkbox{Label: "Weekly digest", Checked: s.digest}.Node(cx, "c-digest", func(v bool) { s.digest = v }),
			ui.Spacer(),
			widget.Switch{Label: "Sounds", On: s.sounds}.Node(cx, "s-sounds", func(v bool) { s.sounds = v }),
		),
		row(
			widget.Checkbox{Label: "Disabled", Checked: true, Disabled: true}.Node(cx, "c-off", nil),
			ui.Spacer(),
			widget.Switch{Label: "Disabled", Disabled: true}.Node(cx, "s-off", nil),
		),
	)

	progress := float32(s.volume) / 100
	status := section("TABS AND PROGRESS",
		widget.Tabs{Options: []string{"Overview", "Activity", "Settings"}, Selected: s.tab}.Node(cx, "tabs", func(i int) { s.tab = i }),
		row(ui.Label("Upload", t.Type.Body, c.Text).W(80), widget.Progress{Value: progress}.Node(cx).Grow(1), ui.Label(strconv.Itoa(int(s.volume))+"%", t.Type.Small, c.TextMuted).W(32)),
		row(
			widget.Switch{Label: "Syncing", On: s.busy}.Node(cx, "busy", func(v bool) { s.busy = v }).W(110),
			widget.Progress{Indeterminate: s.busy, Value: 0}.Node(cx).Grow(1),
		),
	)

	choices := section("CHOICES",
		row(
			ui.Label("Appearance", t.Type.Body, c.Text).Grow(1),
			widget.Segmented{Options: []string{"System", "Light", "Dark"}, Selected: s.appearance}.Node(cx, "appearance", func(i int) { s.appearance = i }),
		),
		row(
			ui.Label("Period", t.Type.Body, c.Text).Grow(1),
			widget.Segmented{Options: []string{"Day", "Week", "Month"}, Selected: s.period}.Node(cx, "period", func(i int) { s.period = i }),
		),
		row(
			ui.Label("Volume", t.Type.Body, c.Text).Grow(1),
			widget.Slider{Value: s.volume, Max: 100, Step: 1}.Node(cx, "volume", func(v float32) { s.volume = v }),
			ui.Label(strconv.Itoa(int(s.volume)), t.Type.Body, c.TextMuted).W(28),
		),
	)

	saved := "Press return to save"
	if s.saved != "" {
		saved = "Saved “" + s.saved + "”"
	}
	inputs := section("TEXT",
		widget.TextInput{Field: &s.name, Placeholder: "Display name", OnSubmit: func(v string) { s.saved = v }}.Node(cx, "name"),
		widget.TextInput{Field: &s.token, Placeholder: "API token", Secret: true}.Node(cx, "token"),
		widget.TextArea{Field: &s.notes, Placeholder: "Notes", Lines: 3, Width: 360}.Node(cx, "notes"),
		ui.Label(saved, t.Type.Small, c.TextSubtle),
	)

	closeMore := func() { s.more = false }
	if s.more {
		cx.Overlay(ui.Overlay{Anchor: "more", Place: ui.BelowEnd, Gap: 4, OnDismiss: closeMore}, func() *ui.Node {
			return widget.Menu{Width: 220, Items: []widget.MenuItem{
				{Label: "Rename", Shortcut: "⌘R", Run: func() { s.note = "Rename" }},
				{Label: "Duplicate", Shortcut: "⌘D", Run: func() { s.note = "Duplicate" }},
				{Label: "Archive", Disabled: true},
				{Separator: true},
				{Label: "Delete", Shortcut: "⌘⌫", Danger: true, Run: func() { s.confirm = true }},
			}}.Node(cx, "more-menu", closeMore)
		})
	}
	if s.confirm {
		closeConfirm := func() { s.confirm = false }
		widget.Dialog{
			Title:   "Delete this project?",
			Message: "Its files and history are removed for everyone. This can't be undone.",
			Actions: []*ui.Node{
				widget.Button{Label: "Cancel"}.Node(cx, "d-cancel", closeConfirm),
				widget.Button{Label: "Delete project", Kind: widget.Danger}.Node(cx, "d-delete", func() {
					s.note = "Deleted"
					closeConfirm()
				}),
			},
		}.Show(cx, "confirm", closeConfirm)
	}
	if s.ctxAt != nil {
		closeCtx := func() { s.ctxAt = nil }
		cx.Overlay(ui.Overlay{At: geom.Rect{X: s.ctxAt.X, Y: s.ctxAt.Y}, Place: ui.Below, OnDismiss: closeCtx}, func() *ui.Node {
			return widget.Menu{Width: 200, Items: []widget.MenuItem{
				{Label: "Copy", Shortcut: "⌘C", Run: func() { s.note = "Copy" }},
				{Label: "Paste", Shortcut: "⌘V", Run: func() { s.note = "Paste" }},
				{Separator: true},
				{Label: "Show grid", Checked: true},
				{Label: "Snap to grid"},
			}}.Node(cx, "ctx-menu", closeCtx)
		})
	}
	note := "Right-click here for a context menu"
	if s.note != "" {
		note = "Chose “" + s.note + "”"
	}
	overlays := section("OVERLAYS",
		row(
			widget.Select{Options: []string{"Newest first", "Oldest first", "Most active", "Alphabetical"}, Selected: s.sort, Width: 180}.Node(cx, "sort", func(i int) { s.sort = i }),
			widget.Button{Label: "Help"}.Node(cx, "help", func() {}).Tooltip("Opens the guide in your browser"),
			ui.Spacer(),
			widget.Button{Label: "More", Trailing: widget.ChevronDownIcon}.Node(cx, "more", func() { s.more = !s.more }),
		),
		ui.Row(ui.Label(note, t.Type.Body, c.TextMuted)).Key("canvas").H(64).Align(ui.Center).Pad(geom.Sym(0, t.Space.L)).
			Radius(t.Radius.M).Bg(c.Sunken).Border(1, c.Divider).
			OnContextMenu(func(p geom.Point) { s.ctxAt = &p }),
	)

	list := ui.List(len(s.items), t.Size.Row, func(i int) *ui.Node {
		k := "item:" + strconv.Itoa(i)
		fg, bg := c.Text, gfx.Color{}
		switch {
		case i == s.pick:
			bg = c.Selected
		case cx.Hovered(k):
			bg = c.Hover
		}
		return ui.Row(ui.Label(s.items[i], t.Type.Body, fg).Grow(1), ui.Label("#"+strconv.Itoa(i+1), t.Type.Small, c.TextSubtle)).
			Key(k).Pad(geom.Sym(0, t.Space.M)).Align(ui.Center).Radius(t.Radius.M).Bg(bg).OnClick(func() { s.pick = i })
	}).Key("items").H(276).Gap(2).Pad(geom.All(6))
	lists := section("LIST OF "+strconv.Itoa(len(s.items))+" ROWS", list)
	lists.Children()[1].Pad(geom.All(0))

	return ui.Col(
		ui.Row(ui.Label("Gallery", t.Type.Title, c.Text)).H(52).Align(ui.Center).Pad(geom.Insets{Left: 92}).DragWindow(),
		ui.Col(
			ui.Row(
				ui.Col(buttons, toggles, status).Gap(t.Space.XL).Grow(1),
				ui.Col(choices, inputs, overlays).Gap(t.Space.XL).Grow(1),
			).Gap(t.Space.XL).Align(ui.Start),
			lists,
		).Key("page").ScrollY().Grow(1).Gap(t.Space.XL).Pad(geom.Insets{Left: t.Space.XL, Right: t.Space.XL, Bottom: t.Space.XL}),
	)
}

func main() {
	perf.Record("main")
	probe := flag.Bool("probe-launch", false, "print launch timing as JSON after the first frame, then quit")
	out := flag.String("png", "", "render one frame to this PNG file and quit")
	appearance := flag.String("appearance", "system", "system, light or dark")
	focus := flag.String("focus", "", "focus this key, as if by keyboard")
	click := flag.String("click", "", "comma-separated keys to click before rendering")
	rclick := flag.String("context", "", "key to right-click before rendering")
	hover := flag.String("hover", "", "key to hover long enough for its tooltip")
	flag.Parse()

	s := &state{notify: true, sync: true, period: 1, volume: 64, busy: true}
	for i := range 10000 {
		s.items = append(s.items, "Item "+strconv.Itoa(i+1))
	}
	switch *appearance {
	case "light":
		s.appearance = 1
	case "dark":
		s.appearance = 2
	}
	fonts := theme.Fonts{UI: theme.System().UI}
	root := ui.NewRoot(s.view)
	themeFor := func() *theme.Theme { return theme.For(s.dark(), fonts) }
	root.SetTheme(themeFor())

	if *out != "" {
		c := gfx.NewCanvas(1960, 1640, 2)
		draw := func() {
			c.Clear(root.Theme().Color.Window)
			root.Draw(c)
		}
		draw()
		at := func(key string) geom.Point {
			if n := root.Find(key); n != nil {
				f := n.Frame()
				return geom.Point{X: f.X + f.W/2, Y: f.Y + f.H/2}
			}
			return geom.Point{}
		}
		for _, k := range strings.Split(*click, ",") {
			if k == "" {
				continue
			}
			p := at(k)
			root.Handle(input.Event{Kind: input.MouseDown, Pos: p, Clicks: 1})
			root.Handle(input.Event{Kind: input.MouseUp, Pos: p, Clicks: 1})
			draw()
		}
		if *rclick != "" {
			p := at(*rclick)
			root.Handle(input.Event{Kind: input.MouseDown, Button: input.ButtonRight, Pos: geom.Point{X: p.X - 60, Y: p.Y}})
			draw()
		}
		if *hover != "" {
			root.Handle(input.Event{Kind: input.MouseMove, Pos: at(*hover)})
			draw()
			time.Sleep(700 * time.Millisecond)
		}
		if *focus != "" {
			root.Focus(*focus)
		}
		draw()
		f, err := os.Create(*out)
		if err == nil {
			err = png.Encode(f, c.Image())
			f.Close()
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "gallery:", err)
			os.Exit(1)
		}
		return
	}

	var win *platform.Window
	apply := func() {
		t := themeFor()
		if t.Dark != root.Theme().Dark {
			root.SetTheme(t)
			win.SetAppearance(t.Dark, t.Color.Window)
		}
	}
	err := platform.Run(platform.Options{
		Name: "Gallery",
		AppearanceChanged: func() {
			apply()
			win.Invalidate()
		},
		Ready: func() {
			first := true
			t := root.Theme()
			win = platform.OpenWindow(platform.WindowOptions{
				Title:        "Gallery",
				Width:        980,
				Height:       820,
				MinWidth:     760,
				MinHeight:    480,
				TallTitleBar: true,
				Background:   t.Color.Window,
				Light:        !t.Dark,
				Draw: func(c *gfx.Canvas) {
					apply()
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
						_ = perf.WriteProbe(os.Stdout, nil)
						platform.Quit()
					}
				},
				Closed: platform.Quit,
			})
			root.SetHost(win)
			root.SetClipboard(ui.Clipboard{Get: platform.ClipboardText, Set: platform.SetClipboardText})
		},
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "gallery:", err)
		os.Exit(1)
	}
}
