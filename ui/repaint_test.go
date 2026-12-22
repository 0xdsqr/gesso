package ui

import (
	"bytes"
	"fmt"
	"math/rand"
	"testing"

	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
)

// spec is a random tree, mutated between frames.
type spec struct {
	kind                      int
	kids                      []*spec
	w, h, grow, gap, pad, rad float32
	dx, dy, bw, sh            float32
	bg, bd                    gfx.Color
	al                        Align
	clip                      bool
	s                         string
	key                       string
}

func rc(r *rand.Rand) gfx.Color {
	c := gfx.Color{R: uint8(r.Intn(256)), G: uint8(r.Intn(256)), B: uint8(r.Intn(256)), A: 255}
	if r.Intn(3) == 0 {
		c.A = uint8(r.Intn(256))
	}
	return c
}

var cnt int

func gen(r *rand.Rand, d int, overflow bool) *spec {
	cnt++
	s := &spec{kind: r.Intn(6), key: fmt.Sprint("k", cnt)}
	if d == 0 {
		s.kind = 4 + r.Intn(2)
	}
	for _, p := range []*float32{&s.w, &s.h} {
		if r.Intn(2) == 0 {
			*p = float32(r.Intn(160)) / 2
		}
	}
	if s.kind == 3 {
		s.h = float32(20 + r.Intn(80))
	}
	if r.Intn(3) == 0 {
		s.grow = float32(r.Intn(3))
	}
	s.gap, s.pad, s.rad = float32(r.Intn(6)), float32(r.Intn(6)), float32(r.Intn(12))
	if overflow && r.Intn(6) == 0 {
		s.dx, s.dy = float32(r.Intn(60)-30), float32(r.Intn(60)-30)
	}
	if r.Intn(3) == 0 {
		s.bw, s.bd = float32(r.Intn(3)), rc(r)
	}
	if r.Intn(6) == 0 {
		s.sh = float32(r.Intn(10))
	}
	if r.Intn(2) == 0 {
		s.bg = rc(r)
	}
	s.al = Align(r.Intn(4))
	s.clip = !overflow || r.Intn(4) == 0
	s.s = []string{"", "hello", "the quick brown fox jumps over", "a\nb", "Wj"}[r.Intn(5)]
	if s.kind < 4 {
		for i := r.Intn(5); i >= 0; i-- {
			s.kids = append(s.kids, gen(r, d-1, overflow))
		}
	}
	return s
}

func (s *spec) node() *Node {
	var k []*Node
	for _, c := range s.kids {
		k = append(k, c.node())
	}
	var n *Node
	switch s.kind {
	case 0:
		n = Col(k...)
	case 1:
		n = Row(k...)
	case 2:
		n = Stack(k...)
	case 3:
		n = Col(k...).ScrollY()
	case 4:
		n = Label(s.s, body(), gfx.Hex(0xffffff))
	default:
		n = Text(s.s, body(), gfx.Hex(0x88ff88))
	}
	n.Key(s.key).W(s.w).H(s.h).Grow(s.grow).Gap(s.gap).Pad(geom.All(s.pad)).Radius(s.rad).Offset(s.dx, s.dy).Border(s.bw, s.bd).Bg(s.bg).Align(s.al)
	if s.sh > 0 {
		n.Shadow(gfx.Color{A: 180}, s.sh, s.sh/2)
	}
	if s.clip {
		n.Clip()
	}
	if len(s.key)%2 == 0 {
		n.Focusable()
	}
	return n
}

func all(s *spec, o []*spec) []*spec {
	o = append(o, s)
	for _, c := range s.kids {
		o = all(c, o)
	}
	return o
}

// runFuzz changes random trees and checks that repainting what changed gives
// the same picture as repainting everything.
func runFuzz(t *testing.T, overflow bool, scale float32) {
	bad := 0
	for seed := int64(0); seed < 300; seed++ {
		r := rand.New(rand.NewSource(seed))
		root := gen(r, 3, overflow)
		over := gen(r, 1, overflow)
		showOver, modal := false, false
		view := func(cx *Ctx) *Node {
			if showOver {
				cx.Overlay(Overlay{Place: Centered, Modal: modal}, over.node)
			}
			return root.node()
		}
		a := NewRoot(view)
		W, H := int(200*scale), int(160*scale)
		ca := gfx.NewCanvas(W, H, scale)
		a.Draw(ca)
		for step := 0; step < 8; step++ {
			ns := all(root, nil)
			s := ns[r.Intn(len(ns))]
			what := r.Intn(10)
			switch what {
			case 0:
				s.bg = rc(r)
			case 1:
				s.s = s.s + "x"
			case 2:
				s.w, s.h = float32(r.Intn(90)), float32(r.Intn(90))
			case 3:
				if len(s.kids) > 0 {
					s.kids = s.kids[1:]
				}
			case 4:
				if s.kind < 4 {
					s.kids = append([]*spec{gen(r, 1, overflow)}, s.kids...)
				}
			case 5:
				s.rad, s.bw, s.bd = float32(r.Intn(12)), 1, rc(r)
			case 6:
				a.Focus(s.key)
			case 7:
				for _, x := range ns {
					if x.kind == 3 {
						a.SetScrollOffset(x.key, float32(r.Intn(60)))
					}
				}
			case 8:
				showOver, modal = !showOver, r.Intn(2) == 0
			case 9:
				s.sh = float32(r.Intn(12))
			}
			a.Draw(ca)
			part := bytes.Clone(ca.Pix)
			a.RepaintAll()
			a.Draw(ca)
			if !bytes.Equal(part, ca.Pix) {
				n, mx, at := 0, 0, 0
				for i := range part {
					if d := int(part[i]) - int(ca.Pix[i]); d != 0 {
						n++
						if d < 0 {
							d = -d
						}
						if d > mx {
							mx, at = d, i
						}
					}
				}
				if mx <= 1 {
					continue // an edge rounded the other way
				}
				bad++
				if bad <= 12 {
					t.Errorf("seed %d step %d mutation %d: %d bytes differ, max %d at %d,%d", seed, step, what, n, mx, at/4%W, at/4/W)
				}
				break
			}
		}
	}
}

func TestRandomRepaintClipped(t *testing.T)       { runFuzz(t, false, 1) }
func TestRandomRepaintClippedRetina(t *testing.T) { runFuzz(t, false, 2) }
func TestRandomRepaintOverflowing(t *testing.T)   { runFuzz(t, true, 1) }
