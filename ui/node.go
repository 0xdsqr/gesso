package ui

import (
	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/input"
	"github.com/0xdsqr/gesso/text"
)

type Axis uint8

const (
	Vertical Axis = iota
	Horizontal
	Layered
)

type Align uint8

const (
	Stretch Align = iota
	Start
	Center
	End
)

type Node struct {
	key      string
	label    string
	face     *text.Face
	children []*Node
	onClick  func()
	ext      *nodeExt
	draw     func(c *gfx.Canvas, r geom.Rect)
	list     *listSpec
	wrapped  []string

	pad    geom.Insets
	frame  geom.Rect
	offset geom.Point
	isize  geom.Size

	width     float32
	height    float32
	grow      float32
	gap       float32
	radius    float32
	borderW   float32
	leading   float32
	scrollMax float32
	wrapW     float32
	hForW     float32
	hForH     float32
	main      float32

	bg     gfx.Color
	border gfx.Color
	fg     gfx.Color

	axis   Axis
	align  Align
	cursor input.Cursor
	wrap   bool
	pre    bool
	center bool
	clip   bool
	scroll bool
	drag   bool
	focus  bool
	sized  bool
	hasH   bool
}

func Col(children ...*Node) *Node { return container(Vertical, children) }

func Row(children ...*Node) *Node { return container(Horizontal, children) }

func Stack(children ...*Node) *Node { return container(Layered, children) }

func container(axis Axis, children []*Node) *Node {
	n := newNode()
	n.axis, n.children = axis, kids(children)
	return n
}

func Draw(fn func(c *gfx.Canvas, r geom.Rect)) *Node {
	n := newNode()
	n.draw = fn
	return n
}

func Spacer() *Node {
	n := newNode()
	n.grow = 1
	return n
}

func Label(s string, face *text.Face, col gfx.Color) *Node {
	n := newNode()
	n.label, n.face, n.fg = s, face, col
	return n
}

func Text(s string, face *text.Face, col gfx.Color) *Node {
	n := Label(s, face, col)
	n.wrap = true
	return n
}

func (n *Node) Pre() *Node { n.pre = true; return n }

func (n *Node) Center() *Node { n.center = true; return n }

func (n *Node) Leading(v float32) *Node { n.leading = v; return n }

func (n *Node) Key(k string) *Node { n.key = k; return n }

func (n *Node) W(v float32) *Node { n.width = v; return n }

func (n *Node) H(v float32) *Node { n.height = v; return n }

func (n *Node) Grow(f float32) *Node { n.grow = f; return n }

func (n *Node) Pad(i geom.Insets) *Node { n.pad = i; return n }

func (n *Node) Gap(v float32) *Node { n.gap = v; return n }

func (n *Node) Align(a Align) *Node { n.align = a; return n }

func (n *Node) Bg(c gfx.Color) *Node { n.bg = c; return n }

func (n *Node) Radius(r float32) *Node { n.radius = r; return n }

func (n *Node) Border(w float32, c gfx.Color) *Node { n.borderW, n.border = w, c; return n }

func (n *Node) Clip() *Node { n.clip = true; return n }

func (n *Node) OnClick(fn func()) *Node {
	n.onClick = fn
	if n.cursor == input.CursorDefault {
		n.cursor = input.CursorPointer
	}
	return n
}

type nodeExt struct {
	onContext  func(p geom.Point)
	tooltip    string
	shadow     gfx.Color
	shadowBlur float32
	shadowY    float32
	onDouble   func()
	onDrag     func(p geom.Point, frame geom.Rect)
	onPointer  func(ev input.Event, frame geom.Rect)
	heightFor  func(w float32) float32
	onGesture  func(ev input.Event) bool
	dragData   any
	draggable  bool
	acceptDrop func(d Drop) bool
	onDrop     func(d Drop)
	version    uint64
	versioned  bool
	field      *TextField
	onKey      func(input.Event) bool
	shortcuts  []shortcut
}

type shortcut struct {
	key  input.Key
	mods input.Modifiers
	run  func()
}

func (n *Node) extra() *nodeExt {
	if n.ext == nil {
		if building != nil {
			n.ext = building.exts.one()
		} else {
			n.ext = &nodeExt{}
		}
	}
	return n.ext
}

func (n *Node) OnDoubleClick(fn func()) *Node { n.extra().onDouble = fn; return n }

func (n *Node) OnDrag(fn func(p geom.Point, frame geom.Rect)) *Node {
	n.extra().onDrag = fn
	if n.cursor == input.CursorDefault {
		n.cursor = input.CursorPointer
	}
	return n
}

func (n *Node) OnPointer(fn func(ev input.Event, frame geom.Rect)) *Node {
	n.extra().onPointer = fn
	return n
}

func (n *Node) HeightFor(fn func(w float32) float32) *Node {
	n.extra().heightFor = fn
	return n
}

func (n *Node) OnGesture(fn func(ev input.Event) bool) *Node {
	n.extra().onGesture = fn
	return n
}

func (n *Node) Focusable() *Node { n.focus = true; return n }

func (n *Node) OnKey(fn func(ev input.Event) bool) *Node { n.extra().onKey = fn; return n }

func (n *Node) Shortcut(k input.Key, mods input.Modifiers, run func()) *Node {
	e := n.extra()
	e.shortcuts = append(e.shortcuts, shortcut{key: k, mods: mods, run: run})
	return n
}

func (n *Node) Cursor(c input.Cursor) *Node { n.cursor = c; return n }

func (n *Node) ScrollY() *Node { n.scroll, n.clip, n.axis = true, true, Vertical; return n }

func (n *Node) Offset(dx, dy float32) *Node { n.offset = geom.Point{X: dx, Y: dy}; return n }

func (n *Node) DragWindow() *Node { n.drag = true; return n }

func (n *Node) Add(children ...*Node) *Node {
	if need := len(n.children) + len(children); need > cap(n.children) {
		s := newKids(max(need, 2*cap(n.children), 4))
		copy(s, n.children)
		n.children = s[:len(n.children)]
	}
	n.children = append(n.children, children...)
	return n
}

func (n *Node) Frame() geom.Rect { return n.frame }

func (n *Node) Find(k string) *Node {
	if n.key == k {
		return n
	}
	for _, c := range n.children {
		if f := c.Find(k); f != nil {
			return f
		}
	}
	return nil
}

func (n *Node) Children() []*Node { return n.children }
