// Command chat is a messaging app: conversations in a sidebar, a thread of
// message bubbles, and a composer. Run it with GESSO_PNG=chat.png to draw
// one frame to a file instead of opening a window.
package main

import (
	"fmt"
	"os"
	"strings"

	gesso "github.com/0xdsqr/gesso/app"
	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/svg"
	"github.com/0xdsqr/gesso/theme"
	"github.com/0xdsqr/gesso/ui"
	"github.com/0xdsqr/gesso/widget"
)

type person struct {
	name   string
	colour gfx.Color
	online bool
}

type message struct {
	from     *person // nil is you
	text     string
	at       string
	reaction string
}

type chat struct {
	with     *person
	group    string
	messages []message
	unread   int
	muted    bool
}

func (c *chat) title() string {
	if c.group != "" {
		return c.group
	}
	return c.with.name
}

var (
	mira = &person{"Mira Okafor", gfx.Hex(0x8b5cf6), true}
	theo = &person{"Theo Lindqvist", gfx.Hex(0x0ea5e9), false}
	juno = &person{"Juno Park", gfx.Hex(0xf97316), true}
	sami = &person{"Sami Haddad", gfx.Hex(0x10b981), false}
	ines = &person{"Inès Moreau", gfx.Hex(0xec4899), true}
)

func chats() []*chat {
	return []*chat{
		{with: mira, messages: []message{
			{from: mira, text: "Morning! Did the new build go out?", at: "9:12"},
			{text: "It did, about ten minutes ago. Launch is down to 120 ms on my machine 🚀", at: "9:14"},
			{from: mira, text: "That's wild for a UI that draws every pixel on the CPU.", at: "9:15"},
			{from: mira, text: "Partial repaint is doing a lot of the work, right? The idle window wasn't even showing up in Activity Monitor.", at: "9:15", reaction: "👀"},
			{text: "Yes, a frame only repaints what changed, and an idle window draws nothing at all.", at: "9:17"},
			{text: "Next up is the diff view, then text shaping.", at: "9:17"},
			{from: mira, text: "Love it. Can you send me the screenshots for the README when you have them?", at: "9:20"},
			{text: "On it 👍", at: "9:21", reaction: "❤️"},
		}},
		{group: "Design crit", with: juno, unread: 3, messages: []message{
			{from: juno, text: "Pushed the new sidebar spacing", at: "8:47"},
		}},
		{with: theo, messages: []message{
			{from: theo, text: "Lunch on Thursday?", at: "Yesterday"},
		}},
		{with: ines, unread: 1, messages: []message{
			{from: ines, text: "The font fallback for Japanese looks perfect now 🎌", at: "Yesterday"},
		}},
		{with: sami, muted: true, messages: []message{
			{text: "Sent you the profiling notes", at: "Mon"},
		}},
	}
}

