//go:build !darwin

package platform

import (
	"errors"
	"fmt"
	"runtime"
	"time"

	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/input"
)

// Run returns an error wrapping [errors.ErrUnsupported]: there is no window
// backend for this system yet.
func Run(Options) error {
	return fmt.Errorf("platform: no window backend for %s: %w", runtime.GOOS, errors.ErrUnsupported)
}

// Post calls fn immediately.
func Post(fn func()) { fn() }

// OpenURL does nothing and returns false.
func OpenURL(string) bool { return false }

// ClipboardText returns "".
func ClipboardText() string { return "" }

// SetClipboardText does nothing.
func SetClipboardText(string) {}

// SetCommands does nothing.
func SetCommands([]Command) {}

// Bundled returns false.
func Bundled() bool { return false }

// SetAppIcon does nothing.
func SetAppIcon(*gfx.Canvas) {}

// StatusItem is a menu bar item that is never shown.
type StatusItem struct{}

// NewStatusItem returns an item that is never shown.
func NewStatusItem(StatusItemOptions) *StatusItem { return &StatusItem{} }

// SetTitle does nothing.
func (*StatusItem) SetTitle(string) {}

// SetIcon does nothing.
func (*StatusItem) SetIcon(*gfx.Canvas) {}

// SetTooltip does nothing.
func (*StatusItem) SetTooltip(string) {}

// Remove does nothing.
func (*StatusItem) Remove() {}

// Notify calls done, if not nil, with [errors.ErrUnsupported].
func Notify(_ Notification, done func(error)) {
	if done != nil {
		done(errors.ErrUnsupported)
	}
}

// RemoveNotifications does nothing.
func RemoveNotifications(...string) {}

// Quit does nothing.
func Quit() {}

// Window is a window that is never opened.
type Window struct{}

// OpenWindow returns a window that is never shown.
func OpenWindow(WindowOptions) *Window { return &Window{} }

// Invalidate does nothing.
func (*Window) Invalidate() {}

// RequestFrame does nothing.
func (*Window) RequestFrame() {}

// InvalidateAfter does nothing.
func (*Window) InvalidateAfter(time.Duration) {}

// Announce does nothing.
func (*Window) Announce(string) {}

// SetCursor does nothing.
func (*Window) SetCursor(input.Cursor) {}

// StartDrag returns false.
func (*Window) StartDrag() bool { return false }

// DragOut returns false.
func (*Window) DragOut([]string, string, *gfx.Canvas, geom.Rect) bool { return false }

// TitleBarDoubleClick does nothing.
func (*Window) TitleBarDoubleClick() {}

// Focus does nothing.
func (*Window) Focus() {}

// SetAppearance does nothing.
func (*Window) SetAppearance(bool, gfx.Color) {}

// SystemDark returns true.
func SystemDark() bool { return true }

// SetFullScreen does nothing.
func (*Window) SetFullScreen(bool) {}

// FullScreen returns false.
func (*Window) FullScreen() bool { return false }

// Close does nothing.
func (*Window) Close() {}

// IsOpen returns false.
func (*Window) IsOpen() bool { return false }

// SecretSet returns [errors.ErrUnsupported].
func SecretSet(string, string, []byte) error { return errors.ErrUnsupported }

// SecretGet returns [errors.ErrUnsupported].
func SecretGet(string, string) ([]byte, error) { return nil, errors.ErrUnsupported }

// SecretDelete returns [errors.ErrUnsupported].
func SecretDelete(string, string) error { return errors.ErrUnsupported }

// OpenFile calls done with nil.
func (*Window) OpenFile(_ OpenOptions, done func([]string)) { done(nil) }

// SaveFile calls done with "".
func (*Window) SaveFile(_ SaveOptions, done func(string)) { done("") }

// Alert calls done, if not nil, with -1.
func (*Window) Alert(_ AlertOptions, done func(int)) {
	if done != nil {
		done(-1)
	}
}

// PickColor does nothing.
func (*Window) PickColor(gfx.Color, func(gfx.Color)) {}
