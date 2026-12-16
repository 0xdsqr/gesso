package platform

import (
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/internal/objc"
)

// Bundled reports whether the program is running from an application bundle,
// which gives it a Dock icon, a bundle identifier and a keychain identity.
func Bundled() bool {
	return class("NSBundle").Send(sel("mainBundle")).Send(sel("bundleIdentifier")) != 0
}

// SetAppIcon sets the Dock icon to the canvas's image, for programs run
// without a bundle. Draw the icon at twice the size it should appear.
func SetAppIcon(c *gfx.Canvas) {
	img := cgImageWith(c.Pix, c.Width, c.Height, c.Stride, cgImageAlphaPremultipliedLast)
	defer cgImageRelease.Call(img)
	size := objc.Size{W: float64(c.Width) / float64(c.Scale) / 2, H: float64(c.Height) / float64(c.Scale) / 2}
	ns := class("NSImage").Send(sel("alloc")).Send(sel("initWithCGImage:size:"), objc.ID(img), size)
	app.nsApp.Send(sel("setApplicationIconImage:"), ns)
	ns.Send(sel("release"))
}
