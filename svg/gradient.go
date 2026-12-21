package svg

import (
	"math"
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
	at  float32
	col [4]float32 // not premultiplied, 0 to 255
}

func (g *gradient) addStop(a map[string]string) {
	col := gfx.Color{A: 255}
	if p := parsePaint(a["stop-color"], paint{}); p.kind == paintColor {
		col = p.col
	}
	op := float32(1)
	if v, ok := a["stop-opacity"]; ok {
		op = min(max(parseLen(v), 0), 1)
	}
	at := min(max(fraction(a["offset"], 0), 0), 1)
	if n := len(g.stops); n > 0 {
		at = max(at, g.stops[n-1].at)
	}
	g.stops = append(g.stops, stop{at, [4]float32{float32(col.R), float32(col.G), float32(col.B), 255 * op}})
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
// say itself from another. It returns nil if there is no such gradient or it
// has no colours.
func resolve(all map[string]*gradient, id string) *gradient {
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
	get := func(k string, def float32) float32 { return fraction(attrs[k], def) }
	if out.radial {
		out.a = geom.Point{X: get("cx", 0.5), Y: get("cy", 0.5)}
		out.r = get("r", 0.5)
	} else {
		out.a = geom.Point{X: get("x1", 0), Y: get("y1", 0)}
		out.b = geom.Point{X: get("x2", 1), Y: get("y2", 0)}
	}
	return out
}

// colour returns the colour at t along the gradient.
func (g *gradient) colour(t float32) [4]float32 {
	prev := g.stops[0]
	for _, s := range g.stops {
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

// shade paints the mask onto c in the gradient's colours. toPixels goes from
// the shape's coordinates to pixels, and box is around the shape in its own
// coordinates.
func (g *gradient) shade(c, mask *gfx.Canvas, toPixels matrix, box geom.Rect) {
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
	var table [steps + 1][4]float32
	for i := range table {
		table[i] = g.colour(float32(i) / steps)
	}
	for y := range mask.Height {
		row := mask.Pix[y*mask.Stride:]
		for x := range mask.Width {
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
	c.BlendImage(mask, 0, 0)
}
