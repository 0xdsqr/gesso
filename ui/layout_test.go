package ui

import (
	"testing"

	"github.com/0xdsqr/gesso/geom"
)

func rect(x, y, w, h float32) geom.Rect { return geom.Rect{X: x, Y: y, W: w, H: h} }

func TestRowGrowAndGap(t *testing.T) {
	a, b, c := Col().W(20), Spacer(), Col().W(30).Grow(1)
	root := Row(a, b, c).Gap(10).Pad(geom.All(5))
	root.Layout(geom.Size{W: 200, H: 50})
	if a.Frame() != rect(5, 5, 20, 40) {
		t.Errorf("fixed child = %v", a.Frame())
	}
	// 190 inside, 50 fixed, 20 of gaps: 120 free, shared 1:1 by b and c.
	if b.Frame() != rect(35, 5, 60, 40) || c.Frame() != rect(105, 5, 90, 40) {
		t.Errorf("growing children = %v, %v", b.Frame(), c.Frame())
	}
}

func TestRowShrinksGrowingChildren(t *testing.T) {
	fixed, flex := Col().W(80), Col().W(80).Grow(1)
	Row(fixed, flex).Layout(geom.Size{W: 100, H: 10})
	if fixed.Frame().W != 80 || flex.Frame().W != 20 {
		t.Errorf("widths = %v, %v; want 80, 20", fixed.Frame().W, flex.Frame().W)
	}
}

func TestColGrowAndAlign(t *testing.T) {
	top, fill := Col().H(10).W(40), Col().Grow(1)
	root := Col(top, fill).Gap(4).Align(Center)
	root.Layout(geom.Size{W: 100, H: 100})
	if top.Frame() != rect(30, 0, 40, 10) {
		t.Errorf("centred child = %v", top.Frame())
	}
	if f := fill.Frame(); f.Y != 14 || f.H != 86 {
		t.Errorf("growing child = %v", f)
	}

	end := Col().W(40).H(10)
	Col(end).Align(End).Layout(geom.Size{W: 100, H: 100})
	if end.Frame().X != 60 {
		t.Errorf("end-aligned x = %v", end.Frame().X)
	}

	stretch := Col().H(10)
	Col(stretch).Layout(geom.Size{W: 100, H: 100})
	if stretch.Frame().W != 100 {
		t.Errorf("stretched width = %v", stretch.Frame().W)
	}
}

func TestStack(t *testing.T) {
	back, badge := Col(), Col().W(10).H(10)
	Stack(back, badge).Align(Center).Pad(geom.All(10)).Layout(geom.Size{W: 100, H: 60})
	if back.Frame() != rect(10, 10, 80, 40) {
		t.Errorf("filling child = %v", back.Frame())
	}
	if badge.Frame() != rect(45, 25, 10, 10) {
		t.Errorf("centred child = %v", badge.Frame())
	}
}

func TestIntrinsicSizes(t *testing.T) {
	f := body()
	l := Label("hello", f, fg).Pad(geom.Sym(2, 3))
	row := Row(l)
	row.Layout(geom.Size{W: 500, H: 500})
	want := geom.Size{W: f.Measure("hello") + 6, H: f.Metrics().LineHeight + 4}
	if got := row.intrinsic(); got != want {
		t.Errorf("row intrinsic = %v, want %v", got, want)
	}
}

func TestTextWrapsToWidth(t *testing.T) {
	f := body()
	txt := Text("one two three four five six seven eight nine ten", f, fg).Leading(20)
	col := Col(txt)
	col.Layout(geom.Size{W: f.Measure("one two three"), H: 1000})
	lines := len(txt.lines(txt.Frame().W))
	if lines < 3 || txt.Frame().H != float32(lines)*20 {
		t.Errorf("wrapped text: %d lines, height %v", lines, txt.Frame().H)
	}
}

func TestHeightFor(t *testing.T) {
	sq := Draw(nil).HeightFor(func(w float32) float32 { return w / 2 })
	Col(sq).Layout(geom.Size{W: 80, H: 500})
	if sq.Frame().H != 40 {
		t.Errorf("HeightFor height = %v, want 40", sq.Frame().H)
	}
}

func TestOffsetAndFind(t *testing.T) {
	child := Col().Key("c").H(10).Offset(3, 4)
	root := Col(Col(child))
	root.Layout(geom.Size{W: 50, H: 50})
	if root.Find("c") != child || root.Find("nope") != nil {
		t.Error("Find failed")
	}
	if child.Frame().X != 3 || child.Frame().Y != 4 {
		t.Errorf("offset frame = %v", child.Frame())
	}
	if len(root.Children()) != 1 {
		t.Errorf("Children = %d", len(root.Children()))
	}
}

func TestAddGrowsChildren(t *testing.T) {
	n := Col()
	for range 10 {
		n.Add(Col().H(1))
	}
	n.Layout(geom.Size{W: 10, H: 100})
	if len(n.Children()) != 10 || n.Children()[9].Frame().Y != 9 {
		t.Errorf("Add: %d children, last at %v", len(n.Children()), n.Children()[9].Frame())
	}
}
