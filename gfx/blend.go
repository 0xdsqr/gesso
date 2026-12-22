package gfx

import "encoding/binary"

func opaquePixel(col Color) uint32 {
	return uint32(col.R) | uint32(col.G)<<8 | uint32(col.B)<<16 | 0xff000000
}

// blendMaskGo paints col through mask onto w by h pixels, neither of them
// zero. Rows of dst are stride bytes apart and those of mask mstride.
func blendMaskGo(dst, mask []byte, w, h, stride, mstride int, col Color) {
	solid := opaquePixel(col)
	crb := uint32(col.R) | uint32(col.B)<<16
	cag := uint32(col.G) | 0xff<<16
	ca := uint32(col.A)
	for y := range h {
		mrow := mask[y*mstride:][:w]
		drow := dst[y*stride:][:w*4]
		for i, m := range mrow {
			if m == 0 {
				continue
			}
			px := drow[i*4 : i*4+4 : i*4+4]
			a := uint32(m)
			if ca != 255 {
				a = ca * a / 255
			}
			if a == 255 {
				binary.LittleEndian.PutUint32(px, solid)
				continue
			}
			d := binary.LittleEndian.Uint32(px)
			ia := 255 - a
			rb := crb*a + (d&0x00ff00ff)*ia + 0x00800080
			rb = (rb + (rb>>8)&0x00ff00ff) >> 8 & 0x00ff00ff
			ag := cag*a + (d>>8&0x00ff00ff)*ia + 0x00800080
			ag = (ag + (ag>>8)&0x00ff00ff) &^ 0x00ff00ff
			binary.LittleEndian.PutUint32(px, rb|ag)
		}
	}
}

// fadeGo makes each pixel of span src plus keep/255 of what it was.
func fadeGo(span []byte, src uint32, keep uint8) {
	src2 := uint64(src) | uint64(src)<<32
	for ; len(span) >= 8; span = span[8:] {
		d := binary.LittleEndian.Uint64(span)
		binary.LittleEndian.PutUint64(span, src2+scale2(d, uint64(keep)))
	}
	if len(span) >= 4 {
		d := binary.LittleEndian.Uint32(span)
		binary.LittleEndian.PutUint32(span, src+uint32(scale2(uint64(d), uint64(keep))))
	}
}

const lanes = 0x00ff00ff00ff00ff

// scale2 multiplies each byte of d by a/255, rounded to the nearest.
func scale2(d, a uint64) uint64 {
	rb := (d&lanes)*a + 0x0080008000800080
	rb = ((rb + (rb>>8)&lanes) >> 8) & lanes
	ag := ((d>>8)&lanes)*a + 0x0080008000800080
	ag = (ag + (ag>>8)&lanes) &^ lanes
	return rb | ag
}
