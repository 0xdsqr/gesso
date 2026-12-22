package gfx

// blendMaskNEON does what blendMaskGo does. col is the colour as an opaque
// pixel and alpha its alpha; w and h are at least 1.
//
//go:noescape
func blendMaskNEON(dst, mask *byte, w, h, stride, mstride int, col uint32, alpha uint8)

// fadeNEON does what fadeGo does to n blocks of 16 pixels.
//
//go:noescape
func fadeNEON(dst *byte, n int, src uint32, keep uint8)

func blendMask(dst, mask []byte, w, h, stride, mstride int, col Color) {
	// The last pixel of each, so that a mask too short panics here.
	_, _ = dst[(h-1)*stride+w*4-1], mask[(h-1)*mstride+w-1]
	blendMaskNEON(&dst[0], &mask[0], w, h, stride, mstride, opaquePixel(col), col.A)
}

func fade(span []byte, src uint32, keep uint8) {
	if n := len(span) / 64; n > 0 {
		fadeNEON(&span[0], n, src, keep)
		span = span[n*64:]
	}
	fadeGo(span, src, keep)
}
