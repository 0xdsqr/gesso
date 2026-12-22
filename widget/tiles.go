package widget

import (
	"slices"
	"time"

	"github.com/0xdsqr/gesso/access"
	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/input"
	"github.com/0xdsqr/gesso/ui"
)

const (
	tilesGap   = 12
	tileW      = 520
	tileH      = 440
	tileLeast  = 120
	tileBar    = 34
	tileGlide  = 180 * time.Millisecond
	tileSlop   = 4
	tileHandle = 10
)

// Direction is a way to go from one tile to another.
type Direction uint8

// The directions of the arrow keys.
const (
	Left Direction = iota
	Right
	Up
	Down
)

// Tiles arranges panels the way a tiling window manager does its windows, on a
// [ui.Board] that has no edges: in rows of columns, each column with one tile
// or several that share its height. A tile keeps its size when others come and
// go, and the view moves to the one that has the focus.
//
// Tiles are known by an id of the program's choosing. Keep one Tiles for as
// long as the board lives, and change it at any time. The zero value is empty
// and ready to use.
type Tiles struct {
	// Camera is what part of the board is in view.
	Camera ui.Camera
	// Width and Height are the size of a new tile that has a column of its own,
	// in points. Zero means 520 and 440.
	Width, Height float32
	// Gap is the space between tiles. Zero means 12 points.
	Gap float32

	rows  []*tileRow
	focus string
	enter bool // the keyboard is to go to the tile with the focus
	still bool // and the view stays where it is
	all   bool // the view was made to show everything
	drag  tileDrag
	// cx and key are those of the last Node.
	cx  *ui.Ctx
	key string
}

type tileRow struct {
	h    float32
	cols []*tileCol
}

type tileCol struct {
	w     float32
	tiles []*tileCell
}

type tileCell struct {
	id    string
	share float32 // of the column's height, next to those of the others
}

// tileDrag is a tile being moved, or a handle, by the pointer. It is over when
// the node with key is no longer pressed.
type tileDrag struct {
	key    string
	from   geom.Point // where on the board the pointer went down
	id     string     // the tile, if it is not a handle
	was    geom.Rect  // where the tile was then
	at     geom.Rect  // where it is shown
	moving bool
	resize func(by geom.Point) // if it is a handle
}

// Tile is what a tile of [Tiles] shows.
type Tile struct {
	// Title is shown in the bar at the top, which also moves the tile.
	Title string
	// Body is the content. It gets all of the tile below the bar.
	Body *ui.Node
	// Focus is the key of what in the body takes the keyboard when the tile is
	// gone to. Empty means the tile itself.
	Focus string
	// OnClose, if set, adds a close button. It is up to the function to call
	// [Tiles.Close].
	OnClose func()
}

// tileSpot is a place in the arrangement.
type tileSpot struct{ row, col, at int }

func (t *Tiles) find(id string) (tileSpot, bool) {
	for i, r := range t.rows {
		for j, c := range r.cols {
			for k, x := range c.tiles {
				if x.id == id {
					return tileSpot{i, j, k}, true
				}
			}
		}
	}
	return tileSpot{}, false
}

// Has reports whether there is a tile with id.
func (t *Tiles) Has(id string) bool { _, ok := t.find(id); return ok }

// IDs returns the tiles from the first row to the last, in each from left to
// right and top to bottom.
func (t *Tiles) IDs() []string {
	var ids []string
	for _, r := range t.rows {
		for _, c := range r.cols {
			for _, x := range c.tiles {
				ids = append(ids, x.id)
			}
		}
	}
	return ids
}

// Focused returns the tile that has the focus, or "" if there are none. It is
// the one the keyboard goes to while the keyboard is with the tiles.
func (t *Tiles) Focused() string { return t.focus }

// Focus gives the focus to the tile with id and brings it into view.
func (t *Tiles) Focus(id string) {
	if t.Has(id) {
		t.focus, t.enter, t.still, t.all = id, true, false, false
	}
}

// Open adds a tile in a new column to the right of the one with the focus, and
// goes to it. If there is a tile with id already, it only goes to it.
func (t *Tiles) Open(id string) {
	if !t.Has(id) {
		at, ok := t.find(t.focus)
		if !ok {
			t.OpenRow(id)
			return
		}
		r := t.rows[at.row]
		r.cols = slices.Insert(r.cols, at.col+1, t.column(id))
	}
	t.Focus(id)
}

