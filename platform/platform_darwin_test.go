package platform

import (
	"fmt"
	"runtime"
	"sync"
	"testing"

	"github.com/0xdsqr/gesso/input"
	"github.com/0xdsqr/gesso/internal/objc"
)

// Only the name check is tested: the Secret functions run the real keychain.
func TestCheckSecretName(t *testing.T) {
	for _, name := range []string{"", `a"b`, `a\b`, "a\nb", "a\rb"} {
		if checkSecretName(name, "ok") == nil || checkSecretName("ok", name) == nil {
			t.Errorf("%q accepted as a keychain name", name)
		}
	}
	if err := checkSecretName("com.example.app", "user@example.com"); err != nil {
		t.Errorf("ordinary names rejected: %v", err)
	}
}

func frameworks(t *testing.T) {
	t.Helper()
	if err := loadFrameworks(); err != nil {
		t.Skip(err)
	}
}

// Cocoa throws, ending the process, when it gets nil for a string, as
// stringWithUTF8String: returns for invalid UTF-8.
func TestNSStringTakesAnything(t *testing.T) {
	frameworks(t)
	// A pool belongs to the thread that made it.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool := class("NSAutoreleasePool").Send(sel("alloc")).Send(sel("init"))
	defer pool.Send(sel("drain"))
	for _, c := range []struct{ in, want string }{
		{"", ""},
		{"ok", "ok"},
		{"héllo 👋", "héllo 👋"},
		{"bad\xffutf8", "bad\uFFFDutf8"},
		{"\xc3", "\uFFFD"},
		{"nul\x00kept", "nul\x00kept"},
		{"\x00", "\x00"},
	} {
		ns := nsString(c.in)
		if ns == 0 {
			t.Errorf("nsString(%q) = nil", c.in)
			continue
		}
		if got := goString(ns); got != c.want {
			t.Errorf("nsString(%q) holds %q, want %q", c.in, got, c.want)
		}
		if n, want := ns.Uint(sel("length")), utf16Len(c.want); n != want {
			t.Errorf("nsString(%q) has length %d, want %d", c.in, n, want)
		}
	}
}

// Post may be called from any goroutine while the main goroutine looks up
// selectors for the first time; run with -race.
func TestPostWhileRegisteringSelectors(t *testing.T) {
	frameworks(t)
	// An object nothing will drain: the main run loop never runs here. It is
	// never released, since the performs queued for the main thread keep
	// referring to it.
	target := class("NSObject").Send(sel("new"))
	startPosting(target)
	defer func() {
		posted.target.Store(0)
		drainPosted()
	}()
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for range 500 {
				Post(func() {})
			}
		})
	}
	for i := range 5000 {
		sel(fmt.Sprintf("gessoTestSelector%d:", i))
		if i%50 == 0 {
			drainPosted()
		}
	}
	wg.Wait()
}

func TestUTF16Len(t *testing.T) {
	for s, want := range map[string]uint{"": 0, "abc": 3, "é": 1, "かな": 2, "👋": 2, "a👨‍👩‍👧": 9} {
		if got := utf16Len(s); got != want {
			t.Errorf("utf16Len(%q) = %d, want %d", s, got, want)
		}
	}
}

func TestAlertButton(t *testing.T) {
	for _, c := range []struct{ result, buttons, want int }{
		{1000, 1, 0}, {1001, 2, 1}, {1002, 2, -1}, {-1000, 2, -1}, {-1001, 2, -1}, {0, 1, -1}, {1, 1, -1},
	} {
		if got := alertButton(c.result, c.buttons); got != c.want {
			t.Errorf("alertButton(%d, %d) = %d, want %d", c.result, c.buttons, got, c.want)
		}
	}
}

func TestFourCC(t *testing.T) {
	if fourCC("aevt") != 0x61657674 || fourCC("quit") != 0x71756974 {
		t.Error("four-character codes are wrong")
	}
}

func TestValidPath(t *testing.T) {
	for s, want := range map[string]bool{"/tmp/a": true, "": false, "/tmp/\xff": false, "/tmp/a\x00b": false} {
		if validPath(s) != want {
			t.Errorf("validPath(%q) = %v", s, !want)
		}
	}
}

func TestNotificationButton(t *testing.T) {
	for action, want := range map[string]int{
		unDefaultAction: -1, "gesso.button.0": 0, "gesso.button.12": 12,
		"": -2, "gesso.button.": -2, "gesso.button.-1": -2, "7": -2,
		"com.apple.UNNotificationDismissActionIdentifier": -2,
	} {
		got, ok := notificationButton(action)
		if !ok {
			got = -2
		}
		if got != want {
			t.Errorf("notificationButton(%q) = %d, want %d", action, got, want)
		}
	}
}

func TestKeyEvents(t *testing.T) {
	frameworks(t)
	event := func(flags uint, characters, ignoring string, code uint16) objc.ID {
		return class("NSEvent").Send(sel("keyEventWithType:location:modifierFlags:timestamp:windowNumber:context:characters:charactersIgnoringModifiers:isARepeat:keyCode:"),
			uint(10), objc.Point{}, flags, 0.0, 0, objc.ID(0), nsString(characters), nsString(ignoring), false, code)
	}
	for _, c := range []struct {
		name string
		ev   objc.ID
		key  input.Key
		code input.Code
	}{
		{"Command-C on a Russian keyboard", event(nsModCommand, "c", "с", 8), 'c', input.CodeC},
		{"с on a Russian keyboard", event(0, "с", "с", 8), 'с', input.CodeC},
		{"F5", event(0, "\uF708", "\uF708", 96), input.KeyF5, input.CodeF5},
		{"F13", event(0, "\uF710", "\uF710", 105), 0, input.CodeF13},
		{"keypad 7", event(0, "7", "7", 89), '7', input.CodeKeypad7},
	} {
		if e := keyEvent(c.ev); e.Kind != input.KeyDown || e.Key != c.key || e.Code != c.code {
			t.Errorf("%s: kind %d, key %q, code %#x", c.name, e.Kind, rune(e.Key), e.Code)
		}
		if e := keyUpEvent(c.ev); e.Kind != input.KeyUp || e.Text != "" || e.Code != c.code {
			t.Errorf("%s let go: %+v", c.name, e)
		}
	}
}

func TestSecretTooLong(t *testing.T) {
	if err := SecretSet("gesso-test", "nobody", make([]byte, 4000)); err != ErrSecretTooLong {
		t.Errorf("got %v", err)
	}
}
