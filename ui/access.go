package ui

import (
	"strings"

	"github.com/0xdsqr/gesso/access"
	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/input"
)

// What assistive technology sees is worked out from the last tree built, and
// only when it asks, so an interface nobody asks about pays nothing for it.
// Once it has asked, lists also build some rows out of view with each frame:
// the functions that build rows can only be trusted while the view runs, since
// afterwards the program may have changed what they read.

// Access says what the node is to VoiceOver and other assistive technology,
// where that cannot be worked out: for custom drawings and controls. Text,
// buttons, text fields, lists and all the widgets need nothing, except a name
// where they show no text, for which [Node.AccessLabel] is enough.
func (n *Node) Access(i access.Info) *Node {
	*n.info() = i
	return n
}

// AccessLabel names the node for VoiceOver and other assistive technology, as
// for a button with only an icon, or a slider. It keeps everything else known
// about the node.
func (n *Node) AccessLabel(s string) *Node {
	n.info().Label = s
	return n
}

func (n *Node) info() *access.Info {
	e := n.extra()
	if e.access == nil {
		if building != nil {
			e.access = building.infos.one()
		} else {
			e.access = &access.Info{}
		}
	}
	return e.access
}

// accessState is the tree last described, and the nodes its elements are of.
type accessState struct {
	on     bool // something has asked
	tree   access.Tree
	nodes  []*Node
	menus  []*Node // whose context menu opens for each element, or nil
	scopes []scope
	in     []int32 // the innermost scope each element is in
	builds uint64  // what the tree is of
	focus  string
}

// scope is a scrolling node, how far down it was laid out, and the index of
// the one it is in, or -1.
type scope struct {
	n   *Node
	off float64
	up  int32
}

// spot is where in the tree a node is being described.
type spot struct {
	parent int32
	scope  int32
	id     uint64
	clip   geom.Rect
	menu   *Node // the nearest node around with a context menu
}

// AccessTree describes the interface to assistive technology.
func (r *Root) AccessTree() *access.Tree {
	a := &r.access
	if !a.on {
		a.on = true
		if r.host != nil {
			r.host.Invalidate() // for the rows out of view, and Listening
		}
	}
	if a.builds == r.builds && a.tree.Version != 0 {
		if a.focus != r.focus {
			a.focus = r.focus
			a.tree.Version++
			r.findAccessFocus()
		}
		return &a.tree
	}
	a.tree.Reset()
	clear(a.nodes)
	clear(a.menus)
	clear(a.scopes)
	a.nodes, a.menus, a.scopes, a.in = a.nodes[:0], a.menus[:0], a.scopes[:0], a.in[:0]
	a.builds, a.focus = r.builds, r.focus
	a.tree.Version++
	if r.tree == nil {
		return &a.tree
	}
	// Nothing below a modal or an open menu can be used.
	from := 0
	for i, l := range r.layers {
		if l.blocks() {
			from = i + 1
		}
	}
	at := spot{parent: -1, scope: -1, id: fnvOffset, clip: geom.Rect{W: r.size.W, H: r.size.H}}
	if from == 0 {
		r.describe(r.tree, at)
	}
	for i := max(from-1, 0); i < len(r.layers); i++ {
		l := r.layers[i]
		if l.passive {
			continue // a tooltip, which is the help of what it is for
		}
		at.id = Mix(^uint64(fnvOffset), uint64(i+1))
		if l.modal && accessRole(l.node) == access.Auto {
			e := access.Element{Info: access.Info{Role: access.Dialog}, Frame: l.node.Frame()}
			in := at
			in.parent = int32(r.element(l.node, e, at))
			r.describe(l.node, in)
			r.closeElement(in.parent)
			continue
		}
		r.describe(l.node, at)
	}
	r.findAccessFocus()
	return &a.tree
}

// findAccessFocus points the tree at the focused element, or at the active one
// inside it.
func (r *Root) findAccessFocus() {
	a := &r.access
	a.tree.Focus = -1
	if r.focus == "" {
		return
	}
	for i, n := range a.nodes {
		if n.key != r.focus {
			continue
		}
		a.tree.Focus = i
		for j := i + 1; j < int(a.tree.Elements[i].End); j++ {
			if a.nodes[j].focus {
				j = int(a.tree.Elements[j].End) - 1 // active only when that has the focus
				continue
			}
			if a.tree.Elements[j].State&access.Active != 0 {
				a.tree.Focus = j
				break
			}
		}
		return
	}
}

func accessRole(n *Node) access.Role {
	if n.ext != nil && n.ext.access != nil {
		return n.ext.access.Role
	}
	return access.Auto
}

