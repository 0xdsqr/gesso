// Package app runs an interface in a native window with the wiring most
// programs need: a theme that follows the system's light or dark
// appearance, input routed to the root, the system clipboard for text
// fields, and input methods placed at the caret.
//
//	func main() {
//		root := ui.NewRoot(view)
//		if err := app.Run(root, app.Options{Title: "Hello"}); err != nil {
//			log.Fatal(err)
//		}
//	}
//
// Any program that uses Run can also be drawn without a window: with
// GESSO_PNG=out.png in the environment, Run draws one frame at twice the
// window size, writes it to that file and returns, so the interface can be
// checked from a script or by a coding agent. GESSO_APPEARANCE=light or
// dark picks the theme. With GESSO_ACCESS=out.txt, Run instead writes what
// VoiceOver would be told of that frame, and marks what has no name.
//
// Programs that need more control use [github.com/0xdsqr/gesso/platform]
// directly; Run is a few dozen lines on top of it.
package app

import (
	"bytes"
	"fmt"
	"image/png"
	"os"

	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/input"
	"github.com/0xdsqr/gesso/platform"
	"github.com/0xdsqr/gesso/theme"
	"github.com/0xdsqr/gesso/ui"
)

// Options describe the window [Run] opens.
type Options struct {
	// Title is the window and application name.
	Title string
	// Width and Height are the window's starting size in points; the
	// default is 960 by 640.
	Width, Height float32
	// MinWidth and MinHeight stop the user shrinking the window further.
	MinWidth, MinHeight float32
	// TallTitleBar gives the window a taller title bar that the interface
	// draws under, as in apps with a toolbar. Mark the nodes that should drag
	// the window with [ui.Node.DragWindow].
	TallTitleBar bool
	// Commands are added to the application's menus.
	Commands []platform.Command
	// Theme returns the theme for a light or dark appearance. The default
	// is [theme.For] with the system fonts.
	Theme func(dark bool) *theme.Theme
	// Window, if set, may change anything about how the window is opened, as
	// to hear when it goes full screen. Call the functions already there from
	// any that take their place.
	Window func(w *platform.WindowOptions)
	// Ready, if set, is called once the window is open, as when focusing a
	// field or keeping the window for its dialogs.
	Ready func(w *platform.Window)
}

// Run opens a window that draws root and blocks until the application quits,
// which it does when the window closes. It must be called from the main
// goroutine, and only once. See the package documentation for drawing to
// a PNG instead.
func Run(root *ui.Root, o Options) error {
	if o.Width <= 0 || o.Height <= 0 {
		o.Width, o.Height = 960, 640
	}
	if o.Theme == nil {
		fonts := theme.System()
		o.Theme = func(dark bool) *theme.Theme { return theme.For(dark, fonts) }
	}
	dark := func() bool {
		switch os.Getenv("GESSO_APPEARANCE") {
		case "light":
			return false
		case "dark":
			return true
		}
		return platform.SystemDark()
	}
	root.SetTheme(o.Theme(dark()))
	if path := os.Getenv("GESSO_PNG"); path != "" {
		return SavePNG(path, Render(root, o.Width, o.Height, 2))
	}
	if path := os.Getenv("GESSO_ACCESS"); path != "" {
		root.AccessTree() // asks, so that the frame is drawn for a listener
		Render(root, o.Width, o.Height, 1)
		return os.WriteFile(path, []byte(root.AccessTree().String()), 0o644)
	}

	var win *platform.Window
	return platform.Run(platform.Options{
		Name:     o.Title,
		Commands: o.Commands,
		AppearanceChanged: func() {
			t := o.Theme(dark())
			root.SetTheme(t)
			win.SetAppearance(t.Dark, t.Color.Window)
			win.Invalidate()
		},
		Ready: func() {
			t := root.Theme()
			root.SetClipboard(ui.Clipboard{Get: platform.ClipboardText, Set: platform.SetClipboardText})
			w := platform.WindowOptions{
				Title: o.Title, Width: o.Width, Height: o.Height, MinWidth: o.MinWidth, MinHeight: o.MinHeight,
				TallTitleBar: o.TallTitleBar, Background: t.Color.Window, Light: !t.Dark,
				Draw:      root.Draw,
				Event:     func(ev input.Event) bool { return root.Dispatch(ev, win) },
				TextInput: root.TextInput,
				Access:    root,
				Closed:    platform.Quit,
			}
			if o.Window != nil {
				o.Window(&w)
			}
			win = platform.OpenWindow(w)
			if o.Ready != nil {
				o.Ready(win)
			}
		},
	})
}

// Render draws one frame of root on a new w by h point canvas at scale, as
// a window would, and returns it. Animations are drawn where they are at
// that moment.
func Render(root *ui.Root, w, h, scale float32) *gfx.Canvas {
	c := gfx.NewCanvas(int(w*scale+0.5), int(h*scale+0.5), scale)
	root.Draw(c)
	// A second frame settles anything that depends on the first layout,
	// such as scroll positions and overlays placed against their anchors.
	root.RepaintAll()
	root.Draw(c)
	return c
}

// SavePNG writes the canvas to path as a PNG.
func SavePNG(path string, c *gfx.Canvas) error {
	var buf bytes.Buffer
	if err := png.Encode(&buf, c.Image()); err != nil {
		return fmt.Errorf("app: encode %s: %w", path, err)
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}
