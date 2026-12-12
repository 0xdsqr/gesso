package ui

import (
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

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
		Draw(func(c *gfx.Canvas, r geom.Rect) { c.FillRoundRect(r, r.W/2, accent) }).W(18).H(18).Version(1),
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

// frameStats averages how much of the canvas each frame repainted, from
// the canvas's Damage: the bounding box of the regions the frame painted.
type frameStats struct {
	px     float64
	frames int
}

func (s *frameStats) add(c *gfx.Canvas) {
	d := c.Damage
	s.px += float64(d.W * d.H * c.Scale * c.Scale)
	s.frames++
}

// report adds damage-px/op (device pixels repainted per frame) and damage-%
// (their share of the canvas) to the benchmark's output.
func (s *frameStats) report(b *testing.B, c *gfx.Canvas) {
	px := 0.0
	if s.frames > 0 {
		px = s.px / float64(s.frames)
	}
	b.ReportMetric(px, "damage-px/op")
	b.ReportMetric(px/float64(c.Width*c.Height)*100, "damage-%")
}

func benchVirtualFrame(b *testing.B, n int) {
	c := gfx.NewCanvas(2400, 1600, 2)
	r := NewRoot(newList(n).virtual)
	r.Draw(c)
	var st frameStats
	for b.Loop() {
		r.RepaintAll()
		r.Draw(c)
		st.add(c)
	}
	st.report(b, c)
}

func BenchmarkVirtualFrame1000(b *testing.B) { benchVirtualFrame(b, 1000) }

func BenchmarkVirtualFrame100000(b *testing.B) { benchVirtualFrame(b, 100000) }

func BenchmarkVirtualScroll100000(b *testing.B) {
	c := gfx.NewCanvas(2400, 1600, 2)
	r := NewRoot(newList(100000).virtual)
	r.Draw(c)
	ev := input.Event{Kind: input.Scroll, Pos: geom.Point{X: 400, Y: 400}, Delta: geom.Point{Y: -40}}
	var st frameStats
	for b.Loop() {
		if r.ScrollOffset("list") > 5000000 {
			r.SetScrollOffset("list", 0)
		}
		r.Handle(ev)
		r.Draw(c)
		st.add(c)
	}
	st.report(b, c)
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
	var st frameStats
	for b.Loop() {
		r.Handle(moves[i&1])
		r.Draw(c)
		st.add(c)
		i++
	}
	st.report(b, c)
}

// The benchmarks below are the per-frame cost of interactions in a
// 100,000-row virtual list on a Retina 2400x1600 canvas: what one frame of
// each costs, and how much of the window it repaints.

func BenchmarkHoverRedrawVirtual100000(b *testing.B) {
	c := gfx.NewCanvas(2400, 1600, 2)
	r := NewRoot(newList(100000).virtual)
	r.Draw(c)
	moves := []input.Event{
		{Kind: input.MouseMove, Pos: geom.Point{X: 600, Y: 200}},
		{Kind: input.MouseMove, Pos: geom.Point{X: 600, Y: 260}},
	}
	i := 0
	var st frameStats
	for b.Loop() {
		r.Handle(moves[i&1])
		r.Draw(c)
		st.add(c)
		i++
	}
	st.report(b, c)
}

// BenchmarkUnchangedFrame100000 draws a frame in which nothing changed: the
// tree is rebuilt, laid out and fingerprinted, and nothing is painted.
func BenchmarkUnchangedFrame100000(b *testing.B) {
	c := gfx.NewCanvas(2400, 1600, 2)
	l := newList(100000)
	h0 := liveHeap()
	r := NewRoot(l.virtual)
	r.Draw(c)
	heap := liveHeap() - h0
	var st frameStats
	for b.Loop() {
		r.Draw(c)
		st.add(c)
	}
	st.report(b, c)
	b.ReportMetric(float64(heap), "heap-B")
}

// BenchmarkAnimateFrame100000 is one frame of a 250 ms animation, a bar in
// the list's header easing back and forth, on a 120 Hz clock.
func BenchmarkAnimateFrame100000(b *testing.B) {
	clock := time.Unix(0, 0)
	defer func(old func() time.Time) { now = old }(now)
	now = func() time.Time { return clock }
	l := newList(100000)
	target := float32(240)
	r := NewRoot(func(cx *Ctx) *Node {
		w := cx.Animate("bar", target, 250*time.Millisecond)
		rows := List(len(l.titles), 52, func(i int) *Node { return l.row(cx, i) }).Key("list").Grow(1).Gap(2).Pad(geom.Insets{Left: 8, Right: 8, Bottom: 8})
		bar := Draw(func(c *gfx.Canvas, r geom.Rect) { c.FillRoundRect(geom.Rect{X: r.X, Y: r.Y, W: w, H: r.H}, 2, accent) }).
			W(240).H(4).Version(MixFloat(fnvOffset, w))
		return Row(
			Col().W(220),
			Col(Row(Label("Actions", l.title, fg), Spacer(), bar).H(52).Align(Center).Pad(geom.Insets{Left: 20, Right: 20}), rows).Grow(1).Bg(panel).Radius(12).Clip(),
		).Pad(geom.Insets{Top: 8, Right: 8, Bottom: 8})
	})
	r.Draw(c120)
	var st frameStats
	for b.Loop() {
		clock = clock.Add(time.Second / 120)
		r.Draw(c120)
		st.add(c120)
		if !r.Animating() {
			target = 240 - target
		}
	}
	st.report(b, c120)
}

var c120 = gfx.NewCanvas(2400, 1600, 2)

// BenchmarkResizeVirtual100000 is one frame of a live window resize at
// Retina size: a new canvas size forces a full relayout and repaint.
func BenchmarkResizeVirtual100000(b *testing.B) {
	c := gfx.NewCanvas(2400, 1600, 2)
	r := NewRoot(newList(100000).virtual)
	r.Draw(c)
	i := 0
	var st frameStats
	for b.Loop() {
		c.Resize(2400-(i&1)*8, 1600-(i&1)*6, 2)
		r.Draw(c)
		st.add(c)
		i++
	}
	st.report(b, c)
}

// grid builds rows*cols plain nodes with no allocation of its own, so the
// per-node cost of the tree shows on its own.
func grid(rows, cols int) func(*Ctx) *Node {
	return func(*Ctx) *Node {
		col := Col().Gap(1).Pad(geom.All(8))
		for range rows {
			row := Row().Gap(1).H(14)
			for j := range cols {
				row.Add(Row().W(10).H(12).Bg(gfx.Color{R: uint8(j), G: 40, B: 60, A: 255}))
			}
			col.Add(row)
		}
		return col
	}
}

// liveHeap returns the bytes of live heap objects after a collection.
func liveHeap() int64 {
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return int64(m.HeapAlloc)
}

func countNodes(n *Node) int {
	total := 1
	for _, c := range n.Children() {
		total += countNodes(c)
	}
	return total
}

func reportPerNode(b *testing.B, nodes int) {
	b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N)/float64(nodes), "ns/node")
}

// BenchmarkNodes10000Unchanged is the per-node cost of a frame in which
// nothing changed: build, layout and fingerprint, nothing painted.
func BenchmarkNodes10000Unchanged(b *testing.B) {
	c := gfx.NewCanvas(2400, 1600, 2)
	h0 := liveHeap()
	r := NewRoot(grid(100, 99))
	r.Draw(c)
	nodes := countNodes(r.Tree())
	heap := liveHeap() - h0
	for b.Loop() {
		r.Draw(c)
	}
	reportPerNode(b, nodes)
	b.ReportMetric(float64(nodes), "nodes")
	b.ReportMetric(float64(heap)/float64(nodes), "heap-B/node")
}

// BenchmarkNodes10000Repaint is BenchmarkNodes10000Unchanged with every
// node painted again.
func BenchmarkNodes10000Repaint(b *testing.B) {
	c := gfx.NewCanvas(2400, 1600, 2)
	r := NewRoot(grid(100, 99))
	r.Draw(c)
	nodes := countNodes(r.Tree())
	for b.Loop() {
		r.RepaintAll()
		r.Draw(c)
	}
	reportPerNode(b, nodes)
	b.ReportMetric(float64(nodes), "nodes")
}
