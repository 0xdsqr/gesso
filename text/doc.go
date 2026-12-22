// Package text loads fonts and measures, wraps and draws text onto a
// [gfx.Canvas].
//
// A [Font] is a parsed font file; a [Face] is a font at one size and weight,
// with caches for glyph masks, widths and wrapped lines. Characters a font
// lacks are drawn from system fallback fonts, and emoji come from the
// system's colour emoji font when it is present.
//
// Text is shaped: letters join, stack and take their marks as their script and
// font ask, and Arabic and Hebrew run from right to left, also when mixed with
// other text. [Face.Carets] and [Face.Spans] say where that puts each
// character. Text that needs none of this, such as most of what is in Latin
// letters, does not pay for it. Khmer, Myanmar, Malayalam and Sinhala have
// rules that are not implemented, and come out in the order they are stored.
//
// Faces are cached and shared, including the system fallback faces, and are
// not safe for concurrent use: measure and draw text from one goroutine at a
// time.
package text