// Stack adds a tile below the one with the focus, in the same column, and goes
// to it. If there is a tile with id already, it only goes to it.
func (t *Tiles) Stack(id string) {
	if !t.Has(id) {
		at, ok := t.find(t.focus)
		if !ok {
			t.OpenRow(id)
			return
		}
		t.insert(t.rows[at.row], t.rows[at.row].cols[at.col], at.at+1, id)
	}
	t.Focus(id)
}

// OpenRow adds a tile in a new row below the one with the focus, and goes to
// it. If there is a tile with id already, it only goes to it.
func (t *Tiles) OpenRow(id string) {
	if !t.Has(id) {
		i := len(t.rows)
		if at, ok := t.find(t.focus); ok {
			i = at.row + 1
		}
		t.rows = slices.Insert(t.rows, i, t.row(t.column(id)))
	}
	t.Focus(id)
}

func (t *Tiles) column(id string) *tileCol {
	return &tileCol{w: orElse(t.Width, tileW), tiles: []*tileCell{{id, 1}}}
}

func (t *Tiles) row(c *tileCol) *tileRow {
	return &tileRow{h: orElse(t.Height, tileH), cols: []*tileCol{c}}
}

func (t *Tiles) gap() float32 { return orElse(t.Gap, tilesGap) }

func orElse(v, other float32) float32 {
	if v > 0 {
		return v
	}
	return other
}

// insert adds a tile to c, a column of r, that takes as much of it as the others
// do on average. The row gets higher if there is too little for all.
func (t *Tiles) insert(r *tileRow, c *tileCol, at int, id string) {
	c.tiles = slices.Insert(c.tiles, at, &tileCell{id, c.shares() / float32(len(c.tiles))})
	r.h = max(r.h, t.least(r))
}

// least returns the least height of r, with room for all tiles of any column.
func (t *Tiles) least(r *tileRow) float32 {
	n := 1
	for _, c := range r.cols {
		n = max(n, len(c.tiles))
	}
	return (tileLeast+t.gap())*float32(n) - t.gap()
}

func (c *tileCol) shares() float32 {
	var sum float32
	for _, x := range c.tiles {
		sum += x.share
	}
	return sum
}

// Close takes the tile with id away. If it had the focus, the one beside it
// gets it.
func (t *Tiles) Close(id string) {
	at, ok := t.find(id)
	if !ok {
		return
	}
	if t.focus == id {
		c := t.rows[at.row].cols[at.col]
		next := ""
		switch {
		case at.at+1 < len(c.tiles):
			next = c.tiles[at.at+1].id
		case at.at > 0:
			next = c.tiles[at.at-1].id
		default:
			for _, d := range [...]Direction{Left, Right, Up, Down} {
				if next = t.beside(id, d); next != "" {
					break
				}
			}
		}
		t.focus = next
		// If the keyboard is elsewhere, it stays there.
		t.enter, t.still = next != "" && t.cx != nil && t.cx.FocusWithin(t.key), false
	}
	t.remove(t.rows[at.row].cols[at.col].tiles[at.at])
}

// remove takes x out, and the column and row it was in if they have no other.
func (t *Tiles) remove(x *tileCell) {
	t.rows = slices.DeleteFunc(t.rows, func(r *tileRow) bool {
		r.cols = slices.DeleteFunc(r.cols, func(c *tileCol) bool {
			c.tiles = slices.DeleteFunc(c.tiles, func(o *tileCell) bool { return o == x })
			return len(c.tiles) == 0
		})
		return len(r.cols) == 0
	})
}

// Rect returns where the tile with id is on the board, or an empty rectangle.
func (t *Tiles) Rect(id string) geom.Rect {
	var out geom.Rect
	t.each(func(x *tileCell, r geom.Rect, _ tileSpot) {
		if x.id == id {
			out = r
		}
	})
	return out
}

// Bounds returns the part of the board that has tiles.
func (t *Tiles) Bounds() geom.Rect {
	var out geom.Rect
	t.each(func(_ *tileCell, r geom.Rect, _ tileSpot) {
		out.W, out.H = max(out.W, r.MaxX()), max(out.H, r.MaxY())
	})
	return out
}

