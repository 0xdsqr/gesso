//go:build !arm64

package platform

// toBGRA copies RGBA pixels to dst, of the same length, as opaque BGRA.
func toBGRA(dst, src []byte) { bgraWords(dst, src) }
