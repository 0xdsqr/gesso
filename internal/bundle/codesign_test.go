package bundle

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// With GESSO_LIVE=1, sign a real app the way Apple's codesign does and
// compare the two byte for byte. This needs a Mac.
func TestAgainstCodesign(t *testing.T) {
	const codesign = "/usr/bin/codesign"
	if os.Getenv("GESSO_LIVE") == "" {
		t.Skip("set GESSO_LIVE=1 on a Mac to run")
	}
	dir := t.TempDir()
	o := Options{Name: "Hello", ID: "dev.gesso.hello", Icon: testIcon(512)}
	for _, arch := range []string{"arm64", "amd64"} {
		path := filepath.Join(dir, arch)
		cmd := exec.Command("go", "build", "-ldflags=-s -w", "-o", path, "../../examples/hello")
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS=darwin", "GOARCH="+arch)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		o.Binaries = [][]byte{b}
		app, err := Write(dir, o)
		if err != nil {
			t.Fatal(err)
		}
		if out, err := exec.Command(codesign, "--verify", "--strict", "--verbose=4", app).CombinedOutput(); err != nil {
			t.Fatalf("%s: %v: %s", arch, err, out)
		}
		read := func(name string) []byte {
			b, err := os.ReadFile(filepath.Join(app, "Contents", name))
			if err != nil {
				t.Fatal(err)
			}
			return b
		}
		ours, list := read("MacOS/Hello"), read("_CodeSignature/CodeResources")
		// Have codesign start from the program as it was built.
		if err := os.WriteFile(filepath.Join(app, "Contents/MacOS/Hello"), b, 0o755); err != nil {
			t.Fatal(err)
		}
		if out, err := exec.Command(codesign, "--force", "--sign", "-", "--options", "runtime", app).CombinedOutput(); err != nil {
			t.Fatalf("%s: %v: %s", arch, err, out)
		}
		theirs := read("MacOS/Hello")
		// Its padding at the end is whatever was in memory.
		p, err := parse(ours)
		if err != nil {
			t.Fatal(err)
		}
		end := p.signedAt + int(be.Uint32(ours[p.signedAt+4:]))
		if len(ours) != len(theirs) || !bytes.Equal(ours[:end], theirs[:end]) {
			for i := range min(len(ours), len(theirs)) {
				if ours[i] != theirs[i] {
					t.Errorf("%s: programs of %d and %d bytes differ from byte %d", arch, len(ours), len(theirs), i)
					break
				}
			}
		}
		if !bytes.Equal(list, read("_CodeSignature/CodeResources")) {
			t.Errorf("%s: the lists of files differ", arch)
		}
	}
}
