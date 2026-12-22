package widget

import (
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/input"
	"github.com/0xdsqr/gesso/theme"
	"github.com/0xdsqr/gesso/ui"
)

// shape writes the arrangement as rows of columns: "a b,c / d" is a column
// with a, one with b over c, and a second row with d.
func shape(t *Tiles) string {
	var rows []string
	for _, r := range t.rows {
		var cols []string
		for _, c := range r.cols {
			var ids []string
			for _, x := range c.tiles {
				ids = append(ids, x.id)
			}
			cols = append(cols, strings.Join(ids, ","))
		}
		rows = append(rows, strings.Join(cols, " "))
	}
	return strings.Join(rows, " / ")
}

func TestTilesArrange(t *testing.T) {
	ts := &Tiles{Width: 100, Height: 300, Gap: 10}
	step := func(want, focus string) {
		t.Helper()
		if got := shape(ts); got != want || ts.Focused() != focus {
			t.Fatalf("got %q with %q focused, want %q with %q", got, ts.Focused(), want, focus)
		}
	}
	ts.Go(Left)
	ts.Move(Up)
	ts.Close("no")
	ts.Overview()
	step("", "")
	ts.Open("a")
	ts.Open("b")
	ts.Stack("c")
	step("a b,c", "c")
	ts.Focus("a")
	ts.Open("d")
	step("a d b,c", "d")
	ts.Open("a") // already there
	step("a d b,c", "a")
	if r := ts.Rect("c"); r != (geom.Rect{X: 220, Y: 155, W: 100, H: 145}) {
		t.Errorf("c at %v", r)
	}
	ts.Go(Right)
	ts.Go(Right)
	step("a d b,c", "b")
	ts.Go(Down)
	if ts.Go(Down) {
		t.Error("went beyond the last tile")
	}
	step("a d b,c", "c")
	ts.Move(Left)
	step("a d c b", "c")
	ts.Move(Left)
	step("a c d b", "c")
	ts.Move(Down)
	step("a d b / c", "c")
	ts.Move(Down) // the only one in the last row stays
	step("a d b / c", "c")
	ts.Go(Up)
	step("a d b / c", "a")
	ts.Focus("b")
	ts.Move(Down)
	step("a d / c b", "b")
	ts.Focus("a")
	ts.Stack("e")
	ts.Move(Up)
	step("e,a d / c b", "e")
	ts.Close("e")
	step("a d / c b", "a")
	ts.Close("a")
	step("d / c b", "d")
	ts.Close("d")
	step("c b", "c")
	ts.Close("c")
	ts.Close("b")
	step("", "")
}

func tilesRoot(ts *Tiles) (*ui.Root, *gfx.Canvas, func(...input.Event)) {
	r := ui.NewRoot(func(cx *ui.Ctx) *ui.Node {
		return ts.Node(cx, "t", func(id string) Tile {
			return Tile{Title: id, Body: ui.Col(ui.Label("In "+id, cx.Theme().Type.Body, cx.Theme().Color.Text)), OnClose: func() { ts.Close(id) }}
		})
	})
	r.SetTheme(theme.Dark(theme.Fallback()))
	c := gfx.NewCanvas(800, 600, 1)
	r.Draw(c)
	return r, c, func(evs ...input.Event) {
		for _, ev := range evs {
			r.Handle(ev)
			r.Draw(c)
		}
	}
}

