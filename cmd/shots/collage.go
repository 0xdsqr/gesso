package main

import (
	"fmt"
	"path/filepath"

	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/theme"
)

// tile is a scene in the collage and the height it gets there.
type tile struct {
	name string
	h    float32
}

// collage lists the scenes pictured together in the main README, column by
// column. The columns must come out equally tall.
var collage = [][]tile{
	{{"controls", 252}, {"menus", 246}, {"drawing", 316}, {"buttons", 116}},
	{{"scripts", 216}, {"list", 290}, {"dialog", 250}, {"media", 174}},
	{{"text", 264}, {"fields", 222}, {"tiles", 340}, {"ime", 104}},
}

const (
	collageColumn = 440 // the width of a column
	collageGap    = 16
	collageRadius = 12
)

// drawCollage lays the scenes out side by side on a transparent canvas.
// Each is drawn afresh at the column's width, so text is the same size in
// all of them.
func drawCollage(t *theme.Theme) (*gfx.Canvas, error) {
	byName := map[string]scene{}
	for _, s := range scenes {
		byName[s.name] = s
	}
	var height float32
	for i, col := range collage {
		h := float32(collageGap * (len(col) - 1))
		for _, tl := range col {
			h += tl.h
		}
		if i > 0 && h != height {
			return nil, fmt.Errorf("collage: column %d is %g tall, the first is %g", i+1, h, height)
		}
		height = h
	}
	width := len(collage)*(collageColumn+collageGap) - collageGap
	c := gfx.NewCanvas(width*scale, int(height*scale), scale)
	for i, col := range collage {
		at := geom.Rect{X: float32(i * (collageColumn + collageGap)), W: collageColumn}
		for _, tl := range col {
			s, ok := byName[tl.name]
			if !ok {
				return nil, fmt.Errorf("collage: no scene %q", tl.name)
			}
			s.w, s.h, at.H = collageColumn, tl.h, tl.h
			c.DrawImage(gfx.NewImage(render(s, t).Image()), at, collageRadius)
			c.StrokeRoundRect(at, collageRadius, 1, t.Color.Border)
			at.Y += tl.h + collageGap
		}
	}
	return c, nil
}

// saveCollage draws the collage in both themes.
func saveCollage(out string, fonts theme.Fonts) error {
	for _, dark := range []bool{false, true} {
		c, err := drawCollage(theme.For(dark, fonts))
		if err != nil {
			return err
		}
		path := filepath.Join(out, "images", "collage-"+mode(dark)+".png")
		if err := save(path, c); err != nil {
			return err
		}
		fmt.Printf("%-14s %-5s %s\n", "collage", mode(dark), path)
	}
	return nil
}
