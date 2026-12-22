package main

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strconv"
	"time"

	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/input"
	"github.com/0xdsqr/gesso/svg"
	"github.com/0xdsqr/gesso/ui"
	"github.com/0xdsqr/gesso/widget"
)

// The scenes, in the order the README shows them. Each view below is
// documented; its comment becomes the caption.
var scenes = []scene{
	{name: "hello", title: "Hello", w: 420, h: 150, view: hello, act: func(d *driver) {
		d.click("button")
		d.click("button")
		d.click("button")
	}},
	{name: "layout", title: "Layout", w: 640, h: 330, view: layout},
	{name: "buttons", title: "Buttons", w: 560, h: 170, view: buttons, act: func(d *driver) { d.hover("b-primary") }},
	{name: "controls", title: "Toggles, choices and sliders", w: 520, h: 300, view: controls},
	{name: "text", title: "Text", w: 560, h: 330, view: textScene},
	{name: "scripts", title: "Font fallback and colour emoji", w: 560, h: 250, view: scripts},
	{name: "fields", title: "Text fields", w: 520, h: 300, view: fields, act: func(d *driver) {
		d.click("name")
		d.typ("Ada Lovelace")
		d.key(input.KeyArrowLeft, input.Shift|input.Option)
	}},
	{name: "ime", title: "Input methods", w: 520, h: 130, view: ime, act: func(d *driver) {
		d.click("jp")
		d.typ("東京で")
		d.send(input.Event{Kind: input.Compose, Text: "にほんご"})
	}},
	{name: "menus", title: "Menus and selects", w: 560, h: 330, view: menus, act: func(d *driver) { d.click("more") }},
	{name: "tooltip", title: "Tooltips", w: 420, h: 150, view: tooltip, act: func(d *driver) {
		d.hover("help")
		pause()
		d.hover("help")
	}},
	{name: "dialog", title: "Dialogs", w: 560, h: 300, view: dialog},
	{name: "list", title: "Virtualized lists", w: 460, h: 360, view: list, act: func(d *driver) {
		d.r.SetScrollOffset("rows", 31_337*34)
		d.r.Draw(d.c)
		d.hover("row:31339")
	}},
	{name: "focus", title: "Keyboard focus", w: 520, h: 150, view: focus, act: func(d *driver) {
		d.key(input.KeyTab, 0)
		d.key(input.KeyTab, 0)
	}},
	{name: "media", title: "Icons and images", w: 520, h: 190, view: media},
	{name: "drawing", title: "Custom drawing", w: 520, h: 280, view: drawing},
	{name: "drag", title: "Drag and drop", w: 560, h: 260, view: drag, act: func(d *driver) {
		from, to := d.at("card:Sketch the canvas"), d.at("done")
		d.send(input.Event{Kind: input.MouseDown, Pos: from, Clicks: 1})
		for i := 1; i <= 8; i++ {
			k := float32(i) / 8
			d.send(input.Event{Kind: input.MouseMove, Pos: geom.Point{X: from.X + (to.X-from.X)*k, Y: from.Y + (to.Y-from.Y)*k}})
		}
	}},
	{name: "tiles", title: "Infinite canvas and tiles", w: 640, h: 400, view: tiles, act: func(d *driver) {
		desk.Width, desk.Height = 340, 300
		desk.Open("editor")
		desk.Open("server")
		desk.Stack("tests")
		desk.Open("notes")
		desk.OpenRow("logs")
		desk.Open("metrics")
		desk.Focus("server")
		d.r.Draw(d.c)
		desk.Overview()
		d.r.Draw(d.c)
	}},
	{name: "repaint", title: "Partial repaint", w: 520, h: 210, view: repaint, act: func(d *driver) {
		d.click("sync")
		damage := d.c.Damage
		d.after = func(c *gfx.Canvas) {
			c.StrokeRoundRect(damage, 4, 2, gfx.Hex(0xef4444))
		}
	}},
}

