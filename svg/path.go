package svg

import (
	"math"
	"strconv"

	"github.com/0xdsqr/gesso/geom"
)

type scanner struct {
	s string
	i int
}

func (sc *scanner) skip() {
	for sc.i < len(sc.s) {
		switch sc.s[sc.i] {
		case ' ', '\t', '\n', '\r', ',':
			sc.i++
		default:
			return
		}
	}
}

func (sc *scanner) number() (float32, bool) {
	sc.skip()
	start := sc.i
	if sc.i < len(sc.s) && (sc.s[sc.i] == '-' || sc.s[sc.i] == '+') {
		sc.i++
	}
	digits, dot := false, false
	for sc.i < len(sc.s) {
		ch := sc.s[sc.i]
		switch {
		case ch >= '0' && ch <= '9':
			digits = true
		case ch == '.' && !dot:
			dot = true
		case (ch == 'e' || ch == 'E') && digits && sc.i+1 < len(sc.s) && (sc.s[sc.i+1] == '-' || sc.s[sc.i+1] == '+' || sc.s[sc.i+1] >= '0' && sc.s[sc.i+1] <= '9'):
			sc.i += 2
			for sc.i < len(sc.s) && sc.s[sc.i] >= '0' && sc.s[sc.i] <= '9' {
				sc.i++
			}
			v, err := strconv.ParseFloat(sc.s[start:sc.i], 32)
			return float32(v), err == nil
		default:
			goto done
		}
		sc.i++
	}
done:
	if !digits {
		sc.i = start
		return 0, false
	}
	v, err := strconv.ParseFloat(sc.s[start:sc.i], 32)
	return float32(v), err == nil
}

func (sc *scanner) flag() (bool, bool) {
	sc.skip()
	if sc.i < len(sc.s) && (sc.s[sc.i] == '0' || sc.s[sc.i] == '1') {
		sc.i++
		return sc.s[sc.i-1] == '1', true
	}
	return false, false
}

func (sc *scanner) command() (byte, bool) {
	sc.skip()
	if sc.i < len(sc.s) {
		ch := sc.s[sc.i]
		if ch >= 'A' && ch <= 'Z' || ch >= 'a' && ch <= 'z' {
			sc.i++
			return ch, true
		}
	}
	return 0, false
}

func parsePath(d string) []seg {
	sc := scanner{s: d}
	var out []seg
	var cur, start, ctrl geom.Point
	var prev byte
	open := false
	moveIfClosed := func() {
		if !open {
			out = append(out, seg{op: opMove, pts: [3]geom.Point{cur}})
			open = true
		}
	}
	cmd, ok := sc.command()
	if !ok {
		return nil
	}
	for {
		rel := cmd >= 'a'
		up := cmd
		if rel {
			up -= 'a' - 'A'
		}
		base := geom.Point{}
		if rel {
			base = cur
		}
		pt := func() (geom.Point, bool) {
			x, ok1 := sc.number()
			y, ok2 := sc.number()
			return geom.Point{X: base.X + x, Y: base.Y + y}, ok1 && ok2
		}
		switch up {
		case 'Z':
			if open {
				out = append(out, seg{op: opClose})
			}
			cur, open = start, false
		case 'M':
			p, ok := pt()
			if !ok {
				return out
			}
			cur, start, open = p, p, true
			out = append(out, seg{op: opMove, pts: [3]geom.Point{p}})
			cmd = 'L'
			if rel {
				cmd = 'l'
			}
			prev = up
			if c, ok := sc.command(); ok {
				cmd = c
				continue
			}
			if _, ok := sc.peekNumber(); !ok {
				return out
			}
			continue
		case 'L', 'T':
			p, ok := pt()
			if !ok {
				return out
			}
			moveIfClosed()
			if up == 'T' {
				c := cur
				if prev == 'Q' || prev == 'T' {
					c = geom.Point{X: 2*cur.X - ctrl.X, Y: 2*cur.Y - ctrl.Y}
				}
				out = append(out, quadSeg(cur, c, p))
				ctrl = c
			} else {
				out = append(out, seg{op: opLine, pts: [3]geom.Point{p}})
			}
			cur = p
		case 'H', 'V':
			v, ok := sc.number()
			if !ok {
				return out
			}
			moveIfClosed()
			p := cur
			if up == 'H' {
				p.X = v
				if rel {
					p.X = cur.X + v
				}
			} else {
				p.Y = v
				if rel {
					p.Y = cur.Y + v
				}
			}
			out = append(out, seg{op: opLine, pts: [3]geom.Point{p}})
			cur = p
		case 'C', 'S':
			var c1 geom.Point
			ok := true
			if up == 'C' {
				c1, ok = pt()
			} else {
				c1 = cur
				if prev == 'C' || prev == 'S' {
					c1 = geom.Point{X: 2*cur.X - ctrl.X, Y: 2*cur.Y - ctrl.Y}
				}
			}
			c2, ok2 := pt()
			p, ok3 := pt()
			if !ok || !ok2 || !ok3 {
				return out
			}
			moveIfClosed()
			out = append(out, seg{op: opCubic, pts: [3]geom.Point{c1, c2, p}})
			ctrl, cur = c2, p
		case 'Q':
			c, ok1 := pt()
			p, ok2 := pt()
			if !ok1 || !ok2 {
				return out
			}
			moveIfClosed()
			out = append(out, quadSeg(cur, c, p))
			ctrl, cur = c, p
		case 'A':
			rx, ok1 := sc.number()
			ry, ok2 := sc.number()
			rot, ok3 := sc.number()
			large, ok4 := sc.flag()
			sweep, ok5 := sc.flag()
			p, ok6 := pt()
			if !(ok1 && ok2 && ok3 && ok4 && ok5 && ok6) {
				return out
			}
			moveIfClosed()
			out = arcSegs(out, cur, rx, ry, rot, large, sweep, p)
			cur = p
		default:
			return out
		}
		prev = up
		if c, ok := sc.command(); ok {
			cmd = c
			continue
		}
		if up == 'Z' {
			return out
		}
		if _, ok := sc.peekNumber(); !ok {
			return out
		}
	}
}

