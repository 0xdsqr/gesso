// Package ui builds, lays out, paints and drives an interface from a tree of
// [Node] values that is rebuilt from plain Go every frame.
//
// A [Root] owns a view function. Each frame it calls the view to get a fresh
// tree, lays it out to the window size, and paints only the parts that
// changed since the last frame. Events go to [Root.Dispatch], which routes
// clicks, drags, scrolls, keys and focus to the nodes under them.
//
//	root := ui.NewRoot(func(cx *ui.Ctx) *ui.Node {
//		t := cx.Theme()
//		return ui.Col(
//			ui.Label("Hello", t.Type.Title, t.Color.Text),
//			ui.Label("Click me", t.Type.Body, t.Color.Accent).Key("go").OnClick(run),
//		).Gap(t.Space.M).Pad(geom.All(t.Space.L))
//	})
//
// # Keys
//
// Nodes have no identity between frames except their key, set with
// [Node.Key]. Hover, press, focus and scroll position are remembered by key,
// so give a key to every node that is interactive or scrolls, and keep keys
// unique within a frame. [Ctx.Animate] and [State] take keys of their own.
//
// # Node lifetime
//
// Nodes are allocated from arenas that are reused on alternate frames. A
// *Node is valid while the view builds it and until the next frame is built;
// do not keep one any longer. Keep application state in your own variables,
// or in [State].
//
// # Layout
//
// [Col] stacks children top to bottom, [Row] left to right, and [Stack] on
// top of each other. Along its parent's axis a node is as big as its content
// plus padding, unless [Node.W] or [Node.H] fixes a size or [Node.Grow]
// gives it a share of the space left over. Across the axis, children
// stretch to fill their parent by default; [Node.Align] places them at the
// start, centre or end instead.
//
// A Root and its nodes must be used from a single goroutine, and nodes must
// be created only on that goroutine, inside a view or Layout: nodes made
// elsewhere while a root is building would come from its arena.
package ui
