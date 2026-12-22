package platform

import (
	"github.com/0xdsqr/gesso/access"
	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/input"
)

// Options configure the application.
type Options struct {
	// Name is the application name shown in the app menu.
	Name string
	// Commands are extra menu items, each with an optional keyboard shortcut.
	Commands []Command

	// MenuBarOnly leaves the app out of the Dock and the app switcher, for one
	// that lives in the menu bar as a [StatusItem]. An app packaged with
	// LSUIElement in its property list stays out of them either way.
	MenuBarOnly bool

	// Ready is called once the application has finished launching; open the
	// first window from here.
	Ready func()

	// AppearanceChanged is called when the system switches between light and
	// dark mode.
	AppearanceChanged func()

	// NotificationClicked is called when the user clicks a notification sent
	// with [Notify], with its ID and the index of the button clicked in
	// Buttons, or -1 for the notification itself. The system starts the app if
	// it is not running, so the notification may be from an earlier run.
	NotificationClicked func(id string, button int)
}

// Menu names a menu in the menu bar.
type Menu uint8

const (
	// MenuApp is the application menu, named after the app.
	MenuApp Menu = iota
	// MenuView is the View menu, shown only when it has commands.
	MenuView
)

// Command is a menu item.
type Command struct {
	// Menu is the menu the item goes in.
	Menu Menu
	// Title is the item's label.
	Title string
	// Key is the shortcut key, or 0 for none. Only printable keys can be
	// shortcuts.
	Key input.Key
	// Mods are the shortcut's modifiers, usually [input.Command].
	Mods input.Modifiers
	// Disabled greys the item out, and its shortcut does nothing.
	Disabled bool
	// Run is called when the item is chosen.
	Run func()
}

// WindowOptions configure a window opened with [OpenWindow].
type WindowOptions struct {
	// Title is the window title, shown in the Window menu and Mission Control.
	// The title bar itself is drawn by the app.
	Title string
	// Width and Height are the initial content size in points. Either being zero
	// or less gives 1024 by 700.
	Width, Height float32
	// MinWidth and MinHeight are the smallest content size the user can resize
	// to, or zero for no limit.
	MinWidth, MinHeight float32
	// FixedSize stops the user resizing the window.
	FixedSize bool
	// Background is the colour shown before the first frame and while resizing.
	Background gfx.Color
	// Light gives the window a light appearance; otherwise it is dark.
	Light bool

	// TallTitleBar gives the window a taller title bar, as in apps with a
	// toolbar, moving the window controls down to [TallTitleBarCentre].
	TallTitleBar bool

	// Draw paints a frame. It is called when the window needs redrawing, after
	// [Window.Invalidate] or [Window.RequestFrame], with Damage set to the whole
	// canvas.
	Draw func(c *gfx.Canvas)

	// Event receives input and reports whether it handled it. Menu shortcuts
	// are matched before Event sees a key; an unhandled key goes on to the
	// system. For DragEnter, DragMove and DragDrop, returning true accepts
	// the drag.
	Event func(ev input.Event) bool

	// FirstFrame is called once, after the first frame reaches the screen.
	FirstFrame func()

	// Closed is called after the window closes.
	Closed func()

	// FullScreenChanged is called after the window has gone to or come back from
	// a screen of its own, by [Window.SetFullScreen] or by the user.
	FullScreenChanged func(on bool)

	// TextInput reports whether a text field has focus, and where its caret is
	// in window coordinates. While active, typing goes through the system's input
	// methods, and their candidate window is placed at the caret.
	TextInput func() (active bool, caret geom.Rect)

	// Access, if set, describes the window's contents to VoiceOver and other
	// assistive technology. A [github.com/0xdsqr/gesso/ui.Root] can.
	Access access.Source
}

// Layout of a window with TallTitleBar, in points from the top-left corner.
const (
	// TallTitleBarCentre is the y coordinate of the middle of the title bar,
	// where the window controls sit; centre title bar content on it.
	TallTitleBarCentre = 26
	// TallTitleBarControlsEnd is the x coordinate just past the close, minimise
	// and zoom buttons; start title bar content after it.
	TallTitleBarControlsEnd = 73
)