func TestTilesPointer(t *testing.T) {
	ts := &Tiles{Width: 200, Height: 200, Gap: 10}
	for _, id := range []string{"a", "b", "c"} {
		ts.Open(id)
	}
	r, _, send := tilesRoot(ts)
	drag := func(key string, by geom.Point) {
		t.Helper()
		ts.Camera = ui.Camera{} // at rest
		r.Draw(gfx.NewCanvas(800, 600, 1))
		r.Draw(gfx.NewCanvas(800, 600, 1))
		n := r.Find(key)
		if n == nil {
			t.Fatalf("no %q", key)
		}
		f := n.Frame()
		p := geom.Point{X: f.X + f.W/2, Y: f.Y + f.H/2}
		to := geom.Point{X: p.X + by.X, Y: p.Y + by.Y}
		send(input.Event{Kind: input.MouseDown, Pos: p, Clicks: 1}, input.Event{Kind: input.MouseMove, Pos: to}, input.Event{Kind: input.MouseUp, Pos: to, Clicks: 1})
	}
	want := func(s string) {
		t.Helper()
		if got := shape(ts); got != s {
			t.Fatalf("got %q, want %q", got, s)
		}
	}
	drag("t/a\x00bar", geom.Point{X: 2}) // too little to move
	want("a b c")
	if ts.Focused() != "a" {
		t.Error("a press on the title does not give the focus")
	}
	drag("t/a\x00bar", geom.Point{X: 210})
	want("a,b c")
	drag("t/c\x00bar", geom.Point{X: -300})
	want("c a,b")
	drag("t/b\x00bar", geom.Point{Y: 300})
	want("c a / b")
	drag("t/b\x00bar", geom.Point{Y: -300})
	want("b / c a")

	drag("t/c\x00side", geom.Point{X: 50})
	if w := ts.Rect("c").W; abs(w-250) > 1 {
		t.Errorf("resized to %v wide, want 250", w)
	}
	drag("t/c\x00side", geom.Point{X: -2000})
	if w := ts.Rect("c").W; w != tileLeast {
		t.Errorf("resized to %v wide, want %v", w, tileLeast)
	}
	was := ts.Rect("b").H
	drag("t/b\x00below", geom.Point{Y: 40})
	if h := ts.Rect("b").H; abs(h-was-40) > 1 {
		t.Errorf("resized from %v to %v high, want 40 more", was, h)
	}
	ts.Focus("c")
	ts.Stack("d")
	if a, b := ts.Rect("c").H, ts.Rect("d").H; a != tileLeast || b != tileLeast {
		t.Errorf("%v and %v high in a row too low for two", a, b)
	}
	drag("t/d\x00below", geom.Point{Y: 100})
	drag("t/c\x00below", geom.Point{Y: 20})
	if a, b := ts.Rect("c").H, ts.Rect("d").H; abs(a-190) > 1 || abs(b-150) > 1 {
		t.Errorf("shared as %v and %v, want 190 and 150", a, b)
	}
	drag("t/c\x00below", geom.Point{Y: 500})
	if b := ts.Rect("d").H; abs(b-tileLeast) > 1 {
		t.Errorf("squeezed to %v", b)
	}
	h := ts.Rect("c").H
	drag("t/c\x00bar", geom.Point{X: 5}) // dropped where it was
	if ts.Rect("c").H != h {
		t.Error("a nudge changed the height")
	}
	f := r.Find("t/d\x00close").Frame()
	p := geom.Point{X: f.X + 5, Y: f.Y + 5}
	send(input.Event{Kind: input.MouseDown, Pos: p, Clicks: 1}, input.Event{Kind: input.MouseUp, Pos: p, Clicks: 1})
	want("b / c a")
}

func TestTilesKeys(t *testing.T) {
	ts := &Tiles{Width: 200, Height: 200, Gap: 10}
	ts.Open("a")
	ts.Open("b")
	r, _, send := tilesRoot(ts)
	const mods = input.Option | input.Command
	if r.FocusedKey() != "t/b" {
		t.Fatalf("%q has the focus", r.FocusedKey())
	}
	send(input.Event{Kind: input.KeyDown, Key: input.KeyArrowLeft, Mods: mods})
	if r.FocusedKey() != "t/a" {
		t.Errorf("%q has the focus after the arrow", r.FocusedKey())
	}
	send(input.Event{Kind: input.KeyDown, Key: input.KeyArrowRight, Mods: mods | input.Shift})
	if got := shape(ts); got != "b a" {
		t.Errorf("moved to %q", got)
	}
	r.Focus("t/b") // as by a click
	send(input.Event{Kind: input.MouseLeave})
	if ts.Focused() != "b" {
		t.Error("the tile with the keyboard focus is not the one focused")
	}
	send(input.Event{Kind: input.KeyDown, Key: '-', Mods: input.Command})
	if z := ts.Camera.Goal(); z != 0.8 {
		t.Errorf("zooming to %v", z)
	}
	if tree := r.AccessTree().String(); !strings.Contains(tree, "Close a") {
		t.Errorf("tiles not described in\n%s", tree)
	}
}

