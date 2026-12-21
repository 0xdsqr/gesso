// Package platform opens native windows and connects them to the rest of
// gesso: it delivers input events, presents drawn frames, runs the menu
// bar, and wraps system services such as the clipboard, the keychain, file and
// alert dialogs, menu bar items and notifications.
//
// macOS is reached through the Objective-C runtime with gesso's own bridge, in
// internal/objc, so neither cgo nor any other module is needed. On other
// systems [Run] returns an error wrapping [errors.ErrUnsupported] and the rest
// of the package does nothing.
//
// Everything except [Post] and [Window.InvalidateAfter] must be called on the
// main goroutine, which the package locks to the main thread when it is
// imported.
//
// Strings handed to the system, such as titles and clipboard text, may hold
// anything: bytes that are not valid UTF-8 become U+FFFD.
package platform
