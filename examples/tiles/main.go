// Command tiles is panels on a board without edges, arranged like the windows
// of a tiling window manager. Scroll to move about, pinch or scroll with
// Command to zoom, and drag titles and gaps to rearrange and resize. The arrow
// keys with Option and Command go from tile to tile, and with Shift move them.
package main

import (
	"fmt"
	"log"
	"math"
	"strconv"

	"github.com/0xdsqr/gesso/app"
	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/ui"
	"github.com/0xdsqr/gesso/widget"
)

// panel is what a tile shows, by its kind.
type panel struct {
	kind  string
	title string
	text  *ui.TextField
	done  [6]bool
	level float32
}

type desk struct {
	tiles  widget.Tiles
	panels map[string]*panel
	made   int
}

func (d *desk) add(kind, title string, open func(id string)) {
	d.made++
	id := strconv.Itoa(d.made)
	p := &panel{kind: kind, title: title, text: &ui.TextField{Multiline: true}, level: 40}
	p.done[0], p.done[2] = true, true
	d.panels[id] = p
	open(id)
}

func (d *desk) view(cx *ui.Ctx) *ui.Node {
	t, c := cx.Theme(), cx.Theme().Color
	button := func(key, label string, do func()) *ui.Node {
		return widget.Button{Label: label, Small: true}.Node(cx, key, do)
	}
	bar := ui.Row(
		ui.Spacer(),
		button("note", "New note", func() { d.add("note", "Note", d.tiles.Open) }),
		button("log", "Log below", func() { d.add("log", "Log", d.tiles.Stack) }),
		button("row", "Chart in a new row", func() { d.add("chart", "Load", d.tiles.OpenRow) }),
		button("all", "Overview", d.tiles.Overview),
		ui.Row(ui.Spacer(), ui.Label(fmt.Sprintf("%.0f%%", d.tiles.Camera.Goal()*100), t.Type.Small, c.TextMuted)).W(40),
	).H(52).Gap(t.Space.S).Pad(geom.Sym(0, t.Space.L)).Align(ui.Center).Bg(c.Surface).DragWindow()
	board := d.tiles.Node(cx, "desk", func(id string) widget.Tile {
		p := d.panels[id]
		what := widget.Tile{Title: p.title, Body: p.body(cx, id), OnClose: func() {
			d.tiles.Close(id)
		}}
		if p.kind == "note" {
			what.Focus = "note:" + id
		}
		return what
	})
	return ui.Col(bar, ui.Col().H(1).Bg(c.Divider), board.Grow(1))
}

func (p *panel) body(cx *ui.Ctx, id string) *ui.Node {
	t, c := cx.Theme(), cx.Theme().Color
	switch p.kind {
	case "note":
		return ui.Col(widget.TextArea{Field: p.text, Placeholder: "Write something", Lines: 14}.Node(cx, "note:"+id)).Pad(geom.All(t.Space.M))
	case "log":
		return ui.List(5000, 20, func(i int) *ui.Node {
			col := c.TextMuted
			if i%7 == 3 {
				col = c.Success
			}
			return ui.Label(fmt.Sprintf("%04d  request %x served in %d ms", i, i*7919%65536, 3+i*31%90), t.Type.Mono, col)
		}).Key("log:" + id).Pad(geom.Sym(t.Space.S, t.Space.M))
	case "tasks":
		list := ui.Col().Gap(t.Space.M).Pad(geom.All(t.Space.L))
		for i, s := range [...]string{"Pan with two fingers", "Pinch to zoom", "Drag a tile by its title", "Resize by the gap", "Stack two in a column", "Press Option Command Return"} {
			list.Add(widget.Checkbox{Label: s, Checked: p.done[i]}.Node(cx, "task:"+id+":"+strconv.Itoa(i), func(on bool) { p.done[i] = on }))
		}
		return list
	}
	line := c.Accent
	return ui.Col(
		ui.Draw(func(cv *gfx.Canvas, r geom.Rect) {
			var path gfx.Path
			for i := range 61 {
				x := float32(i) / 60
				y := 0.5 + float32(math.Sin(float64(x)*9)*0.25+math.Sin(float64(x)*23)*0.1)*p.level/50
				at := geom.Point{X: r.X + x*r.W, Y: r.Y + y*r.H}
				if i == 0 {
					path.MoveTo(at.X, at.Y)
				} else {
					path.LineTo(at.X, at.Y)
				}
			}
			cv.StrokePath(&path, 2, line)
		}).Grow(1).Version(ui.MixFloat(ui.MixColor(1, line), p.level)).AccessLabel("Load over the last hour"),
		widget.Slider{Value: p.level, Max: 100}.Node(cx, "level:"+id, func(v float32) { p.level = v }).AccessLabel("Load"),
	).Gap(t.Space.M).Pad(geom.All(t.Space.L))
}

func main() {
	d := &desk{panels: map[string]*panel{}}
	d.tiles.Width, d.tiles.Height = 380, 400
	d.add("tasks", "To do", d.tiles.Open)
	d.add("log", "Server log", d.tiles.Open)
	d.add("chart", "Load", d.tiles.Stack)
	d.add("note", "Note", d.tiles.Open)
	d.panels["4"].text.SetText("Tiles keep their size when others come and go.\n\nThe view moves instead.")
	d.add("log", "Build log", d.tiles.OpenRow)
	d.add("chart", "Memory", d.tiles.Open)
	d.tiles.Focus("1")
	d.tiles.Overview()
	if err := app.Run(ui.NewRoot(d.view), app.Options{Title: "Tiles", Width: 1160, Height: 780}); err != nil {
		log.Fatal(err)
	}
}
