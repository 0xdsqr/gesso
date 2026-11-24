package text

import (
	"fmt"
	"os"

	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/sfnt"
)

type Font struct {
	sf    *sfnt.Font
	name  string
	faces map[faceKey]*Face
}

type faceKey struct {
	size float32
	bold bool
}

func Parse(data []byte, name string) (*Font, error) {
	c, err := sfnt.ParseCollection(data)
	if err != nil {
		return nil, fmt.Errorf("text: parse %s: %w", name, err)
	}
	for i := range c.NumFonts() {
		f, err := c.Font(i)
		if err != nil {
			continue
		}
		var b sfnt.Buffer
		if _, err := f.GlyphIndex(&b, 'a'); err == nil {
			return &Font{sf: f, name: name, faces: map[faceKey]*Face{}}, nil
		}
	}
	return nil, fmt.Errorf("text: %s: no usable font in file", name)
}

func Load(path string) (*Font, error) {
	data, err := mapFile(path)
	if err != nil {
		return nil, err
	}
	return Parse(data, path)
}

func Fallback() *Font {
	f, err := Parse(goregular.TTF, "goregular")
	if err != nil {
		panic(err)
	}
	return f
}

func FallbackMono() *Font {
	f, err := Parse(gomono.TTF, "gomono")
	if err != nil {
		panic(err)
	}
	return f
}

func SystemUI() *Font {
	if f := first(os.Getenv("VELLUM_FONT"), systemUIPaths); f != nil {
		return f
	}
	return Fallback()
}

func SystemMono() *Font {
	if f := first(os.Getenv("VELLUM_MONO_FONT"), systemMonoPaths); f != nil {
		return f
	}
	return FallbackMono()
}

func first(override string, paths []string) *Font {
	if override != "" {
		paths = append([]string{override}, paths...)
	}
	for _, p := range paths {
		if f, err := Load(p); err == nil {
			return f
		}
	}
	return nil
}

func (f *Font) Name() string { return f.name }

func (f *Font) Face(size float32) *Face { return f.face(faceKey{size, false}) }

func (f *Font) Bold(size float32) *Face { return f.face(faceKey{size, true}) }

func (f *Font) face(k faceKey) *Face {
	if fc, ok := f.faces[k]; ok {
		return fc
	}
	fc := newFace(f, k.size, k.bold)
	f.faces[k] = fc
	return fc
}
