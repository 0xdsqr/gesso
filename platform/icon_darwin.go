package platform

import "github.com/0xdsqr/gesso/gfx"

// Bundled reports whether the program is running from an application bundle,
// which gives it a Dock icon, a bundle identifier and a keychain identity.
func Bundled() bool {
	return class("NSBundle").Send(sel("mainBundle")).Send(sel("bundleIdentifier")) != 0
}

// SetAppIcon sets the Dock icon to the canvas's image, for programs run
// without a bundle. Draw the icon at twice the size it should appear.
func SetAppIcon(c *gfx.Canvas) {
	scale := 2 * float64(c.Scale)
	app.nsApp.Send(sel("setApplicationIconImage:"), nsImage(c, float64(c.Width)/scale, float64(c.Height)/scale))
}
