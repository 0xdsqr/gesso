package main

import (
	"errors"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/input"
	"github.com/0xdsqr/gesso/perf"
	"github.com/0xdsqr/gesso/platform"
	"github.com/0xdsqr/gesso/svg"
	"github.com/0xdsqr/gesso/theme"
	"github.com/0xdsqr/gesso/ui"
	"github.com/0xdsqr/gesso/widget"
)

var icons = []*svg.Icon{
	svg.MustParse(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="11" cy="11" r="7"/><path d="m20 20-4-4"/></svg>`),
	svg.MustParse(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M3 10.5 12 3l9 7.5V20a1 1 0 0 1-1 1h-5v-6H9v6H4a1 1 0 0 1-1-1z"/></svg>`),
	svg.MustParse(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="4" width="18" height="17" rx="3"/><path d="M3 9h18M8 2v4M16 2v4"/></svg>`),
	svg.MustParse(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 21a9 9 0 1 1 0-18 9 9 0 0 1 0 18z"/><path d="M12 7v5l3 3"/></svg>`),
	svg.MustParse(`<svg viewBox="0 0 24 24" fill="currentColor"><path d="M12 2l2.9 6.6 7.1.6-5.4 4.7 1.6 7.1L12 17.3 5.8 21l1.6-7.1L2 9.2l7.1-.6z"/></svg>`),
	svg.MustParse(`<svg viewBox="0 0 24 24"><circle cx="12" cy="12" r="10" fill="#22c55e"/><path d="m7 12.5 3 3 7-7" fill="none" stroke="#fff" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"/></svg>`),
}

func avatar(a, b color.RGBA) *gfx.Image {
	m := image.NewRGBA(image.Rect(0, 0, 128, 128))
	for y := range 128 {
		for x := range 128 {
			t := float32(x+y) / 254
			l := func(p, q uint8) uint8 { return uint8(float32(p) + (float32(q)-float32(p))*t) }
			m.SetRGBA(x, y, color.RGBA{l(a.R, b.R), l(a.G, b.G), l(a.B, b.B), 255})
		}
	}
	return gfx.NewImage(m)
}

var avatars = []*gfx.Image{
	avatar(color.RGBA{0xf9, 0x73, 0x16, 255}, color.RGBA{0xdb, 0x27, 0x77, 255}),
	avatar(color.RGBA{0x06, 0xb6, 0xd4, 255}, color.RGBA{0x63, 0x66, 0xf1, 255}),
	avatar(color.RGBA{0x84, 0xcc, 0x16, 255}, color.RGBA{0x0d, 0x94, 0x88, 255}),
}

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
	win        *platform.Window
	status     *platform.StatusItem
	picked     string
	swatch     gfx.Color
	zoom       float32
	angle      float32
	hue        int
	board      [2][]string
	dropped    string
	noteFile   string
}