func TestTilesKeyboardFocus(t *testing.T) {
	ts := &Tiles{Width: 300, Height: 300}
	notes := map[string]*ui.TextField{}
	var search ui.TextField
	for _, id := range []string{"a", "b", "c"} {
		notes[id] = &ui.TextField{}
		ts.Open(id)
	}
	hide := false
	r := ui.NewRoot(func(cx *ui.Ctx) *ui.Node {
		n := ui.Col(TextInput{Field: &search}.Node(cx, "search"))
		if !hide {
			n.Add(ts.Node(cx, "t", func(id string) Tile {
				return Tile{Title: id, Body: TextArea{Field: notes[id]}.Node(cx, "note:"+id), Focus: "note:" + id}
			}).Grow(1))
		}
		return n
	})
	r.SetTheme(theme.Dark(theme.Fallback()))
	c := gfx.NewCanvas(400, 400, 1)
	r.Draw(c)
	send := func(evs ...input.Event) {
		for _, ev := range evs {
			r.Handle(ev)
			r.Draw(c)
		}
	}
	want := func(key, why string) {
		t.Helper()
		if got := r.FocusedKey(); got != key {
			t.Errorf("%q has the keyboard %s, want %q", got, why, key)
		}
	}
	settle := func() {
		for i := 0; i < 200 && (i < 2 || r.Animating()); i++ {
			time.Sleep(5 * time.Millisecond)
			r.Draw(c)
		}
		if r.Animating() {
			t.Error("never comes to rest")
		}
	}
	want("note:c", "at first")
	send(input.Event{Kind: input.KeyDown, Key: input.KeyArrowLeft, Mods: input.Option | input.Command})
	want("note:b", "after the shortcut in a field")
	settle()

	// The board and the handles leave the keyboard where it is.
	press := func(p geom.Point) {
		send(input.Event{Kind: input.MouseDown, Pos: p, Clicks: 1}, input.Event{Kind: input.MouseUp, Pos: p, Clicks: 1})
	}
	press(geom.Point{X: 200, Y: 395})
	want("note:b", "after a click beside the tiles")
	f := r.Find("t/b\x00side").Frame()
	press(geom.Point{X: f.X + 2, Y: f.Y + 50})
	want("note:b", "after a press on a handle")

	// Closing goes to the neighbour, which is brought into view.
	r.Focus("note:b")
	r.Draw(c)
	ts.Close("b")
	r.Draw(c)
	want("note:a", "after closing")
	settle()
	if f := r.Find("t/a").Frame(); f.X < 0 || f.MaxX() > 400 {
		t.Errorf("the tile gone to is at %v", f)
	}
	// But not if the keyboard is elsewhere.
	r.Focus("search")
	r.Draw(c)
	ts.Close("a")
	r.Draw(c)
	want("search", "after a tile closed by itself")

	// A drag that is cut short leaves nothing behind.
	b := r.Find("t/c\x00bar").Frame()
	p := geom.Point{X: b.X + 40, Y: b.Y + 5}
	send(input.Event{Kind: input.MouseDown, Pos: p, Clicks: 1}, input.Event{Kind: input.MouseMove, Pos: geom.Point{X: p.X + 50, Y: p.Y + 60}})
	hide = true
	r.Draw(c)
	send(input.Event{Kind: input.MouseUp, Pos: p, Clicks: 1})
	hide = false
	r.Draw(c)
	if ts.dragging() {
		t.Error("still being dragged")
	}
}

func TestTilesOverview(t *testing.T) {
	ts := &Tiles{Width: 700, Height: 500}
	ts.Open("a")
	ts.Open("b")
	r, c, _ := tilesRoot(ts)
	settle := func() float64 {
		for i := 0; i < 200 && (i < 2 || r.Animating()); i++ {
			time.Sleep(5 * time.Millisecond)
			r.Draw(c)
		}
		return ts.Camera.Zoom
	}
	ts.Overview()
	all := settle()
	if all >= 1 {
		t.Fatalf("overview at %v", all)
	}
	ts.Camera.ZoomTo(2)
	settle()
	ts.Overview()
	if z := settle(); z != all {
		t.Errorf("overview after zooming in is at %v, want %v", z, all)
	}
	ts.Overview()
	if z := settle(); z != 1 {
		t.Errorf("back to %v, want 1", z)
	}
}

// TestTilesRandom checks that nothing is lost or left empty, whatever is done.
func TestTilesRandom(t *testing.T) {
	rnd := rand.New(rand.NewPCG(3, 4))
	ts := &Tiles{Width: 200, Height: 200}
	r, c, _ := tilesRoot(ts)
	have := map[string]bool{}
	for i := range 3000 {
		id := strconv.Itoa(rnd.IntN(12))
		switch rnd.IntN(9) {
		case 0:
			ts.Open(id)
			have[id] = true
		case 1:
			ts.Stack(id)
			have[id] = true
		case 2:
			ts.OpenRow(id)
			have[id] = true
		case 3:
			ts.Close(id)
			delete(have, id)
		case 4, 5:
			ts.Move(Direction(rnd.IntN(4)))
		case 6:
			ts.Go(Direction(rnd.IntN(4)))
		case 7, 8:
			to, _ := ts.target(geom.Point{X: rnd.Float32()*2000 - 200, Y: rnd.Float32()*2000 - 200})
			ts.put(id, to)
		}
		ids := ts.IDs()
		slices.Sort(ids)
		if n := len(slices.Compact(ids)); n != len(have) || len(ts.IDs()) != n {
			t.Fatalf("step %d: have %v, want %v", i, ts.IDs(), have)
		}
		if len(have) > 0 != ts.Has(ts.Focused()) {
			t.Fatalf("step %d: %q has the focus of %v", i, ts.Focused(), ids)
		}
		ts.each(func(x *tileCell, r geom.Rect, _ tileSpot) {
			if !(r.W > 0 && r.H > 0) {
				t.Fatalf("step %d: %s at %v", i, x.id, r)
			}
		})
		if i%20 == 0 {
			r.Draw(c)
		}
	}
}