// hello is the smallest useful app: a count kept in state and a button that
// changes it. The view runs again after every event, so the label is
// always current.
func hello(cx *ui.Ctx) *ui.Node {
	t, c := cx.Theme(), cx.Theme().Color
	clicks := ui.State[int](cx, "clicks")
	return ui.Col(
		ui.Label(fmt.Sprintf("Clicked %d times", *clicks), t.Type.Body, c.TextMuted),
		widget.Button{Label: "Click me", Kind: widget.Primary}.Node(cx, "button", func() { *clicks++ }),
	).Gap(t.Space.M).Align(ui.Start)
}

// layout builds a window from rows, columns and stacks. Children share
// space by Grow, Gap spaces them, Pad insets them, and Align places them
// across the axis. Sizes not set are measured from the content.
func layout(cx *ui.Ctx) *ui.Node {
	t, c := cx.Theme(), cx.Theme().Color
	item := func(label string, selected bool) *ui.Node {
		bg := gfx.Color{}
		if selected {
			bg = c.Selected
		}
		return ui.Row(ui.Label(label, t.Type.Body, c.Text)).H(30).Pad(geom.Sym(0, t.Space.M)).Align(ui.Center).Radius(t.Radius.M).Bg(bg)
	}
	card := func(title, value string) *ui.Node {
		return ui.Col(
			ui.Label(title, t.Type.Small, c.TextMuted),
			ui.Label(value, t.Type.Heading, c.Text),
		).Grow(1).Gap(t.Space.XS).Pad(geom.All(t.Space.L)).Radius(t.Radius.L).Bg(c.Surface).Border(1, c.Border)
	}
	sidebar := ui.Col(item("Inbox", true), item("Drafts", false), item("Sent", false), ui.Spacer(), item("Settings", false)).
		W(150).Gap(2).Pad(geom.All(t.Space.S)).Radius(t.Radius.L).Bg(c.Sunken)
	content := ui.Col(
		ui.Row(ui.Label("Overview", t.Type.Title, c.Text), ui.Spacer(), widget.Button{Label: "New", Kind: widget.Primary, Small: true}.Node(cx, "new", func() {})).Align(ui.Center),
		ui.Row(card("Unread", "24"), card("Sent today", "7"), card("Response time", "1.4 h")).Gap(t.Space.M),
		ui.Text("Rows lay children out left to right and columns top to bottom. A stack draws them over each other, and a spacer takes up the slack.", t.Type.Body, c.TextMuted),
	).Grow(1).Gap(t.Space.L)
	return ui.Row(sidebar, content).Grow(1).Gap(t.Space.L)
}

// buttons shows the four kinds, small and disabled buttons. The primary
// button is hovered. Buttons are focusable and respond to Space and Return.
func buttons(cx *ui.Ctx) *ui.Node {
	t := cx.Theme()
	row := func(children ...*ui.Node) *ui.Node { return ui.Row(children...).Gap(t.Space.S).Align(ui.Center) }
	return ui.Col(
		row(
			widget.Button{Label: "Save changes", Kind: widget.Primary}.Node(cx, "b-primary", func() {}),
			widget.Button{Label: "Cancel"}.Node(cx, "b-secondary", func() {}),
			widget.Button{Label: "Learn more", Kind: widget.Ghost}.Node(cx, "b-ghost", func() {}),
			widget.Button{Label: "Delete", Kind: widget.Danger}.Node(cx, "b-danger", func() {}),
		),
		row(
			widget.Button{Label: "Small", Small: true}.Node(cx, "b-small", func() {}),
			widget.Button{Label: "Disabled", Disabled: true}.Node(cx, "b-disabled", nil),
			widget.Button{Label: "Options", Trailing: widget.ChevronDownIcon}.Node(cx, "b-more", func() {}),
		),
	).Gap(t.Space.M)
}

