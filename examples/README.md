# Examples

Every picture here was drawn by the code beside it, headlessly, with `go run ./cmd/shots`. Nothing is mocked up: the shots come from the same CPU renderer a window uses, at 2× scale, in the light or dark theme to match your system.

The full apps sit next to this file: [workbench](workbench), [chat](chat), [diff](diff), [tiles](tiles) on an infinite canvas, and the interactive [gallery](gallery) of every widget; [hello](hello) and [rows](rows) are the launch benchmarks. Run any of them with `go run ./examples/chat`, or draw one to a file with `GESSO_PNG=chat.png go run ./examples/chat`. The feature scenes below live in [cmd/shots/scenes.go](../cmd/shots/scenes.go).

Every view is a plain Go function from a [ui.Ctx](https://pkg.go.dev/github.com/0xdsqr/gesso/ui#Ctx) to a tree of [ui.Node](https://pkg.go.dev/github.com/0xdsqr/gesso/ui#Node)s, rebuilt each frame. State lives in your own variables, or in [ui.State](https://pkg.go.dev/github.com/0xdsqr/gesso/ui#State) keyed by name as here.

## Hello

hello is the smallest useful app: a count kept in state and a button that changes it. The view runs again after every event, so the label is always current.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="images/hello-dark.png">
  <img alt="Hello" src="images/hello-light.png" width="420">
</picture>

```go
func hello(cx *ui.Ctx) *ui.Node {
	t, c := cx.Theme(), cx.Theme().Color
	clicks := ui.State[int](cx, "clicks")
	return ui.Col(
		ui.Label(fmt.Sprintf("Clicked %d times", *clicks), t.Type.Body, c.TextMuted),
		widget.Button{Label: "Click me", Kind: widget.Primary}.Node(cx, "button", func() { *clicks++ }),
	).Gap(t.Space.M).Align(ui.Start)
}
```

## Layout

layout builds a window from rows, columns and stacks. Children share space by Grow, Gap spaces them, Pad insets them, and Align places them across the axis. Sizes not set are measured from the content.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="images/layout-dark.png">
  <img alt="Layout" src="images/layout-light.png" width="640">
</picture>

```go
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
```

## Buttons

buttons shows the four kinds, small and disabled buttons. The primary button is hovered. Buttons are focusable and respond to Space and Return.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="images/buttons-dark.png">
  <img alt="Buttons" src="images/buttons-light.png" width="560">
</picture>

```go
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
```

## Toggles, choices and sliders

controls shows checkboxes, switches, segmented controls, a slider and progress bars, each bound to a value in state.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="images/controls-dark.png">
  <img alt="Toggles, choices and sliders" src="images/controls-light.png" width="520">
</picture>

```go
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
```

## Text

textScene shows the type scale, a label truncated with an ellipsis, text that wraps to its width, and preformatted text that keeps its spaces. Glyphs are cached, kerned, and placed on whole pixels.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="images/text-dark.png">
  <img alt="Text" src="images/text-light.png" width="560">
</picture>

```go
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
```

## Font fallback and colour emoji

scripts draws text in several writing systems and colour emoji, including skin tones, flags and joined sequences. Characters missing from the UI font come from system fonts, loaded the first time they are needed. Arabic letters join and run from right to left, and Hebrew, Thai and Indic letters stack with their marks.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="images/scripts-dark.png">
  <img alt="Font fallback and colour emoji" src="images/scripts-light.png" width="560">
</picture>

```go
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
```

## Text fields

fields shows a single-line input being edited, with the last word selected by Shift-Option-Left, a secret field and a multi-line area. Fields support the system clipboard, undo, word movement and double- and triple-click selection.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="images/fields-dark.png">
  <img alt="Text fields" src="images/fields-light.png" width="520">
</picture>

```go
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
```

## Input methods

ime shows Japanese being typed through an input method: the composing text is underlined in place, and the system's candidate window opens at the caret.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="images/ime-dark.png">
  <img alt="Input methods" src="images/ime-light.png" width="520">
</picture>

```go
func ime(cx *ui.Ctx) *ui.Node {
	t, c := cx.Theme(), cx.Theme().Color
	return ui.Col(
		widget.TextInput{Field: ui.State[ui.TextField](cx, "jp"), Placeholder: "日本語"}.Node(cx, "jp"),
		ui.Label("Composing “にほんご” after “東京で”", t.Type.Small, c.TextSubtle),
	).Gap(t.Space.M)
}
```

## Menus and selects

menus opens a menu from a button. Menus have shortcuts, checkmarks, separators, disabled and destructive items, and are driven by the keyboard too. Overlays place themselves to stay inside the window.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="images/menus-dark.png">
  <img alt="Menus and selects" src="images/menus-light.png" width="560">
</picture>

```go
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
```

## Tooltips

tooltip shows a tooltip, which appears after the pointer rests on a node for a moment.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="images/tooltip-dark.png">
  <img alt="Tooltips" src="images/tooltip-light.png" width="420">
</picture>

```go
func tooltip(cx *ui.Ctx) *ui.Node {
	return ui.Row(
		widget.Button{Label: "Help"}.Node(cx, "help", func() {}).Tooltip("Opens the guide in your browser"),
	)
}
```

## Dialogs

dialog shows a modal dialog. It dims the window, traps Tab, and closes on Escape or a click outside.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="images/dialog-dark.png">
  <img alt="Dialogs" src="images/dialog-light.png" width="560">
</picture>

```go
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
```

## Virtualized lists

list shows row 31,338 of a 100,000-row list. Only the rows on screen are built, laid out and painted, so it costs the same as a list of ten.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="images/list-dark.png">
  <img alt="Virtualized lists" src="images/list-light.png" width="460">
</picture>

```go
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
```

## Keyboard focus

focus shows the focus ring after pressing Tab twice. Tab and Shift-Tab move between focusable nodes in order; the ring only shows when focus came from the keyboard.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="images/focus-dark.png">
  <img alt="Keyboard focus" src="images/focus-light.png" width="520">
</picture>

```go
func focus(cx *ui.Ctx) *ui.Node {
	t := cx.Theme()
	on := ui.State[bool](cx, "on")
	return ui.Row(
		widget.Button{Label: "First"}.Node(cx, "first", func() {}),
		widget.Button{Label: "Second", Kind: widget.Primary}.Node(cx, "second", func() {}),
		widget.Switch{Label: "Third", On: *on}.Node(cx, "third", func(v bool) { *on = v }),
	).Gap(t.Space.M).Align(ui.Center)
}
```

## Icons and images

media shows SVG icons, which take the colour they are drawn in unless they set their own, and images scaled to cover a rounded frame.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="images/media-dark.png">
  <img alt="Icons and images" src="images/media-light.png" width="520">
</picture>

```go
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
```

## Custom drawing

drawing paints a chart with paths. A Draw node is given the canvas and its frame; Version tells partial repaint when what it draws has changed, so an unchanged chart is never repainted.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="images/drawing-dark.png">
  <img alt="Custom drawing" src="images/drawing-light.png" width="520">
</picture>

```go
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
```

## Drag and drop

drag moves a card between columns. The card follows the pointer with a shadow and the column under it lights up. Drop targets also accept files and text from other apps, and DragOutFiles or DragOutText lets a node be dragged into them.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="images/drag-dark.png">
  <img alt="Drag and drop" src="images/drag-light.png" width="560">
</picture>

```go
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
```

## Infinite canvas and tiles

tiles shows panels on a board without edges, arranged like the windows of a tiling window manager and zoomed out. Two fingers move around and a pinch zooms; tiles are moved by their titles and resized by the gaps. Everything in them works at any zoom. ui.Board is the same surface without the arrangement, for a map or a diagram.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="images/tiles-dark.png">
  <img alt="Infinite canvas and tiles" src="images/tiles-light.png" width="640">
</picture>

```go
func tiles(cx *ui.Ctx) *ui.Node {
	t, c := cx.Theme(), cx.Theme().Color
	return desk.Node(cx, "desk", func(id string) widget.Tile {
		lines := ui.List(1000, 22, func(i int) *ui.Node {
			return ui.Label(fmt.Sprintf("%s %d", id, i+1), t.Type.Mono, c.TextMuted)
		}).Key("lines:" + id).Pad(geom.Sym(t.Space.S, t.Space.M))
		return widget.Tile{Title: id, Body: lines, OnClose: func() { desk.Close(id) }}
	}).Grow(1).Radius(t.Radius.L).Bg(c.Sunken).Border(1, c.Border)
}
```

## Partial repaint

repaint shows partial repaint at work. After the switch is clicked, the next frame repaints only the region outlined in red; the rest of the window keeps its pixels, and a frame where nothing changed is not even presented.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="images/repaint-dark.png">
  <img alt="Partial repaint" src="images/repaint-light.png" width="520">
</picture>

```go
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
```

