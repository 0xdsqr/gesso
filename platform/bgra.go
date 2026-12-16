package platform

import "encoding/binary"

// bgraWords copies RGBA pixels to dst as opaque BGRA, two at a time in a
// 64-bit word. The slices are of the same length, a multiple of four.
func bgraWords(dst, src []byte) {
	const (
		green = 0x0000FF000000FF00
		low   = 0x000000FF000000FF
		alpha = 0xFF000000FF000000
	)
	for len(src) >= 8 && len(dst) >= 8 {
		v := binary.LittleEndian.Uint64(src)
		binary.LittleEndian.PutUint64(dst, v&green|v>>16&low|v&low<<16|alpha)
		src, dst = src[8:], dst[8:]
	}
	if len(src) >= 4 && len(dst) >= 4 {
		dst[0], dst[1], dst[2], dst[3] = src[2], src[1], src[0], 0xFF
	}
}
