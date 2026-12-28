package gfx

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"testing"
	"time"

	"github.com/0xdsqr/gesso/geom"
)

var full = Color{255, 255, 255, 255}

// near reports whether two levels are the same but for rounding.
func near(a uint8, b float32) bool { return float32(a) >= b-2 && float32(a) <= b+2 }

func TestPathGoesOnAfterClose(t *testing.T) {
	var p, q Path
	for _, s := range []*Path{&p, &q} {
		s.MoveTo(2, 2)
		s.LineTo(8, 2)
		s.LineTo(8, 8)
		s.Close()
		if s == &q {
			s.MoveTo(2, 2)
		}
		s.LineTo(2, 18)
		s.LineTo(18, 18)
	}
	a, b := NewCanvas(20, 20, 1), NewCanvas(20, 20, 1)
	a.StrokePath(&p, 2, full)
	b.StrokePath(&q, 2, full)
	if !bytes.Equal(a.Pix, b.Pix) {
		t.Error("a line after Close does not start where the closed part did")
	}
}

func TestSquareEdges(t *testing.T) {
	for _, r := range []geom.Rect{{X: .4, W: .2, H: 4}, {X: .25, W: .5, H: 4}, {X: .45, Y: .45, W: .1, H: .1}, {X: .5, Y: .5, W: 2, H: 2}} {
		c := NewCanvas(4, 4, 1)
		c.FillRect(r, full)
		if got, want := px(c, 0, 0)[3], 255*min(r.W, 1-r.X)*min(r.H, 1-r.Y); !near(got, want) {
			t.Errorf("%v covers %d of the first pixel, want %v", r, got, want)
		}
	}
	// A line as wide as half of what it goes round leaves nothing inside.
	for _, w := range []float32{1.5, 1.6, 2, 3} {
		c := NewCanvas(20, 8, 1)
		c.StrokeRoundRect(geom.Rect{X: 2, Y: 1, W: 14, H: 3}, 0, w, full)
		for y := 1; y < 4; y++ {
			if got := px(c, 9, y)[3]; got != 255 {
				t.Errorf("a border of %v leaves %d at %d", w, got, y)
			}
		}
	}
}

func TestShrinkOddImage(t *testing.T) {
	// The last column is black: it must count as much as any other.
	for _, n := range []int{7, 15} {
		src := image.NewRGBA(image.Rect(0, 0, n, n))
		for y := range n {
			for x := range n {
				c := color.RGBA{255, 255, 255, 255}
				if x == n-1 || x == 0 {
					c = color.RGBA{0, 0, 0, 255}
				}
				src.SetRGBA(x, y, c)
			}
		}
		c := NewCanvas(3, 3, 1)
		c.DrawImage(NewImage(src), geom.Rect{W: 3, H: 3}, 0)
		l, r := px(c, 0, 1)[0], px(c, 2, 1)[0]
		if d := int(l) - int(r); d < -12 || d > 12 || l > 220 {
			t.Errorf("%d to 3: the edges are %d and %d", n, l, r)
		}
	}
}

func TestShadowAroundWithoutBlur(t *testing.T) {
	c := NewCanvas(20, 20, 1)
	c.FillShadowAround(geom.Rect{X: 2, Y: 2, W: 16, H: 16}, 0, 0, Color{0, 0, 0, 255}, geom.Rect{X: 5, Y: 5, W: 10, H: 10})
	if got := px(c, 10, 10)[3]; got != 0 {
		t.Errorf("the hole is %d", got)
	}
	for _, p := range [][2]int{{3, 3}, {10, 3}, {10, 16}, {3, 10}, {16, 10}} {
		if got := px(c, p[0], p[1])[3]; got != 255 {
			t.Errorf("%v is %d", p, got)
		}
	}
}

func TestDecodeImageTooLarge(t *testing.T) {
	for _, tt := range []struct {
		side  uint32
		depth byte
		large bool
	}{
		{30000, 8, true},
		{9000, 8, false},
		{9000, 16, true},
		{8000, 16, false},
	} {
		var b bytes.Buffer
		b.WriteString("\x89PNG\r\n\x1a\n")
		head := make([]byte, 13)
		binary.BigEndian.PutUint32(head, tt.side)
		binary.BigEndian.PutUint32(head[4:], tt.side)
		head[8], head[9] = tt.depth, 6
		b.Write([]byte{0, 0, 0, 13})
		chunk := append([]byte("IHDR"), head...)
		b.Write(binary.BigEndian.AppendUint32(chunk, crc32.ChecksumIEEE(chunk)))
		// The file ends here, so one that is not too large fails otherwise.
		if _, err := DecodeImage(&b); err == nil || errors.Is(err, ErrImageTooLarge) != tt.large {
			t.Errorf("%d pixels square of %d bits: got %v", tt.side, tt.depth, err)
		}
	}
}