func (t *Tiles) each(fn func(x *tileCell, r geom.Rect, at tileSpot)) {
	gap := t.gap()
	var y float32
	for i, row := range t.rows {
		var x float32
		for j, col := range row.cols {
			free, sum, top := row.h-gap*float32(len(col.tiles)-1), col.shares(), y
			for k, cell := range col.tiles {
				h := max(free*cell.share/sum, 0)
				fn(cell, geom.Rect{X: x, Y: top, W: col.w, H: h}, tileSpot{i, j, k})
				top += h + gap
			}
			x += col.w + gap
		}
		y += row.h + gap
	}
}

// beside returns the tile next to the one with id, or "".
func (t *Tiles) beside(id string, d Direction) string {
	at, ok := t.find(id)
	if !ok {
		return ""
	}
	from := t.Rect(id)
	row := at.row
	switch d {
	case Up, Down:
		step := 1
		if d == Up {
			step = -1
		}
		c := t.rows[at.row].cols[at.col]
		if i := at.at + step; i >= 0 && i < len(c.tiles) {
			return c.tiles[i].id
		}
		if row += step; row < 0 || row >= len(t.rows) {
			return ""
		}
	}
	// The nearest there is that way: in the next column, or the next row.
	best, near := "", float32(0)
	t.each(func(x *tileCell, r geom.Rect, p tileSpot) {
		if p.row != row {
			return
		}
		away := abs(r.Y + r.H/2 - from.Y - from.H/2)
		switch d {
		case Left, Right:
			if d == Left && p.col != at.col-1 || d == Right && p.col != at.col+1 {
				return
			}
		case Up, Down:
			col := t.rows[row].cols[p.col]
			if d == Up && p.at != len(col.tiles)-1 || d == Down && p.at != 0 {
				return
			}
			away = abs(r.X + r.W/2 - from.X - from.W/2)
		}
		if best == "" || away < near {
			best, near = x.id, away
		}
	})
	return best
}

// Go moves the focus to the next tile in a direction, and reports whether there
// is one.
func (t *Tiles) Go(d Direction) bool {
	id := t.beside(t.focus, d)
	t.Focus(id)
	return id != ""
}

// Move moves the tile with the focus. To the left or right it leaves the column
// it shares, or changes places with the next column if it has one to itself. Up
// or down it changes places in its column, or goes on to the next row, which is
// made if there is none.
func (t *Tiles) Move(d Direction) {
	at, ok := t.find(t.focus)
	if !ok {
		return
	}
	r := t.rows[at.row]
	c := r.cols[at.col]
	switch d {
	case Left, Right:
		to := at.col + 1
		if d == Left {
			to = at.col - 1
		}
		switch {
		case len(c.tiles) > 1:
			t.put(t.focus, tilePlace{row: r, at: max(at.col, to)})
		case to >= 0 && to < len(r.cols):
			r.cols[at.col], r.cols[to] = r.cols[to], r.cols[at.col]
		}
	case Up, Down:
		to, row := at.at+1, at.row+1
		if d == Up {
			to, row = at.at-1, at.row-1
		}
		switch {
		case to >= 0 && to < len(c.tiles):
			c.tiles[at.at], c.tiles[to] = c.tiles[to], c.tiles[at.at]
		case row >= 0 && row < len(t.rows):
			x, i := t.Rect(t.focus), 0
			var left float32
			for _, o := range t.rows[row].cols {
				if left+o.w/2 < x.X+x.W/2 {
					i++
				}
				left += o.w + t.gap()
			}
			t.put(t.focus, tilePlace{row: t.rows[row], at: i})
		case len(r.cols) > 1 || len(c.tiles) > 1:
			t.put(t.focus, tilePlace{at: max(row, 0)})
		}
	}
	t.Focus(t.focus)
}

// tilePlace is where a tile can be put: at a place in col, a column of row, in a
// column of its own at a place in row, or in a row of its own at a place on the
// board.
type tilePlace struct {
	row *tileRow
	col *tileCol
	at  int
}