var (
	searchIcon = svg.MustParse(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="11" cy="11" r="7"/><path d="m20 20-4-4"/></svg>`)
	sendIcon   = svg.MustParse(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 19V5M5 12l7-7 7 7"/></svg>`)
	phoneIcon  = svg.MustParse(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M22 16.9v3a2 2 0 0 1-2.2 2 19.8 19.8 0 0 1-8.6-3.1 19.5 19.5 0 0 1-6-6A19.8 19.8 0 0 1 2.1 4.2 2 2 0 0 1 4.1 2h3a2 2 0 0 1 2 1.7c.1.9.4 1.8.7 2.7a2 2 0 0 1-.5 2.1L8 9.8a16 16 0 0 0 6 6l1.3-1.3a2 2 0 0 1 2.1-.4c.9.3 1.8.6 2.7.7a2 2 0 0 1 1.7 2z"/></svg>`)
	infoIcon   = svg.MustParse(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><path d="M12 11v5M12 8h.01"/></svg>`)
	plusIcon   = svg.MustParse(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M12 5v14M5 12h14"/></svg>`)
)

type app struct {
	chats []*chat
	open  int
	draft ui.TextField
	root  *ui.Root
}

func (a *app) send() {
	s := strings.TrimSpace(a.draft.Text())
	if s == "" {
		return
	}
	c := a.chats[a.open]
	c.messages = append(c.messages, message{text: s, at: "Now"})
	a.draft.SetText("")
	a.root.SetScrollOffset("thread", 1e9)
}

func avatar(p *person, size float32, t *theme.Theme) *ui.Node {
	initials := ""
	for _, w := range strings.Fields(p.name) {
		initials += string([]rune(w)[:1])
	}
	face := t.Type.SmallStrong
	if size > 36 {
		face = t.Type.Strong
	}
	a := ui.Stack(
		ui.Row(ui.Spacer(), ui.Label(initials, face, gfx.Hex(0xffffff)), ui.Spacer()).Align(ui.Center).W(size).H(size).Radius(size / 2).Bg(p.colour),
	).W(size).H(size)
	if p.online {
		dot := size / 3.6
		a.Add(ui.Row().W(dot).H(dot).Radius(dot/2).Bg(t.Color.Success).Border(2, t.Color.Surface).Offset(size-dot, size-dot))
	}
	return a
}

func (a *app) view(cx *ui.Ctx) *ui.Node {
	t := cx.Theme()
	return ui.Row(a.sidebar(cx, t), a.thread(cx, t)).Grow(1)
}

func (a *app) sidebar(cx *ui.Ctx, t *theme.Theme) *ui.Node {
	c := t.Color
	list := ui.Col().Gap(2).Pad(geom.Sym(0, t.Space.S))
	for i, ch := range a.chats {
		key := fmt.Sprint("chat:", i)
		bg := gfx.Color{}
		switch {
		case i == a.open:
			bg = c.Selected
		case cx.Hovered(key):
			bg = c.Hover
		}
		last := ch.messages[len(ch.messages)-1]
		preview := last.text
		if last.from == nil {
			preview = "You: " + preview
		}
		var badge *ui.Node
		if ch.unread > 0 {
			badge = ui.Row(ui.Label(fmt.Sprint(ch.unread), t.Type.SmallStrong, c.TextOnAccent)).Align(ui.Center).H(18).Pad(geom.Sym(0, 6)).Radius(9).Bg(c.Accent)
		}
		name := t.Type.Body
		if ch.unread > 0 {
			name = t.Type.Strong
		}
		list.Add(ui.Row(
			avatar(ch.with, 40, t),
			ui.Col(
				ui.Row(ui.Label(ch.title(), name, c.Text).Grow(1), ui.Label(last.at, t.Type.Small, c.TextSubtle)).Gap(t.Space.S).Align(ui.Center),
				ui.Row(ui.Label(preview, t.Type.Small, c.TextMuted).Grow(1), badge).Gap(t.Space.S).Align(ui.Center),
			).Grow(1).Gap(3),
		).Key(key).Gap(t.Space.M).Align(ui.Center).Pad(geom.Sym(t.Space.S, t.Space.M)).Radius(t.Radius.L).Bg(bg).
			OnClick(func() {
				a.open, ch.unread = i, 0
				a.root.SetScrollOffset("thread", 1e9)
			}))
	}
	search := ui.Row(
		ui.Icon(searchIcon, 15, c.TextSubtle),
		ui.Label("Search", t.Type.Body, c.TextSubtle),
	).H(32).Gap(t.Space.S).Align(ui.Center).Pad(geom.Sym(0, t.Space.M)).Radius(t.Radius.M).Bg(c.Sunken)
	return ui.Col(
		ui.Row().H(52).DragWindow(),
		ui.Col(
			ui.Row(ui.Label("Messages", t.Type.Heading, c.Text).Grow(1), ui.Icon(plusIcon, 20, c.TextMuted)).Align(ui.Center),
			search,
		).Gap(t.Space.M).Pad(geom.Insets{Left: t.Space.L, Right: t.Space.L, Bottom: t.Space.M}),
		list,
	).W(300).Bg(c.Surface).Border(1, c.Divider)
}

func (a *app) thread(cx *ui.Ctx, t *theme.Theme) *ui.Node {
	c := t.Color
	ch := a.chats[a.open]
	status := "Offline"
	if ch.with.online {
		status = "Active now"
	}
	header := ui.Row(
		avatar(ch.with, 36, t),
		ui.Col(ui.Label(ch.title(), t.Type.Strong, c.Text), ui.Label(status, t.Type.Small, c.TextMuted)).Gap(2).Grow(1),
		ui.Icon(phoneIcon, 18, c.TextMuted),
		ui.Icon(infoIcon, 18, c.TextMuted),
	).H(64).Gap(t.Space.M).Align(ui.Center).Pad(geom.Sym(0, t.Space.XL)).DragWindow()

	msgs := ui.Col(
		ui.Row(ui.Spacer(), ui.Label("Today", t.Type.SmallStrong, c.TextSubtle), ui.Spacer()).Pad(geom.Sym(t.Space.M, 0)),
	).Gap(3).Pad(geom.Sym(t.Space.L, t.Space.XL))
	for i, m := range ch.messages {
		mine := m.from == nil
		bg, fg := c.Raised, c.Text
		if mine {
			bg, fg = c.Accent, c.TextOnAccent
		}
		next := i+1 < len(ch.messages) && ch.messages[i+1].from == m.from
		bubble := ui.Col(ui.Text(m.text, t.Type.Body, fg)).Pad(geom.Sym(t.Space.S+1, t.Space.M+2)).Radius(18).Bg(bg).Grow(0.0001)
		if !mine {
			bubble.Border(1, c.Border)
		}
		var b *ui.Node
		if m.reaction != "" {
			chip := ui.Row(ui.Label(m.reaction, t.Type.Small, c.Text)).H(22).Pad(geom.Sym(0, 7)).Align(ui.Center).Radius(11).Bg(c.Surface).Border(1, c.Border)
			if mine {
				b = ui.Col(bubble, ui.Row(ui.Spacer(), chip).Offset(-8, -6)).Grow(0.0001)
			} else {
				b = ui.Col(bubble, ui.Row(chip).Offset(8, -6)).Grow(0.0001)
			}
		} else {
			b = bubble
		}
		var row *ui.Node
		if mine {
			row = ui.Row(ui.Spacer(), b).Pad(geom.Insets{Left: 160})
		} else {
			face := ui.Row().W(28)
			if !next {
				face = avatar(m.from, 28, t)
			}
			row = ui.Row(face, b, ui.Spacer()).Gap(t.Space.S).Align(ui.End).Pad(geom.Insets{Right: 160})
		}
		msgs.Add(row)
		if !next {
			stamp := ui.Label(m.at, t.Type.Small, c.TextSubtle)
			if mine {
				msgs.Add(ui.Row(ui.Spacer(), ui.Label("Read "+m.at, t.Type.Small, c.TextSubtle)).Pad(geom.Insets{Top: 2, Bottom: t.Space.M}))
			} else {
				msgs.Add(ui.Row(stamp).Pad(geom.Insets{Left: 36, Top: 2, Bottom: t.Space.M}))
			}
		}
	}

	send := c.Accent
	if cx.Hovered("send") {
		send = c.AccentHover
	}
	composer := ui.Row(
		widget.TextInput{Field: &a.draft, Placeholder: "Message " + strings.Fields(ch.title())[0], OnSubmit: func(string) { a.send() }}.Node(cx, "draft").Grow(1),
		ui.Row(ui.Spacer(), ui.Icon(sendIcon, 16, c.TextOnAccent), ui.Spacer()).Key("send").W(32).H(32).Align(ui.Center).Radius(16).Bg(send).OnClick(a.send).AccessLabel("Send"),
	).Gap(t.Space.S).Align(ui.Center).Pad(geom.Sym(t.Space.M, t.Space.XL))

	return ui.Col(
		header,
		ui.Row().H(1).Bg(c.Divider),
		msgs.Key("thread").ScrollY().Grow(1),
		composer,
	).Grow(1)
}

func main() {
	a := &app{chats: chats()}
	a.root = ui.NewRoot(a.view)
	a.root.SetScrollOffset("thread", 1e9)
	a.root.Focus("draft")
	err := gesso.Run(a.root, gesso.Options{
		Title: "Chat", Width: 1100, Height: 720, MinWidth: 760, MinHeight: 480, TallTitleBar: true,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "chat:", err)
		os.Exit(1)
	}
}
