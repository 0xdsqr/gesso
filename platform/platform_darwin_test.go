package platform

import "testing"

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
