package bundle

import (
	"bytes"
	"crypto/sha256"
	"debug/macho"
	"encoding/xml"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/0xdsqr/gesso/gfx"
)

// machO returns a small program that parses but does not run, with room for
// one more load command, or none.
func machO(cpu macho.Cpu, size int, room bool) []byte {
	const text = 4096
	b := make([]byte, text+size)
	for i := range b[text:] {
		b[text+i] = byte(i * 7)
	}
	var cmds []byte
	u32 := func(vs ...uint32) {
		for _, v := range vs {
			cmds = le.AppendUint32(cmds, v)
		}
	}
	segment := func(name string, off, size uint64, sections uint32) {
		u32(loadSegment64, 72+80*sections)
		cmds = append(cmds, (name + strings.Repeat("\x00", 16-len(name)))...)
		for _, v := range []uint64{off, size, off, size} {
			cmds = le.AppendUint64(cmds, v)
		}
		u32(5, 5, sections, 0)
	}
	commands := uint32(72 + 80 + 72 + 24)
	first := uint32(text)
	if !room {
		first = 32 + commands + 8
	}
	segment("__TEXT", 0, text, 1)
	cmds = append(cmds, "__text\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00__TEXT\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00"...)
	cmds = le.AppendUint64(cmds, uint64(first))
	cmds = le.AppendUint64(cmds, 16)
	u32(first, 0, 0, 0, 0, 0, 0, 0)
	segment("__LINKEDIT", text, uint64(size), 0)
	u32(loadBuildVersion, 24, 1, 13<<16|2<<8, 26<<16, 0)
	head := b[:0]
	for _, v := range []uint32{macho.Magic64, uint32(cpu), 0, uint32(macho.TypeExec), 3, commands, 0, 0} {
		head = le.AppendUint32(head, v)
	}
	copy(b[32:], cmds)
	return b
}

// verify checks a signature the way the system does.
func verify(t *testing.T, b []byte, id string, info, resources []byte) {
	t.Helper()
	p, err := parse(b)
	if err != nil {
		t.Fatal(err)
	}
	if p.signature == 0 {
		t.Fatal("not signed")
	}
	room := int(le.Uint32(b[p.signature+12:]))
	seg := b[p.linkedit:]
	if p.signedAt+room != len(b) || le.Uint64(seg[40:])+le.Uint64(seg[48:]) != uint64(len(b)) || le.Uint64(seg[32:]) < le.Uint64(seg[48:]) {
		t.Errorf("signature of %d bytes at %d in a file of %d", room, p.signedAt, len(b))
	}
	super := b[p.signedAt:]
	if be.Uint32(super) != magicSuperBlob || int(be.Uint32(super[4:])) > room {
		t.Fatalf("super blob % x", super[:12])
	}
	d := super[be.Uint32(super[16:]):]
	u := func(at int) int { return int(be.Uint32(d[at:])) }
	hashes, ident, special, pages, limit, page := u(16), u(20), u(24), u(28), u(32), 1<<d[39]
	if got, _, _ := bytes.Cut(d[ident:], []byte{0}); string(got) != id {
		t.Errorf("identifier %q", got)
	}
	if special != 3 || limit != p.signedAt || pages != (limit+page-1)/page {
		t.Errorf("%d special hashes and %d pages up to %d", special, pages, limit)
	}
	slot := func(i int) []byte { return d[hashes+i*32 : hashes+i*32+32] }
	for i := range pages {
		if h := sha256.Sum256(b[i*page : min((i+1)*page, limit)]); !bytes.Equal(slot(i), h[:]) {
			t.Fatalf("wrong hash of page %d", i)
		}
	}
	for i, data := range map[int][]byte{-1: info, -3: resources} {
		if h := sha256.Sum256(data); !bytes.Equal(slot(i), h[:]) {
			t.Errorf("wrong hash in slot %d", i)
		}
	}
}

