package ui

import (
	"testing"

	"github.com/0xdsqr/gesso/input"
)

func TestRawKeysGoToFocusedNodeFirst(t *testing.T) {
	var got []input.Kind
	shortcuts, handle := 0, true
	a := newApp(100, 100, func(*Ctx) *Node {
		return Col(
			Col().Key("screen").H(50).Focusable().OnRawKey(func(ev input.Event) bool {
				got = append(got, ev.Kind)
				return handle
			}),
			Col().Key("other").H(20).Focusable(),
		).Shortcut('k', input.Command, func() { shortcuts++ })
	})
	all := []input.Event{key('k', input.Command), {Kind: input.KeyUp, Key: 'k'}, {Kind: input.ModifierKey}, {Kind: input.Deactivate}}
	a.send(all...)
	if len(got) != 0 || shortcuts != 1 {
		t.Fatalf("without focus the node got %v and the shortcut ran %d times", got, shortcuts)
	}
	a.r.Focus("screen")
	a.send(all...)
	a.send(key(input.KeyTab, 0))
	if len(got) != 5 || shortcuts != 1 || a.r.FocusedKey() != "screen" {
		t.Errorf("focused, the node got %v, the shortcut ran %d times, focus is on %q", got, shortcuts, a.r.FocusedKey())
	}
	handle = false
	a.send(all...)
	a.send(key(input.KeyTab, 0))
	if shortcuts != 2 || a.r.FocusedKey() != "other" {
		t.Errorf("unhandled keys were lost: %d shortcuts, focus on %q", shortcuts, a.r.FocusedKey())
	}
}
