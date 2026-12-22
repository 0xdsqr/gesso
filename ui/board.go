package ui

import (
	"math"
	"time"

	"github.com/0xdsqr/gesso/anim"
	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/input"
)

const (
	boardGlide  = 220 * time.Millisecond
	boardMargin = 16
	minZoom     = 0.1
	maxZoom     = 4
)

// Camera is what part of a [Board] is in view. The program keeps it, and may
// set its fields at any time, such as to restore where the user was; use the
// methods to move there smoothly. The zero value shows the board's origin at
// its natural size.
type Camera struct {
	// X and Y are the point of the board at the top left of the view.
	X, Y float64
	// Zoom is how large the board is shown: 2 for twice its natural size. Zero
	// means 1.
	Zoom float64
	// MinZoom and MaxZoom limit how far the user can zoom. Zero means 0.1 and 4.
	MinZoom, MaxZoom float64

	view geom.Size // the size of the node, once laid out
	// ox and oy are where the origin of the board was put by the last layout, in
	// the points of what is on it.
	ox, oy float64
	move   camMove
	back   camPose // where a double tap to zoom goes back to
	near   bool
	grab   geom.Point
	drag   bool // the background was dragged, not just clicked
	led    bool // the program asked for the move under way
	deaf   bool // to the momentum of a scroll that a move has cut short
}

type camPose struct{ x, y, zoom float64 }

// camMove is a move under way, or asked for before the size of the view was
// known.
type camMove struct {
	kind     moveKind
	rect     geom.Rect
	most     float64
	from, to camPose
	t        anim.Value
}

type moveKind uint8

const (
	moveNone moveKind = iota
	moveShow
	moveReveal
	moveGo // from and to are set
)

// Show moves the view smoothly to the middle of r, a rectangle on the board,
// zoomed so that all of it can be seen but to no more than most, or to no more
// than its natural size if most is 0.
func (c *Camera) Show(r geom.Rect, most float64) {
	if most <= 0 {
		most = 1
	}
	c.near, c.led = false, true
	if c.view.W <= 0 || c.view.H <= 0 {
		c.move = camMove{kind: moveShow, rect: r, most: most}
		return
	}
	c.start(c.showing(r, most))
}

// Reveal moves the view smoothly just enough to have r, a rectangle on the
// board, in it. The zoom stays as it is.
func (c *Camera) Reveal(r geom.Rect) {
	if c.reveal(r) {
		c.led = true
	}
}

// reveal is Reveal, and reports whether there is anywhere to go.
func (c *Camera) reveal(r geom.Rect) bool {
	if c.view.W <= 0 || c.view.H <= 0 {
		if c.move.kind == moveNone {
			c.move = camMove{kind: moveReveal, rect: r}
		}
		return true
	}
	to := c.revealing(r)
	if to == c.goal() {
		return false
	}
	c.near = false
	c.start(to)
	return true
}

// ZoomTo zooms smoothly to zoom, keeping the middle of the view in place.
func (c *Camera) ZoomTo(zoom float64) {
	zoom = c.limit(zoom)
	if c.view.W <= 0 || c.view.H <= 0 {
		c.Zoom = zoom
		return
	}
	c.near, c.led = false, true
	c.start(c.goal().zoomed(zoom, float64(c.view.W)/2, float64(c.view.H)/2))
}

// showing returns the pose with all of r in the middle of the view.
func (c *Camera) showing(r geom.Rect, most float64) camPose {
	z := c.fit(r, most)
	return camPose{
		float64(r.X) + float64(r.W)/2 - float64(c.view.W)/2/z,
		float64(r.Y) + float64(r.H)/2 - float64(c.view.H)/2/z, z,
	}
}

// revealing returns the pose nearest to where the camera is or goes that has r
// in view.
func (c *Camera) revealing(r geom.Rect) camPose {
	to := c.goal()
	to.x = into(to.x, float64(c.view.W)/to.zoom, float64(r.X), float64(r.W), boardMargin/to.zoom)
	to.y = into(to.y, float64(c.view.H)/to.zoom, float64(r.Y), float64(r.H), boardMargin/to.zoom)
	return to
}