// put moves the tile with id.
func (t *Tiles) put(id string, to tilePlace) {
	at, ok := t.find(id)
	if !ok {
		return
	}
	row := t.rows[at.row]
	from := row.cols[at.col]
	cell := from.tiles[at.at]
	alone := len(from.tiles) == 1
	switch { // it stays where it is
	case to.col == from && (to.at == at.at || to.at == at.at+1),
		to.col == nil && to.row == row && alone && (to.at == at.col || to.at == at.col+1),
		to.col == nil && to.row == nil && alone && len(row.cols) == 1 && (to.at == at.row || to.at == at.row+1):
		return
	}
	own := &tileCol{w: from.w, tiles: []*tileCell{{id, 1}}}
	switch {
	case to.col != nil:
		t.insert(to.row, to.col, to.at, id)
	case to.row != nil:
		to.row.cols = slices.Insert(to.row.cols, to.at, own)
	default:
		r := t.row(own)
		r.h = row.h
		t.rows = slices.Insert(t.rows, to.at, r)
	}
	t.remove(cell)
}

// Overview shows all tiles at once, or goes back to the one with the focus if
// they are shown already.
func (t *Tiles) Overview() {
	if len(t.rows) == 0 {
		return
	}
	b, v := t.Bounds(), t.Camera.View()
	if t.all && (t.Camera.Moving() || v.Intersect(b) == b) {
		t.all = false
		t.Camera.Show(t.Rect(t.focus), 0)
		return
	}
	t.all = true
	t.Camera.Show(b, 0)
}

// Node returns the board with its tiles, asking tile what each shows. Give it a
// size, such as with [ui.Node.Grow].
//
// While the focus is in it, the arrow keys with Option and Command go to the
// next tile, with Shift too they move the tile, Option Command Return shows all
// tiles and goes back, and Command with plus, minus and 0 zooms. A tile is also
// moved by its title and resized by the space beside and below it.
func (t *Tiles) Node(cx *ui.Ctx, key string, tile func(id string) Tile) *ui.Node {
	c := cx.Theme().Color
	switch {
	case t.enter:
	case t.focus == "" || !cx.FocusWithin(key+"/"+t.focus):
		for _, id := range t.IDs() {
			if cx.FocusWithin(key + "/" + id) {
				t.focus = id
				break
			}
		}
	}
	if t.dragging() && (!cx.Pressed(t.drag.key) || t.drag.id != "" && !t.Has(t.drag.id)) {
		t.drag = tileDrag{}
	}
	t.cx, t.key = cx, key
	n := ui.Board(&t.Camera).Key(key).KeepFocus().Grid(32, c.Divider).Access(access.Info{Role: access.Group})
	var lifted *ui.Node
	t.each(func(x *tileCell, r geom.Rect, at tileSpot) {
		k := key + "/" + x.id
		what := tile(x.id)
		if t.enter && x.id == t.focus {
			t.enter = false
			if !t.all && !t.still {
				t.Camera.Reveal(r)
			}
			focus := what.Focus
			if focus == "" {
				focus = k
			}
			cx.Focus(focus)
		}
		shown := r
		if t.drag.moving && t.drag.id == x.id {
			shown = t.drag.at
		}
		if !t.dragging() || t.drag.moving && t.drag.id != x.id {
			shown.X = cx.Animate(k+"\x00x", shown.X, tileGlide)
			shown.Y = cx.Animate(k+"\x00y", shown.Y, tileGlide)
			shown.W = cx.Animate(k+"\x00w", shown.W, tileGlide)
			shown.H = cx.Animate(k+"\x00h", shown.H, tileGlide)
		} else { // follow the pointer
			cx.Animate(k+"\x00x", shown.X, 0)
			cx.Animate(k+"\x00y", shown.Y, 0)
			cx.Animate(k+"\x00w", shown.W, 0)
			cx.Animate(k+"\x00h", shown.H, 0)
		}
		p := t.panel(cx, k, x.id, what).W(shown.W).H(shown.H).At(shown.X, shown.Y)
		if t.drag.moving && t.drag.id == x.id {
			lifted = p
		} else {
			n.Add(p)
		}
		n.Add(t.handles(k, r, at)...)
	})
	if lifted != nil {
		_, mark := t.target(t.drag.pointer())
		n.Add(ui.Col().W(mark.W).H(mark.H).At(mark.X, mark.Y).Radius(2).Bg(c.Accent), lifted)
	}
	return t.shortcuts(n)
}

// dragging reports whether the pointer has hold of something.
func (t *Tiles) dragging() bool { return t.drag.key != "" }

