// Package theme holds the design tokens widgets draw with: colours, spacing,
// corner radii, control sizes and type, in matching light and dark sets.
//
// Build one with [For], [Light] or [Dark], tint it with [Theme.WithAccent], and
// pass it to the widgets. Themes are values; derive a new one rather than
// changing one that is in use.
package theme

import (
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/text"
)

// Colors are the theme's colour tokens.
type Colors struct {
	// Window is the window background.
	Window gfx.Color
	// Surface is the background of cards and panels.
	Surface gfx.Color
	// Raised is the background of controls and popovers that sit above a surface.
	Raised gfx.Color
	// Sunken is the background of wells, tracks and text fields.
	Sunken gfx.Color
	// Border outlines controls and panels.
	Border gfx.Color
	// Divider separates rows and sections.
	Divider gfx.Color

	// Text is the primary text colour.
	Text gfx.Color
	// TextMuted is secondary text, such as descriptions.
	TextMuted gfx.Color
	// TextSubtle is the faintest text, such as placeholders and hints.
	TextSubtle gfx.Color
	// TextOnAccent is text drawn on an Accent background.
	TextOnAccent gfx.Color

	// Accent marks primary actions and selected controls.
	Accent gfx.Color
	// AccentHover is Accent under the pointer.
	AccentHover gfx.Color
	// AccentSoft is a translucent Accent for tinted backgrounds.
	AccentSoft gfx.Color
	// Focus is the keyboard focus ring.
	Focus gfx.Color

	// Hover is a translucent overlay for items under the pointer.
	Hover gfx.Color
	// Pressed is a translucent overlay for items being pressed.
	Pressed gfx.Color
	// Selected is the background of selected rows and text.
	Selected gfx.Color

	// Success marks positive states.
	Success gfx.Color
	// Warning marks states that need attention.
	Warning gfx.Color
	// Danger marks errors and destructive actions.
	Danger gfx.Color

	// Shadow is the colour of drop shadows under overlays.
	Shadow gfx.Color
	// Scrim dims the window behind a modal dialog.
	Scrim gfx.Color
}

// Spacing is the spacing scale for padding and gaps, from extra small to
// extra-extra large, in points.
type Spacing struct {
	XS, S, M, L, XL, XXL float32
}

// Radii are corner radii in points. Full is large enough to make a pill or
// circle of any control.
type Radii struct {
	S, M, L, Full float32
}

// Sizes are standard control dimensions in points.
type Sizes struct {
	// Control is the height of buttons, inputs and selects.
	Control float32
	// ControlSmall is the height of compact controls.
	ControlSmall float32
	// Row is the height of list and menu rows.
	Row float32
	// Focus is the width of the keyboard focus ring.
	Focus float32
}

// Type is the type scale: the faces text is drawn with, and the line height.
type Type struct {
	// Small is captions and fine print.
	Small *text.Face
	// SmallStrong is bold Small, for section labels.
	SmallStrong *text.Face
	// Body is the default face for labels and content.
	Body *text.Face
	// Strong is bold Body.
	Strong *text.Face
	// Title is for window and dialog titles.
	Title *text.Face
	// Heading is for page headings.
	Heading *text.Face
	// Mono is a monospaced face for code, or nil when no monospaced font was
	// given.
	Mono *text.Face
	// Leading is the line height of Body text in points.
	Leading float32
}

// Fonts are the font families a theme builds its faces from.
type Fonts struct {
	// UI is the font for interface text.
	UI *text.Font
	// Mono is the monospaced font, or nil for none.
	Mono *text.Font
}

// Theme is a complete set of design tokens.
type Theme struct {
	// Dark reports whether the theme is for a dark appearance.
	Dark bool
	// Color holds the colour tokens.
	Color Colors
	// Space holds the spacing scale.
	Space Spacing
	// Radius holds the corner radii.
	Radius Radii
	// Size holds standard control dimensions.
	Size Sizes
	// Type holds the type scale.
	Type Type
}

// System returns the platform's interface and monospaced fonts (SF and SF Mono
// on macOS), falling back to the bundled Go fonts where those are missing.
func System() Fonts { return Fonts{UI: text.SystemUI(), Mono: text.SystemMono()} }

// Fallback returns the bundled Go fonts, which are always available.
func Fallback() Fonts { return Fonts{UI: text.Fallback(), Mono: text.FallbackMono()} }

// For returns the dark theme when dark is true and the light theme otherwise.
func For(dark bool, f Fonts) *Theme {
	if dark {
		return Dark(f)
	}
	return Light(f)
}

// Dark returns the dark theme built from f.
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

// Light returns the light theme built from f.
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

// WithAccent returns a copy of the theme with c as its accent colour, and the
// hover, soft, selected and focus colours derived from it. t is not changed.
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