func (sc *scanner) peekNumber() (float32, bool) {
	i := sc.i
	v, ok := sc.number()
	sc.i = i
	return v, ok
}

func quadSeg(p0, c, p geom.Point) seg {
	return seg{op: opCubic, pts: [3]geom.Point{
		{X: p0.X + 2.0/3*(c.X-p0.X), Y: p0.Y + 2.0/3*(c.Y-p0.Y)},
		{X: p.X + 2.0/3*(c.X-p.X), Y: p.Y + 2.0/3*(c.Y-p.Y)},
		p,
	}}
}

func arcSegs(out []seg, p0 geom.Point, rx, ry, rotDeg float32, large, sweep bool, p1 geom.Point) []seg {
	if p0 == p1 {
		return out
	}
	rxf, ryf := math.Abs(float64(rx)), math.Abs(float64(ry))
	if rxf == 0 || ryf == 0 {
		return append(out, seg{op: opLine, pts: [3]geom.Point{p1}})
	}
	phi := float64(rotDeg) * math.Pi / 180
	cs, sn := math.Cos(phi), math.Sin(phi)
	dx, dy := float64(p0.X-p1.X)/2, float64(p0.Y-p1.Y)/2
	x1 := cs*dx + sn*dy
	y1 := -sn*dx + cs*dy
	if l := x1*x1/(rxf*rxf) + y1*y1/(ryf*ryf); l > 1 {
		s := math.Sqrt(l)
		rxf, ryf = rxf*s, ryf*s
	}
	num := rxf*rxf*ryf*ryf - rxf*rxf*y1*y1 - ryf*ryf*x1*x1
	den := rxf*rxf*y1*y1 + ryf*ryf*x1*x1
	co := math.Sqrt(max(num/den, 0))
	if large == sweep {
		co = -co
	}
	cxp := co * rxf * y1 / ryf
	cyp := -co * ryf * x1 / rxf
	cx := cs*cxp - sn*cyp + float64(p0.X+p1.X)/2
	cy := sn*cxp + cs*cyp + float64(p0.Y+p1.Y)/2
	ang := func(ux, uy, vx, vy float64) float64 {
		a := math.Atan2(ux*vy-uy*vx, ux*vx+uy*vy)
		return a
	}
	t1 := ang(1, 0, (x1-cxp)/rxf, (y1-cyp)/ryf)
	dt := ang((x1-cxp)/rxf, (y1-cyp)/ryf, (-x1-cxp)/rxf, (-y1-cyp)/ryf)
	if !sweep && dt > 0 {
		dt -= 2 * math.Pi
	} else if sweep && dt < 0 {
		dt += 2 * math.Pi
	}
	n := int(math.Ceil(math.Abs(dt) / (math.Pi / 2)))
	step := dt / float64(n)
	k := 4.0 / 3 * math.Tan(step/4)
	point := func(t float64) (float64, float64, float64, float64) {
		ct, st := math.Cos(t), math.Sin(t)
		x := cx + rxf*ct*cs - ryf*st*sn
		y := cy + rxf*ct*sn + ryf*st*cs
		ddx := -rxf*st*cs - ryf*ct*sn
		ddy := -rxf*st*sn + ryf*ct*cs
		return x, y, ddx, ddy
	}
	t := t1
	for i := range n {
		ax, ay, adx, ady := point(t)
		bx, by, bdx, bdy := point(t + step)
		if i == n-1 {
			bx, by = float64(p1.X), float64(p1.Y)
		}
		out = append(out, seg{op: opCubic, pts: [3]geom.Point{
			{X: float32(ax + k*adx), Y: float32(ay + k*ady)},
			{X: float32(bx - k*bdx), Y: float32(by - k*bdy)},
			{X: float32(bx), Y: float32(by)},
		}})
		t += step
	}
	return out
}
