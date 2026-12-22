package gfx

import (
	"encoding/binary"
	"image"
	"math"
	"runtime"
	"sync"
	"sync/atomic"

	"github.com/0xdsqr/gesso/geom"
)

// PixelOrder is the order of the four bytes of each pixel in memory.
type PixelOrder uint8

const (
	// OrderRGBA is red, green, blue and an unused byte.
	OrderRGBA PixelOrder = iota
	// OrderBGRA is blue, green, red and an unused byte, as screens and video
	// often have it.
	OrderBGRA
)

// Bitmap is a picture whose pixels change in place, for video, remote screens
// and anything else that streams. Unlike an [Image] it keeps no scaled
// copies: drawing scales just the part of it inside the clip, on as many
// cores as that is worth, and allocates nothing.
//
// Bitmaps are opaque. One may be written from one goroutine while another
// draws it.
type Bitmap struct {
	mu    sync.Mutex
	pix   []byte
	w, h  int
	order PixelOrder

	// log is what changed, oldest first. When it is full two of its entries
	// become one, so a reader that is behind sees more change than there was,
	// never less.
	log []bitmapChange
	seq uint64

	draw bitmapDraw
}

type bitmapChange struct {
	seq uint64
	r   image.Rectangle
}

const maxBitmapLog = 64

// NewBitmap returns a black bitmap of w by h pixels, whose bytes are in the
// given order.
func NewBitmap(w, h int, order PixelOrder) *Bitmap {
	b := &Bitmap{order: order}
	b.Resize(w, h)
	return b
}

// Resize changes the bitmap's size and makes it black.
func (b *Bitmap) Resize(w, h int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.w, b.h = max(w, 0), max(h, 0)
	b.pix = make([]byte, b.w*b.h*4)
	b.Changed(image.Rect(0, 0, b.w, b.h))
}

// Size returns the bitmap's size in pixels.
func (b *Bitmap) Size() (w, h int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.w, b.h
}

// Set copies pixels into the part r of the bitmap and marks it changed. The
// first pixel of src goes to r's top left, and stride is the number of bytes
// from one row of src to the next. The fourth byte of each pixel is ignored.
func (b *Bitmap) Set(r image.Rectangle, src []byte, stride int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	in := r.Intersect(image.Rect(0, 0, b.w, b.h))
	if in.Empty() {
		return
	}
	src = src[(in.Min.Y-r.Min.Y)*stride+(in.Min.X-r.Min.X)*4:]
	for y := range in.Dy() {
		at := ((in.Min.Y+y)*b.w + in.Min.X) * 4
		copy(b.pix[at:at+in.Dx()*4], src[y*stride:])
	}
	b.Changed(in)
}

// Lock keeps the bitmap from being drawn until [Bitmap.Unlock] and returns
// its pixels, four bytes each, row after row, to change in place. Call
// [Bitmap.Changed] with what was changed before unlocking. Hold the lock
// briefly: a window that draws the bitmap waits for it.
func (b *Bitmap) Lock() []byte {
	b.mu.Lock()
	return b.pix
}

// Unlock ends what [Bitmap.Lock] began.
func (b *Bitmap) Unlock() { b.mu.Unlock() }

// Changed records that the pixels in r changed, so that what shows them is
// drawn again. The bitmap must be locked.
func (b *Bitmap) Changed(r image.Rectangle) {
	r = r.Intersect(image.Rect(0, 0, b.w, b.h))
	if r.Empty() {
		return
	}
	b.seq++
	if n := len(b.log); n > 0 && r == b.log[n-1].r {
		b.log[n-1].seq = b.seq
		return
	}
	if len(b.log) == maxBitmapLog {
		// Join the neighbours that waste the least by it.
		size := func(r image.Rectangle) int { return r.Dx() * r.Dy() }
		at, least := 0, math.MaxInt
		for i := range len(b.log) - 1 {
			p, q := b.log[i].r, b.log[i+1].r
			if waste := size(p.Union(q)) - size(p) - size(q); waste < least {
				at, least = i, waste
			}
		}
		b.log[at+1].r = b.log[at+1].r.Union(b.log[at].r)
		b.log = append(b.log[:at], b.log[at+1:]...)
	}
	b.log = append(b.log, bitmapChange{b.seq, r})
}