func (n *Node) clickable() bool {
	return n.key != "" && (n.onClick != nil || n.ext != nil && n.ext.onDouble != nil)
}

// ownField returns the node that draws the text field n is the frame of, or
// nil if n has none or it is in something else that takes the focus.
func (n *Node) ownField() *Node {
	if n.ext != nil && n.ext.field != nil {
		return n
	}
	for _, c := range n.children {
		if !c.apart() {
			if f := c.ownField(); f != nil {
				return f
			}
		}
	}
	return nil
}

// roleOf returns what n is, or Auto if only what is in it matters.
func (n *Node) roleOf() access.Role {
	role, label := access.Auto, ""
	if n.ext != nil && n.ext.access != nil {
		role, label = n.ext.access.Role, n.ext.access.Label
	}
	switch {
	case role != access.Auto:
		return role
	case n.ext != nil && n.ext.field != nil, n.focus && n.ownField() != nil:
		return access.TextField
	case n.clickable():
		return access.Button
	case n.face != nil:
		if strings.TrimSpace(n.label) == "" && label == "" {
			return access.Auto
		}
		return access.Text
	case n.list != nil:
		return access.List
	case label != "" && n.draw != nil && len(n.children) == 0:
		return access.Image
	case label != "", n.focus:
		return access.Group
	}
	return access.Auto
}

// single reports whether something with the role is described as one thing,
// named by the text in it, rather than as what it contains.
func single(role access.Role) bool {
	switch role {
	case access.Auto, access.Group, access.RadioGroup, access.TabList, access.Menu, access.List, access.Dialog:
		return false
	}
	return true
}

// element adds an element for n.
func (r *Root) element(n *Node, e access.Element, at spot) int {
	a := &r.access
	e.ID, e.Parent = at.id, at.parent
	e.Visible = e.Frame.Intersect(at.clip)
	if e.Visible.Empty() {
		e.Visible = geom.Rect{}
	}
	if at.scope >= 0 {
		e.Can |= access.Reveal
	}
	if at.menu != nil {
		e.Can |= access.ShowMenu
	}
	a.nodes, a.menus, a.in = append(a.nodes, n), append(a.menus, at.menu), append(a.in, at.scope)
	return a.tree.Add(e)
}

// closeElement ends an element that others were added to.
func (r *Root) closeElement(i int32) {
	t := &r.access.tree
	t.Elements[i].End = int32(len(t.Elements))
}

// describe adds what n and the nodes in it are.
func (r *Root) describe(n *Node, at spot) {
	role := n.roleOf()
	if role == access.Hidden || n.frame.Empty() {
		return
	}
	if n.key != "" {
		at.id = MixString(fnvOffset, n.key)
	}
	if n.ext != nil && n.ext.onContext != nil {
		at.menu = n
	}
	if role == access.Auto {
		r.describeChildren(n, at)
		return
	}
	e := access.Element{Frame: n.Frame()}
	if n.ext != nil {
		if n.ext.access != nil {
			e.Info = *n.ext.access
		}
		if e.Help == "" {
			e.Help = n.ext.tooltip
		}
	}
	e.Role = role
	disabled := e.State&access.Disabled != 0
	switch {
	case role == access.TextField:
		if f := n.ownField(); f != nil {
			e.Edit = fieldText{f.ext.field, f}
			if !n.focus {
				e.State |= access.Disabled
				disabled = true
			}
			if !disabled {
				e.Can |= access.Select | access.Insert
			}
		}
	case role == access.Text || role == access.Heading:
		if e.Value == "" {
			e.Value = nameOf(n)
		}
	case single(role) && e.Label == "" && e.Value == "":
		e.Label = nameOf(n)
	}
	if e.Label == "" && single(role) && role != access.Text && role != access.Heading {
		// A tooltip often names what shows only an icon.
		if e.Label = e.Help; e.Label != "" {
			e.Help = ""
		}
	}
	if !disabled {
		if n.clickable() {
			e.Can |= access.Press
		}
		if n.focus && n.key != "" {
			e.Can |= access.Focus
		}
		if role == access.Slider && n.ext != nil && n.ext.onKey != nil {
			e.Can |= access.Increment | access.Decrement
		}
	}
	i := int32(r.element(n, e, at))
	if single(role) {
		// Buttons in a clickable card, and the like, come after it.
		r.describeNested(n, at)
		return
	}
	in := at
	in.parent = i
	r.describeChildren(n, in)
	r.closeElement(i)
}

