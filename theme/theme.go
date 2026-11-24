package theme

import (
	"github.com/0xdsqr/vellum/gfx"
	"github.com/0xdsqr/vellum/text"
)

type Colors struct {
	Window  gfx.Color
	Surface gfx.Color
	Raised  gfx.Color
	Sunken  gfx.Color
	Border  gfx.Color
	Divider gfx.Color

	Text         gfx.Color
	TextMuted    gfx.Color
	TextSubtle   gfx.Color
	TextOnAccent gfx.Color

	Accent      gfx.Color
	AccentHover gfx.Color
	AccentSoft  gfx.Color
	Focus       gfx.Color

	Hover    gfx.Color
	Pressed  gfx.Color
	Selected gfx.Color

	Success gfx.Color
	Warning gfx.Color
	Danger  gfx.Color

	Shadow gfx.Color
	Scrim  gfx.Color
}

type Spacing struct {
	XS, S, M, L, XL, XXL float32
}

type Radii struct {
	S, M, L, Full float32
}

type Sizes struct {
	Control      float32
	ControlSmall float32
	Row          float32
	Focus        float32
}

type Type struct {
	Small       *text.Face
	SmallStrong *text.Face
	Body        *text.Face
	Strong      *text.Face
	Title       *text.Face
	Heading     *text.Face
	Mono        *text.Face
	Leading     float32
}

type Fonts struct {
	UI   *text.Font
	Mono *text.Font
}

type Theme struct {
	Dark   bool
	Color  Colors
	Space  Spacing
	Radius Radii
	Size   Sizes
	Type   Type
}

func System() Fonts { return Fonts{UI: text.SystemUI(), Mono: text.SystemMono()} }

func Fallback() Fonts { return Fonts{UI: text.Fallback(), Mono: text.FallbackMono()} }

func For(dark bool, f Fonts) *Theme {
	if dark {
		return Dark(f)
	}
	return Light(f)
}

func Dark(f Fonts) *Theme {
	t := base(f)
	t.Dark = true
	t.Color = Colors{
		Window:       gfx.Hex(0x0b0b0c),
		Surface:      gfx.Hex(0x161618),
		Raised:       gfx.Hex(0x1f1f22),
		Sunken:       gfx.Hex(0x111113),
		Border:       gfx.Hex(0x2c2c31),
		Divider:      gfx.Hex(0x232327),
		Text:         gfx.Hex(0xededef),
		TextMuted:    gfx.Hex(0xa1a1a8),
		TextSubtle:   gfx.Hex(0x6e6e76),
		TextOnAccent: gfx.Hex(0xffffff),
		Hover:        gfx.Hex(0xffffff).WithAlpha(0.06),
		Pressed:      gfx.Hex(0xffffff).WithAlpha(0.1),
		Success:      gfx.Hex(0x3ecf8e),
		Warning:      gfx.Hex(0xf5a524),
		Danger:       gfx.Hex(0xf2555a),
		Shadow:       gfx.Hex(0x000000).WithAlpha(0.45),
		Scrim:        gfx.Hex(0x000000).WithAlpha(0.4),
	}
	return t.WithAccent(gfx.Hex(0x8b6cf6))
}

func Light(f Fonts) *Theme {
	t := base(f)
	t.Color = Colors{
		Window:       gfx.Hex(0xf5f5f6),
		Surface:      gfx.Hex(0xffffff),
		Raised:       gfx.Hex(0xffffff),
		Sunken:       gfx.Hex(0xefeff1),
		Border:       gfx.Hex(0xdedee3),
		Divider:      gfx.Hex(0xebebee),
		Text:         gfx.Hex(0x18181b),
		TextMuted:    gfx.Hex(0x5b5b63),
		TextSubtle:   gfx.Hex(0x8e8e96),
		TextOnAccent: gfx.Hex(0xffffff),
		Hover:        gfx.Hex(0x000000).WithAlpha(0.045),
		Pressed:      gfx.Hex(0x000000).WithAlpha(0.08),
		Success:      gfx.Hex(0x16a36a),
		Warning:      gfx.Hex(0xc77c02),
		Danger:       gfx.Hex(0xdc2f36),
		Shadow:       gfx.Hex(0x000000).WithAlpha(0.16),
		Scrim:        gfx.Hex(0x000000).WithAlpha(0.2),
	}
	return t.WithAccent(gfx.Hex(0x7457ee))
}

func (t *Theme) WithAccent(c gfx.Color) *Theme {
	n := *t
	n.Color.Accent = c
	if t.Dark {
		n.Color.AccentHover = gfx.Lerp(c, gfx.Hex(0xffffff), 0.12)
		n.Color.AccentSoft = c.WithAlpha(0.22)
		n.Color.Selected = c.WithAlpha(0.2)
	} else {
		n.Color.AccentHover = gfx.Lerp(c, gfx.Hex(0x000000), 0.1)
		n.Color.AccentSoft = c.WithAlpha(0.14)
		n.Color.Selected = c.WithAlpha(0.12)
	}
	n.Color.Focus = c.WithAlpha(0.55)
	return &n
}

func base(f Fonts) *Theme {
	if f.UI == nil {
		f.UI = text.Fallback()
	}
	t := &Theme{
		Space:  Spacing{XS: 4, S: 8, M: 12, L: 16, XL: 24, XXL: 32},
		Radius: Radii{S: 4, M: 6, L: 10, Full: 9999},
		Size:   Sizes{Control: 28, ControlSmall: 22, Row: 32, Focus: 3},
		Type: Type{
			Small:       f.UI.Face(11),
			SmallStrong: f.UI.Bold(11),
			Body:        f.UI.Face(13),
			Strong:      f.UI.Bold(13),
			Title:       f.UI.Bold(15),
			Heading:     f.UI.Bold(20),
			Leading:     19,
		},
	}
	if f.Mono != nil {
		t.Type.Mono = f.Mono.Face(12)
	}
	return t
}