// newStatusItem adds an item to the menu bar whose menu changes the same state
// as the window.
func (s *state) newStatusItem() *platform.StatusItem {
	icon := gfx.NewCanvas(36, 36, 2)
	icons[3].Draw(icon, geom.Rect{W: 18, H: 18}, gfx.Color{A: 255})
	set := func(change func()) func() {
		return func() {
			change()
			s.win.Invalidate()
		}
	}
	return platform.NewStatusItem(platform.StatusItemOptions{
		Icon: icon, Tooltip: "Gallery",
		Menu: func() []platform.MenuItem {
			var looks []platform.MenuItem
			for i, name := range []string{"System", "Light", "Dark"} {
				looks = append(looks, platform.MenuItem{
					Title: name, Checked: s.appearance == i,
					Run: set(func() { s.appearance = i }),
				})
			}
			return []platform.MenuItem{
				{Title: "Show Gallery", Run: s.win.Focus},
				{Separator: true},
				{Title: "Syncing", Checked: s.busy, Run: set(func() { s.busy = !s.busy })},
				{Title: "Appearance", Items: looks},
				{Separator: true},
				{Title: "Quit Gallery", Key: 'q', Mods: input.Command, Run: platform.Quit},
			}
		},
	})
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
		row(ui.Label("Upload", t.Type.Body, c.Text).W(80), widget.Progress{Value: progress}.Node(cx).AccessLabel("Upload").Grow(1), ui.Label(strconv.Itoa(int(s.volume))+"%", t.Type.Small, c.TextMuted).W(32)),
		row(
			widget.Switch{Label: "Syncing", On: s.busy}.Node(cx, "busy", func(v bool) { s.busy = v }).W(110),
			widget.Progress{Indeterminate: s.busy, Value: 0}.Node(cx).AccessLabel("Syncing").Grow(1),
		),
	)

	iconRow := row()
	for _, ic := range icons {
		iconRow.Add(ui.Icon(ic, 20, c.TextMuted))
	}
	people := []string{"Mira Okafor", "Theo Lindqvist", "Juno Park"}
	peopleRow := row()
	for i, name := range people {
		peopleRow.Add(row(ui.Image(avatars[i], ui.Cover).W(28).H(28).Radius(14), ui.Label(name, t.Type.Body, c.Text)).Grow(1))
	}
	media := section("ICONS AND IMAGES", iconRow.Gap(t.Space.L), peopleRow)

	shapes := []gfx.Color{c.Accent, gfx.Hex(0x22c55e), gfx.Hex(0xf97316), gfx.Hex(0x06b6d4)}
	shape := shapes[(s.hue%len(shapes)+len(shapes))%len(shapes)]
	zoom, angle := s.zoom, s.angle
	pad := ui.Draw(func(cv *gfx.Canvas, r geom.Rect) {
		cx0, cy0 := r.X+r.W/2, r.Y+r.H/2
		half := 28 * zoom
		a := float64(angle) * math.Pi / 180
		cs, sn := float32(math.Cos(a)), float32(math.Sin(a))
		var p gfx.Path
		for i, d := range [4][2]float32{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}} {
			x, y := cx0+(d[0]*cs-d[1]*sn)*half, cy0+(d[0]*sn+d[1]*cs)*half
			if i == 0 {
				p.MoveTo(x, y)
			} else {
				p.LineTo(x, y)
			}
		}
		p.Close()
		cv.FillPath(&p, shape)
	}).Version(ui.MixColor(ui.MixFloat(ui.MixFloat(0, zoom), angle), shape)).Key("pad").H(150).Radius(t.Radius.M).Bg(c.Sunken).Border(1, c.Divider).OnGesture(func(ev input.Event) bool {
		switch ev.Kind {
		case input.Magnify:
			s.zoom = min(max(s.zoom*(1+ev.Delta.X), 0.3), 2.4)
		case input.Rotate:
			s.angle -= ev.Delta.X
		case input.SmartMagnify:
			s.zoom, s.angle = 1, 0
		case input.Swipe:
			s.hue -= int(ev.Delta.X + ev.Delta.Y)
		}
		return true
	})
	trackpad := section("TRACKPAD", pad,
		ui.Label(fmt.Sprintf("Pinch to zoom (%d%%), rotate (%d°), swipe to recolour, double-tap with two fingers to reset", int(s.zoom*100+0.5), int(math.Round(float64(-s.angle)))), t.Type.Small, c.TextSubtle))

	choices := section("CHOICES",
		row(
			ui.Label("Appearance", t.Type.Body, c.Text).Grow(1),
			widget.Segmented{Options: []string{"System", "Light", "Dark"}, Selected: s.appearance}.Node(cx, "appearance", func(i int) { s.appearance = i }).AccessLabel("Appearance"),
		),
		row(
			ui.Label("Period", t.Type.Body, c.Text).Grow(1),
			widget.Segmented{Options: []string{"Day", "Week", "Month"}, Selected: s.period}.Node(cx, "period", func(i int) { s.period = i }).AccessLabel("Period"),
		),
		row(
			ui.Label("Volume", t.Type.Body, c.Text).Grow(1),
			widget.Slider{Value: s.volume, Max: 100, Step: 1}.Node(cx, "volume", func(v float32) { s.volume = v }).AccessLabel("Volume"),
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
		widget.TextArea{Field: &s.notes, Placeholder: "Notes", Lines: 3}.Node(cx, "notes"),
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
			widget.Select{Options: []string{"Newest first", "Oldest first", "Most active", "Alphabetical"}, Selected: s.sort, Width: 180}.Node(cx, "sort", func(i int) { s.sort = i }).AccessLabel("Sort by"),
			widget.Button{Label: "Help"}.Node(cx, "help", func() {}).Tooltip("Opens the guide in your browser"),
			ui.Spacer(),
			widget.Button{Label: "More", Trailing: widget.ChevronDownIcon}.Node(cx, "more", func() { s.more = !s.more }),
		),
		ui.Row(ui.Label(note, t.Type.Body, c.TextMuted)).Key("canvas").H(64).Align(ui.Center).Pad(geom.Sym(0, t.Space.L)).
			Radius(t.Radius.M).Bg(c.Sunken).Border(1, c.Divider).
			OnContextMenu(func(p geom.Point) { s.ctxAt = &p }),
	)

	native := func(fn func(w *platform.Window)) func() {
		return func() {
			if s.win != nil {
				fn(s.win)
			}
		}
	}
	done := func(msg string) {
		s.picked = msg
		if s.win != nil {
			s.win.Invalidate()
		}
	}
	picked := s.picked
	if picked == "" {
		picked = "Results from the system dialogs appear here"
	}
	dialogs := section("NATIVE DIALOGS, MENU BAR AND NOTIFICATIONS",
		row(
			widget.Button{Label: "Open…"}.Node(cx, "open", native(func(w *platform.Window) {
				w.OpenFile(platform.OpenOptions{Extensions: []string{"png", "jpg", "jpeg"}}, func(p []string) {
					if len(p) == 0 {
						done("Open cancelled")
						return
					}
					done("Opened " + filepath.Base(p[0]))
				})
			})),
			widget.Button{Label: "Save…"}.Node(cx, "save", native(func(w *platform.Window) {
				w.SaveFile(platform.SaveOptions{Name: "Untitled.txt"}, func(p string) {
					if p == "" {
						done("Save cancelled")
						return
					}
					done("Would save to " + filepath.Base(p))
				})
			})),
			widget.Button{Label: "Alert"}.Node(cx, "alert", native(func(w *platform.Window) {
				w.Alert(platform.AlertOptions{Style: platform.AlertWarning, Message: "Discard this draft?", Detail: "Your edits since the last save are lost.", Buttons: []string{"Discard", "Keep editing"}}, func(b int) {
					done([]string{"Discarded", "Kept editing"}[min(max(b, 0), 1)])
				})
			})),
			ui.Spacer(),
			widget.Button{Label: "Colour"}.Node(cx, "colour", native(func(w *platform.Window) {
				w.PickColor(s.swatch, func(col gfx.Color) {
					s.swatch = col
					done(fmt.Sprintf("Picked #%02x%02x%02x", col.R, col.G, col.B))
				})
			})),
			ui.Row().W(28).H(28).Radius(t.Radius.M).Bg(s.swatch).Border(1, c.Border),
		),
		row(
			widget.Switch{On: s.status != nil, Label: "Menu bar item"}.Node(cx, "status", func(on bool) {
				if s.status != nil {
					s.status.Remove()
					s.status = nil
				}
				if on && s.win != nil {
					s.status = s.newStatusItem()
				}
			}),
			ui.Spacer(),
			widget.Button{Label: "Notify"}.Node(cx, "notify", native(func(*platform.Window) {
				platform.Notify(platform.Notification{
					ID: "gallery", Title: "Gallery", Body: "Sent with platform.Notify.", Buttons: []string{"Nice"},
				}, func(err error) {
					switch {
					case errors.Is(err, platform.ErrNotBundled):
						done("Notifications need an application bundle, not go run")
					case err != nil:
						done(err.Error())
					default:
						done("Notification sent")
					}
				})
			})),
		),
		ui.Label(picked, t.Type.Small, c.TextSubtle),
	)

	move := func(card string, to int) {
		for k := range s.board {
			for j, x := range s.board[k] {
				if x == card {
					s.board[k] = append(s.board[k][:j:j], s.board[k][j+1:]...)
					break
				}
			}
		}
		s.board[to] = append(s.board[to], card)
	}
	columns := row().Align(ui.Start)
	for ci, title := range []string{"To do", "Done"} {
		key := []string{"todo", "done"}[ci]
		bg, border := c.Sunken, c.Divider
		if cx.DropHover(key) {
			bg, border = c.AccentSoft, c.Accent
		}
		col := ui.Col(ui.Label(title, t.Type.SmallStrong, c.TextMuted)).Key(key).Grow(1).Gap(t.Space.S).
			Pad(geom.All(t.Space.M)).Radius(t.Radius.M).Bg(bg).Border(1, border)
		for _, card := range s.board[ci] {
			col.Add(ui.Row(ui.Label(card, t.Type.Body, c.Text)).Key("card:"+card).H(36).Pad(geom.Sym(0, t.Space.M)).
				Align(ui.Center).Radius(t.Radius.S).Bg(c.Surface).Border(1, c.Border).Draggable(card).DragOutText(card))
		}
		to := ci
		col.OnDrop(func(d ui.Drop) bool { _, ok := d.Data.(string); return ok || len(d.Paths) > 0 }, func(d ui.Drop) {
			if card, ok := d.Data.(string); ok {
				move(card, to)
				return
			}
			names := make([]string, 0, len(d.Paths))
			for _, p := range d.Paths {
				names = append(names, filepath.Base(p))
			}
			s.dropped = "Dropped " + strings.Join(names, ", ")
		})
		columns.Add(col)
	}
	dropped := s.dropped
	if dropped == "" {
		dropped = "Drag cards between columns or into other apps, or drop files from Finder"
	}
	var file *ui.Node
	if s.noteFile != "" {
		file = ui.Row(ui.Label(filepath.Base(s.noteFile), t.Type.Body, c.Text)).Key("note-file").H(36).Pad(geom.Sym(0, t.Space.M)).
			Align(ui.Center).Radius(t.Radius.S).Bg(c.Surface).Border(1, c.Border).DragOutFiles(s.noteFile).
			Tooltip("Drag this file to the Finder or the Desktop")
	}
	dnd := section("DRAG AND DROP", columns, row(ui.Label(dropped, t.Type.Small, c.TextSubtle).Grow(1), file).Align(ui.Center))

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
				ui.Col(buttons, toggles, status, media, trackpad).Gap(t.Space.XL).Grow(1),
				ui.Col(choices, inputs, overlays, dialogs, dnd).Gap(t.Space.XL).Grow(1),
			).Gap(t.Space.XL).Align(ui.Start),
			lists,
		).Key("page").ScrollY().Grow(1).Gap(t.Space.XL).Pad(geom.Insets{Left: t.Space.XL, Right: t.Space.XL, Bottom: t.Space.XL}),
	)
}