// controls shows checkboxes, switches, segmented controls, a slider and
// progress bars, each bound to a value in state.
func controls(cx *ui.Ctx) *ui.Node {
	t, c := cx.Theme(), cx.Theme().Color
	type settings struct {
		mentions, digest, sync bool
		period                 int
		volume                 float32
	}
	s := ui.State[settings](cx, "settings")
	if s.volume == 0 {
		*s = settings{mentions: true, sync: true, period: 1, volume: 64}
	}
	row := func(children ...*ui.Node) *ui.Node { return ui.Row(children...).Gap(t.Space.S).Align(ui.Center) }
	return ui.Col(
		row(widget.Checkbox{Label: "Email me about mentions", Checked: s.mentions}.Node(cx, "mentions", func(v bool) { s.mentions = v }),
			ui.Spacer(), widget.Switch{Label: "Sync", On: s.sync}.Node(cx, "sync", func(v bool) { s.sync = v })),
		row(widget.Checkbox{Label: "Weekly digest", Checked: s.digest}.Node(cx, "digest", func(v bool) { s.digest = v }),
			ui.Spacer(), widget.Switch{Label: "Disabled", Disabled: true}.Node(cx, "off", nil)),
		row(ui.Label("Period", t.Type.Body, c.Text).Grow(1),
			widget.Segmented{Options: []string{"Day", "Week", "Month"}, Selected: s.period}.Node(cx, "period", func(i int) { s.period = i })),
		row(ui.Label("Volume", t.Type.Body, c.Text).Grow(1),
			widget.Slider{Value: s.volume, Max: 100, Step: 1}.Node(cx, "volume", func(v float32) { s.volume = v }),
			ui.Label(strconv.Itoa(int(s.volume)), t.Type.Body, c.TextMuted).W(28)),
		row(ui.Label("Upload", t.Type.Body, c.Text).W(80), widget.Progress{Value: s.volume / 100}.Node(cx).Grow(1)),
		widget.Tabs{Options: []string{"Overview", "Activity", "Settings"}, Selected: 1}.Node(cx, "tabs", func(int) {}),
	).Gap(t.Space.M)
}

// textScene shows the type scale, a label truncated with an ellipsis,
// text that wraps to its width, and preformatted text that keeps its
// spaces. Glyphs are cached, kerned, and placed on whole pixels.
func textScene(cx *ui.Ctx) *ui.Node {
	t, c := cx.Theme(), cx.Theme().Color
	mono := t.Type.Mono
	if mono == nil {
		mono = t.Type.Small
	}
	return ui.Col(
		ui.Label("Heading", t.Type.Heading, c.Text),
		ui.Row(ui.Label("Title", t.Type.Title, c.Text), ui.Label("Strong", t.Type.Strong, c.Text), ui.Label("Body", t.Type.Body, c.Text),
			ui.Label("Small", t.Type.Small, c.TextMuted)).Gap(t.Space.L).Align(ui.End),
		ui.Label("A label that is far too long for the space it has is cut short with an ellipsis", t.Type.Body, c.Text).W(380),
		ui.Text("Text wraps at spaces to whatever width it is given. Wrapping is cached by width, so a paragraph that has not changed costs almost nothing to lay out again on the next frame.", t.Type.Body, c.TextMuted),
		ui.Text("func main() {\n    fmt.Println(\"spaces    kept\")\n}", mono, c.Text).Pre().Pad(geom.All(t.Space.M)).Radius(t.Radius.M).Bg(c.Sunken),
	).Gap(t.Space.M)
}

