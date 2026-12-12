// Package text loads fonts and measures, wraps and draws text onto a
// [gfx.Canvas].
//
// A [Font] is a parsed font file; a [Face] is a font at one size and weight,
// with caches for glyph masks, widths and wrapped lines. Characters a font
// lacks are drawn from system fallback fonts, and emoji come from the
// system's colour emoji font when it is present.
//
// Faces are cached and shared, including the system fallback faces, and are
// not safe for concurrent use: measure and draw text from one goroutine at a
// time.
package text
