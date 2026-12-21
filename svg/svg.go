// Package svg parses the subset of SVG used for icons and draws it onto a
// [gfx.Canvas].
//
// It understands paths, rectangles, circles, ellipses, lines, polylines and
// polygons, filled and stroked with solid colours or linear and radial
// gradients, with fill rules, opacity, and transforms. Clip paths, masks,
// filters, text and CSS stylesheets are ignored, and so are the focus and
// repeating of gradients.
package svg

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"math"
	"strconv"
	"strings"

	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
)

const maxRasters = 6

// Icon is a parsed SVG drawing. It keeps a few rasterized copies for the
// sizes and colours it was last drawn at. An Icon is not safe for concurrent
// use.
type Icon struct {
	vb      geom.Rect
	shapes  []shape
	mono    bool
	rasters []raster
}

// raster is the icon drawn w by h pixels in col, or the rw by rh pixels of
// that from (x, y) when it is much larger than the canvas.
type raster struct {
	w, h, x, y float64
	rw, rh     int
	col        gfx.Color
	pix        []byte
}

type paintKind uint8

const (
	paintNone paintKind = iota
	paintCurrent
	paintColor
	paintGradient
)

type paint struct {
	kind paintKind
	col  gfx.Color

	// For a gradient:
	id       string
	fallback paintKind // what to do without it; the colour is col
	grad     *gradient // found once the whole file is read
}

type seg struct {
	op  uint8
	pts [3]geom.Point
}

const (
	opMove uint8 = iota
	opLine
	opCubic
	opClose
)

type shape struct {
	segs    []seg
	fill    paint
	stroke  paint
	width   float32
	fillOp  float32
	strokeO float32
	evenOdd bool
	m       matrix    // from the shape's own coordinates to the icon's
	box     geom.Rect // around the shape in its own coordinates
}

type style struct {
	fill, stroke     paint
	width            float32
	opacity          float32
	fillOp, strokeOp float32
	evenOdd          bool
	m                matrix
}

type matrix [6]float32

var identity = matrix{1, 0, 0, 1, 0, 0}

func (m matrix) apply(p geom.Point) geom.Point {
	return geom.Point{X: m[0]*p.X + m[2]*p.Y + m[4], Y: m[1]*p.X + m[3]*p.Y + m[5]}
}

func (m matrix) mul(n matrix) matrix {
	return matrix{
		m[0]*n[0] + m[2]*n[1], m[1]*n[0] + m[3]*n[1],
		m[0]*n[2] + m[2]*n[3], m[1]*n[2] + m[3]*n[3],
		m[0]*n[4] + m[2]*n[5] + m[4], m[1]*n[4] + m[3]*n[5] + m[5],
	}
}

func (m matrix) scale() float32 {
	return float32(math.Sqrt(math.Abs(float64(m[0]*m[3] - m[1]*m[2]))))
}

// MustParse is [Parse] for SVG source known to be valid, such as an embedded
// icon. It panics on error.
func MustParse(s string) *Icon {
	ic, err := Parse([]byte(s))
	if err != nil {
		panic(err)
	}
	return ic
}