// scripts draws text in several writing systems and colour emoji,
// including skin tones, flags and joined sequences. Characters missing
// from the UI font come from system fonts, loaded the first time they are
// needed. Arabic letters join and run from right to left, and Hebrew, Thai and
// Indic letters stack with their marks.
func scripts(cx *ui.Ctx) *ui.Node {
	t, c := cx.Theme(), cx.Theme().Color
	lines := []string{
		"Hello · Grüß Gott · Здравствуйте · Γειά σου",
		"你好 · こんにちは · 안녕하세요 · 再见 · さようなら",
		"السلام عليكم · שָׁלוֹם · สวัสดี",
		"नमस्ते · নমস্কার · வணக்கம் · నమస్కారం",
		"∑ ∫ √ ≠ ∞ · → ⇒ ↩ · ⌘ ⌥ ⇧ ⌃ · ½ ¾ · € £ ¥",
		"👋🏽 👍🏿 🇯🇵 🇧🇷 👨‍👩‍👧 ❤️‍🔥 🧑🏻‍💻 🎉",
	}
	col := ui.Col().Gap(t.Space.M)
	for i, s := range lines {
		face := t.Type.Title
		if i == len(lines)-1 {
			face = t.Type.Heading
		}
		col.Add(ui.Label(s, face, c.Text))
	}
	return col
}

// fields shows a single-line input being edited, with the last word
// selected by Shift-Option-Left, a secret field and a multi-line area.
// Fields support the system clipboard, undo, word movement and double-
// and triple-click selection.
func fields(cx *ui.Ctx) *ui.Node {
	t, c := cx.Theme(), cx.Theme().Color
	name := ui.State[ui.TextField](cx, "name")
	token := ui.State[ui.TextField](cx, "token")
	notes := ui.State[ui.TextField](cx, "notes")
	if token.Text() == "" {
		token.SetText("sk-live-0123456789")
		notes.SetText("Multi-line areas wrap their text and grow to the number of lines asked for.")
	}
	return ui.Col(
		widget.TextInput{Field: name, Placeholder: "Display name"}.Node(cx, "name"),
		widget.TextInput{Field: token, Placeholder: "API token", Secret: true}.Node(cx, "token"),
		widget.TextArea{Field: notes, Placeholder: "Notes", Lines: 3}.Node(cx, "notes"),
		ui.Label("Return submits; Escape leaves the field", t.Type.Small, c.TextSubtle),
	).Gap(t.Space.M)
}

// ime shows Japanese being typed through an input method: the composing
// text is underlined in place, and the system's candidate window opens at
// the caret.
func ime(cx *ui.Ctx) *ui.Node {
	t, c := cx.Theme(), cx.Theme().Color
	return ui.Col(
		widget.TextInput{Field: ui.State[ui.TextField](cx, "jp"), Placeholder: "日本語"}.Node(cx, "jp"),
		ui.Label("Composing “にほんご” after “東京で”", t.Type.Small, c.TextSubtle),
	).Gap(t.Space.M)
}

// menus opens a menu from a button. Menus have shortcuts, checkmarks,
// separators, disabled and destructive items, and are driven by the
// keyboard too. Overlays place themselves to stay inside the window.
func menus(cx *ui.Ctx) *ui.Node {
	t := cx.Theme()
	open := ui.State[bool](cx, "open")
	sort := ui.State[int](cx, "sort")
	closeMenu := func() { *open = false }
	if *open {
		cx.Overlay(ui.Overlay{Anchor: "more", Place: ui.BelowEnd, Gap: 4, OnDismiss: closeMenu}, func() *ui.Node {
			return widget.Menu{Width: 220, Items: []widget.MenuItem{
				{Label: "Rename", Shortcut: "⌘R"},
				{Label: "Duplicate", Shortcut: "⌘D"},
				{Label: "Show grid", Checked: true},
				{Label: "Archive", Disabled: true},
				{Separator: true},
				{Label: "Delete", Shortcut: "⌘⌫", Danger: true},
			}}.Node(cx, "menu", closeMenu)
		})
	}
	return ui.Row(
		widget.Select{Options: []string{"Newest first", "Oldest first", "Most active"}, Selected: *sort, Width: 180}.Node(cx, "sort", func(i int) { *sort = i }),
		ui.Spacer(),
		widget.Button{Label: "More", Trailing: widget.ChevronDownIcon}.Node(cx, "more", func() { *open = !*open }),
	).Gap(t.Space.S).Align(ui.Center)
}

