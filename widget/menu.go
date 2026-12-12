package widget

import (
	"strconv"

	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/input"
	"github.com/0xdsqr/gesso/ui"
)

// MenuItem is one row of a [Menu].
type MenuItem struct {
	// Label is the item's text.
	Label string
	// Shortcut is a hint shown at the right, such as "⌘C". It does not bind the
	// key.
	Shortcut string
	// Icon, if set, draws an icon before the label.
	Icon func(c *gfx.Canvas, r geom.Rect, col gfx.Color)
	// Checked shows a tick before the label.
	Checked bool
	// Danger colours the item red, for destructive actions.
	Danger bool
	// Disabled greys the item out and skips it.
	Disabled bool
	// Separator makes the item a dividing line; its other fields are ignored.
	Separator bool
	// Run is called when the item is chosen, after the menu closes.
	Run func()
}

// Menu is a list of items shown in an overlay, chosen with the pointer or
// the arrow keys and Return.
type Menu struct {
	// Items are the menu's rows.
	Items []MenuItem
	// Width fixes the menu's width; zero sizes it to its items.
	Width float32
}

type menuState struct {
	opened bool
	active int
	hover  string
}

func (m Menu) usable(i int) bool {
	return i >= 0 && i < len(m.Items) && !m.Items[i].Separator && !m.Items[i].Disabled
}

func (m Menu) step(from, dir int) int {
	for i, n := from+dir, 0; n < len(m.Items); i, n = i+dir, n+1 {
		i = (i + len(m.Items)) % len(m.Items)
		if m.usable(i) {
			return i
		}
	}
	return from
}

// Node returns the menu panel and takes keyboard focus. Show it with
// [ui.Ctx.Overlay]. close is called when an item is chosen and should stop
// showing the overlay; give the overlay an OnDismiss for Escape and clicks
// outside.
func (m Menu) Node(cx *ui.Ctx, key string, close func()) *ui.Node {
	t := cx.Theme()
	c := t.Color
	st := ui.State[menuState](cx, key)
	if !st.opened {
		st.opened, st.active = true, -1
		cx.Focus(key)
	}
	gutter := false
	for _, it := range m.Items {
		gutter = gutter || it.Checked || it.Icon != nil
	}
	run := func(i int) {
		it := m.Items[i]
		close()
		if it.Run != nil {
			it.Run()
		}
	}
	list := ui.Col().Key(key).Pad(geom.All(5)).Gap(1).Bg(c.Raised).Radius(t.Radius.L).Border(1, c.Border).Shadow(c.Shadow, 16, 4)
	if m.Width > 0 {
		list.W(m.Width)
	}
	hovered := false
	for i, it := range m.Items {
		if it.Separator {
			list.Add(ui.Col(ui.Col().H(1).Bg(c.Divider)).H(9).Pad(geom.Insets{Top: 4, Left: 6, Right: 6}))
			continue
		}
		k := key + ":" + strconv.Itoa(i)
		if cx.Hovered(k) {
			hovered = true
			if st.hover != k {
				st.hover, st.active = k, i
			}
		}
		fg, sub, bg := c.Text, c.TextSubtle, gfx.Color{}
		if it.Danger {
			fg = c.Danger
		}
		switch {
		case it.Disabled:
			fg, sub = fade(fg, disabledAlpha), fade(sub, disabledAlpha)
		case i == st.active:
			bg = c.Hover
		}
		row := ui.Row().Key(k).H(28).Gap(t.Space.S).Pad(geom.Sym(0, t.Space.S)).Align(ui.Center).Radius(t.Radius.M).Bg(bg)
		if gutter {
			icon, checked := it.Icon, it.Checked
			row.Add(ui.Draw(func(cv *gfx.Canvas, r geom.Rect) {
				switch {
				case icon != nil:
					icon(cv, r, fg)
				case checked:
					CheckIcon(cv, r, c.Accent)
				}
			}).W(14).H(14).Version(colors(ui.Mix(funcID(icon), boolBits(checked)), fg, c.Accent)))
		}
		row.Add(ui.Label(it.Label, t.Type.Body, fg).Grow(1))
		if it.Shortcut != "" {
			row.Add(ui.Label(it.Shortcut, t.Type.Small, sub))
		}
		if !it.Disabled {
			row.OnClick(func() { run(i) })
		} else {
			row.Cursor(input.CursorDefault)
		}
		list.Add(row)
	}
	if !hovered {
		// Forget the item the pointer left, so coming back to it makes it
		// active again after the arrow keys moved on.
		st.hover = ""
	}
	return list.OnKey(func(ev input.Event) bool {
		if ev.Mods&^input.Shift != 0 {
			return false
		}
		switch ev.Key {
		case input.KeyArrowDown:
			st.active = m.step(st.active, 1)
		case input.KeyArrowUp:
			if st.active < 0 {
				st.active = len(m.Items)
			}
			st.active = m.step(st.active, -1)
		case input.KeyEnter, input.KeySpace:
			if m.usable(st.active) {
				run(st.active)
			}
		default:
			return false
		}
		return true
	})
}