// Parse reads an SVG document. It needs a viewBox, or a width and height, on
// the root element.
func Parse(data []byte) (*Icon, error) {
	d := xml.NewDecoder(bytes.NewReader(data))
	ic := &Icon{mono: true}
	stack := []style{{fill: paint{kind: paintColor, col: gfx.Color{A: 255}}, width: 1, opacity: 1, fillOp: 1, strokeOp: 1, m: identity}}
	skip := 0
	seen := false
	gradients := map[string]*gradient{}
	var open *gradient
	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			// Gradients count wherever they are, though usually in defs.
			switch t.Name.Local {
			case "linearGradient", "radialGradient":
				open = &gradient{attrs: attrMap(t.Attr), radial: t.Name.Local == "radialGradient"}
				gradients[open.attrs["id"]] = open
			case "stop":
				if open != nil {
					open.addStop(attrMap(t.Attr))
				}
			}
			if skip > 0 {
				skip++
				continue
			}
			attrs := attrMap(t.Attr)
			st := inherit(stack[len(stack)-1], attrs)
			stack = append(stack, st)
			switch t.Name.Local {
			case "svg":
				if !seen {
					seen = true
					ic.vb = viewBox(attrs)
				}
			case "defs", "clipPath", "mask", "symbol", "title", "desc", "metadata", "style", "linearGradient", "radialGradient", "pattern":
				skip = 1
				stack = stack[:len(stack)-1]
			case "path":
				ic.add(st, parsePath(attrs["d"]))
			case "rect":
				ic.add(st, rectSegs(num(attrs, "x"), num(attrs, "y"), num(attrs, "width"), num(attrs, "height"), attrs))
			case "circle":
				r := num(attrs, "r")
				ic.add(st, ellipseSegs(num(attrs, "cx"), num(attrs, "cy"), r, r))
			case "ellipse":
				ic.add(st, ellipseSegs(num(attrs, "cx"), num(attrs, "cy"), num(attrs, "rx"), num(attrs, "ry")))
			case "line":
				ic.add(st, []seg{
					{op: opMove, pts: [3]geom.Point{{X: num(attrs, "x1"), Y: num(attrs, "y1")}}},
					{op: opLine, pts: [3]geom.Point{{X: num(attrs, "x2"), Y: num(attrs, "y2")}}},
				})
			case "polyline", "polygon":
				ic.add(st, polySegs(attrs["points"], t.Name.Local == "polygon"))
			}
		case xml.EndElement:
			if n := t.Name.Local; n == "linearGradient" || n == "radialGradient" {
				open = nil
			}
			if skip > 0 {
				skip--
				continue
			}
			if len(stack) > 1 {
				stack = stack[:len(stack)-1]
			}
		}
	}
	if !seen {
		return nil, errors.New("svg: no svg element")
	}
	if ic.vb.Empty() {
		return nil, errors.New("svg: missing viewBox or size")
	}
	for i := range ic.shapes {
		for _, p := range []*paint{&ic.shapes[i].fill, &ic.shapes[i].stroke} {
			if p.kind != paintGradient {
				continue
			}
			// Without its gradient a paint is its fallback colour, if any.
			if p.grad = resolve(gradients, p.id, ic.vb); p.grad == nil {
				p.kind = p.fallback
			}
		}
	}
	return ic, nil
}

func attrMap(as []xml.Attr) map[string]string {
	m := make(map[string]string, len(as))
	for _, a := range as {
		m[a.Name.Local] = strings.TrimSpace(a.Value)
	}
	if s, ok := m["style"]; ok {
		for _, kv := range strings.Split(s, ";") {
			k, v, ok := strings.Cut(kv, ":")
			if ok {
				m[strings.TrimSpace(k)] = strings.TrimSpace(v)
			}
		}
	}
	return m
}

func inherit(st style, a map[string]string) style {
	if v, ok := a["fill"]; ok {
		st.fill = parsePaint(v, st.fill)
	}
	if v, ok := a["stroke"]; ok {
		st.stroke = parsePaint(v, st.stroke)
	}
	if v, ok := a["stroke-width"]; ok {
		st.width = parseLen(v)
	}
	if v, ok := a["opacity"]; ok {
		st.opacity *= fraction(v, 1)
	}
	if v, ok := a["fill-opacity"]; ok {
		st.fillOp = fraction(v, 1)
	}
	if v, ok := a["stroke-opacity"]; ok {
		st.strokeOp = fraction(v, 1)
	}
	if v, ok := a["fill-rule"]; ok {
		switch v {
		case "evenodd":
			st.evenOdd = true
		case "nonzero":
			st.evenOdd = false
		}
	}
	if v, ok := a["transform"]; ok {
		st.m = st.m.mul(parseTransform(v))
	}
	return st
}

