package ui

import (
	"github.com/0xdsqr/gesso/access"
	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/input"
	"github.com/0xdsqr/gesso/text"
)

// Axis is the direction a container arranges its children in.
type Axis uint8

const (
	// Vertical places children top to bottom.
	Vertical Axis = iota
	// Horizontal places children left to right.
	Horizontal
	// Layered places children on top of each other, the last frontmost.
	Layered
)

// Align is how a container places children across its axis: horizontally
// in a column, vertically in a row, and both ways in a stack.
type Align uint8

const (
	// Stretch makes children fill the cross axis, unless they have a fixed size
	// on it.
	Stretch Align = iota
	// Start aligns children to the left or top.
	Start
	// Center centres children.
	Center
	// End aligns children to the right or bottom.
	End
)

// Node is an element of the interface: a container, text, or a custom
// drawing, with its style and event handlers. Build nodes with the
// constructors ([Col], [Row], [Stack], [Label], [Text], [Draw] and others)
// and configure them with the chaining methods, which return the node.
//
// Nodes live for one frame; see the package documentation.
type Node struct {
	key       string
	label     string
	face      *text.Face
	children  []*Node
	scrollMax float64
	onClick   func()
	ext       *nodeExt
	draw      func(c *gfx.Canvas, r geom.Rect)
	list      *listSpec
	wrapped   []string

	pad    geom.Insets
	frame  geom.Rect
	reach  geom.Rect // what the node and all under it may paint
	offset geom.Point
	isize  geom.Size

	width   float32
	height  float32
	maxH    float32
	grow    float32
	gap     float32
	radius  float32
	borderW float32
	leading float32
	wrapW   float32
	hForW   float32
	hForH   float32
	main    float32
	space   float32 // how much larger than its own size the node is shown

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
	fixedW bool
	fixedH bool
}

// Col returns a container that stacks children top to bottom. Nil children
// are left out, here and in [Row], [Stack] and [Node.Add], so optional parts
// can be written in place.
func Col(children ...*Node) *Node { return container(Vertical, children) }

// Row returns a container that places children left to right.
func Row(children ...*Node) *Node { return container(Horizontal, children) }

// Stack returns a container that layers children on top of each other, each
// filling the stack unless it has a fixed size.
func Stack(children ...*Node) *Node { return container(Layered, children) }

func container(axis Axis, children []*Node) *Node {
	n := newNode()
	n.axis, n.children = axis, kids(children)
	return n
}

// Draw returns a node that paints itself with fn, given its frame. It has no
// size of its own, so set one with [Node.W] and [Node.H] or [Node.Grow].
//
// Without [Node.Version] the node repaints every frame; give it a version
// that changes whenever what fn draws changes, so unchanged drawings are
// skipped.
func Draw(fn func(c *gfx.Canvas, r geom.Rect)) *Node {
	n := newNode()
	n.draw = fn
	return n
}

// Spacer returns an empty node that grows to take up free space.
func Spacer() *Node {
	n := newNode()
	n.grow = 1
	return n
}

// Label returns a single line of text that is truncated with an ellipsis
// when it does not fit.
func Label(s string, face *text.Face, col gfx.Color) *Node {
	n := newNode()
	n.label, n.face, n.fg = s, face, col
	return n
}

// Text returns text that wraps at spaces to the width it is given.
func Text(s string, face *text.Face, col gfx.Color) *Node {
	n := Label(s, face, col)
	n.wrap = true
	return n
}

// Pre keeps the spaces in wrapped text and breaks long lines anywhere, as
// for logs and code.
func (n *Node) Pre() *Node { n.pre = true; return n }

// Center centres each line of a [Text] node horizontally.
func (n *Node) Center() *Node { n.center = true; return n }

// Leading sets the distance between lines of text, in points.
func (n *Node) Leading(v float32) *Node { n.leading = v; return n }

// Key names the node so its hover, press, focus and scroll position persist
// across frames. Keys must be unique within a frame.
func (n *Node) Key(k string) *Node { n.key = k; return n }

