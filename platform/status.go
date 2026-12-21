package platform

import (
	"errors"

	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/input"
)

// StatusItemOptions configure an item made with [NewStatusItem].
type StatusItemOptions struct {
	// Icon is the item's picture. Draw it about 18 points tall, on a canvas of
	// scale 2 to look sharp. Only its shape is used, in whatever colour suits
	// the menu bar, unless ColourIcon is set.
	Icon *gfx.Canvas
	// ColourIcon shows Icon in its own colours.
	ColourIcon bool
	// Title is text shown after the icon, or on its own.
	Title string
	// Tooltip is shown when the pointer rests on the item, and names it for
	// VoiceOver.
	Tooltip string
	// Menu returns the menu to show when the item is clicked. It is called
	// each time the menu opens, so the items can show the app's state.
	Menu func() []MenuItem
	// Click is called when the item is clicked, if there is no Menu.
	Click func()
}

// MenuItem is an item in the menu of a [StatusItem].
type MenuItem struct {
	// Title is the item's label.
	Title string
	// Separator makes the item a line between others. The other fields are
	// then unused.
	Separator bool
	// Checked puts a tick beside the title.
	Checked bool
	// Disabled greys the item out.
	Disabled bool
	// Key is a shortcut that works while the menu is open, or 0 for none.
	// Only printable keys can be shortcuts.
	Key input.Key
	// Mods are the shortcut's modifiers, usually [input.Command].
	Mods input.Modifiers
	// Items are shown in a submenu. An item with a submenu does not run.
	Items []MenuItem
	// Run is called when the item is chosen.
	Run func()
}

// Notification is a message shown by the system, sent with [Notify].
type Notification struct {
	// ID names the notification, to replace it, remove it, or recognise it in
	// [Options.NotificationClicked]. Sending another with the same ID replaces
	// it. Empty gives each notification an ID of its own.
	ID string
	// Title is the bold first line.
	Title string
	// Subtitle is an optional second line.
	Subtitle string
	// Body is the message.
	Body string
	// Sound plays the default notification sound.
	Sound bool
	// Buttons are the titles of buttons to offer.
	Buttons []string
}

var (
	// ErrNotBundled is given by [Notify] in a program that is not running from
	// an application bundle. macOS identifies whoever sends a notification by
	// their bundle, so a bare program cannot send any.
	ErrNotBundled = errors.New("platform: notifications need an application bundle")
	// ErrNotificationsOff is given by [Notify] when the user has not allowed
	// the app to send notifications.
	ErrNotificationsOff = errors.New("platform: notifications are turned off for this app")
)
