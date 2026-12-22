package svg

import (
	"math"
	"slices"
	"strings"

	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
)

// gradient is a linearGradient, from a to b, or a radialGradient, around a
// with radius r.
type gradient struct {
	attrs  map[string]string
	radial bool
	stops  []stop

	// Set by resolve.
	a, b      geom.Point
	r         float32
	userSpace bool // in the shape's coordinates, not fractions of its box
	m         matrix
}

type stop struct {
	at      float32
	col     [4]float32 // not premultiplied, 0 to 255
	current bool       // the icon's colour, with the alpha in col
}

func (g *gradient) addStop(a map[string]string) {
	s := stop{col: [4]float32{3: 255}, at: min(max(fraction(a["offset"], 0), 0), 1)}
	switch p := parsePaint(a["stop-color"], paint{kind: paintColor, col: gfx.Color{A: 255}}); p.kind {
	case paintColor:
		s.col = [4]float32{float32(p.col.R), float32(p.col.G), float32(p.col.B), float32(p.col.A)}
	case paintCurrent:
		s.current = true
	case paintNone:
		s.col[3] = 0
	}
	s.col[3] *= min(max(fraction(a["stop-opacity"], 1), 0), 1)
	if n := len(g.stops); n > 0 {
		s.at = max(s.at, g.stops[n-1].at)
	}
	g.stops = append(g.stops, s)
}

// fraction parses a number or a percentage, or returns def if s is empty.
func fraction(s string, def float32) float32 {
	if s == "" {
		return def
	}
	if p, ok := strings.CutSuffix(s, "%"); ok {
		return parseLen(p) / 100
	}
	return parseLen(s)
}

// resolve works out the gradient called id, which may take what it does not
// say itself from another, in an icon with the view box vb. It returns nil if
// there is no such gradient or it has no colours.
func resolve(all map[string]*gradient, id string, vb geom.Rect) *gradient {
	first := all[id]
	if first == nil {
		return nil
	}
	attrs := map[string]string{}
	var stops []stop
	g := first
	for range 8 { // enough for any real file, and an end to circles
		for k, v := range g.attrs {
			if _, ok := attrs[k]; !ok {
				attrs[k] = v
			}
		}
		if len(stops) == 0 {
			stops = g.stops
		}
		if g = all[strings.TrimPrefix(g.attrs["href"], "#")]; g == nil {
			break
		}
	}
	if len(stops) == 0 {
		return nil
	}
	out := &gradient{
		radial: first.radial, stops: stops, m: parseTransform(attrs["gradientTransform"]),
		userSpace: attrs["gradientUnits"] == "userSpaceOnUse",
	}
	// Percentages are of the shape's box or, in the page's coordinates, of the
	// view box, and so are the defaults.
	w, h, diagonal := float32(1), float32(1), float32(1)
	if out.userSpace {
		w, h = vb.W, vb.H
		diagonal = float32(math.Sqrt(float64(w*w+h*h) / 2))
	}
	get := func(k string, def, whole float32) float32 {
		v, ok := attrs[k]
		if !ok || v == "" {
			return def * whole
		}
		if strings.HasSuffix(v, "%") {
			return fraction(v, 0) * whole
		}
		return parseLen(v)
	}
	if out.radial {
		out.a = geom.Point{X: get("cx", 0.5, w), Y: get("cy", 0.5, h)}
		out.r = get("r", 0.5, diagonal)
	} else {
		out.a = geom.Point{X: get("x1", 0, w), Y: get("y1", 0, h)}
		out.b = geom.Point{X: get("x2", 1, w), Y: get("y2", 0, h)}
	}
	return out
}

// colour returns the colour at t along the stops.
func colour(stops []stop, t float32) [4]float32 {
	prev := stops[0]
	for _, s := range stops {
		if t < s.at {
			if s.at <= prev.at {
				return prev.col
			}
			k := (t - prev.at) / (s.at - prev.at)
			var c [4]float32
			for i := range c {
				c[i] = prev.col[i] + (s.col[i]-prev.col[i])*max(k, 0)
			}
			return c
		}
		prev = s
	}
	return prev.col
}

// invert returns the inverse of m, if it has one.
func (m matrix) invert() (matrix, bool) {
	a, b, c, d, e, f := float64(m[0]), float64(m[1]), float64(m[2]), float64(m[3]), float64(m[4]), float64(m[5])
	det := a*d - b*c
	if det == 0 || math.IsNaN(det) || math.IsInf(det, 0) {
		return matrix{}, false
	}
	return matrix{
		float32(d / det), float32(-b / det), float32(-c / det), float32(a / det),
		float32((c*f - d*e) / det), float32((b*e - a*f) / det),
	}, true
}

// shade paints the mask, which is empty outside r, onto c in the gradient's
// colours, and spoils it. toPixels goes from
// the shape's coordinates to pixels, and box is around the shape in its own
// coordinates. Stops in the icon's own colour take col.
func (g *gradient) shade(c, mask *gfx.Canvas, r geom.Rect, toPixels matrix, box geom.Rect, col gfx.Color) {
	m := toPixels
	if !g.userSpace {
		if box.W <= 0 || box.H <= 0 {
			return // as the specification says
		}
		m = m.mul(matrix{box.W, 0, 0, box.H, box.X, box.Y})
	}
	back, ok := m.mul(g.m).invert()
	dx, dy := g.b.X-g.a.X, g.b.Y-g.a.Y
	length := dx*dx + dy*dy
	if g.radial {
		length = g.r
	}
	if !ok || !(length > 0) {
		// Nowhere to spread: everything is past the end.
		back, length = matrix{}, 0
	}
	// Colours at 512 steps look the same as calculating each pixel's.
	const steps = 512
	stops := slices.Clone(g.stops)
	for i, s := range stops {
		if s.current {
			stops[i].col = [4]float32{float32(col.R), float32(col.G), float32(col.B), float32(col.A) * s.col[3] / 255}
		}
	}
	var table [steps + 1][4]float32
	for i := range table {
		table[i] = colour(stops, float32(i)/steps)
	}
	for y := int(r.Y); y < int(r.MaxY()); y++ {
		row := mask.Pix[y*mask.Stride:]
		for x := int(r.X); x < int(r.MaxX()); x++ {
			px := row[4*x : 4*x+4 : 4*x+4]
			if px[3] == 0 {
				continue
			}
			t := float32(1)
			if length > 0 {
				p := back.apply(geom.Point{X: float32(x) + 0.5, Y: float32(y) + 0.5})
				ex, ey := p.X-g.a.X, p.Y-g.a.Y
				if g.radial {
					t = float32(math.Sqrt(float64(ex*ex+ey*ey))) / length
				} else {
					t = (ex*dx + ey*dy) / length
				}
			}
			if !(t > 0) {
				t = 0
			}
			col := &table[int(min(t, 1)*steps+0.5)]
			a := float32(px[3]) / 255 * col[3]
			for i := range 3 {
				px[i] = uint8(col[i]*a/255 + 0.5)
			}
			px[3] = uint8(a + 0.5)
		}
	}
	c.PushClip(r)
	c.BlendImage(mask, 0, 0)
	c.PopClip()
}
