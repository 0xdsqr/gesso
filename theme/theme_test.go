package theme

import (
	"testing"

	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/text"
)

func TestFor(t *testing.T) {
	f := Fallback()
	if d := For(true, f); !d.Dark {
		t.Error("For(true) is not dark")
	}
	if l := For(false, f); l.Dark {
		t.Error("For(false) is dark")
	}
}

func TestFacesAndTokens(t *testing.T) {
	for _, th := range []*Theme{Light(Fallback()), Dark(Fallback())} {
		ty := th.Type
		for name, f := range map[string]*text.Face{"Small": ty.Small, "Body": ty.Body, "Strong": ty.Strong, "Title": ty.Title, "Heading": ty.Heading, "Mono": ty.Mono} {
			if f == nil {
				t.Errorf("dark=%v: %s face is nil", th.Dark, name)
			}
		}
		if ty.Body.Size() != 13 || ty.Heading.Size() != 20 {
			t.Errorf("Body, Heading sizes = %v, %v", ty.Body.Size(), ty.Heading.Size())
		}
		if th.Color.Text == th.Color.Window || th.Color.Accent.A != 255 {
			t.Errorf("dark=%v: implausible colours %+v", th.Dark, th.Color)
		}
	}
}

func TestMissingFonts(t *testing.T) {
	th := Light(Fonts{})
	if th.Type.Body == nil {
		t.Error("no UI font should fall back to the built-in font")
	}
	if th.Type.Mono != nil {
		t.Error("no mono font should leave Mono nil")
	}
}

func TestWithAccent(t *testing.T) {
	base := Dark(Fallback())
	red := gfx.Hex(0xff0000)
	th := base.WithAccent(red)
	if base.Color.Accent == red {
		t.Error("WithAccent changed the original theme")
	}
	if th.Color.Accent != red || th.Color.AccentHover == red || th.Color.Focus.A == 255 {
		t.Errorf("derived accents = %+v", th.Color)
	}
	if th.Color.Text != base.Color.Text {
		t.Error("WithAccent changed other colours")
	}
}