// Select is a button that opens a menu of options and shows the chosen one.
type Select struct {
	// Options are the choices.
	Options []string
	// Selected is the index of the chosen option, or -1 for none.
	Selected int
	// Placeholder is shown when no option is chosen.
	Placeholder string
	// Disabled greys the select out and ignores clicks.
	Disabled bool
	// Width fixes the select's width; zero sizes it to its label.
	Width float32
}

// Node returns the select, calling onChange with the index of the option
// chosen. It opens on click, or the down arrow when focused.
func (s Select) Node(cx *ui.Ctx, key string, onChange func(int)) *ui.Node {
	t := cx.Theme()
	c := t.Color
	open := cx.Open(key) && !s.Disabled
	label, fg := s.Placeholder, c.TextSubtle
	if s.Selected >= 0 && s.Selected < len(s.Options) {
		label, fg = s.Options[s.Selected], c.Text
	}
	bg, border, chevron := c.Raised, c.Border, c.TextMuted
	switch {
	case s.Disabled:
		fg, bg, border, chevron = fade(fg, disabledAlpha), fade(bg, disabledAlpha), fade(border, disabledAlpha), fade(chevron, disabledAlpha)
	case open:
		border = c.Accent
	case cx.Hovered(key):
		bg = over(bg, c.Hover)
	}
	n := ui.Row(
		ui.Label(label, t.Type.Body, fg).Grow(1),
		ui.Draw(func(cv *gfx.Canvas, r geom.Rect) { ChevronDownIcon(cv, r, chevron) }).W(14).H(14).Version(ui.MixColor(0, chevron)),
	).Key(key).H(t.Size.Control).Gap(t.Space.S).Pad(geom.Insets{Left: 10, Right: 8}).Align(ui.Center).Radius(t.Radius.M).Bg(bg).Border(1, border)
	if s.Width > 0 {
		n.W(s.Width)
	}
	if s.Disabled {
		return n.Cursor(input.CursorDefault)
	}
	toggle := func() { cx.SetOpen(key, !open) }
	if open {
		closeMenu := func() {
			cx.SetOpen(key, false)
			cx.Focus(key)
		}
		cx.Overlay(ui.Overlay{Anchor: key, Place: ui.Below, Gap: 4, MatchWidth: true, OnDismiss: closeMenu}, func() *ui.Node {
			items := make([]MenuItem, len(s.Options))
			for i, o := range s.Options {
				items[i] = MenuItem{Label: o, Checked: i == s.Selected, Run: func() { onChange(i) }}
			}
			return Menu{Items: items}.Node(cx, key+":menu", closeMenu)
		})
	}
	return n.OnClick(toggle).Focusable().OnKey(func(ev input.Event) bool {
		if ev.Mods&^input.Shift != 0 {
			return false
		}
		if ev.Key == input.KeyArrowDown && !open {
			toggle()
			return true
		}
		return false
	})
}

// Dialog is a modal panel in the middle of the window with a title, message,
// optional content, and a row of actions.
type Dialog struct {
	// Title is the dialog's heading.
	Title string
	// Message is wrapped text under the title.
	Message string
	// Body, if set, is shown under the message.
	Body *ui.Node
	// Actions are shown right-aligned at the bottom, usually buttons.
	Actions []*ui.Node
	// Width is the dialog's width; zero gives 420 points.
	Width float32
}

// Show displays the dialog for this frame, dimming the window behind it.
// onDismiss is called for Escape or a click outside the dialog. Call Show
// every frame the dialog should stay open.
func (d Dialog) Show(cx *ui.Ctx, key string, onDismiss func()) {
	t := cx.Theme()
	c := t.Color
	cx.Overlay(ui.Overlay{Place: ui.Centered, Modal: true, OnDismiss: onDismiss}, func() *ui.Node {
		w := d.Width
		if w <= 0 {
			w = 420
		}
		n := ui.Col().Key(key).W(w).Gap(t.Space.M).Pad(geom.All(t.Space.XL)).Bg(c.Raised).Radius(t.Radius.L+2).Border(1, c.Border).Shadow(c.Shadow, 28, 10)
		if d.Title != "" {
			n.Add(ui.Label(d.Title, t.Type.Title, c.Text))
		}
		if d.Message != "" {
			n.Add(ui.Text(d.Message, t.Type.Body, c.TextMuted).Leading(t.Type.Leading))
		}
		if d.Body != nil {
			n.Add(d.Body)
		}
		if len(d.Actions) > 0 {
			row := ui.Row(ui.Spacer()).Gap(t.Space.S).Align(ui.Center).Pad(geom.Insets{Top: t.Space.S})
			row.Add(d.Actions...)
			n.Add(row)
		}
		return n
	})
}
