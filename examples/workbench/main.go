// Command workbench is the shell of a coding-agent app: threads across
// projects in a sidebar, a conversation with tool calls, a live task, and a
// composer. It shows how far plain gesso nodes go for a dense, polished
// interface. Run it with GESSO_PNG=workbench.png to draw one frame to a
// file instead of opening a window.
package main

import (
	"fmt"
	"math"
	"os"
	"strings"
	"time"

	gesso "github.com/0xdsqr/gesso/app"
	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/svg"
	"github.com/0xdsqr/gesso/theme"
	"github.com/0xdsqr/gesso/ui"
	"github.com/0xdsqr/gesso/widget"
)

type thread struct {
	project, tag string
	colour       gfx.Color
	title        string
	working      time.Duration // how long it has been working, or 0
	ago          string
	branch       string
	added, gone  int
}

var threads = []*thread{
	{project: "gesso", tag: "GE", colour: gfx.Hex(0x8b5cf6), title: "Ship drag out and the diff view", working: 14 * time.Minute, branch: "master", added: 604, gone: 36},
	{project: "tastings", tag: "TA", colour: gfx.Hex(0x0ea5e9), title: "Audit the build and test setup", ago: "5d", branch: "main", added: 88, gone: 12},
	{project: "website", tag: "WE", colour: gfx.Hex(0x22c55e), title: "Accessibility pass on the blog", ago: "8d", branch: "master", added: 31, gone: 9},
	{project: "homelab", tag: "HO", colour: gfx.Hex(0xf97316), title: "Understand the router config", working: 4 * time.Minute, branch: "master"},
	{project: "gesso", tag: "GE", colour: gfx.Hex(0x8b5cf6), title: "Profile the idle window", ago: "9d", branch: "perf/idle", added: 140, gone: 51},
	{project: "notes", tag: "NO", colour: gfx.Hex(0xec4899), title: "Draft the release post", ago: "2w", branch: "main", added: 12},
}