// Goal returns the zoom the camera has, or is moving to.
func (c *Camera) Goal() float64 { return c.goal().zoom }

// View returns the part of the board in view. It is empty before the board is
// first laid out.
func (c *Camera) View() geom.Rect {
	z := c.zoom()
	return geom.Rect{X: float32(c.X), Y: float32(c.Y), W: float32(float64(c.view.W) / z), H: float32(float64(c.view.H) / z)}
}

// OnBoard returns where on the board p is, a point given to a handler of
// something directly on it.
func (c *Camera) OnBoard(p geom.Point) geom.Point {
	return geom.Point{X: float32(float64(p.X) - c.ox), Y: float32(float64(p.Y) - c.oy)}
}

// Moving reports whether the camera is on its way somewhere.
func (c *Camera) Moving() bool { return c.move.kind != moveNone }

func (c *Camera) zoom() float64 {
	if c.Zoom > 0 && !math.IsInf(c.Zoom, 0) {
		return c.Zoom
	}
	return 1
}

func (c *Camera) limits() (lo, hi float64) {
	lo, hi = c.MinZoom, c.MaxZoom
	if !(lo > 0) {
		lo = minZoom
	}
	if !(hi > 0) {
		hi = maxZoom
	}
	return lo, max(lo, hi)
}

func (c *Camera) limit(z float64) float64 {
	lo, hi := c.limits()
	if !(z > lo) {
		return lo
	}
	return min(z, hi)
}

func (c *Camera) pose() camPose { return camPose{c.X, c.Y, c.zoom()} }

func (c *Camera) set(p camPose) { c.X, c.Y, c.Zoom = p.x, p.y, p.zoom }

func (c *Camera) goal() camPose {
	if c.move.kind == moveGo {
		return c.move.to
	}
	return c.pose()
}

// zoomed returns the pose with another zoom, which keeps what is x, y from the
// top left of the view there.
func (p camPose) zoomed(z, x, y float64) camPose {
	return camPose{p.x + x/p.zoom - x/z, p.y + y/p.zoom - y/z, z}
}

func (c *Camera) start(to camPose) {
	c.move = camMove{kind: moveGo, from: c.pose(), to: to}
	c.move.t.Set(1, now(), boardGlide)
}

// stop leaves the camera where it is, for the user to take over.
func (c *Camera) stop() { c.move, c.led = camMove{}, false }

// pan moves the board with a scroll or drag of dx, dy points of the view.
func (c *Camera) pan(dx, dy float32) {
	c.stop()
	c.near = false
	z := c.zoom()
	c.X -= float64(dx) / z
	c.Y -= float64(dy) / z
}

// pinch zooms by a factor about at, a point of the view.
func (c *Camera) pinch(by float64, at geom.Point) {
	c.stop()
	c.near = false
	c.set(c.pose().zoomed(c.limit(c.zoom()*by), float64(at.X), float64(at.Y)))
}

// step moves the camera along for a frame of a view of the given size, and
// reports whether it has further to go.
func (c *Camera) step(size geom.Size) bool {
	c.view = size
	if size.W <= 0 || size.H <= 0 {
		return false // nothing to place it in yet
	}
	switch m := c.move; m.kind {
	case moveNone:
		return false
	case moveShow: // from before there was a view, so there is nowhere to come from
		c.set(c.showing(m.rect, m.most))
		c.stop()
		return false
	case moveReveal:
		c.move = camMove{}
		c.set(c.revealing(m.rect))
		c.stop()
		return false
	}
	t := now()
	c.set(between(c.move.from, c.move.to, float64(c.move.t.Get(t))))
	if !c.move.t.Active(t) {
		c.set(c.move.to)
		c.stop()
		return false
	}
	return true
}

// fit returns the zoom at which all of r is in view with room to spare.
func (c *Camera) fit(r geom.Rect, most float64) float64 {
	z := most
	if r.W > 0 {
		z = min(z, float64(c.view.W-2*boardMargin)/float64(r.W))
	}
	if r.H > 0 {
		z = min(z, float64(c.view.H-2*boardMargin)/float64(r.H))
	}
	return c.limit(z)
}