// ChangedSince appends to out the parts of the bitmap that changed after the
// moment seq stands for, and returns them with the number that stands for
// now. The first moment is 0.
func (b *Bitmap) ChangedSince(seq uint64, out []image.Rectangle) ([]image.Rectangle, uint64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, c := range b.log {
		if c.seq > seq {
			out = append(out, c.r)
		}
	}
	return out, b.seq
}

// Covers returns the part of a canvas, in points, that the pixels in src have
// a say in when a w by h bitmap is drawn to r with [Canvas.DrawBitmap] and
// the canvas has the given scale.
func Covers(w, h int, src image.Rectangle, r geom.Rect, scale float32) geom.Rect {
	x, y, dw, dh, ok := pixelFrame(r, scale)
	if !ok || src.Empty() || w <= 0 || h <= 0 {
		return geom.Rect{}
	}
	side := func(lo, hi, sn int, dn float64) (float64, float64) {
		a, b, s := float64(lo), float64(hi), dn/float64(sn)
		if s > 1 { // enlarged, each pixel fades into those next to it
			a, b = a-1, b+1
		}
		return max(math.Floor(a*s), 0), min(math.Ceil(b*s), dn)
	}
	x0, x1 := side(src.Min.X, src.Max.X, w, dw)
	y0, y1 := side(src.Min.Y, src.Max.Y, h, dh)
	s := float64(scale)
	return geom.Rect{X: float32((x + x0) / s), Y: float32((y + y0) / s), W: float32((x1 - x0) / s), H: float32((y1 - y0) / s)}
}

// pixelFrame returns r in whole pixels, in float64 so that a huge or far-off
// picture neither overflows nor loses its place, and whether it has any.
func pixelFrame(r geom.Rect, scale float32) (x, y, w, h float64, ok bool) {
	x = math.Round(float64(r.X * scale))
	y = math.Round(float64(r.Y * scale))
	w = math.Round(float64(r.MaxX()*scale)) - x
	h = math.Round(float64(r.MaxY()*scale)) - y
	return x, y, w, h, w >= 1 && h >= 1
}