// tooltip shows a tooltip, which appears after the pointer rests on a node
// for a moment.
func tooltip(cx *ui.Ctx) *ui.Node {
	return ui.Row(
		widget.Button{Label: "Help"}.Node(cx, "help", func() {}).Tooltip("Opens the guide in your browser"),
	)
}

// dialog shows a modal dialog. It dims the window, traps Tab, and closes
// on Escape or a click outside.
func dialog(cx *ui.Ctx) *ui.Node {
	t, c := cx.Theme(), cx.Theme().Color
	open := ui.State[bool](cx, "open")
	if !*open {
		*open = true
	}
	closeDialog := func() { *open = false }
	widget.Dialog{
		Title:   "Delete this project?",
		Message: "Its files and history are removed for everyone. This can't be undone.",
		Actions: []*ui.Node{
			widget.Button{Label: "Cancel"}.Node(cx, "cancel", closeDialog),
			widget.Button{Label: "Delete project", Kind: widget.Danger}.Node(cx, "delete", closeDialog),
		},
	}.Show(cx, "confirm", closeDialog)
	return ui.Col(
		ui.Label("Projects", t.Type.Title, c.Text),
		ui.Text("The window behind a modal dialog is dimmed and ignores the pointer.", t.Type.Body, c.TextMuted),
	).Gap(t.Space.M)
}

// list shows row 31,338 of a 100,000-row list. Only the rows on screen are
// built, laid out and painted, so it costs the same as a list of ten.
func list(cx *ui.Ctx) *ui.Node {
	t, c := cx.Theme(), cx.Theme().Color
	return ui.List(100_000, 32, func(i int) *ui.Node {
		k := "row:" + strconv.Itoa(i)
		bg := gfx.Color{}
		if cx.Hovered(k) {
			bg = c.Hover
		}
		return ui.Row(
			ui.Label("Item "+strconv.Itoa(i+1), t.Type.Body, c.Text).Grow(1),
			ui.Label("#"+strconv.Itoa(i+1), t.Type.Small, c.TextSubtle),
		).Key(k).Pad(geom.Sym(0, t.Space.M)).Align(ui.Center).Radius(t.Radius.M).Bg(bg).OnClick(func() {})
	}).Key("rows").Grow(1).Gap(2).Pad(geom.All(6)).Radius(t.Radius.L).Bg(c.Surface).Border(1, c.Border)
}

// focus shows the focus ring after pressing Tab twice. Tab and Shift-Tab
// move between focusable nodes in order; the ring only shows when focus
// came from the keyboard.
func focus(cx *ui.Ctx) *ui.Node {
	t := cx.Theme()
	on := ui.State[bool](cx, "on")
	return ui.Row(
		widget.Button{Label: "First"}.Node(cx, "first", func() {}),
		widget.Button{Label: "Second", Kind: widget.Primary}.Node(cx, "second", func() {}),
		widget.Switch{Label: "Third", On: *on}.Node(cx, "third", func(v bool) { *on = v }),
	).Gap(t.Space.M).Align(ui.Center)
}