// panel returns the tile itself.
func (t *Tiles) panel(cx *ui.Ctx, key, id string, what Tile) *ui.Node {
	th := cx.Theme()
	c := th.Color
	name, line := c.TextMuted, c.Border
	if id == t.focus {
		name, line = c.Text, c.Accent
	}
	bar := ui.Row(ui.Label(what.Title, th.Type.Strong, name).Grow(1)).Key(key + "\x00bar").H(tileBar).
		Pad(geom.Insets{Left: th.Space.M, Right: th.Space.XS}).Gap(th.Space.S).Align(ui.Center)
	bar.KeepFocus().OnPointer(func(ev input.Event, _ geom.Rect) { t.dragTile(key+"\x00bar", id, ev) })
	if what.OnClose != nil {
		k := key + "\x00close"
		col := c.TextSubtle
		if cx.Hovered(k) {
			col = c.Text
		}
		bar.Add(ui.Row(ui.Draw(func(cv *gfx.Canvas, r geom.Rect) { crossIcon(cv, r, col) }).W(12).H(12).Version(ui.MixColor(1, col))).
			Key(k).W(24).H(24).Pad(geom.All(6)).Radius(th.Radius.S).OnClick(what.OnClose).AccessLabel("Close " + what.Title))
	}
	body := ui.Col().Grow(1).Clip()
	if what.Body != nil {
		body.Add(what.Body.Grow(1))
	}
	return ui.Col(bar, ui.Col().H(1).Bg(c.Divider), body).Key(key).Bg(c.Surface).Radius(th.Radius.L).Border(1, line).
		Shadow(c.Shadow, 12, 3).Clip().Focusable().OnPointer(func(input.Event, geom.Rect) {}). // or the board would take the press
		Access(access.Info{Role: access.Group, Label: what.Title})
}

func crossIcon(c *gfx.Canvas, r geom.Rect, col gfx.Color) {
	var p gfx.Path
	p.MoveTo(r.X+r.W*0.2, r.Y+r.H*0.2)
	p.LineTo(r.X+r.W*0.8, r.Y+r.H*0.8)
	p.MoveTo(r.X+r.W*0.8, r.Y+r.H*0.2)
	p.LineTo(r.X+r.W*0.2, r.Y+r.H*0.8)
	c.StrokePath(&p, 1.4, col)
}

// dragTile moves the tile with id by its title, the node with key.
func (t *Tiles) dragTile(key, id string, ev input.Event) {
	at := t.Camera.OnBoard(ev.Pos)
	d := &t.drag
	switch ev.Kind {
	case input.MouseDown:
		r := t.Rect(id)
		*d = tileDrag{key: key, id: id, from: at, was: r, at: r}
		if t.focus != id || !t.cx.FocusWithin(t.key+"/"+id) {
			t.focus, t.enter, t.still = id, true, true
		}
	case input.MouseMove:
		if d.id != id {
			return
		}
		dx, dy := at.X-d.from.X, at.Y-d.from.Y
		if !d.moving && max(abs(dx), abs(dy)) < tileSlop {
			return
		}
		d.moving = true
		d.at.X, d.at.Y = d.was.X+dx, d.was.Y+dy
	case input.MouseUp:
		if d.moving {
			to, _ := t.target(d.pointer())
			t.put(id, to)
		}
		*d = tileDrag{}
	}
}

// pointer returns the middle of the title of the tile being moved, which says
// where it goes.
func (d tileDrag) pointer() geom.Point {
	return geom.Point{X: d.at.X + d.at.W/2, Y: d.at.Y + tileBar/2}
}