// into returns at, the start of a view size long, moved just enough to have
// what is n long at v in it, with a margin if there is room. The start of what
// does not fit is what shows.
func into(at, size, v, n, margin float64) float64 {
	margin = max(min(margin, (size-n)/2), 0)
	if v+n+margin > at+size {
		at = v + n + margin - size
	}
	if v-margin < at {
		at = v - margin
	}
	return at
}

// between returns the pose a part t of the way from a to b. The zoom changes by
// the same factor all along, about the one point that is in the same place in
// both views, so nothing swings about on the way.
func between(a, b camPose, t float64) camPose {
	if math.Abs(a.zoom-b.zoom) < 1e-6*a.zoom {
		return camPose{a.x + (b.x-a.x)*t, a.y + (b.y-a.y)*t, b.zoom}
	}
	z := a.zoom * math.Pow(b.zoom/a.zoom, t)
	axis := func(p, q float64) float64 {
		still := (p*a.zoom - q*b.zoom) / (a.zoom - b.zoom)
		return still - (still-p)*a.zoom/z
	}
	return camPose{axis(a.x, b.x), axis(a.y, b.y), z}
}

// Board returns a surface without edges that shows its children where [Node.At]
// puts them, each at its fixed or natural size, the last frontmost. cam says
// what part of it is in view. Two fingers or a drag of the background move
// around, and a pinch, or scrolling with Command held, zooms; something on the
// board that scrolls, or takes presses, does so first. Everything in the board zooms with it and
// works at any zoom, and text stays sharp. Give the board a key, and a size
// with [Node.Grow] or [Node.W] and [Node.H].
//
// Inside a board, positions and frames given to handlers and drawings are in
// the points of what is zoomed, not of the window. Overlays are not zoomed, and
// what places them is in the window's points: [Overlay.At], [Ctx.Pointer] and
// the point given to an [Node.OnContextMenu] handler. So are [Drop.At] and
// [Node.Frame].
func Board(cam *Camera, children ...*Node) *Node {
	n := container(Layered, children)
	n.clip = true
	n.extra().board = cam
	return n
}

// Grid draws dots of col behind what is on a [Board], step points apart. They
// thin out as the board gets smaller.
func (n *Node) Grid(step float32, col gfx.Color) *Node {
	if e := n.extra(); e.board != nil && step > 0 {
		e.grid, e.gridCol = step, col
	}
	return n
}

// gridLeast is how close together the dots of a grid come, in points.
const gridLeast = 14

func (n *Node) paintGrid(c *gfx.Canvas) {
	cam := n.ext.board
	z := cam.zoom()
	step := float64(n.ext.grid) * z
	for step < gridLeast {
		step *= 2
	}
	const dot = 2
	clip := n.frame.Intersect(c.ClipRect())
	// The first dot at or before the clip, along either axis.
	first := func(frame, at, from float32) float64 {
		o := float64(frame) - float64(at)
		return o + math.Floor((float64(from)-dot-o)/step)*step
	}
	x0 := first(n.frame.X, float32(math.Mod(cam.X*z, step)), clip.X)
	y0 := first(n.frame.Y, float32(math.Mod(cam.Y*z, step)), clip.Y)
	c.PushClip(n.frame)
	for y := y0; y < float64(clip.MaxY())+dot; y += step {
		for x := x0; x < float64(clip.MaxX())+dot; x += step {
			c.FillRoundRect(geom.Rect{X: float32(x) - dot/2, Y: float32(y) - dot/2, W: dot, H: dot}, dot/2, n.ext.gridCol)
		}
	}
	c.PopClip()
}

// At places the node's top left corner on the [Board] it is a child of.
func (n *Node) At(x, y float32) *Node { return n.Offset(x, y) }

func (n *Node) board() *Camera {
	if n.ext == nil {
		return nil
	}
	return n.ext.board
}

// space is how much larger than their own size nodes are shown, while they are
// being placed.
var space float32 = 1

