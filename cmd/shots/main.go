// Command shots renders the scenes in scenes.go to PNGs, in light and dark,
// and writes examples/README.md with each picture next to the code that drew
// it. It also draws the collage and the sample apps in the main README. Every pixel
// comes from the same CPU renderer a window uses, so the pictures are exactly
// what an app shows.
//
// Run it from the repository root:
//
//	go run ./cmd/shots
package main

import (
	"bytes"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"time"

	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/input"
	"github.com/0xdsqr/gesso/theme"
	"github.com/0xdsqr/gesso/ui"
)

// scene is one picture: a view, the window size it is drawn at, and what
// the user does before the picture is taken.
type scene struct {
	name  string
	title string
	w, h  float32
	view  func(cx *ui.Ctx) *ui.Node
	act   func(d *driver)
}

const scale = 2

func main() {
	out := flag.String("out", "examples", "directory for README.md and images/")
	only := flag.String("only", "", "render just the scene with this name, or the collage")
	apps := flag.Bool("apps", true, "also draw the sample apps pictured in the README")
	appsOut := flag.String("apps-out", "examples/images", "directory for the sample app pictures")
	flag.Parse()

	docs, err := sceneDocs("cmd/shots/scenes.go")
	if err != nil {
		fail(err)
	}
	if err := os.MkdirAll(filepath.Join(*out, "images"), 0o755); err != nil {
		fail(err)
	}
	fonts := theme.System()
	var md strings.Builder
	md.WriteString(readmeHead)
	for _, s := range scenes {
		fn := funcName(s.view)
		doc, ok := docs[fn]
		if !ok {
			fail(fmt.Errorf("no source for %s in scenes.go", fn))
		}
		if *only == "" || *only == s.name {
			for _, dark := range []bool{false, true} {
				start := time.Now()
				c := render(s, theme.For(dark, fonts))
				path := filepath.Join(*out, "images", s.name+"-"+mode(dark)+".png")
				if err := save(path, c); err != nil {
					fail(err)
				}
				fmt.Printf("%-14s %-5s %4.0f×%-4.0f %6.1f ms\n", s.name, mode(dark), s.w, s.h, float64(time.Since(start).Microseconds())/1000)
			}
		}
		fmt.Fprintf(&md, "## %s\n\n%s\n\n", s.title, doc.comment)
		fmt.Fprintf(&md, "<picture>\n  <source media=\"(prefers-color-scheme: dark)\" srcset=\"images/%[1]s-dark.png\">\n  <img alt=\"%[2]s\" src=\"images/%[1]s-light.png\" width=\"%.0[3]f\">\n</picture>\n\n", s.name, s.title, s.w)
		fmt.Fprintf(&md, "```go\n%s\n```\n\n", doc.source)
	}
	if *only == "" {
		if err := os.WriteFile(filepath.Join(*out, "README.md"), []byte(md.String()), 0o644); err != nil {
			fail(err)
		}
	}
	if *only == "" || *only == "collage" {
		if err := saveCollage(*out, fonts); err != nil {
			fail(err)
		}
	}
	if *apps {
		if err := os.MkdirAll(*appsOut, 0o755); err != nil {
			fail(err)
		}
		for _, shot := range appShots {
			name := shot.name
			for _, dark := range []bool{false, true} {
				path := filepath.Join(*appsOut, name+"-"+mode(dark)+".png")
				start := time.Now()
				cmd := exec.Command("go", append([]string{"run", "./examples/" + shot.app}, shot.args...)...)
				cmd.Env = append(os.Environ(), "GESSO_PNG="+path, "GESSO_APPEARANCE="+mode(dark))
				cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
				if err := cmd.Run(); err != nil {
					fail(fmt.Errorf("%s: %w", name, err))
				}
				fmt.Printf("%-14s %-5s %s (%.1fs)\n", name, mode(dark), path, time.Since(start).Seconds())
			}
		}
	}
}

// appShots are the example apps pictured in the main README. Each is drawn
// by running it with GESSO_PNG set; see package app.
var appShots = []struct {
	name string // the picture's name
	app  string // the directory under examples
	args []string
}{
	{name: "workbench", app: "workbench"},
	{name: "chat", app: "chat"},
	{name: "diff", app: "diff", args: []string{"-split"}},
	{name: "canvas", app: "tiles"},
}