// target returns where a tile dropped at p goes, and the rectangle to show for
// it. In the middle of a column it goes into that, near its sides between it
// and the next, and beyond the first and last rows into a new one.
func (t *Tiles) target(p geom.Point) (tilePlace, geom.Rect) {
	const thick = 4
	gap := t.gap()
	b := t.Bounds()
	if p.Y < -gap {
		return tilePlace{at: 0}, geom.Rect{Y: -(gap + thick) / 2, W: b.W, H: thick}
	}
	var y float32
	for _, r := range t.rows {
		if p.Y >= y+r.h+gap {
			y += r.h + gap
			continue
		}
		var x float32
		for j, c := range r.cols {
			switch {
			case p.X < x+c.w/4:
				return tilePlace{row: r, at: j}, geom.Rect{X: x - (gap+thick)/2, Y: y, W: thick, H: r.h}
			case p.X < x+c.w*3/4:
				top, free, sum := y, r.h-gap*float32(len(c.tiles)-1), c.shares()
				for k, o := range c.tiles {
					h := free * o.share / sum
					if p.Y < top+h/2 {
						return tilePlace{row: r, col: c, at: k}, geom.Rect{X: x, Y: top - (gap+thick)/2, W: c.w, H: thick}
					}
					top += h + gap
				}
				return tilePlace{row: r, col: c, at: len(c.tiles)}, geom.Rect{X: x, Y: top - (gap+thick)/2, W: c.w, H: thick}
			}
			x += c.w + gap
		}
		return tilePlace{row: r, at: len(r.cols)}, geom.Rect{X: x - (gap+thick)/2, Y: y, W: thick, H: r.h}
	}
	return tilePlace{at: len(t.rows)}, geom.Rect{Y: y - (gap+thick)/2, W: b.W, H: thick}
}

// handles returns what resizes a tile at r: the space to the right of its
// column, and the space below it.
func (t *Tiles) handles(key string, r geom.Rect, at tileSpot) []*ui.Node {
	row := t.rows[at.row]
	col := row.cols[at.col]
	wide := max(t.gap(), tileHandle)
	mid := t.gap() / 2
	handle := func(k string, cur input.Cursor, start func() func(by geom.Point)) *ui.Node {
		return ui.Col().Key(k).Cursor(cur).KeepFocus().OnPointer(func(ev input.Event, _ geom.Rect) {
			p := t.Camera.OnBoard(ev.Pos)
			switch ev.Kind {
			case input.MouseDown:
				t.drag = tileDrag{key: k, from: p, resize: start()}
			case input.MouseMove:
				if t.drag.resize != nil {
					t.drag.resize(geom.Point{X: p.X - t.drag.from.X, Y: p.Y - t.drag.from.Y})
				}
			case input.MouseUp:
				t.drag = tileDrag{}
			}
		}).Access(access.Info{Role: access.Hidden})
	}
	below := handle(key+"\x00below", input.CursorResizeY, func() func(geom.Point) {
		if at.at+1 >= len(col.tiles) {
			was := row.h
			return func(by geom.Point) { row.h = max(was+by.Y, t.least(row)) }
		}
		a, b := col.tiles[at.at], col.tiles[at.at+1]
		was, both := a.share, a.share+b.share
		points := (row.h - t.gap()*float32(len(col.tiles)-1)) / col.shares() // to a share
		least := min(tileLeast/points, both/2)
		return func(by geom.Point) {
			a.share = clamp(was+by.Y/points, least, both-least)
			b.share = both - a.share
		}
	}).W(r.W).H(wide).At(r.X, r.MaxY()+mid-wide/2)
	if at.at > 0 {
		return []*ui.Node{below}
	}
	side := handle(key+"\x00side", input.CursorResizeX, func() func(geom.Point) {
		was := col.w
		return func(by geom.Point) { col.w = max(was+by.X, tileLeast) }
	}).W(wide).H(row.h).At(r.MaxX()+mid-wide/2, r.Y)
	return []*ui.Node{below, side}
}

func (t *Tiles) shortcuts(n *ui.Node) *ui.Node {
	const mods = input.Option | input.Command
	for i, k := range [...]input.Key{input.KeyArrowLeft, input.KeyArrowRight, input.KeyArrowUp, input.KeyArrowDown} {
		d := Direction(i)
		n.Shortcut(k, mods, func() { t.Go(d) })
		n.Shortcut(k, mods|input.Shift, func() { t.Move(d) })
	}
	n.Shortcut(input.KeyEnter, mods, t.Overview)
	zoom := func(by float64) func() { return func() { t.Camera.ZoomTo(t.Camera.Goal() * by) } }
	n.Shortcut('=', input.Command, zoom(1.25))
	n.Shortcut('=', input.Command|input.Shift, zoom(1.25))
	n.Shortcut('+', input.Command|input.Shift, zoom(1.25))
	n.Shortcut('-', input.Command, zoom(0.8))
	n.Shortcut('0', input.Command, func() { t.Camera.ZoomTo(1) })
	return n
}