// inside returns the spot for what is in n.
func (r *Root) inside(n *Node, at spot) spot {
	if n.clip {
		at.clip = at.clip.Intersect(n.Frame())
	}
	if n.board() != nil {
		a := &r.access
		a.scopes = append(a.scopes, scope{n, 0, at.scope})
		at.scope = int32(len(a.scopes) - 1)
	}
	if n.scroll && n.key != "" {
		a := &r.access
		off := r.scroll[n.key]
		for _, s := range r.arenas[r.flip^1].scrolled {
			if s.key == n.key {
				off = s.off
			}
		}
		a.scopes = append(a.scopes, scope{n, off, at.scope})
		at.scope = int32(len(a.scopes) - 1)
	}
	return at
}

func (r *Root) describeChildren(n *Node, at spot) {
	in := r.inside(n, at)
	if n.list == nil {
		for i, c := range n.children {
			in.id = Mix(at.id, uint64(i+1))
			r.describe(c, in)
		}
		return
	}
	// Rows just out of view are described too, so there is something to move
	// on to, which then scrolls into view.
	l := n.list
	row := func(i int, c *Node) {
		in.id = Mix(at.id, uint64(i+1))
		r.describe(c, in)
	}
	far := l.far
	for ; len(far) > 0 && far[0].i < l.first; far = far[1:] {
		row(far[0].i, far[0].n)
	}
	for i, c := range n.children {
		if at := l.first + i; i >= len(l.rows) {
			row(at, c)
		} else {
			row(l.rows[i], c)
		}
	}
	for _, f := range far {
		row(f.i, f.n)
	}
}

// Listening reports whether assistive technology such as VoiceOver has asked
// about the interface. A view can use it to leave out a description that takes
// work to make until there is someone to hear it.
func (cx *Ctx) Listening() bool { return cx.r.access.on }

// describeNested adds the things in n that are something of their own.
func (r *Root) describeNested(n *Node, at spot) {
	in := r.inside(n, at)
	for i, c := range n.children {
		in.id = Mix(at.id, uint64(i+1))
		switch {
		case accessRole(c) == access.Hidden || c.frame.Empty():
		case c.apart():
			r.describe(c, in)
		default:
			if c.key != "" {
				in.id = MixString(fnvOffset, c.key)
			}
			r.describeNested(c, in)
		}
	}
}

// apart reports whether n is something of its own even inside a button or
// another single thing, rather than part of how that looks.
func (n *Node) apart() bool {
	if n.focus || n.clickable() || n.list != nil {
		return true
	}
	switch accessRole(n) {
	case access.Auto, access.Hidden, access.Text, access.Heading, access.Image:
		return false
	}
	return true
}

// nameOf returns the text shown in n, without that of anything in it that is
// something of its own.
func nameOf(n *Node) string {
	if n.face != nil && (n.ext == nil || n.ext.access == nil || n.ext.access.Label == "") {
		return n.label
	}
	var parts []string
	var add func(n *Node)
	add = func(n *Node) {
		for _, c := range n.children {
			if accessRole(c) == access.Hidden || c.frame.Empty() || c.apart() {
				continue
			}
			var i access.Info
			if c.ext != nil && c.ext.access != nil {
				i = *c.ext.access
			}
			if i.Label != "" {
				parts = append(parts, i.Label)
			}
			switch {
			case i.Value != "":
				parts = append(parts, i.Value)
			case c.face != nil && c.label != "" && i.Label == "":
				parts = append(parts, c.label)
			case i.Label == "":
				add(c)
			}
		}
	}
	add(n)
	if len(parts) == 1 {
		return parts[0]
	}
	return strings.Join(parts, " ")
}

// AccessDo does what assistive technology asks of an element.
func (r *Root) AccessDo(id uint64, q access.Request) bool {
	t := r.AccessTree()
	i := t.Find(id)
	if i < 0 || t.Elements[i].Can&q.Action == 0 {
		return false
	}
	n := r.access.nodes[i]
	done := true
	switch q.Action {
	case access.Press:
		if n.onClick != nil {
			n.onClick()
		} else {
			n.ext.onDouble()
		}
	case access.ShowMenu:
		f := t.Elements[i].Frame
		r.access.menus[i].ext.onContext(geom.Point{X: f.X + f.W/2, Y: f.Y + f.H/2})
	case access.Increment:
		done = n.ext.onKey(input.Event{Kind: input.KeyDown, Key: input.KeyArrowRight})
	case access.Decrement:
		done = n.ext.onKey(input.Event{Kind: input.KeyDown, Key: input.KeyArrowLeft})
	case access.Focus:
		r.revealElement(i) // a row out of view is only there to focus once it is in view
		r.setFocus(n.key, true)
	case access.Reveal:
		r.revealElement(i)
	case access.Select:
		n.ownField().ext.field.Select(q.From, q.To)
	case access.Insert:
		done = n.insert(q.Text)
	}
	if r.host != nil {
		r.host.Invalidate()
	}
	return done
}

