package platform

import (
	"github.com/ebitengine/purego/objc"

	"github.com/0xdsqr/vellum/gfx"
)

func Bundled() bool {
	return class("NSBundle").Send(sel("mainBundle")).Send(sel("bundleIdentifier")) != 0
}

func SetAppIcon(c *gfx.Canvas) {
	img := cgImageWith(c.Pix, c.Width, c.Height, c.Stride, cgImageAlphaPremultipliedLast)
	defer cgImageRelease(img)
	size := nsSize{W: float64(c.Width) / float64(c.Scale) / 2, H: float64(c.Height) / float64(c.Scale) / 2}
	ns := class("NSImage").Send(sel("alloc")).Send(sel("initWithCGImage:size:"), objc.ID(img), size)
	app.nsApp.Send(sel("setApplicationIconImage:"), ns)
	ns.Send(sel("release"))
}