// DrawBitmap scales b to fill r exactly. Made smaller, each pixel is the
// average of those it stands for, so fine text stays readable; made larger,
// pixels fade into each other. At its own size the bitmap is copied as it is.
func (c *Canvas) DrawBitmap(b *Bitmap, r geom.Rect) {
	x, y, w, h, ok := pixelFrame(r, c.Scale)
	if b == nil || !ok {
		return
	}
	x0, y0 := pxClamp(x, c.clip.x0, c.clip.x1), pxClamp(y, c.clip.y0, c.clip.y1)
	x1, y1 := pxClamp(x+w, c.clip.x0, c.clip.x1), pxClamp(y+h, c.clip.y0, c.clip.y1)
	if x0 >= x1 || y0 >= y1 {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.w == 0 || b.h == 0 {
		return
	}
	d := &b.draw
	d.src, d.stride, d.swap = b.pix, b.w*4, b.order == OrderBGRA
	d.dst, d.dstStride = c.Pix[y0*c.Stride+x0*4:], c.Stride
	d.w, d.h = x1-x0, y1-y0
	d.x.set(b.w, w, float64(x0)-x, d.w)
	d.y.set(b.h, h, float64(y0)-y, d.h)
	d.run()
	d.src, d.dst = nil, nil
}

// bitmapDraw is one drawing of a bitmap: the w by h pixels at the start of
// dst, each a weighted sum of some of src.
type bitmapDraw struct {
	src, dst          []byte
	stride, dstStride int
	w, h              int
	x, y              axis
	swap              bool

	next  atomic.Int32 // the first row nobody has taken yet
	wait  sync.WaitGroup
	spare [][]uint64 // a row for each worker
}

// axis says which source pixels make up each pixel across or down.
type axis struct {
	sn, n   int
	dn, off float64
	spans   []axisSpan
	weights []uint32 // out of 256 for each span
}

// axisSpan is the source pixels from start on, with the weights from off up to
// the next span's.
type axisSpan struct{ start, off int32 }

// set works out the n pixels from off, of sn source pixels scaled to dn.
func (a *axis) set(sn int, dn, off float64, n int) {
	if a.sn == sn && a.dn == dn && a.off == off && a.n == n {
		return
	}
	a.sn, a.dn, a.off, a.n = sn, dn, off, n
	a.spans, a.weights = a.spans[:0], a.weights[:0]
	step := float64(sn) / dn
	for i := range n {
		at := int32(len(a.weights))
		if step < 1 {
			center := (off+float64(i)+0.5)*step - 0.5
			lo := math.Floor(center)
			w := uint32(math.Round((center - lo) * 256))
			first, second := min(max(int(lo), 0), sn-1), min(max(int(lo)+1, 0), sn-1)
			a.spans = append(a.spans, axisSpan{int32(first), at})
			if first == second || w == 0 {
				a.weights = append(a.weights, 256)
			} else {
				a.weights = append(a.weights, 256-w, w)
			}
			continue
		}
		from, to := (off+float64(i))*step, (off+float64(i)+1)*step
		lo := min(int(from), sn-1)
		hi := min(max(int(math.Ceil(to-1e-9)), lo+1), sn)
		a.spans = append(a.spans, axisSpan{int32(lo), at})
		// Rounding the running total rather than each weight makes them add
		// up to 256.
		done := uint32(0)
		for j := lo; j < hi; j++ {
			upTo := uint32(256)
			if j < hi-1 {
				upTo = uint32(math.Round((float64(j+1) - from) / step * 256))
			}
			a.weights = append(a.weights, upTo-done)
			done = upTo
		}
	}
	a.spans = append(a.spans, axisSpan{0, int32(len(a.weights))})
}

// span returns the first source pixel of pixel i and the weights from it on.
func (a *axis) span(i int) (int, []uint32) {
	return int(a.spans[i].start), a.weights[a.spans[i].off:a.spans[i+1].off]
}

// exactly reports whether every pixel is made of n whole ones.
func (a *axis) exactly(n float64) bool { return float64(a.sn) == n*a.dn }

const (
	bitmapBand   = 16      // rows a worker takes at a time
	bitmapInline = 1 << 16 // source pixels not worth waking another core for
)

// run draws, on several cores if there is much to do.
func (d *bitmapDraw) run() {
	d.next.Store(0)
	first, _ := d.y.span(0)
	last, ws := d.y.span(d.h - 1)
	left, _ := d.x.span(0)
	right, _ := d.x.span(d.w - 1)
	work := (last + len(ws) - first) * (right - left + 1)
	helpers := min(work/bitmapInline, (d.h-1)/bitmapBand, runtime.GOMAXPROCS(0)-1)
	for len(d.spare) < helpers+1 {
		d.spare = append(d.spare, nil)
	}
	if helpers > 0 {
		startHelpers()
		d.wait.Add(helpers)
		for i := range helpers {
			bitmapWork <- bitmapJob{d, i + 1}
		}
	}
	d.bands(0)
	d.wait.Wait()
}

type bitmapJob struct {
	d     *bitmapDraw
	spare int
}

var (
	bitmapWork   chan bitmapJob
	startHelpers = sync.OnceFunc(func() {
		n := runtime.NumCPU()
		bitmapWork = make(chan bitmapJob, n)
		for range n {
			go func() {
				for j := range bitmapWork {
					j.d.bands(j.spare)
					j.d.wait.Done()
				}
			}()
		}
	})
)

func (d *bitmapDraw) bands(spare int) {
	for {
		y0 := int(d.next.Add(bitmapBand)) - bitmapBand
		if y0 >= d.h {
			return
		}
		for y := y0; y < min(y0+bitmapBand, d.h); y++ {
			d.row(y, spare)
		}
	}
}

// Pixels are summed four channels at a time, each in 16 bits of a uint64: in
// order the first, third, second and fourth bytes. That is enough for 255
// times weights that add up to 256.
const halves = 0x0080008000800080

func spread(p uint32) uint64 {
	return uint64(p&0x00ff00ff) | uint64(p>>8&0x00ff00ff)<<32
}

// join packs the four channels, in the low bytes of their lanes, into a pixel
// that is opaque, with the first and third swapped if turn is 16 and not if it
// is 0.
func join(v uint64, turn uint) uint32 {
	odd := uint32(v)
	return odd>>turn | odd<<turn | uint32(v>>32)<<8 | 0xff000000
}

func (d *bitmapDraw) row(y, spare int) {
	out := d.dst[y*d.dstStride:][:d.w*4]
	sy, wy := d.y.span(y)
	turn := uint(0)
	if d.swap {
		turn = 16
	}
	le := binary.LittleEndian
	left, _ := d.x.span(0)
	switch {
	case d.x.exactly(1) && len(wy) == 1:
		copyOpaque(out, d.src[sy*d.stride+left*4:][:len(out)], d.swap)
		return
	case d.x.exactly(2) && d.y.exactly(2):
		a := d.src[sy*d.stride+left*4:][:2*len(out)]
		b := d.src[(sy+1)*d.stride+left*4:][:len(a)]
		for len(out) >= 4 && len(a) >= 8 && len(b) >= 8 {
			p, q := le.Uint64(a), le.Uint64(b)
			odd := p&lanes + q&lanes
			even := p>>8&lanes + q>>8&lanes
			o := (uint32(odd) + uint32(odd>>32) + 0x00020002) >> 2 & 0x00ff00ff
			e := (uint32(even) + uint32(even>>32) + 0x00020002) >> 2 & 0x00ff00ff
			le.PutUint32(out, o>>turn|o<<turn|e<<8|0xff000000)
			out, a, b = out[4:], a[8:], b[8:]
		}
		return
	}
	// Add up the rows, then the columns of the sum.
	last, wl := d.x.span(d.w - 1)
	n := last + len(wl) - left
	if cap(d.spare[spare]) < n {
		d.spare[spare] = make([]uint64, n)
	}
	sum := d.spare[spare][:n]
	rows := func(k int) []byte { return d.src[(sy+k)*d.stride+left*4:][:n*4] }
	switch len(wy) {
	case 1:
		a := rows(0)
		for i := range sum {
			if len(a) < 4 {
				break
			}
			sum[i] = spread(le.Uint32(a))
			a = a[4:]
		}
	case 2:
		a, b, u, v := rows(0), rows(1), uint64(wy[0]), uint64(wy[1])
		for i := range sum {
			if len(a) < 4 || len(b) < 4 {
				break
			}
			sum[i] = (spread(le.Uint32(a))*u + spread(le.Uint32(b))*v + halves) >> 8 & lanes
			a, b = a[4:], b[4:]
		}
	case 3:
		a, b, c, u, v, w := rows(0), rows(1), rows(2), uint64(wy[0]), uint64(wy[1]), uint64(wy[2])
		for i := range sum {
			if len(a) < 4 || len(b) < 4 || len(c) < 4 {
				break
			}
			sum[i] = (spread(le.Uint32(a))*u + spread(le.Uint32(b))*v + spread(le.Uint32(c))*w + halves) >> 8 & lanes
			a, b, c = a[4:], b[4:], c[4:]
		}
	default:
		for i := range sum {
			sum[i] = halves
		}
		for k, w := range wy {
			a := rows(k)
			for i := range sum {
				sum[i] += spread(le.Uint32(a[i*4:])) * uint64(w)
			}
		}
		for i := range sum {
			sum[i] = sum[i] >> 8 & lanes
		}
	}
	spans := d.x.spans
	for x := range d.w {
		s, e := spans[x], spans[x+1]
		from, ws := sum[int(s.start)-left:], d.x.weights[s.off:e.off]
		var v uint64
		switch {
		case len(ws) == 2 && len(from) >= 2:
			v = from[0]*uint64(ws[0]) + from[1]*uint64(ws[1]) + halves
		case len(ws) == 3 && len(from) >= 3:
			v = from[0]*uint64(ws[0]) + from[1]*uint64(ws[1]) + from[2]*uint64(ws[2]) + halves
		default:
			v = halves
			for k, w := range ws {
				v += from[k] * uint64(w)
			}
		}
		le.PutUint32(out[x*4:], join(v>>8&lanes, turn))
	}
}

// copyOpaque copies pixels, making them opaque and swapping the first and
// third bytes of each if swap is set.
func copyOpaque(dst, src []byte, swap bool) {
	le := binary.LittleEndian
	const alpha = 0xff000000ff000000
	if !swap {
		for len(dst) >= 8 && len(src) >= 8 {
			le.PutUint64(dst, le.Uint64(src)|alpha)
			dst, src = dst[8:], src[8:]
		}
		if len(dst) >= 4 && len(src) >= 4 {
			le.PutUint32(dst, le.Uint32(src)|0xff000000)
		}
		return
	}
	for len(dst) >= 8 && len(src) >= 8 {
		p := le.Uint64(src)
		odd := p & lanes
		le.PutUint64(dst, p&0x0000ff000000ff00|odd>>16&0x000000ff000000ff|odd<<16&0x00ff000000ff0000|alpha)
		dst, src = dst[8:], src[8:]
	}
	if len(dst) >= 4 && len(src) >= 4 {
		le.PutUint32(dst, join(spread(le.Uint32(src)), 16))
	}
}