// bounds returns the box around the segments.
func bounds(segs []seg) geom.Rect {
	x0, y0 := float32(math.Inf(1)), float32(math.Inf(1))
	x1, y1 := -x0, -y0
	add := func(p geom.Point) {
		x0, y0, x1, y1 = min(x0, p.X), min(y0, p.Y), max(x1, p.X), max(y1, p.Y)
	}
	var at geom.Point
	for _, s := range segs {
		switch s.op {
		case opClose:
			continue
		case opCubic:
			// A curve reaches furthest where it turns back.
			for _, t := range append(turns(at.X, s.pts[0].X, s.pts[1].X, s.pts[2].X), turns(at.Y, s.pts[0].Y, s.pts[1].Y, s.pts[2].Y)...) {
				u := 1 - t
				a, b, c, d := u*u*u, 3*u*u*t, 3*u*t*t, t*t*t
				add(geom.Point{
					X: a*at.X + b*s.pts[0].X + c*s.pts[1].X + d*s.pts[2].X,
					Y: a*at.Y + b*s.pts[0].Y + c*s.pts[1].Y + d*s.pts[2].Y,
				})
			}
			at = s.pts[2]
		default:
			at = s.pts[0]
		}
		add(at)
	}
	return geom.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
}

// turns returns where along a cubic curve, between 0 and 1, one of its
// coordinates changes direction.
func turns(p0, p1, p2, p3 float32) []float32 {
	a, b, c := float64(p3-3*p2+3*p1-p0), float64(2*(p2-2*p1+p0)), float64(p1-p0)
	var out []float32
	add := func(t float64) {
		if t > 0 && t < 1 {
			out = append(out, float32(t))
		}
	}
	if math.Abs(a) < 1e-9 {
		add(-c / b)
		return out
	}
	if d := b*b - 4*a*c; d >= 0 {
		add((-b + math.Sqrt(d)) / (2 * a))
		add((-b - math.Sqrt(d)) / (2 * a))
	}
	return out
}

func (ic *Icon) add(st style, segs []seg) {
	if len(segs) == 0 {
		return
	}
	box := bounds(segs)
	for i := range segs {
		n := 1
		if segs[i].op == opCubic {
			n = 3
		}
		for k := range n {
			segs[i].pts[k] = st.m.apply(segs[i].pts[k])
		}
	}
	sh := shape{segs: segs, fill: st.fill, stroke: st.stroke, width: st.width * st.m.scale(), fillOp: st.fillOp * st.opacity, strokeO: st.strokeOp * st.opacity, evenOdd: st.evenOdd, m: st.m, box: box}
	if sh.width <= 0 {
		sh.stroke.kind = paintNone
	}
	if sh.fill.kind == paintNone && sh.stroke.kind == paintNone {
		return
	}
	if sh.fill.kind >= paintColor || sh.stroke.kind >= paintColor {
		ic.mono = false
	}
	ic.shapes = append(ic.shapes, sh)
}

func viewBox(a map[string]string) geom.Rect {
	if f := floats(a["viewBox"]); len(f) == 4 {
		return geom.Rect{X: f[0], Y: f[1], W: f[2], H: f[3]}
	}
	return geom.Rect{W: num(a, "width"), H: num(a, "height")}
}

func num(a map[string]string, k string) float32 { return parseLen(a[k]) }

func parseLen(s string) float32 {
	s = strings.TrimSuffix(strings.TrimSpace(s), "px")
	v, err := strconv.ParseFloat(s, 32)
	if err != nil {
		return 0
	}
	return float32(v)
}

func floats(s string) []float32 {
	var out []float32
	sc := scanner{s: s}
	for {
		v, ok := sc.number()
		if !ok {
			return out
		}
		out = append(out, v)
	}
}

// parseRGB parses rgb(r, g, b) and rgba(r, g, b, a), whose parts may be
// percentages and separated by commas, spaces or a slash.
func parseRGB(s string) (gfx.Color, bool) {
	_, s, _ = strings.Cut(s, "(")
	s, _, ok := strings.Cut(s, ")")
	parts := strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == '/' || r == ' ' })
	if !ok || len(parts) != 3 && len(parts) != 4 {
		return gfx.Color{}, false
	}
	var v [4]uint8
	v[3] = 255
	for i, p := range parts {
		f := parseLen(p)
		if strings.HasSuffix(p, "%") {
			f = fraction(p, 0) * 255
		} else if i == 3 {
			f *= 255
		}
		v[i] = uint8(min(max(f, 0), 255) + 0.5)
	}
	return gfx.Color{R: v[0], G: v[1], B: v[2], A: v[3]}, true
}