var icons = []*svg.Icon{
	svg.MustParse(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="11" cy="11" r="7"/><path d="m20 20-4-4"/></svg>`),
	svg.MustParse(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M3 10.5 12 3l9 7.5V20a1 1 0 0 1-1 1h-5v-6H9v6H4a1 1 0 0 1-1-1z"/></svg>`),
	svg.MustParse(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="4" width="18" height="17" rx="3"/><path d="M3 9h18M8 2v4M16 2v4"/></svg>`),
	svg.MustParse(`<svg viewBox="0 0 24 24" fill="currentColor"><path d="M12 2l2.9 6.6 7.1.6-5.4 4.7 1.6 7.1L12 17.3 5.8 21l1.6-7.1L2 9.2l7.1-.6z"/></svg>`),
	svg.MustParse(`<svg viewBox="0 0 24 24"><circle cx="12" cy="12" r="10" fill="#22c55e"/><path d="m7 12.5 3 3 7-7" fill="none" stroke="#fff" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"/></svg>`),
}

// gradient is a stand-in for a photo: any image.Image works.
func gradient(hue float64) *gfx.Image {
	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for y := range 64 {
		for x := range 64 {
			a := hue + float64(x+y)/128
			img.Set(x, y, color.RGBA{uint8(127 + 120*math.Sin(a*6.28)), uint8(127 + 120*math.Sin(a*6.28+2.1)), uint8(127 + 120*math.Sin(a*6.28+4.2)), 255})
		}
	}
	return gfx.NewImage(img)
}

var photos = []*gfx.Image{gradient(0), gradient(0.3), gradient(0.6)}

// media shows SVG icons, which take the colour they are drawn in unless
// they set their own, and images scaled to cover a rounded frame.
func media(cx *ui.Ctx) *ui.Node {
	t, c := cx.Theme(), cx.Theme().Color
	iconRow := ui.Row().Gap(t.Space.L).Align(ui.Center)
	for _, ic := range icons {
		iconRow.Add(ui.Icon(ic, 22, c.TextMuted))
	}
	people := ui.Row().Gap(t.Space.L)
	for i, name := range []string{"Mira Okafor", "Theo Lindqvist", "Juno Park"} {
		people.Add(ui.Row(ui.Image(photos[i], ui.Cover).W(32).H(32).Radius(16), ui.Label(name, t.Type.Body, c.Text)).Gap(t.Space.S).Align(ui.Center))
	}
	return ui.Col(iconRow, people, ui.Image(photos[1], ui.Cover).H(40).Radius(t.Radius.L)).Gap(t.Space.L)
}

// drawing paints a chart with paths. A Draw node is given the canvas and
// its frame; Version tells partial repaint when what it draws has changed,
// so an unchanged chart is never repainted.
func drawing(cx *ui.Ctx) *ui.Node {
	t, c := cx.Theme(), cx.Theme().Color
	data := []float32{12, 18, 15, 26, 22, 31, 28, 40, 36, 44, 39, 52}
	chart := ui.Draw(func(cv *gfx.Canvas, r geom.Rect) {
		r = geom.Rect{X: r.X + 16, Y: r.Y + 16, W: r.W - 32, H: r.H - 32}
		pt := func(i int) (float32, float32) {
			return r.X + r.W*float32(i)/float32(len(data)-1), r.Y + r.H - r.H*data[i]/60
		}
		var line, area gfx.Path
		for i := range data {
			x, y := pt(i)
			if i == 0 {
				line.MoveTo(x, y)
				area.MoveTo(x, r.Y+r.H)
			} else {
				line.LineTo(x, y)
			}
			area.LineTo(x, y)
		}
		area.LineTo(r.X+r.W, r.Y+r.H)
		area.Close()
		cv.FillPathLinear(&area, geom.Point{Y: r.Y}, geom.Point{Y: r.Y + r.H}, c.Accent.WithAlpha(0.35), c.Accent.WithAlpha(0))
		cv.StrokePath(&line, 2.5, c.Accent)
		for i := range data {
			x, y := pt(i)
			cv.FillRoundRect(geom.Rect{X: x - 3.5, Y: y - 3.5, W: 7, H: 7}, 3.5, c.Surface)
			cv.StrokeRoundRect(geom.Rect{X: x - 3.5, Y: y - 3.5, W: 7, H: 7}, 3.5, 2, c.Accent)
		}
	}).Version(1).Grow(1).Radius(t.Radius.L).Bg(c.Surface).Border(1, c.Border)
	return ui.Col(ui.Label("Signups per month", t.Type.Strong, c.Text), chart).Grow(1).Gap(t.Space.S)
}

// drag moves a card between columns. The card follows the pointer with a
// shadow and the column under it lights up. Drop targets also accept files
// and text from other apps, and DragOutFiles or DragOutText lets a node be
// dragged into them.
func drag(cx *ui.Ctx) *ui.Node {
	t, c := cx.Theme(), cx.Theme().Color
	board := ui.State[[2][]string](cx, "board")
	if board[0] == nil {
		*board = [2][]string{{"Draft the release notes", "Sketch the canvas"}, {"Ship text selection"}}
	}
	columns := ui.Row().Gap(t.Space.M).Align(ui.Start)
	for i, key := range []string{"todo", "done"} {
		bg, border := c.Sunken, c.Divider
		if cx.DropHover(key) {
			bg, border = c.AccentSoft, c.Accent
		}
		col := ui.Col(ui.Label([]string{"To do", "Done"}[i], t.Type.SmallStrong, c.TextMuted)).Key(key).Grow(1).H(170).
			Gap(t.Space.S).Pad(geom.All(t.Space.M)).Radius(t.Radius.M).Bg(bg).Border(1, border)
		for _, card := range board[i] {
			col.Add(ui.Row(ui.Label(card, t.Type.Body, c.Text)).Key("card:"+card).H(36).Pad(geom.Sym(0, t.Space.M)).
				Align(ui.Center).Radius(t.Radius.S).Bg(c.Surface).Border(1, c.Border).Draggable(card).DragOutText(card))
		}
		to := i
		col.OnDrop(func(d ui.Drop) bool { _, ok := d.Data.(string); return ok }, func(d ui.Drop) {
			card := d.Data.(string)
			for k := range board {
				for j, x := range board[k] {
					if x == card {
						board[k] = append(board[k][:j:j], board[k][j+1:]...)
						break
					}
				}
			}
			board[to] = append(board[to], card)
		})
		columns.Add(col)
	}
	return columns
}

// repaint shows partial repaint at work. After the switch is clicked, the
// next frame repaints only the region outlined in red; the rest of the
// window keeps its pixels, and a frame where nothing changed is not even
// presented.
func repaint(cx *ui.Ctx) *ui.Node {
	t, c := cx.Theme(), cx.Theme().Color
	sync := ui.State[bool](cx, "sync")
	return ui.Col(
		ui.Label("Settings", t.Type.Title, c.Text),
		ui.Text("Each frame fingerprints what every node paints and compares it with the last frame.", t.Type.Body, c.TextMuted),
		ui.Row(ui.Label("Sync across devices", t.Type.Body, c.Text).Grow(1),
			widget.Switch{On: *sync}.Node(cx, "sync", func(v bool) { *sync = v })).Align(ui.Center),
	).Gap(t.Space.M)
}

// pause waits long enough for a tooltip to appear.
func pause() { time.Sleep(700 * time.Millisecond) }

// desk is the state of the tiles scene. A program keeps one Tiles for as long
// as its board lives.
var desk widget.Tiles

// tiles shows panels on a board without edges, arranged like the windows of a
// tiling window manager and zoomed out. Two fingers move around and a pinch
// zooms; tiles are moved by their titles and resized by the gaps. Everything
// in them works at any zoom. ui.Board is the same surface without the
// arrangement, for a map or a diagram.
func tiles(cx *ui.Ctx) *ui.Node {
	t, c := cx.Theme(), cx.Theme().Color
	return desk.Node(cx, "desk", func(id string) widget.Tile {
		lines := ui.List(1000, 22, func(i int) *ui.Node {
			return ui.Label(fmt.Sprintf("%s %d", id, i+1), t.Type.Mono, c.TextMuted)
		}).Key("lines:" + id).Pad(geom.Sym(t.Space.S, t.Space.M))
		return widget.Tile{Title: id, Body: lines, OnClose: func() { desk.Close(id) }}
	}).Grow(1).Radius(t.Radius.L).Bg(c.Sunken).Border(1, c.Border)
}