func main() {
	perf.Record("main")
	probe := flag.Bool("probe-launch", false, perf.LaunchUsage)
	idle := flag.Duration("probe-idle", 0, perf.IdleUsage)
	out := flag.String("png", "", "render one frame to this PNG file and quit")
	appearance := flag.String("appearance", "system", "system, light or dark")
	focus := flag.String("focus", "", "focus this key, as if by keyboard")
	click := flag.String("click", "", "comma-separated keys to click before rendering")
	rclick := flag.String("context", "", "key to right-click before rendering")
	hover := flag.String("hover", "", "key to hover long enough for its tooltip")
	flag.Parse()
	probes := &perf.Probe{Launch: *probe, Idle: *idle}

	s := &state{
		notify: true, sync: true, period: 1, volume: 64, busy: true, swatch: gfx.Hex(0x8b6cf6), zoom: 1,
		board: [2][]string{{"Draft the release notes", "Review the layout pass", "Sketch the canvas"}, {"Ship text selection"}},
	}
	if *out == "" && !*probe {
		note := filepath.Join(os.TempDir(), "gesso-note.txt")
		if os.WriteFile(note, []byte("Dragged out of the gesso gallery.\n"), 0o644) == nil {
			s.noteFile = note
		}
	}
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
		draw := func() { root.Draw(c) }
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
		NotificationClicked: func(_ string, button int) {
			s.picked = "Notification clicked"
			if button == 0 {
				s.picked = "Notification says it is nice"
			}
			win.Focus()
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
					root.Draw(c)
					probes.Draw()
					if first {
						first = false
						perf.Record("first-draw")
					}
				},
				Event:     func(ev input.Event) bool { return root.Dispatch(ev, win) },
				TextInput: root.TextInput,
				Access:    root,
				FirstFrame: func() {
					probes.FirstFrame(os.Stdout, nil, func() { platform.Post(platform.Quit) })
				},
				Closed: platform.Quit,
			})
			s.win = win
			root.SetHost(win)
			root.SetClipboard(ui.Clipboard{Get: platform.ClipboardText, Set: platform.SetClipboardText})
		},
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "gallery:", err)
		os.Exit(1)
	}
}