func parsePaint(s string, parent paint) paint {
	s = strings.TrimSpace(s)
	switch {
	case s == "none" || s == "transparent":
		return paint{kind: paintNone}
	case s == "currentColor":
		return paint{kind: paintCurrent}
	case s == "inherit":
		return parent
	case strings.HasPrefix(s, "url("):
		id, rest, ok := strings.Cut(s[4:], ")")
		if !ok {
			return parent
		}
		f := parsePaint(rest, paint{})
		return paint{kind: paintGradient, id: strings.TrimPrefix(strings.Trim(id, `"' `), "#"), fallback: f.kind, col: f.col}
	case strings.HasPrefix(s, "#"):
		h := s[1:]
		if len(h) == 3 || len(h) == 4 {
			long := make([]byte, 0, 8)
			for i := range len(h) {
				long = append(long, h[i], h[i])
			}
			h = string(long)
		}
		if len(h) == 6 {
			h += "ff"
		}
		v, err := strconv.ParseUint(h, 16, 32)
		if err != nil || len(h) != 8 {
			return parent
		}
		return paint{kind: paintColor, col: gfx.Hex(uint32(v >> 8)).WithAlpha(float32(v&0xFF) / 255)}
	case strings.HasPrefix(s, "rgb(") || strings.HasPrefix(s, "rgba("):
		if col, ok := parseRGB(s); ok {
			return paint{kind: paintColor, col: col}
		}
		return parent
	}
	if c, ok := named()[strings.ToLower(s)]; ok {
		return paint{kind: paintColor, col: c}
	}
	return parent
}

func parseTransform(s string) matrix {
	m := identity
	for s = strings.TrimSpace(s); s != ""; s = strings.TrimSpace(s) {
		open := strings.IndexByte(s, '(')
		end := strings.IndexByte(s, ')')
		if open < 0 || end < open {
			break
		}
		name := strings.TrimSpace(strings.Trim(s[:open], ", "))
		f := floats(s[open+1 : end])
		s = s[end+1:]
		var t matrix
		switch {
		case name == "matrix" && len(f) == 6:
			t = matrix{f[0], f[1], f[2], f[3], f[4], f[5]}
		case name == "translate" && len(f) >= 1:
			t = identity
			t[4] = f[0]
			if len(f) > 1 {
				t[5] = f[1]
			}
		case name == "scale" && len(f) >= 1:
			sy := f[0]
			if len(f) > 1 {
				sy = f[1]
			}
			t = matrix{f[0], 0, 0, sy, 0, 0}
		case name == "rotate" && len(f) >= 1:
			a := float64(f[0]) * math.Pi / 180
			cs, sn := float32(math.Cos(a)), float32(math.Sin(a))
			t = matrix{cs, sn, -sn, cs, 0, 0}
			if len(f) == 3 {
				t = matrix{1, 0, 0, 1, f[1], f[2]}.mul(t).mul(matrix{1, 0, 0, 1, -f[1], -f[2]})
			}
		default:
			continue
		}
		m = m.mul(t)
	}
	return m
}

