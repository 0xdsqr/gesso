package ui

import (
	"strconv"
	"strings"
	"testing"

	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/input"
	"github.com/0xdsqr/gesso/text"
)

var (
	sinkNode *Node
	panel    = gfx.Hex(0x18181a)
	selected = gfx.Hex(0x2a2440)
	fg       = gfx.Hex(0xededef)
	muted    = gfx.Hex(0xa1a1a8)
	accent   = gfx.Hex(0x8b6cf6)
)

type list struct {
	titles, metas []string
	title, meta   *text.Face
}

func newList(n int) *list {
	l := &list{title: text.Fallback().Face(13), meta: text.Fallback().Face(11)}
	for i := range n {
		l.titles = append(l.titles, "Cache rendered glyph masks per face #"+strconv.Itoa(i))
		l.metas = append(l.metas, "acme/render #"+strconv.Itoa(400+i)+" · mira")
	}
	return l
}

func (l *list) view(cx *Ctx) *Node {
	rows := Col().Key("list").ScrollY().Grow(1).Gap(2).Pad(geom.Insets{Left: 8, Right: 8, Bottom: 8})
	for i := range l.titles {
		key := "row:" + strconv.Itoa(i)
		bg := gfx.Color{}
		if i == 0 || cx.Hovered(key) {
			bg = selected
		}
		rows.Add(Row(
			Draw(func(c *gfx.Canvas, r geom.Rect) { c.FillRoundRect(r, r.W/2, accent) }).W(18).H(18).Version(1),
			Col(Label(l.titles[i], l.title, fg), Label(l.metas[i], l.meta, muted)).Gap(4).Grow(1),
			Label("4m", l.meta, muted),
		).Key(key).H(52).Gap(12).Align(Center).Pad(geom.Insets{Left: 12, Right: 8}).Radius(8).Bg(bg).OnClick(func() {}))
	}
	return Row(
		Col().W(220),
		Col(Row(Label("Actions", l.title, fg)).H(52).Pad(geom.Insets{Left: 20}), rows).Grow(1).Bg(panel).Radius(12).Clip(),
	).Pad(geom.Insets{Top: 8, Right: 8, Bottom: 8})
}

func (l *list) row(cx *Ctx, i int) *Node {
	key := "row:" + strconv.Itoa(i)
	bg := gfx.Color{}
	if i == 0 || cx.Hovered(key) {
		bg = selected
	}
	return Row(
		Draw(func(c *gfx.Canvas, r geom.Rect) { c.FillRoundRect(r, r.W/2, accent) }).W(18).H(18),
		Col(Label(l.titles[i], l.title, fg), Label(l.metas[i], l.meta, muted)).Gap(4).Grow(1),
		Label("4m", l.meta, muted),
	).Key(key).Gap(12).Align(Center).Pad(geom.Insets{Left: 12, Right: 8}).Radius(8).Bg(bg).OnClick(func() {})
}

func (l *list) virtual(cx *Ctx) *Node {
	rows := List(len(l.titles), 52, func(i int) *Node { return l.row(cx, i) }).Key("list").Grow(1).Gap(2).Pad(geom.Insets{Left: 8, Right: 8, Bottom: 8})
	return Row(
		Col().W(220),
		Col(Row(Label("Actions", l.title, fg)).H(52).Pad(geom.Insets{Left: 20}), rows).Grow(1).Bg(panel).Radius(12).Clip(),
	).Pad(geom.Insets{Top: 8, Right: 8, Bottom: 8})
}

func benchVirtualFrame(b *testing.B, n int) {
	c := gfx.NewCanvas(2400, 1600, 2)
	r := NewRoot(newList(n).virtual)
	r.Draw(c)
	for b.Loop() {
		r.RepaintAll()
		r.Draw(c)
	}
}

func BenchmarkVirtualFrame1000(b *testing.B) { benchVirtualFrame(b, 1000) }

func BenchmarkVirtualFrame100000(b *testing.B) { benchVirtualFrame(b, 100000) }

func BenchmarkVirtualScroll100000(b *testing.B) {
	c := gfx.NewCanvas(2400, 1600, 2)
	r := NewRoot(newList(100000).virtual)
	r.Draw(c)
	ev := input.Event{Kind: input.Scroll, Pos: geom.Point{X: 400, Y: 400}, Delta: geom.Point{Y: -40}}
	for b.Loop() {
		if r.ScrollOffset("list") > 5000000 {
			r.SetScrollOffset("list", 0)
		}
		r.Handle(ev)
		r.Draw(c)
	}
}