// deviceScale is the pixels in a point of the window being laid out.
var deviceScale float32 = 1

// placeBoard places the children of a board with the frame r.
func (n *Node) placeBoard(r geom.Rect, offsets scrollOffsets) {
	cam := n.ext.board
	if cam.step(r.Size()) && building != nil {
		building.moving = true
	}
	z := cam.zoom()
	outer := space
	space = float32(float64(outer) * z)
	defer func() { space = outer }()

	// Whole pixels, so that text and edges do not shimmer on the move.
	px := float64(space) * float64(deviceScale)
	origin := func(at, cam float64) float64 { return math.Round((at/z-cam)*px) / px }
	ox, oy := origin(float64(r.X), cam.X), origin(float64(r.Y), cam.Y)
	cam.ox, cam.oy = ox, oy
	for _, c := range n.children {
		w := c.intrinsic().W
		at := c.offset
		c.offset = geom.Point{} // added here, where there are digits enough
		c.place(geom.Rect{X: float32(ox + float64(at.X)), Y: float32(oy + float64(at.Y)), W: w, H: c.heightFor(w)}, offsets)
		c.offset = at
	}
}

// inward converts p from the points n's frame is in to those of its children.
func (n *Node) inward(p geom.Point) geom.Point {
	if len(n.children) == 0 || n.board() == nil {
		return p
	}
	z := n.children[0].space / n.space
	return geom.Point{X: p.X / z, Y: p.Y / z}
}

// inwardRect is inward for a rectangle.
func (n *Node) inwardRect(r geom.Rect) geom.Rect {
	if len(n.children) == 0 || n.board() == nil {
		return r
	}
	return scaleRect(r, n.space/n.children[0].space)
}

// outer returns r, in the points of n's frame, in those of the window.
func (n *Node) outer(r geom.Rect) geom.Rect { return scaleRect(r, n.shown()) }

// inner returns r, in the points of the window, in those of n's frame.
func (n *Node) inner(r geom.Rect) geom.Rect { return scaleRect(r, 1/n.shown()) }

// innerPoint is inner for a point.
func (n *Node) innerPoint(p geom.Point) geom.Point {
	z := n.shown()
	return geom.Point{X: p.X / z, Y: p.Y / z}
}

// shown is how much larger than its own size n is in the window.
func (n *Node) shown() float32 {
	if n.space > 0 {
		return n.space
	}
	return 1
}

// innerEvent returns ev with its position in the points of n's frame.
func (n *Node) innerEvent(ev input.Event) input.Event {
	if z := n.shown(); z != 1 {
		ev.Pos = n.innerPoint(ev.Pos)
		if ev.Kind == input.Scroll {
			ev.Delta = geom.Point{X: ev.Delta.X / z, Y: ev.Delta.Y / z}
		}
	}
	return ev
}

func scaleRect(r geom.Rect, z float32) geom.Rect {
	if z == 1 {
		return r
	}
	return geom.Rect{X: r.X * z, Y: r.Y * z, W: r.W * z, H: r.H * z}
}

// fromBoard returns where p, in the points of n's frame, is in the view.
func (n *Node) fromBoard(p geom.Point) geom.Point {
	return geom.Point{X: p.X - n.frame.X, Y: p.Y - n.frame.Y}
}

// boardAt returns the innermost board under p, a point in the window.
func (n *Node) boardAt(p geom.Point) *Node {
	if n.clip && !n.frame.Contains(p) {
		return nil
	}
	in := n.inward(p)
	for i := len(n.children) - 1; i >= 0; i-- {
		if b := n.children[i].boardAt(in); b != nil {
			return b
		}
	}
	if n.board() != nil {
		return n
	}
	return nil
}