// W fixes the node's width in points. Zero hides the node and what is in it.
func (n *Node) W(v float32) *Node { n.width, n.fixedW = notNegative(v), true; return n }

// H fixes the node's height in points. Zero hides the node and what is in it.
func (n *Node) H(v float32) *Node { n.height, n.fixedH = notNegative(v), true; return n }

// MaxH limits the node's height to v points. A scrolling node with a MaxH is
// as tall as its content up to that height, and scrolls beyond it; in a column
// too short for its children, such nodes are the ones that give up height.
func (n *Node) MaxH(v float32) *Node { n.maxH = v; return n }

// notNegative returns v, or 0 for a negative or undefined size.
func notNegative(v float32) float32 {
	if v > 0 {
		return v
	}
	return 0
}

// Grow shares out free space along the parent's axis in proportion to f.
// In a row, growing children are also the ones that shrink when space runs
// short.
func (n *Node) Grow(f float32) *Node { n.grow = f; return n }

// Pad sets the space between the node's edges and its content.
func (n *Node) Pad(i geom.Insets) *Node { n.pad = i; return n }

// Gap sets the space between children.
func (n *Node) Gap(v float32) *Node { n.gap = v; return n }

// Align sets how children are placed across the node's axis.
func (n *Node) Align(a Align) *Node { n.align = a; return n }

// Bg fills the node's frame with c.
func (n *Node) Bg(c gfx.Color) *Node { n.bg = c; return n }

// Radius rounds the corners of the background and border.
func (n *Node) Radius(r float32) *Node { n.radius = r; return n }

// Border draws a line w points wide inside the node's edge.
func (n *Node) Border(w float32, c gfx.Color) *Node { n.borderW, n.border = w, c; return n }

// Clip stops children drawing outside the node's frame.
func (n *Node) Clip() *Node { n.clip = true; return n }

// OnClick calls fn when the node is pressed and released with the left
// button, or activated with Return or Space while focused (see
// [Node.Focusable]), and shows the pointing-hand cursor over it. The node
// needs a key.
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
	onScroll   func(ev input.Event, frame geom.Rect) bool
	dragData   any
	draggable  bool
	outPaths   []string
	outText    string
	dragOut    bool
	outEnd     func(dropped bool)
	acceptDrop func(d Drop) bool
	onDrop     func(d Drop)
	version    uint64
	versioned  bool
	// parts marks the parts of a drawing that change on their own, which the
	// version then leaves out.
	parts     func(out []mark, frame, clip geom.Rect) []mark
	field     *TextField
	bitmap    *gfx.Bitmap
	fit       Fit
	onKey     func(input.Event) bool
	onRawKey  func(input.Event) bool
	shortcuts []shortcut
	access    *access.Info
	board     *Camera
	grid      float32
	gridCol   gfx.Color
	keepFocus bool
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

// OnDoubleClick calls fn on a double click, instead of the click handler for
// the second click. The node needs a key.
func (n *Node) OnDoubleClick(fn func()) *Node { n.extra().onDouble = fn; return n }

// OnDrag calls fn with the pointer position and the node's frame when the
// node is pressed and each time the pointer moves until release, as for a
// slider. The node needs a key.
func (n *Node) OnDrag(fn func(p geom.Point, frame geom.Rect)) *Node {
	n.extra().onDrag = fn
	if n.cursor == input.CursorDefault {
		n.cursor = input.CursorPointer
	}
	return n
}

// OnPointer passes the press, every move while held, and the release to fn,
// for custom pointer handling such as a text field. The node needs a key.
func (n *Node) OnPointer(fn func(ev input.Event, frame geom.Rect)) *Node {
	n.extra().onPointer = fn
	return n
}

// HeightFor makes the node's height depend on its width: fn gets the content
// width and returns the content height.
func (n *Node) HeightFor(fn func(w float32) float32) *Node {
	n.extra().heightFor = fn
	return n
}

// OnGesture passes trackpad pinch, rotate, swipe and smart zoom events over
// the node to fn, which reports whether it handled them.
func (n *Node) OnGesture(fn func(ev input.Event) bool) *Node {
	n.extra().onGesture = fn
	return n
}