func rectSegs(x, y, w, h float32, a map[string]string) []seg {
	if w <= 0 || h <= 0 {
		return nil
	}
	rx, okx := a["rx"]
	ry, oky := a["ry"]
	rxv, ryv := parseLen(rx), parseLen(ry)
	switch {
	case okx && !oky:
		ryv = rxv
	case oky && !okx:
		rxv = ryv
	}
	rxv, ryv = min(rxv, w/2), min(ryv, h/2)
	if rxv <= 0 || ryv <= 0 {
		return []seg{
			{op: opMove, pts: [3]geom.Point{{X: x, Y: y}}},
			{op: opLine, pts: [3]geom.Point{{X: x + w, Y: y}}},
			{op: opLine, pts: [3]geom.Point{{X: x + w, Y: y + h}}},
			{op: opLine, pts: [3]geom.Point{{X: x, Y: y + h}}},
			{op: opClose},
		}
	}
	const k = 0.5522848
	kx, ky := rxv*k, ryv*k
	p := func(px, py float32) geom.Point { return geom.Point{X: px, Y: py} }
	return []seg{
		{op: opMove, pts: [3]geom.Point{p(x+rxv, y)}},
		{op: opLine, pts: [3]geom.Point{p(x+w-rxv, y)}},
		{op: opCubic, pts: [3]geom.Point{p(x+w-rxv+kx, y), p(x+w, y+ryv-ky), p(x+w, y+ryv)}},
		{op: opLine, pts: [3]geom.Point{p(x+w, y+h-ryv)}},
		{op: opCubic, pts: [3]geom.Point{p(x+w, y+h-ryv+ky), p(x+w-rxv+kx, y+h), p(x+w-rxv, y+h)}},
		{op: opLine, pts: [3]geom.Point{p(x+rxv, y+h)}},
		{op: opCubic, pts: [3]geom.Point{p(x+rxv-kx, y+h), p(x, y+h-ryv+ky), p(x, y+h-ryv)}},
		{op: opLine, pts: [3]geom.Point{p(x, y+ryv)}},
		{op: opCubic, pts: [3]geom.Point{p(x, y+ryv-ky), p(x+rxv-kx, y), p(x+rxv, y)}},
		{op: opClose},
	}
}

func ellipseSegs(cx, cy, rx, ry float32) []seg {
	if rx <= 0 || ry <= 0 {
		return nil
	}
	const k = 0.5522848
	kx, ky := rx*k, ry*k
	p := func(px, py float32) geom.Point { return geom.Point{X: px, Y: py} }
	return []seg{
		{op: opMove, pts: [3]geom.Point{p(cx+rx, cy)}},
		{op: opCubic, pts: [3]geom.Point{p(cx+rx, cy+ky), p(cx+kx, cy+ry), p(cx, cy+ry)}},
		{op: opCubic, pts: [3]geom.Point{p(cx-kx, cy+ry), p(cx-rx, cy+ky), p(cx-rx, cy)}},
		{op: opCubic, pts: [3]geom.Point{p(cx-rx, cy-ky), p(cx-kx, cy-ry), p(cx, cy-ry)}},
		{op: opCubic, pts: [3]geom.Point{p(cx+kx, cy-ry), p(cx+rx, cy-ky), p(cx+rx, cy)}},
		{op: opClose},
	}
}

func polySegs(s string, closed bool) []seg {
	f := floats(s)
	var out []seg
	for i := 0; i+1 < len(f); i += 2 {
		op := opLine
		if i == 0 {
			op = opMove
		}
		out = append(out, seg{op: op, pts: [3]geom.Point{{X: f[i], Y: f[i+1]}}})
	}
	if closed && len(out) > 0 {
		out = append(out, seg{op: opClose})
	}
	return out
}

// Draw scales the icon to fit r, keeping its aspect ratio and centring it.
// Shapes painted with currentColor take col, so an icon drawn entirely in
// currentColor matches the text around it. Shapes with explicit colours,
// including the default black fill, keep them.
func (ic *Icon) Draw(c *gfx.Canvas, r geom.Rect, col gfx.Color) {
	if r.Empty() || len(ic.shapes) == 0 {
		return
	}
	// The icon's edges in pixels, in float64 so that a huge or far-off one
	// neither overflows nor loses its place.
	x := math.Round(float64(r.X * c.Scale))
	y := math.Round(float64(r.Y * c.Scale))
	w := math.Round(float64(r.MaxX()*c.Scale)) - x
	h := math.Round(float64(r.MaxY()*c.Scale)) - y
	if !(w >= 1 && h >= 1) {
		return
	}
	cl := c.ClipRect()
	cx0, cy0 := math.Round(float64(cl.X*c.Scale)), math.Round(float64(cl.Y*c.Scale))
	cx1, cy1 := math.Round(float64(cl.MaxX()*c.Scale)), math.Round(float64(cl.MaxY()*c.Scale))
	x0, y0 := max(x, cx0), max(y, cy0)
	x1, y1 := min(x+w, cx1), min(y+h, cy1)
	if !(x0 < x1 && y0 < y1) {
		return
	}
	// Rasterize the whole icon unless it is much bigger than the canvas; then
	// only the part inside the clip.
	rx, ry, rw, rh := 0.0, 0.0, int(w), int(h)
	ox, oy := int(x), int(y)
	if w*h > 2*float64(c.Width*c.Height) {
		rx, ry, rw, rh = x0-x, y0-y, int(x1-x0), int(y1-y0)
		ox, oy = int(x0), int(y0)
	}
	rs := ic.raster(w, h, rx, ry, rw, rh, col)
	if ic.mono {
		c.BlendMask(rs.pix, rw, rh, rw, ox, oy, col)
		return
	}
	c.BlendImage(&gfx.Canvas{Pix: rs.pix, Width: rw, Height: rh, Stride: rw * 4, Scale: 1}, ox, oy)
}