func TestHugeRoundRect(t *testing.T) {
	for _, size := range []float32{1e6, 1e12, 1e20, 1e30} {
		c := NewCanvas(20, 20, 1)
		c.FillRoundRect(geom.Rect{X: -size / 2, Y: -size / 2, W: size, H: size}, size, Color{A: 255})
		for i := 3; i < len(c.Pix); i += 4 {
			if c.Pix[i] != 255 {
				t.Errorf("size %g: pixel %d is not filled", size, i/4)
				break
			}
		}
	}
}

func TestStrokeWideAndLong(t *testing.T) {
	var p Path
	p.MoveTo(0, 0)
	for range 20000 {
		p.LineTo(9, 9)
		p.LineTo(0, 1)
	}
	c := NewCanvas(20, 20, 1)
	start := time.Now()
	c.StrokePath(&p, 1e7, full)
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("took %v", d)
	}
	if got := px(c, 10, 10)[3]; got != 255 {
		t.Errorf("the middle is %d", got)
	}
}

func TestStrokeStyles(t *testing.T) {
	corner := func(p *Path) { p.MoveTo(4, 16); p.LineTo(4, 4); p.LineTo(16, 4) }
	line := func(p *Path) { p.MoveTo(6, 10); p.LineTo(14, 10) }
	dot := func(p *Path) { p.MoveTo(10, 10); p.LineTo(10, 10) }
	for _, tt := range []struct {
		name string
		path func(*Path)
		s    Stroke
		x, y int
		want float32
	}{
		{"round cap", line, Stroke{Width: 4}, 15, 9, 235},
		{"round cap's corner", line, Stroke{Width: 6}, 16, 7, 5},
		{"butt cap", line, Stroke{Width: 4, Cap: ButtCap}, 14, 10, 0},
		{"butt cap ends", line, Stroke{Width: 4, Cap: ButtCap}, 13, 10, 255},
		{"square cap", line, Stroke{Width: 6, Cap: SquareCap}, 16, 7, 255},
		{"square cap ends", line, Stroke{Width: 6, Cap: SquareCap}, 17, 10, 0},
		{"miter", corner, Stroke{Width: 6, Join: MiterJoin}, 1, 1, 255},
		{"miter too sharp", corner, Stroke{Width: 6, Join: MiterJoin, MiterLimit: 1}, 1, 1, 0},
		{"bevel", corner, Stroke{Width: 6, Join: BevelJoin}, 1, 1, 0},
		{"bevel inside", corner, Stroke{Width: 6, Join: BevelJoin}, 3, 3, 255},
		{"dot", dot, Stroke{Width: 6}, 10, 10, 255},
		{"square dot", dot, Stroke{Width: 6, Cap: SquareCap}, 12, 12, 255},
		{"no dot", dot, Stroke{Width: 6, Cap: ButtCap}, 10, 10, 0},
		{"dash", line, Stroke{Width: 4, Cap: ButtCap, Dash: []float32{2, 3}}, 7, 10, 255},
		{"gap", line, Stroke{Width: 4, Cap: ButtCap, Dash: []float32{2, 3}}, 9, 10, 0},
		{"second dash", line, Stroke{Width: 4, Cap: ButtCap, Dash: []float32{2, 3}}, 12, 10, 255},
		{"offset", line, Stroke{Width: 4, Cap: ButtCap, Dash: []float32{2, 3}, DashOffset: 3}, 7, 10, 0},
		{"offset back", line, Stroke{Width: 4, Cap: ButtCap, Dash: []float32{2, 3}, DashOffset: -2}, 7, 10, 0},
		{"odd dashes", line, Stroke{Width: 4, Cap: ButtCap, Dash: []float32{2}}, 9, 10, 0},
		{"dashes round a corner", corner, Stroke{Width: 2, Cap: ButtCap, Dash: []float32{10, 6}}, 4, 4, 0},
		{"dots", line, Stroke{Width: 2, Dash: []float32{0, 4}}, 10, 9, 200},
		{"no such dashes", line, Stroke{Width: 4, Dash: []float32{0, 0}}, 9, 10, 255},
		{"endless dashes", line, Stroke{Width: 4, Dash: []float32{1e-9}}, 9, 10, 255},
	} {
		var p Path
		tt.path(&p)
		c := NewCanvas(20, 20, 1)
		c.StrokePathWith(&p, tt.s, full)
		if got := float32(px(c, tt.x, tt.y)[3]); got < tt.want-25 || got > tt.want+25 {
			t.Errorf("%s: %v at %d,%d, want %v", tt.name, got, tt.x, tt.y, tt.want)
		}
	}
}
