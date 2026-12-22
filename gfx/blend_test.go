package gfx

import (
	"bytes"
	"math/rand"
	"testing"
)

// The assembly gives exactly what the Go does, and touches nothing else.
func TestBlendKernels(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	for range 20000 {
		w, h := 1+r.Intn(40), 1+r.Intn(4)
		stride, mstride := w*4+4*r.Intn(3), w+r.Intn(3)
		at := r.Intn(9)
		dst, mask := make([]byte, at+stride*h+16), make([]byte, mstride*h)
		r.Read(dst)
		r.Read(mask)
		for i := range mask {
			switch r.Intn(3) {
			case 0:
				mask[i] = 0
			case 1:
				mask[i] = 255
			}
		}
		col := Color{uint8(r.Int()), uint8(r.Int()), uint8(r.Int()), uint8(r.Int())}
		if r.Intn(2) == 0 {
			col.A = 255
		}
		want := bytes.Clone(dst)
		blendMask(dst[at:], mask, w, h, stride, mstride, col)
		blendMaskGo(want[at:], mask, w, h, stride, mstride, col)
		if !bytes.Equal(dst, want) {
			t.Fatalf("blendMask %dx%d of %v differs", w, h, col)
		}
		p := premul(col, 255)
		src := uint32(p[0]) | uint32(p[1])<<8 | uint32(p[2])<<16 | uint32(p[3])<<24
		fade(dst[at:at+w*4], src, 255-col.A)
		fadeGo(want[at:at+w*4], src, 255-col.A)
		if !bytes.Equal(dst, want) {
			t.Fatalf("fade of %d pixels with %v differs", w, col)
		}
	}
	// Every coverage, alpha and value of a channel.
	for a := range 256 {
		for m := range 256 {
			dst, mask := make([]byte, 4*256), bytes.Repeat([]byte{byte(m)}, 256)
			for d := range 256 {
				dst[d*4], dst[d*4+1], dst[d*4+2], dst[d*4+3] = byte(d), byte(d), byte(d), byte(d)
			}
			want := bytes.Clone(dst)
			col := Color{0, uint8(m ^ a), 255, uint8(a)}
			blendMask(dst, mask, 256, 1, 0, 0, col)
			blendMaskGo(want, mask, 256, 1, 0, 0, col)
			if !bytes.Equal(dst, want) {
				t.Fatalf("alpha %d through %d differs", a, m)
			}
		}
	}
}
