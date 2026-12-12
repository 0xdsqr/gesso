// Package platform opens native windows and connects them to the rest of
// gesso: it delivers input events, presents drawn frames, runs the menu
// bar, and wraps system services such as the clipboard, the keychain, and
// file and alert dialogs.
//
// macOS is reached through the Objective-C runtime with purego, so no cgo is
// needed. On other systems [Run] returns an error wrapping
// [errors.ErrUnsupported] and the rest of the package does nothing.
//
// Everything except [Post] and [Window.InvalidateAfter] must be called on the
// main goroutine, which the package locks to the main thread when it is
// imported.
package platform
