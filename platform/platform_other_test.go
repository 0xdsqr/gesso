//go:build !darwin

package platform

import (
	"errors"
	"testing"
)

func TestUnsupported(t *testing.T) {
	if err := Run(Options{}); !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("Run = %v, want ErrUnsupported", err)
	}
	if err := SecretSet("s", "a", nil); !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("SecretSet = %v", err)
	}
	ran := false
	Post(func() { ran = true })
	if !ran {
		t.Error("Post did not run its function")
	}
	w := OpenWindow(WindowOptions{})
	if w.IsOpen() {
		t.Error("stub window claims to be open")
	}
	got := -2
	w.Alert(AlertOptions{}, func(i int) { got = i })
	if got != -1 {
		t.Errorf("Alert answered %d", got)
	}
}
