// Package widget provides ready-made controls drawn from the theme: buttons,
// checkboxes, switches, sliders, segmented controls, tabs, progress bars,
// selects, menus, dialogs and text inputs.
//
// Widgets are plain structs describing what to show. Fill one in each frame
// and call its Node method with the view's [ui.Ctx] and a key unique to that
// control; changes come back through callbacks, and the application keeps the
// state:
//
//	widget.Switch{Label: "Wi-Fi", On: wifi}.Node(cx, "wifi", func(on bool) { wifi = on })
package widget

import (
	"unsafe"

	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/ui"
)

func over(bg, layer gfx.Color) gfx.Color {
	if bg.A == 0 {
		return layer
	}
	top := layer
	top.A = 255
	out := gfx.Lerp(bg, top, float32(layer.A)/255)
	out.A = bg.A
	return out
}

func fade(c gfx.Color, f float32) gfx.Color {
	c.A = uint8(float32(c.A)*f + 0.5)
	return c
}

func clamp(v, lo, hi float32) float32 { return min(max(v, lo), hi) }

func abs(v float32) float32 { return max(v, -v) }

const disabledAlpha = 0.45

func funcID[F any](f F) uint64 { return uint64(*(*uintptr)(unsafe.Pointer(&f))) }

func colors(h uint64, cs ...gfx.Color) uint64 {
	for _, c := range cs {
		h = ui.MixColor(h, c)
	}
	return h
}

func boolBits(b bool) uint64 {
	if b {
		return 1
	}
	return 0
}