// revealElement scrolls element i into view. The nodes are where the last
// layout put them, and may have been scrolled since.
func (r *Root) revealElement(i int) {
	a := &r.access
	f := a.tree.Elements[i].Frame
	for s := a.in[i]; s >= 0; s = a.scopes[s].up {
		sc := a.scopes[s]
		if sc.n.board() != nil {
			r.revealIn([]*Node{sc.n}, f)
			f = sc.n.Frame()
			continue
		}
		z := sc.n.shown()
		f.Y -= float32(r.scroll[sc.n.key]-sc.off) * z
		was := r.scroll[sc.n.key]
		r.scrollTo(sc.n, f)
		f.Y -= float32(r.scroll[sc.n.key]-was) * z
	}
}

// insert types s into the text field that n is the frame of, by way of its key
// handler, which is what tells the program.
func (n *Node) insert(s string) bool {
	if n.ext == nil || n.ext.onKey == nil {
		return false
	}
	ev := input.Event{Kind: input.KeyDown, Text: s}
	if s == "" {
		if lo, hi := n.ownField().ext.field.Selection(); lo == hi {
			return true
		}
		ev.Key = input.KeyBackspace
	}
	return n.ext.onKey(ev)
}

// fieldText is the text of a field drawn by the node at.
type fieldText struct {
	f  *TextField
	at *Node
}

func (t fieldText) ready() bool {
	t.f.sync()
	return t.f.hasCarets && (!t.f.Multiline || len(t.f.lines) > 0)
}

func (t fieldText) String() string {
	if t.f.mask != 0 {
		return strings.Repeat(string(t.f.mask), len(t.f.text))
	}
	return string(t.f.text)
}

func (t fieldText) Version() uint64       { return Mix(Mix(t.f.id, uint64(t.f.rev)), uint64(t.f.mask)) }
func (t fieldText) Selection() (int, int) { return t.f.Selection() }
func (t fieldText) Placeholder() string   { return t.f.placeholder }
func (t fieldText) Secret() bool          { return t.f.mask != 0 }
func (t fieldText) Multiline() bool       { return t.f.Multiline }
func (t fieldText) Index(p geom.Point) int {
	t.f.sync()
	i, _ := t.f.indexAt(t.at.innerPoint(p))
	return i
}

func (t fieldText) Lines() int {
	if !t.ready() || !t.f.Multiline {
		return 1
	}
	return len(t.f.lines)
}

func (t fieldText) Line(l int) (from, to int) {
	if !t.ready() || !t.f.Multiline {
		return 0, len(t.f.text)
	}
	l = min(max(l, 0), len(t.f.lines)-1)
	sp := t.f.lines[l]
	if l+1 < len(t.f.lines) {
		return sp.start, t.f.lines[l+1].start
	}
	return sp.start, sp.end
}

func (t fieldText) LineOf(i int) int {
	if !t.ready() || !t.f.Multiline {
		return 0
	}
	return t.f.caretLine(i)
}

func (t fieldText) Bounds(from, to int) geom.Rect { return t.at.outer(t.bounds(from, to)) }

func (t fieldText) bounds(from, to int) geom.Rect {
	if !t.ready() {
		return t.at.frame
	}
	f := t.f
	from, to = min(max(from, 0), len(f.text)), min(max(to, 0), len(f.text))
	line := func(l int, x0, x1 float32) geom.Rect {
		if f.Multiline {
			return geom.Rect{X: t.at.frame.X + x0, Y: t.at.frame.Y + float32(l)*f.lineH, W: x1 - x0, H: f.lineH}
		}
		h := f.face.Metrics().LineHeight
		return geom.Rect{X: t.at.frame.X - f.scrollX + x0, Y: t.at.frame.Y + (t.at.frame.H-h)/2, W: x1 - x0, H: h}
	}
	if from >= to {
		l := t.LineOf(from)
		x := f.caretX(l, from)
		return line(l, x, x+1)
	}
	var out geom.Rect
	for l := t.LineOf(from); l < t.Lines(); l++ {
		sp := f.lineSpan(l)
		if sp.start >= to {
			break
		}
		for _, s := range f.spans(l, max(from, sp.start), min(to, sp.end)) {
			out = union(out, line(l, s.X0, s.X1))
		}
	}
	if out.Empty() { // only a line break
		x := f.caretX(t.LineOf(from), from)
		return line(t.LineOf(from), x, x+1)
	}
	return out
}
