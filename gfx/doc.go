// Package gfx is gesso's software renderer: an anti-aliased RGBA canvas
// with rectangles, rounded rectangles, paths, gradients, soft shadows,
// clipping and image drawing.
//
// Drawing calls take logical points; the canvas multiplies by its Scale to
// reach device pixels, so the same code renders sharply on Retina displays.
// Pixels are stored premultiplied, four bytes per pixel in R, G, B, A order.
package gfx
