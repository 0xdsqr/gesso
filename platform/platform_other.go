//go:build !darwin

package platform

import (
	"errors"
	"fmt"
	"runtime"
	"time"

	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/input"
)

func Run(Options) error {
	return fmt.Errorf("platform: no window backend for %s: %w", runtime.GOOS, errors.ErrUnsupported)
}

func Post(fn func()) { fn() }

func OpenURL(string) bool { return false }

func ClipboardText() string { return "" }

func SetClipboardText(string) {}

func Bundled() bool { return false }

func SetAppIcon(*gfx.Canvas) {}

func Quit() {}

type Window struct{}

func OpenWindow(WindowOptions) *Window { return &Window{} }

func (*Window) Invalidate()                   {}
func (*Window) RequestFrame()                 {}
func (*Window) InvalidateAfter(time.Duration) {}
func (*Window) SetCursor(input.Cursor)        {}
func (*Window) StartDrag() bool               { return false }
func (*Window) TitleBarDoubleClick()          {}
func (*Window) Focus()                        {}
func (*Window) SetAppearance(bool, gfx.Color) {}

func SystemDark() bool       { return true }
func (*Window) Close()       {}
func (*Window) IsOpen() bool { return false }

func SecretSet(string, string, []byte) error { return errors.ErrUnsupported }

func SecretGet(string, string) ([]byte, error) { return nil, errors.ErrUnsupported }

func SecretDelete(string, string) error { return errors.ErrUnsupported }

func (*Window) OpenFile(_ OpenOptions, done func([]string)) { done(nil) }

func (*Window) SaveFile(_ SaveOptions, done func(string)) { done("") }

func (*Window) Alert(_ AlertOptions, done func(int)) {
	if done != nil {
		done(-1)
	}
}

func (*Window) PickColor(gfx.Color, func(gfx.Color)) {}