func (ic *Icon) raster(w, h, x, y float64, rw, rh int, col gfx.Color) *raster {
	if ic.mono {
		col = gfx.Color{}
	}
	for i := range ic.rasters {
		if r := &ic.rasters[i]; r.w == w && r.h == h && r.x == x && r.y == y && r.rw == rw && r.rh == rh && r.col == col {
			return r
		}
	}
	c := gfx.NewCanvas(rw, rh, 1)
	s := min(w/float64(ic.vb.W), h/float64(ic.vb.H))
	ox := (w-float64(ic.vb.W)*s)/2 - x
	oy := (h-float64(ic.vb.H)*s)/2 - y
	tr := func(p geom.Point) geom.Point {
		return geom.Point{
			X: float32((float64(p.X)-float64(ic.vb.X))*s + ox),
			Y: float32((float64(p.Y)-float64(ic.vb.Y))*s + oy),
		}
	}
	white := gfx.Color{R: 255, G: 255, B: 255, A: 255}
	pick := func(p paint, op float32) gfx.Color {
		var out gfx.Color
		switch {
		case ic.mono:
			out = white
		case p.kind == paintCurrent:
			out = col
		default:
			out = p.col
		}
		return out.WithAlpha(float32(out.A) / 255 * op)
	}
	for _, sh := range ic.shapes {
		p := gfx.Path{EvenOdd: sh.evenOdd}
		for _, sg := range sh.segs {
			switch sg.op {
			case opMove:
				q := tr(sg.pts[0])
				p.MoveTo(q.X, q.Y)
			case opLine:
				q := tr(sg.pts[0])
				p.LineTo(q.X, q.Y)
			case opCubic:
				a, b, q := tr(sg.pts[0]), tr(sg.pts[1]), tr(sg.pts[2])
				p.CubeTo(a.X, a.Y, b.X, b.Y, q.X, q.Y)
			case opClose:
				p.Close()
			}
		}
		paint := func(p paint, op float32, draw func(c *gfx.Canvas, col gfx.Color)) {
			switch p.kind {
			case paintNone:
			case paintGradient:
				mask := gfx.NewCanvas(rw, rh, 1)
				draw(mask, white.WithAlpha(op))
				o := tr(geom.Point{})
				p.grad.shade(c, mask, matrix{float32(s), 0, 0, float32(s), o.X, o.Y}.mul(sh.m), sh.box, col)
			default:
				draw(c, pick(p, op))
			}
		}
		paint(sh.fill, sh.fillOp, func(c *gfx.Canvas, col gfx.Color) { c.FillPath(&p, col) })
		paint(sh.stroke, sh.strokeO, func(c *gfx.Canvas, col gfx.Color) { c.StrokePath(&p, sh.width*float32(s), col) })
	}
	pix := c.Pix
	if ic.mono {
		pix = make([]byte, rw*rh)
		for i := range pix {
			pix[i] = c.Pix[i*4+3]
		}
	}
	if len(ic.rasters) == maxRasters {
		ic.rasters = ic.rasters[1:]
	}
	ic.rasters = append(ic.rasters, raster{w: w, h: h, x: x, y: y, rw: rw, rh: rh, col: col, pix: pix})
	return &ic.rasters[len(ic.rasters)-1]
}