func icon(d string) *svg.Icon {
	return svg.MustParse(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">` + d + `</svg>`)
}

var (
	icSearch  = icon(`<circle cx="11" cy="11" r="7"/><path d="m20 20-4-4"/>`)
	icNew     = icon(`<path d="M12 20h9"/><path d="M16.5 3.5a2.1 2.1 0 0 1 3 3L7 19l-4 1 1-4z"/>`)
	icFilter  = icon(`<path d="M4 6h16M7 12h10M10 18h4"/>`)
	icBranch  = icon(`<circle cx="6" cy="5" r="2"/><circle cx="6" cy="19" r="2"/><circle cx="18" cy="8" r="2"/><path d="M6 7v10M18 10c0 4-6 3-10 7"/>`)
	icEdit    = icon(`<path d="M14 4l6 6L9 21H3v-6z"/>`)
	icTerm    = icon(`<path d="m5 7 5 5-5 5M12 19h7"/>`)
	icRead    = icon(`<path d="M4 4h11l5 5v11H4z"/><path d="M15 4v5h5"/>`)
	icCheck   = icon(`<path d="m5 12 5 5 9-10"/>`)
	icChevron = icon(`<path d="m9 6 6 6-6 6"/>`)
	icDown    = icon(`<path d="m6 9 6 6 6-6"/>`)
	icClip    = icon(`<path d="M21 11.5 12.5 20a5 5 0 0 1-7-7L14 4.5a3.3 3.3 0 0 1 4.7 4.7L10.2 17.7a1.7 1.7 0 0 1-2.4-2.4l7.8-7.8"/>`)
	icMic     = icon(`<rect x="9" y="3" width="6" height="11" rx="3"/><path d="M5 11a7 7 0 0 0 14 0M12 18v3"/>`)
	icSend    = icon(`<path d="M12 19V5M5 12l7-7 7 7"/>`)
	icPanels  = icon(`<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M15 4v16"/>`)
	icSidebar = icon(`<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M9 4v16"/>`)
	icGear    = icon(`<circle cx="12" cy="12" r="3"/><path d="M12 2v3M12 19v3M4.2 4.2l2.1 2.1M17.7 17.7l2.1 2.1M2 12h3M19 12h3M4.2 19.8l2.1-2.1M17.7 6.3l2.1-2.1"/>`)
	icSpark   = icon(`<path d="M12 3v4M12 17v4M3 12h4M17 12h4M5.6 5.6l2.8 2.8M15.6 15.6l2.8 2.8M5.6 18.4l2.8-2.8M15.6 8.4l2.8-2.8"/>`)
)

type app struct {
	open     int
	expanded map[string]bool
	model    int
	draft    ui.TextField
	started  time.Time
}

// spinner is a ring with a turning arc, for work in progress. It keeps the
// window animating only while it is on screen.
func spinner(cx *ui.Ctx, size float32, col gfx.Color, since time.Time) *ui.Node {
	cx.KeepAnimating()
	turn := float32(math.Mod(time.Since(since).Seconds(), 1.2) / 1.2)
	return ui.Draw(func(c *gfx.Canvas, r geom.Rect) {
		cx0, cy0, rad := r.X+r.W/2, r.Y+r.H/2, r.W/2-1.5
		var ring, arc gfx.Path
		ring.Arc(cx0, cy0, rad, 0, 2*math.Pi)
		c.StrokePath(&ring, 1.6, col.WithAlpha(0.25))
		a := float64(turn) * 2 * math.Pi
		arc.Arc(cx0, cy0, rad, float32(a), float32(a+math.Pi*0.6))
		c.StrokePath(&arc, 1.6, col)
	}).Version(ui.MixFloat(ui.MixColor(0, col), turn)).W(size).H(size)
}

func (a *app) view(cx *ui.Ctx) *ui.Node {
	t := cx.Theme()
	return ui.Row(a.sidebar(cx, t), ui.Row().W(1).Bg(t.Color.Divider), a.main(cx, t)).Grow(1)
}

func (a *app) sidebar(cx *ui.Ctx, t *theme.Theme) *ui.Node {
	c := t.Color
	list := ui.Col().Gap(4)
	for i, th := range threads {
		key := fmt.Sprint("thread:", i)
		bg := gfx.Color{}
		switch {
		case i == a.open:
			bg = c.Selected
		case cx.Hovered(key):
			bg = c.Hover
		}
		tag := ui.Row(ui.Spacer(), ui.Label(th.tag, t.Type.SmallStrong, th.colour), ui.Spacer()).W(24).H(18).Align(ui.Center).Radius(4).Bg(th.colour.WithAlpha(0.16))
		var status *ui.Node
		if th.working > 0 {
			status = ui.Row(spinner(cx, 13, c.Accent, a.started), ui.Label(fmt.Sprintf("Working %dm", int(th.working.Minutes())), t.Type.Small, c.Accent)).Gap(6).Align(ui.Center)
		} else {
			status = ui.Label(th.ago, t.Type.Small, c.TextSubtle)
		}
		meta := ui.Row(ui.Icon(icBranch, 12, c.TextSubtle), ui.Label(th.branch, t.Type.Small, c.TextSubtle)).Gap(4).Align(ui.Center)
		var stats *ui.Node
		if th.added > 0 || th.gone > 0 {
			stats = ui.Row().Gap(6)
			if th.added > 0 {
				stats.Add(ui.Label(fmt.Sprint("+", th.added), t.Type.Small, c.Success))
			}
			if th.gone > 0 {
				stats.Add(ui.Label(fmt.Sprint("−", th.gone), t.Type.Small, c.Danger))
			}
		}
		list.Add(ui.Col(
			ui.Row(tag, ui.Label(th.project, t.Type.Small, c.TextMuted).Grow(1), status).Gap(t.Space.S).Align(ui.Center),
			ui.Label(th.title, t.Type.Body, c.Text),
			ui.Row(meta, ui.Spacer(), stats).Align(ui.Center),
		).Key(key).Gap(6).Pad(geom.Sym(t.Space.M, t.Space.M)).Radius(t.Radius.L).Bg(bg).OnClick(func() { a.open = i }))
	}
	iconButton := func(ic *svg.Icon) *ui.Node { return ui.Icon(ic, 17, c.TextMuted) }
	return ui.Col(
		ui.Row(ui.Spacer(), iconButton(icSidebar)).H(52).Align(ui.Center).Pad(geom.Sym(0, t.Space.L)).DragWindow(),
		ui.Row(ui.Label("Workbench", t.Type.Title, c.Text).Grow(1), iconButton(icFilter), iconButton(icNew)).Gap(t.Space.M).Align(ui.Center).Pad(geom.Sym(0, t.Space.L)),
		ui.Row(ui.Icon(icSearch, 14, c.TextSubtle), ui.Label("Search threads", t.Type.Body, c.TextSubtle)).H(32).Gap(t.Space.S).Align(ui.Center).
			Pad(geom.Sym(0, t.Space.M)).Radius(t.Radius.M).Bg(c.Sunken),
		list.Key("threads").ScrollY().Grow(1),
		ui.Row(ui.Label("Settled", t.Type.Small, c.TextMuted).Grow(1), ui.Label("16", t.Type.Small, c.TextSubtle), ui.Icon(icChevron, 12, c.TextSubtle)).
			Gap(6).Align(ui.Center).Pad(geom.Sym(t.Space.S, t.Space.M)),
		ui.Row(iconButton(icGear), iconButton(icBranch), iconButton(icSpark), ui.Spacer()).Gap(t.Space.L).Align(ui.Center).Pad(geom.Sym(t.Space.M, t.Space.M)),
	).W(296).Gap(t.Space.M).Pad(geom.Insets{Left: t.Space.S, Right: t.Space.S}).Bg(c.Surface)
}

// span is a run of a paragraph: plain text, or code.
type span struct {
	s    string
	code bool
}

func code(s string) span  { return span{s, true} }
func plain(s string) span { return span{s, false} }

// line draws a short line of text with inline code, on one line.
func line(t *theme.Theme, spans ...span) *ui.Node {
	c := t.Color
	r := ui.Row().Gap(4).Align(ui.Center)
	for _, sp := range spans {
		if sp.code {
			face := t.Type.Mono
			if face == nil {
				face = t.Type.Small
			}
			r.Add(ui.Row(ui.Label(sp.s, face, c.Text)).H(22).Pad(geom.Sym(0, 6)).Align(ui.Center).Radius(5).Bg(c.Sunken).Border(1, c.Divider))
		} else {
			r.Add(ui.Label(sp.s, t.Type.Body, c.Text))
		}
	}
	return r
}

// step is one tool call in the transcript.
type step struct {
	icon   *svg.Icon
	label  string
	detail string
	added  int
	gone   int
	body   []string // shown when expanded
}

func (a *app) step(cx *ui.Ctx, t *theme.Theme, key string, s step) *ui.Node {
	c := t.Color
	open := a.expanded[key]
	chev := icChevron
	if open {
		chev = icDown
	}
	fg := c.TextMuted
	if cx.Hovered(key) {
		fg = c.Text
	}
	head := ui.Row(ui.Icon(s.icon, 15, fg), ui.Label(s.label, t.Type.Body, fg), ui.Label(s.detail, t.Type.Body, c.TextSubtle)).Gap(t.Space.S).Align(ui.Center)
	if s.added+s.gone > 0 {
		head.Add(ui.Label(fmt.Sprint("+", s.added), t.Type.Small, c.Success), ui.Label(fmt.Sprint("−", s.gone), t.Type.Small, c.Danger))
	}
	if len(s.body) > 0 {
		head.Add(ui.Icon(chev, 13, c.TextSubtle))
	}
	col := ui.Col(head.Key(key).H(28).OnClick(func() { a.expanded[key] = !open })).Gap(t.Space.S)
	if open && len(s.body) > 0 {
		mono := t.Type.Mono
		if mono == nil {
			mono = t.Type.Small
		}
		lines := ui.Col().Pad(geom.Sym(t.Space.S, 0))
		for i, l := range s.body {
			bg, fg, mark := gfx.Color{}, c.TextMuted, " "
			switch {
			case strings.HasPrefix(l, "+"):
				bg, fg, mark = c.Success.WithAlpha(0.14), c.Text, "+"
			case strings.HasPrefix(l, "-"):
				bg, fg, mark = c.Danger.WithAlpha(0.14), c.Text, "−"
			}
			lines.Add(ui.Row(
				ui.Label(fmt.Sprint(212+i), mono, c.TextSubtle).W(40),
				ui.Label(mark, mono, fg).W(14),
				ui.Label(l[1:], mono, fg).Grow(1),
			).H(21).Pad(geom.Sym(0, t.Space.M)).Align(ui.Center).Bg(bg))
		}
		col.Add(ui.Col(
			ui.Row(ui.Label("ui/dnd.go", mono, c.TextMuted).Grow(1), ui.Label("+182 −36", mono, c.TextSubtle)).H(30).Pad(geom.Sym(0, t.Space.M)).Align(ui.Center).Bg(c.Raised),
			lines,
		).Clip().Radius(t.Radius.M).Border(1, c.Border).Bg(c.Surface))
	}
	return col
}

func (a *app) main(cx *ui.Ctx, t *theme.Theme) *ui.Node {
	c := t.Color
	th := threads[a.open]
	header := ui.Row(
		ui.Label(th.project, t.Type.Body, c.TextMuted), ui.Label("/", t.Type.Body, c.TextSubtle), ui.Label(th.title, t.Type.Strong, c.Text).Grow(1),
		ui.Icon(icTerm, 17, c.TextMuted), ui.Icon(icPanels, 17, c.TextMuted),
	).H(52).Gap(t.Space.S).Align(ui.Center).Pad(geom.Sym(0, t.Space.XL)).DragWindow()

	para := func(s string) *ui.Node { return ui.Text(s, t.Type.Body, c.Text).Leading(t.Type.Leading + 4) }
	you := func(s string) *ui.Node {
		return ui.Row(ui.Spacer(), ui.Col(ui.Text(s, t.Type.Body, c.Text)).Pad(geom.Sym(t.Space.S+2, t.Space.M+2)).Radius(t.Radius.L).Bg(c.Raised).Border(1, c.Border).Grow(0.0001)).
			Pad(geom.Insets{Left: 120})
	}
	running := ui.Row(
		spinner(cx, 15, c.Accent, a.started),
		ui.Label("Running", t.Type.Body, c.Text), ui.Label("go test -race ./...", t.Type.Body, c.TextMuted).Grow(1),
		widget.Button{Label: "Details", Kind: widget.Ghost, Small: true}.Node(cx, "details", func() {}),
		widget.Button{Label: "Stop", Small: true}.Node(cx, "stop", func() {}),
	).Gap(t.Space.S).Align(ui.Center).Pad(geom.Sym(t.Space.S, t.Space.M)).Radius(t.Radius.L).Bg(c.AccentSoft)

	transcript := ui.Col(
		you("Let files and text be dragged out of the window into other apps, then review it."),
		para("Inside the window a drag works as before. Once the pointer crosses the edge, the drag is handed to the system with a picture of the node, so it can land in the Finder, Mail or a terminal."),
		a.step(cx, t, "s1", step{icon: icRead, label: "Read", detail: "ui/dnd.go, platform/platform_darwin.go"}),
		a.step(cx, t, "s2", step{icon: icEdit, label: "Edited", detail: "ui/dnd.go", added: 182, gone: 36, body: []string{
			"     case input.MouseMove:",
			"-        if d.src == \"\" {",
			"+        if d.src == \"\" || d.away {",
			"             return false, false, false",
			"+        if d.out && !inside(ev.Pos) && r.handOff() {",
			"+            return true, true, true",
			"+        }",
		}}),
		a.step(cx, t, "s3", step{icon: icCheck, label: "Tests passed", detail: "11 packages, 0.4s"}),
		line(t, plain("Added"), code("Node.DragOutFiles"), plain("and"), code("Node.DragOutText"), plain("with an end callback.")),
		running,
	).Gap(t.Space.L).W(720)

	composer := ui.Col(
		widget.TextArea{Field: &a.draft, Placeholder: "Ask for follow-up changes", Lines: 2}.Node(cx, "draft"),
		ui.Row(
			ui.Icon(icClip, 17, c.TextMuted),
			ui.Spacer(),
			widget.Select{Options: []string{"Fast", "Balanced", "Deep"}, Selected: a.model, Width: 130}.Node(cx, "model", func(i int) { a.model = i }).AccessLabel("Model"),
			ui.Icon(icMic, 17, c.TextMuted),
			ui.Row(ui.Spacer(), ui.Icon(icSend, 16, c.TextOnAccent), ui.Spacer()).Key("send").W(32).H(32).Align(ui.Center).Radius(16).Bg(c.Accent).OnClick(func() {}).AccessLabel("Send"),
		).Gap(t.Space.M).Align(ui.Center),
	).W(720).Gap(t.Space.S).Pad(geom.All(t.Space.M)).Radius(18).Bg(c.Surface).Border(1, c.Border)

	centre := func(n *ui.Node) *ui.Node { return ui.Row(ui.Spacer(), n, ui.Spacer()) }
	return ui.Col(
		header,
		ui.Col(transcript).Key("transcript").Align(ui.Center).ScrollY().Grow(1).Pad(geom.Sym(t.Space.L, t.Space.XL)),
		centre(composer).Pad(geom.Insets{Left: t.Space.XL, Right: t.Space.XL, Bottom: t.Space.XL}),
	).Grow(1)
}

func main() {
	a := &app{expanded: map[string]bool{"s2": true}, started: time.Now().Add(-300 * time.Millisecond), model: 1}
	root := ui.NewRoot(a.view)
	err := gesso.Run(root, gesso.Options{Title: "Workbench", Width: 1200, Height: 760, MinWidth: 860, MinHeight: 520, TallTitleBar: true})
	if err != nil {
		fmt.Fprintln(os.Stderr, "workbench:", err)
		os.Exit(1)
	}
}