// OnScroll passes wheel and trackpad scrolling over the node to fn, with the
// node's frame, for a node that scrolls its content itself, such as a terminal
// or a map. fn reports whether it used the event. What it does not use goes on
// to the next node around it that scrolls or has a handler, and something
// inside the node that can still scroll comes before it. A trackpad scroll that
// fn has used stays with the node, momentum included, until fn turns part of it
// down or the next one starts, even if the pointer leaves the node. The node
// needs a key.
func (n *Node) OnScroll(fn func(ev input.Event, frame geom.Rect) bool) *Node {
	n.extra().onScroll = fn
	return n
}

// Focusable lets the node take keyboard focus by clicking or with Tab. The
// node needs a key.
func (n *Node) Focusable() *Node { n.focus = true; return n }

// KeepFocus has a press on the node leave the keyboard focus where it is, as for
// a button in a toolbar or the space between two panes. The node needs a key and
// a handler for the press.
func (n *Node) KeepFocus() *Node { n.extra().keepFocus = true; return n }

// OnKey passes key events to fn while the node or one of its descendants has
// focus. fn reports whether it handled the key; unhandled keys go on to the
// node's ancestors.
func (n *Node) OnKey(fn func(ev input.Event) bool) *Node { n.extra().onKey = fn; return n }

// OnRawKey passes everything the keyboard does to fn while the node itself has
// focus, ahead of any other use of it: [input.KeyDown], [input.KeyUp],
// [input.ModifierKey], and [input.Deactivate] when the window loses the
// keyboard and held keys should be taken as let go. It is for sending keys on,
// as to a remote screen or a game; for typing and commands use [Node.OnKey] or
// [Node.Shortcut]. fn reports whether it handled the event; what it does not
// handle goes on as usual, so leave some way out, such as Tab or a shortcut.
func (n *Node) OnRawKey(fn func(ev input.Event) bool) *Node { n.extra().onRawKey = fn; return n }

// Shortcut calls run when k is pressed with exactly mods while the node or
// one of its descendants has focus. Shortcuts on the root node also work when
// nothing has focus, unless an overlay that takes clicks is open.
func (n *Node) Shortcut(k input.Key, mods input.Modifiers, run func()) *Node {
	e := n.extra()
	e.shortcuts = append(e.shortcuts, shortcut{key: k, mods: mods, run: run})
	return n
}

// Cursor sets the pointer shape shown over the node.
func (n *Node) Cursor(c input.Cursor) *Node { n.cursor = c; return n }

// ScrollY makes the node a vertically scrolling column that clips its
// children. It has no height of its own, so give it one with [Node.H],
// [Node.MaxH] or [Node.Grow]. The node needs a key to remember its scroll position, which is
// forgotten when the node is not laid out for a frame. Made [Node.Focusable],
// it also scrolls with the arrow keys, Page Up, Page Down, Home and End while
// it has focus.
func (n *Node) ScrollY() *Node { n.scroll, n.clip, n.axis = true, true, Vertical; return n }

// Offset moves the node from where layout put it, without affecting its
// siblings.
func (n *Node) Offset(dx, dy float32) *Node { n.offset = geom.Point{X: dx, Y: dy}; return n }

// DragWindow makes presses on the node that no child handles move the
// window, as a title bar does; a double click zooms it.
func (n *Node) DragWindow() *Node { n.drag = true; return n }

// Add appends children to the node.
func (n *Node) Add(children ...*Node) *Node {
	if need := len(n.children) + len(children); need > cap(n.children) {
		s := newKids(max(need, 2*cap(n.children), 4))
		copy(s, n.children)
		n.children = s[:len(n.children)]
	}
	for _, c := range children {
		if c != nil {
			n.children = append(n.children, c)
		}
	}
	return n
}

// Frame returns the rectangle the node has in the window, as large as it is
// shown if it is in a [Board].
func (n *Node) Frame() geom.Rect { return n.outer(n.frame) }

// Find returns the node with key k in this subtree, or nil.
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

// Children returns the node's children. The slice must not be modified.
func (n *Node) Children() []*Node { return n.children }