func TestSign(t *testing.T) {
	info, resources := []byte("info"), []byte("resources")
	for _, cpu := range []macho.Cpu{macho.CpuArm64, macho.CpuAmd64} {
		for _, size := range []int{1, 16, 4096, 50001} {
			once, err := sign(machO(cpu, size, true), "com.example.a", info, resources)
			if err != nil {
				t.Fatal(err)
			}
			verify(t, once, "com.example.a", info, resources)
			// Signing again replaces the signature, whatever its size.
			longer, err := sign(once, "com.example.a.longer.name", info, resources)
			if err != nil {
				t.Fatal(err)
			}
			verify(t, longer, "com.example.a.longer.name", info, resources)
			again, err := sign(longer, "com.example.a", info, resources)
			if err != nil || !bytes.Equal(once, again) {
				t.Errorf("%v %d: signing twice is not the same as once: %v", cpu, size, err)
			}
		}
	}
	if _, err := sign(machO(macho.CpuAmd64, 16, false), "com.example.a", nil, nil); err == nil {
		t.Error("signed a program with no room for the command")
	}
	bad := machO(macho.CpuArm64, 100, true)
	for _, b := range [][]byte{nil, []byte("#!/bin/sh"), bad[:100], bad[:32]} {
		if _, err := sign(b, "a.b", nil, nil); !errors.Is(err, errNotProgram) {
			t.Errorf("signing %d bytes: %v", len(b), err)
		}
	}
}

func FuzzSign(f *testing.F) {
	b := machO(macho.CpuArm64, 100, true)
	f.Add(b)
	s, _ := sign(b, "a.b", nil, nil)
	f.Add(s)
	f.Fuzz(func(_ *testing.T, b []byte) { _, _ = sign(b, "a.b", nil, nil) })
}

func testIcon(size int) *gfx.Image {
	m := image.NewRGBA(image.Rect(0, 0, size, size))
	for i := range m.Pix {
		m.Pix[i] = 255
	}
	m.SetRGBA(0, 0, color.RGBA{A: 255})
	return gfx.NewImage(m)
}

func TestIcns(t *testing.T) {
	for size, want := range map[int]int{128: 3, 300: 5, 1024: 8, 1500: 8} {
		b, err := icns(testIcon(size))
		if err != nil {
			t.Fatal(err)
		}
		if string(b[:4]) != "icns" || int(be.Uint32(b[4:])) != len(b) {
			t.Fatalf("header % x for %d bytes", b[:8], len(b))
		}
		n := 0
		for at := 8; at < len(b); n++ {
			end := at + int(be.Uint32(b[at+4:]))
			c, err := png.DecodeConfig(bytes.NewReader(b[at+8 : end]))
			if err != nil {
				t.Fatal(err)
			}
			for _, s := range iconSizes {
				if s.code == string(b[at:at+4]) && s.size != c.Width {
					t.Errorf("%s is %d pixels wide", s.code, c.Width)
				}
			}
			at = end
		}
		if n != want {
			t.Errorf("a %d pixel icon gives %d pictures, want %d", size, n, want)
		}
	}
	if _, err := icns(testIcon(64)); err == nil {
		t.Error("took a tiny icon")
	}
	if _, err := icns(gfx.NewImage(image.NewRGBA(image.Rect(0, 0, 200, 300)))); err == nil {
		t.Error("took an icon that is not square")
	}
}

func options() Options {
	return Options{
		Name: "Tom & Jerry", ID: "com.example.tom", Version: "1.2.3", Icon: testIcon(128), MenuBarOnly: true,
		Binaries: [][]byte{machO(macho.CpuArm64, 5000, true), machO(macho.CpuAmd64, 9000, true)},
	}
}

