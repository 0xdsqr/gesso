package text

import (
	"fmt"
	"os"
	"sync"

	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/sfnt"
)

// Font is a parsed TrueType or OpenType font. A Font may be shared between
// goroutines.
type Font struct {
	sf       *sfnt.Font
	name     string
	data     []byte
	shared   bool
	fallback bool
	color    *sbixTable
	index    int
	mu       sync.Mutex
	faces    map[faceKey]*Face
}

var shared struct {
	sync.Mutex
	fonts map[string]*Font
}

type faceKey struct {
	size float32
	bold bool
}

// Parse reads a font from TrueType, OpenType or collection data, using the
// first font in a collection that has Latin glyphs. name is used in error
// messages and returned by [Font.Name]. data must not be changed afterwards.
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
			return &Font{sf: f, name: name, index: i, faces: map[faceKey]*Face{}}, nil
		}
	}
	return nil, fmt.Errorf("text: %s: no usable font in file", name)
}

// Load memory-maps and parses the font file at path. [Font.Close] unmaps it.
func Load(path string) (*Font, error) {
	data, err := mapFile(path)
	if err != nil {
		return nil, err
	}
	f, err := Parse(data, path)
	if err != nil {
		_ = unmapFile(data)
		return nil, err
	}
	f.data = data
	return f, nil
}

// Close releases a font returned by [Load]. Faces from it must not be used
// afterwards. Closing a shared system or fallback font does nothing.
func (f *Font) Close() error {
	if f.shared || f.data == nil {
		return nil
	}
	data := f.data
	f.mu.Lock()
	f.data, f.sf = nil, nil
	clear(f.faces)
	f.mu.Unlock()
	return unmapFile(data)
}

// Fallback returns the bundled Go Regular font, shared by every caller.
func Fallback() *Font {
	return sharedFont("goregular", func() *Font { return mustParse(goregular.TTF, "goregular") })
}

// FallbackMono returns the bundled Go Mono font, shared by every caller.
func FallbackMono() *Font {
	return sharedFont("gomono", func() *Font { return mustParse(gomono.TTF, "gomono") })
}

// SystemUI returns the platform's interface font, SF on macOS, shared by
// every caller. The GESSO_FONT environment variable names a font file to use
// instead. When neither is found it returns the Go Regular font.
func SystemUI() *Font {
	override := os.Getenv("GESSO_FONT")
	return sharedFont("ui:"+override, func() *Font {
		if f := first(override, systemUIPaths); f != nil {
			return f
		}
		return mustParse(goregular.TTF, "goregular")
	})
}

// SystemMono returns the platform's monospaced font, SF Mono on macOS, shared
// by every caller. The GESSO_MONO_FONT environment variable names a font file
// to use instead. When neither is found it returns the Go Mono font.
func SystemMono() *Font {
	override := os.Getenv("GESSO_MONO_FONT")
	return sharedFont("mono:"+override, func() *Font {
		if f := first(override, systemMonoPaths); f != nil {
			return f
		}
		return mustParse(gomono.TTF, "gomono")
	})
}

func sharedFont(key string, load func() *Font) *Font {
	shared.Lock()
	defer shared.Unlock()
	if f, ok := shared.fonts[key]; ok {
		return f
	}
	f := load()
	f.shared = true
	if shared.fonts == nil {
		shared.fonts = map[string]*Font{}
	}
	shared.fonts[key] = f
	return f
}

func mustParse(data []byte, name string) *Font {
	f, err := Parse(data, name)
	if err != nil {
		panic(err)
	}
	return f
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

var fallbacks struct {
	sync.Mutex
	fonts []*Font
	tried []bool
}

func fallbackFont(i int) *Font {
	fallbacks.Lock()
	defer fallbacks.Unlock()
	if fallbacks.tried == nil {
		fallbacks.fonts = make([]*Font, len(fallbackPaths))
		fallbacks.tried = make([]bool, len(fallbackPaths))
	}
	if !fallbacks.tried[i] {
		fallbacks.tried[i] = true
		if f, err := Load(fallbackPaths[i]); err == nil {
			f.shared, f.fallback = true, true
			f.color = parseSbix(f.data, f.index, f.sf.NumGlyphs())
			fallbacks.fonts[i] = f
		}
	}
	return fallbacks.fonts[i]
}

// Name returns the name or path the font was loaded with.
func (f *Font) Name() string { return f.name }

// Face returns the font at size points.
func (f *Font) Face(size float32) *Face { return f.face(faceKey{size, false}) }

// Bold returns the font at size points, emboldened by thickening its glyphs.
func (f *Font) Bold(size float32) *Face { return f.face(faceKey{size, true}) }

func (f *Font) face(k faceKey) *Face {
	f.mu.Lock()
	defer f.mu.Unlock()
	if fc, ok := f.faces[k]; ok {
		return fc
	}
	fc := newFace(f, k.size, k.bold)
	f.faces[k] = fc
	return fc
}