func BenchmarkBuildList1000(b *testing.B) {
	l := newList(1000)
	r := NewRoot(l.view)
	for b.Loop() {
		sinkNode = l.view(&Ctx{r})
	}
}

func BenchmarkLayoutList1000(b *testing.B) {
	l := newList(1000)
	r := NewRoot(l.view)
	for b.Loop() {
		n := l.view(&Ctx{r})
		n.Layout(geom.Size{W: 1200, H: 800})
		sinkNode = n
	}
}

func BenchmarkFrameList1000(b *testing.B) {
	c := gfx.NewCanvas(2400, 1600, 2)
	r := NewRoot(newList(1000).view)
	r.Draw(c)
	for b.Loop() {
		r.RepaintAll()
		r.Draw(c)
	}
}

func BenchmarkFrameList100(b *testing.B) {
	c := gfx.NewCanvas(2400, 1600, 2)
	r := NewRoot(newList(100).view)
	r.Draw(c)
	for b.Loop() {
		r.RepaintAll()
		r.Draw(c)
	}
}

func BenchmarkFrameWrappedText(b *testing.B) {
	c := gfx.NewCanvas(2400, 1600, 2)
	body := text.Fallback().Face(13)
	para := strings.Repeat("Rasterizing glyphs dominates frame time when lists scroll, so masks are cached per face. ", 4)
	r := NewRoot(func(*Ctx) *Node {
		col := Col().Key("doc").ScrollY().Grow(1).Gap(12).Pad(geom.All(28))
		for range 40 {
			col.Add(Text(para, body, fg).Leading(19))
		}
		return Col(col).Bg(panel)
	})
	r.Draw(c)
	for b.Loop() {
		r.RepaintAll()
		r.Draw(c)
	}
}

func BenchmarkHoverList1000(b *testing.B) {
	c := gfx.NewCanvas(2400, 1600, 2)
	r := NewRoot(newList(1000).view)
	r.Draw(c)
	moves := []input.Event{
		{Kind: input.MouseMove, Pos: geom.Point{X: 400, Y: 200}},
		{Kind: input.MouseMove, Pos: geom.Point{X: 400, Y: 400}},
	}
	i := 0
	for b.Loop() {
		r.Handle(moves[i&1])
		i++
	}
}

func BenchmarkScrollList1000(b *testing.B) {
	c := gfx.NewCanvas(2400, 1600, 2)
	r := NewRoot(newList(1000).view)
	r.Draw(c)
	ev := input.Event{Kind: input.Scroll, Pos: geom.Point{X: 400, Y: 400}, Delta: geom.Point{Y: -40}}
	for b.Loop() {
		if r.ScrollOffset("list") > 50000 {
			r.SetScrollOffset("list", 0)
		}
		r.Handle(ev)
		r.Draw(c)
	}
}

func BenchmarkTextFieldType(b *testing.B) {
	var f TextField
	ev := input.Event{Kind: input.KeyDown, Key: 'a', Text: "a"}
	del := input.Event{Kind: input.KeyDown, Key: input.KeyBackspace}
	for b.Loop() {
		f.Key(ev, Clipboard{})
		f.Key(del, Clipboard{})
	}
}

func BenchmarkFocusTab1000(b *testing.B) {
	c := gfx.NewCanvas(2400, 1600, 2)
	l := newList(1000)
	r := NewRoot(func(cx *Ctx) *Node {
		n := l.view(cx)
		for _, row := range n.Children()[1].Children()[1].Children() {
			row.Focusable()
		}
		return n
	})
	r.Draw(c)
	tab := input.Event{Kind: input.KeyDown, Key: input.KeyTab}
	for b.Loop() {
		r.Handle(tab)
	}
}

func BenchmarkShortcut(b *testing.B) {
	c := gfx.NewCanvas(2400, 1600, 2)
	l := newList(100)
	hits := 0
	r := NewRoot(func(cx *Ctx) *Node {
		return l.view(cx).Shortcut('k', input.Command, func() { hits++ })
	})
	r.Draw(c)
	ev := input.Event{Kind: input.KeyDown, Key: 'k', Mods: input.Command}
	for b.Loop() {
		r.Handle(ev)
	}
}

func BenchmarkHoverRedrawList1000(b *testing.B) {
	c := gfx.NewCanvas(2400, 1600, 2)
	r := NewRoot(newList(1000).view)
	r.Draw(c)
	moves := []input.Event{
		{Kind: input.MouseMove, Pos: geom.Point{X: 600, Y: 200}},
		{Kind: input.MouseMove, Pos: geom.Point{X: 600, Y: 260}},
	}
	i := 0
	for b.Loop() {
		r.Handle(moves[i&1])
		r.Draw(c)
		i++
	}
}
