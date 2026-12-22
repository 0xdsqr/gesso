//go:build !arm64

package gfx

func blendMask(dst, mask []byte, w, h, stride, mstride int, col Color) {
	blendMaskGo(dst, mask, w, h, stride, mstride, col)
}

func fade(span []byte, src uint32, keep uint8) { fadeGo(span, src, keep) }