func TestWrite(t *testing.T) {
	dir := t.TempDir()
	for range 2 { // the second replaces the first
		app, err := Write(dir, options())
		if err != nil {
			t.Fatal(err)
		}
		if app != filepath.Join(dir, "Tom & Jerry.app") {
			t.Errorf("wrote %s", app)
		}
	}
	if left, _ := os.ReadDir(dir); len(left) != 1 {
		t.Errorf("left %v", left)
	}
	read := func(name string) []byte {
		b, err := os.ReadFile(filepath.Join(dir, "Tom & Jerry.app", "Contents", name))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	info, resources := read("Info.plist"), read("_CodeSignature/CodeResources")
	for _, p := range [][]byte{info, resources} {
		d := xml.NewDecoder(bytes.NewReader(p))
		for {
			if _, err := d.Token(); err == io.EOF {
				break
			} else if err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, want := range []string{
		"<key>CFBundleExecutable</key>\n\t<string>Tom &amp; Jerry</string>",
		"<key>CFBundleIconFile</key>\n\t<string>AppIcon</string>",
		"<key>CFBundleVersion</key>\n\t<string>1.2.3</string>",
		"<key>LSMinimumSystemVersion</key>\n\t<string>13.2</string>",
		"<key>LSUIElement</key>\n\t<true/>",
	} {
		if !strings.Contains(string(info), want) {
			t.Errorf("Info.plist lacks %s", want)
		}
	}
	program := read("MacOS/Tom & Jerry")
	if st, _ := os.Stat(filepath.Join(dir, "Tom & Jerry.app/Contents/MacOS/Tom & Jerry")); st.Mode()&0o111 == 0 {
		t.Error("the program cannot be run")
	}
	fat, err := macho.NewFatFile(bytes.NewReader(program))
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range fat.Arches {
		if a.Offset%(1<<a.Align) != 0 {
			t.Errorf("%v at %d", a.Cpu, a.Offset)
		}
		verify(t, program[a.Offset:a.Offset+a.Size], "com.example.tom", info, resources)
	}
}

// An app copied from the Nix store cannot be written to.
func TestWriteReplacesReadOnly(t *testing.T) {
	dir := t.TempDir()
	app, err := Write(dir, options())
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{"Contents/Resources", "Contents/MacOS", "Contents"} {
		if err := os.Chmod(filepath.Join(app, d), 0o555); err != nil {
			t.Fatal(err)
		}
	}
	o := options()
	o.Version = "2.0"
	if _, err := Write(dir, o); err != nil {
		t.Fatal(err)
	}
	info, err := os.ReadFile(filepath.Join(app, "Contents/Info.plist"))
	if err != nil || !strings.Contains(string(info), "<string>2.0</string>") {
		t.Errorf("not replaced: %v", err)
	}
	if left, _ := os.ReadDir(dir); len(left) != 1 {
		t.Errorf("left %v", left)
	}
}

func TestUniversal(t *testing.T) {
	two := options().Binaries
	fat, err := universal(two)
	if err != nil {
		t.Fatal(err)
	}
	got, err := split(fat)
	if err != nil || len(got) != 2 || !bytes.Equal(got[0], two[0]) || !bytes.Equal(got[1], two[1]) {
		t.Errorf("split gave %d programs: %v", len(got), err)
	}
	if _, err := split(fat[:len(fat)-1]); err == nil {
		t.Error("split a file that is cut short")
	}
}

func TestWriteRefuses(t *testing.T) {
	dir := t.TempDir()
	for name, change := range map[string]func(*Options){
		"no name":        func(o *Options) { o.Name = "" },
		"a path":         func(o *Options) { o.Name = "../x" },
		"hidden":         func(o *Options) { o.Name = ".x" },
		"no identifier":  func(o *Options) { o.ID = "" },
		"one word":       func(o *Options) { o.ID = "chat" },
		"underscore":     func(o *Options) { o.ID = "com.my_app" },
		"version":        func(o *Options) { o.Version = "v1" },
		"no program":     func(o *Options) { o.Binaries = nil },
		"not a program":  func(o *Options) { o.Binaries[1] = []byte("hello") },
		"same processor": func(o *Options) { o.Binaries[1] = o.Binaries[0] },
	} {
		o := options()
		change(&o)
		if app, err := Write(dir, o); err == nil {
			t.Errorf("%s: wrote %s", name, app)
		}
	}
	// Nor may another app be replaced.
	o := options()
	other := filepath.Join(dir, "Tom & Jerry.app")
	if _, err := Write(dir, o); err != nil {
		t.Fatal(err)
	}
	o.ID = "com.example.jerry"
	if _, err := Write(dir, o); err == nil {
		t.Error("replaced a different app")
	}
	if err := os.RemoveAll(other); err != nil {
		t.Fatal(err)
	}
	// A folder that is not an app is somebody's work.
	mine := filepath.Join(dir, "Tom & Jerry.app")
	if err := os.WriteFile(filepath.Join(dir, "keep"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(mine, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Write(dir, options()); err == nil {
		t.Error("replaced a folder that is not an app")
	}
	if left, _ := os.ReadDir(dir); len(left) != 2 {
		t.Errorf("left %v", left)
	}
}