const readmeHead = `# Examples

Every picture here was drawn by the code beside it, headlessly, with ` + "`go run ./cmd/shots`" + `. Nothing is mocked up: the shots come from the same CPU renderer a window uses, at 2× scale, in the light or dark theme to match your system.

The full apps sit next to this file: [workbench](workbench), [chat](chat), [diff](diff), [tiles](tiles) on an infinite canvas, and the interactive [gallery](gallery) of every widget; [hello](hello) and [rows](rows) are the launch benchmarks. Run any of them with ` + "`go run ./examples/chat`" + `, or draw one to a file with ` + "`GESSO_PNG=chat.png go run ./examples/chat`" + `. The feature scenes below live in [cmd/shots/scenes.go](../cmd/shots/scenes.go).

Every view is a plain Go function from a [ui.Ctx](https://pkg.go.dev/github.com/0xdsqr/gesso/ui#Ctx) to a tree of [ui.Node](https://pkg.go.dev/github.com/0xdsqr/gesso/ui#Node)s, rebuilt each frame. State lives in your own variables, or in [ui.State](https://pkg.go.dev/github.com/0xdsqr/gesso/ui#State) keyed by name as here.

`

func render(s scene, t *theme.Theme) *gfx.Canvas {
	r := ui.NewRoot(func(cx *ui.Ctx) *ui.Node {
		return ui.Col(s.view(cx)).Pad(geom.All(cx.Theme().Space.XL))
	})
	r.SetTheme(t)
	c := gfx.NewCanvas(int(s.w*scale), int(s.h*scale), scale)
	d := &driver{r: r, c: c}
	r.Draw(c)
	if s.act != nil {
		s.act(d)
	}
	for i := 0; r.Animating() && i < 120; i++ {
		time.Sleep(10 * time.Millisecond)
		r.Draw(c)
	}
	r.RepaintAll()
	r.Draw(c)
	if d.after != nil {
		d.after(c)
	}
	return c
}

func save(path string, c *gfx.Canvas) error {
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	if err := enc.Encode(&buf, c.Image()); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}

func mode(dark bool) string {
	if dark {
		return "dark"
	}
	return "light"
}

// driver plays the user: it sends input to the root and redraws after each
// event, as a window would.
type driver struct {
	r     *ui.Root
	c     *gfx.Canvas
	after func(c *gfx.Canvas)
}

func (d *driver) send(evs ...input.Event) {
	for _, ev := range evs {
		d.r.Handle(ev)
		d.r.Draw(d.c)
	}
}

func (d *driver) at(key string) geom.Point {
	n := d.r.Find(key)
	if n == nil {
		fail(fmt.Errorf("no node %q", key))
	}
	f := n.Frame()
	return geom.Point{X: f.X + f.W/2, Y: f.Y + f.H/2}
}

func (d *driver) click(key string) {
	p := d.at(key)
	d.send(input.Event{Kind: input.MouseDown, Pos: p, Clicks: 1}, input.Event{Kind: input.MouseUp, Pos: p, Clicks: 1})
}

func (d *driver) hover(key string) { d.send(input.Event{Kind: input.MouseMove, Pos: d.at(key)}) }

func (d *driver) key(k input.Key, mods input.Modifiers) {
	d.send(input.Event{Kind: input.KeyDown, Key: k, Mods: mods})
}

func (d *driver) typ(s string) {
	for _, r := range s {
		d.send(input.Event{Kind: input.KeyDown, Key: input.Key(r), Text: string(r)})
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "shots:", err)
	os.Exit(1)
}

type sceneDoc struct{ comment, source string }

// sceneDocs reads each function's doc comment and body from the scenes
// file, so the README shows the code that drew each picture.
func sceneDocs(path string) (map[string]sceneDoc, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	docs := map[string]sceneDoc{}
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Doc == nil {
			continue
		}
		code := string(src[fset.Position(fn.Pos()).Offset:fset.Position(fn.End()).Offset])
		comment := strings.TrimSpace(fn.Doc.Text())
		comment = strings.Join(strings.Fields(comment), " ")
		docs[fn.Name.Name] = sceneDoc{comment: comment, source: code}
	}
	return docs, nil
}

func funcName(fn any) string {
	name := runtime.FuncForPC(reflect.ValueOf(fn).Pointer()).Name()
	return name[strings.LastIndex(name, ".")+1:]
}