// scrollBoard moves the board n with a scroll in the points of its frame.
func (n *Node) scrollBoard(ev input.Event) bool {
	if ev.Delta == (geom.Point{}) {
		return ev.Phase != input.PhaseNone
	}
	cam := n.ext.board
	if !ev.Momentum {
		cam.deaf = false
	} else if cam.deaf = cam.deaf || cam.Moving(); cam.deaf {
		return true
	}
	if ev.Precise {
		cam.pan(ev.Delta.X, ev.Delta.Y)
		return true
	}
	// A wheel turns in steps, so glide between them.
	to := cam.goal()
	to.x -= float64(ev.Delta.X) / to.zoom
	to.y -= float64(ev.Delta.Y) / to.zoom
	cam.near = false
	cam.start(to)
	return true
}

// zoomScroll zooms the board under the pointer for a scroll with Command held,
// and reports whether there is one.
func (r *Root) zoomScroll(ev input.Event) bool {
	if ev.Mods != input.Command {
		return false
	}
	b := r.top(ev.Pos).boardAt(ev.Pos)
	if b == nil {
		return false
	}
	r.zooming, r.scrolling = true, ""
	if !ev.Momentum && ev.Delta.Y != 0 {
		step := 0.004
		if ev.Precise {
			step = 0.01
		}
		b.ext.board.pinch(math.Exp(float64(ev.Delta.Y)*step), b.fromBoard(b.innerPoint(ev.Pos)))
	}
	return true
}

// gestureBoard zooms the board n for a pinch or a double tap at p, a point in
// its frame's space.
func (n *Node) gestureBoard(ev input.Event, p geom.Point) bool {
	cam := n.ext.board
	switch ev.Kind {
	case input.Magnify:
		cam.pinch(max(1+float64(ev.Delta.X), 0.1), n.fromBoard(p))
		return true
	case input.SmartMagnify:
		if cam.near {
			back := cam.back
			cam.near = false
			cam.start(back)
			return true
		}
		in := n.inward(p)
		for i := len(n.children) - 1; i >= 0; i-- {
			if c := n.children[i]; c.frame.Contains(in) {
				back := cam.goal()
				cam.Show(n.onBoard(c.frame), cam.nearest())
				cam.back, cam.near = back, true
				break
			}
		}
		return true
	}
	return false
}

// nearest is as close as a double tap comes.
func (c *Camera) nearest() float64 { return c.limit(1) }

// onBoard returns where f, in the points of the board's children, is on it.
func (n *Node) onBoard(f geom.Rect) geom.Rect {
	p := n.ext.board.OnBoard(geom.Point{X: f.X, Y: f.Y})
	return geom.Rect{X: p.X, Y: p.Y, W: f.W, H: f.H}
}

// pointBoard drags the board n by its background.
func (n *Node) pointBoard(ev input.Event) {
	cam := n.ext.board
	switch ev.Kind {
	case input.MouseDown:
		cam.stop()
		cam.drag = false
	case input.MouseMove:
		if dx, dy := ev.Pos.X-cam.grab.X, ev.Pos.Y-cam.grab.Y; !cam.drag && dx*dx+dy*dy < dragSlop*dragSlop {
			return
		}
		cam.drag = true
		cam.pan(ev.Pos.X-cam.grab.X, ev.Pos.Y-cam.grab.Y)
	}
	cam.grab = ev.Pos
}

// revealOnBoards moves the boards around the node with key so that it is in
// view.
func (r *Root) revealOnBoards(key string) {
	var path []*Node
	for i := len(r.layers) - 1; i >= 0 && len(path) == 0; i-- {
		path = r.layers[i].node.pathTo(key, path)
	}
	if len(path) == 0 {
		path = r.tree.pathTo(key, path)
	}
	if n := len(path) - 1; n >= 0 && r.revealIn(path[:n], path[n].Frame()) {
		r.animating = true
	}
}

// revealIn moves the boards in path to show f, in the points of the window,
// and reports whether any has to. One the program is moving is left alone.
func (r *Root) revealIn(path []*Node, f geom.Rect) (moved bool) {
	for i := len(path) - 1; i >= 0; i-- {
		if b := path[i]; b.board() != nil && len(b.children) > 0 {
			if cam := b.ext.board; !cam.led && cam.reveal(b.onBoard(b.children[0].inner(f))) {
				moved = true
			}
			f = b.outer(b.frame) // an outer board need only show the inner one
		}
	}
	return moved
}
