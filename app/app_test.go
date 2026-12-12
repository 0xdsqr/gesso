package app

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/theme"
	"github.com/0xdsqr/gesso/ui"
)

func box(cx *ui.Ctx) *ui.Node {
	return ui.Col(ui.Row().Key("box").W(10).H(10).Bg(gfx.Hex(0xff0000))).Pad(geom.All(5))
}

func TestRunDrawsToPNG(t *testing.T) {
	path := filepath.Join(t.TempDir(), "out.png")
	t.Setenv("GESSO_PNG", path)
	t.Setenv("GESSO_APPEARANCE", "light")
	root := ui.NewRoot(box)
	if err := Run(root, Options{Title: "Test", Width: 40, Height: 30}); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 80 || b.Dy() != 60 {
		t.Errorf("image is %v, want 80×60 (2× the window)", b)
	}
	if r, g, b, _ := img.At(20, 20).RGBA(); r>>8 != 255 || g>>8 != 0 || b>>8 != 0 {
		t.Errorf("pixel inside the box is %d,%d,%d, want red", r>>8, g>>8, b>>8)
	}
	if root.Theme().Dark {
		t.Error("GESSO_APPEARANCE=light gave a dark theme")
	}
}

func TestRunUsesTheGivenTheme(t *testing.T) {
	t.Setenv("GESSO_PNG", filepath.Join(t.TempDir(), "out.png"))
	t.Setenv("GESSO_APPEARANCE", "dark")
	var asked []bool
	root := ui.NewRoot(box)
	err := Run(root, Options{Theme: func(dark bool) *theme.Theme {
		asked = append(asked, dark)
		return theme.For(dark, theme.Fallback())
	}})
	if err != nil {
		t.Fatal(err)
	}
	if len(asked) != 1 || !asked[0] {
		t.Errorf("Theme called with %v, want [true]", asked)
	}
}

func TestRender(t *testing.T) {
	root := ui.NewRoot(box)
	c := Render(root, 50, 20, 3)
	if c.Width != 150 || c.Height != 60 || c.Scale != 3 {
		t.Errorf("canvas %d×%d @%v, want 150×60 @3", c.Width, c.Height, c.Scale)
	}
	if root.Find("box").Frame() != (geom.Rect{X: 5, Y: 5, W: 10, H: 10}) {
		t.Errorf("box at %+v", root.Find("box").Frame())
	}
	if err := SavePNG(filepath.Join(t.TempDir(), "missing", "x.png"), c); err == nil {
		t.Error("SavePNG into a missing directory succeeded")
	}
}

func ExampleRender() {
	root := ui.NewRoot(func(cx *ui.Ctx) *ui.Node {
		return ui.Label("Hello", cx.Theme().Type.Body, cx.Theme().Color.Text)
	})
	c := Render(root, 200, 100, 2)
	_ = SavePNG(filepath.Join(os.TempDir(), "hello.png"), c)
}
