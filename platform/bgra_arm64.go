package platform

import "unsafe"

// bgra16 does what bgraWords does to n blocks of 16 pixels.
//
//go:noescape
func bgra16(dst, src unsafe.Pointer, n int)

// toBGRA copies RGBA pixels to dst, of the same length, as opaque BGRA.
func toBGRA(dst, src []byte) {
	if n := len(src) / 64; n > 0 && len(dst) >= len(src) {
		bgra16(unsafe.Pointer(&dst[0]), unsafe.Pointer(&src[0]), n)
		dst, src = dst[64*n:], src[64*n:]
	}
	bgraWords(dst, src)
}
