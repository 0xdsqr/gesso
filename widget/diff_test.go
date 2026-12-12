package widget

import (
	"strconv"
	"strings"
	"testing"

	"github.com/0xdsqr/gesso/diff"
	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/input"
	"github.com/0xdsqr/gesso/theme"
	"github.com/0xdsqr/gesso/ui"
)

// codeLines returns n distinct lines of Go-like code.
func codeLines(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = "\tv" + strconv.Itoa(i) + " := compute(ctx, \"key-" + strconv.Itoa(i) + "\")"
	}
	return out
}

// changed returns lines with every step-th line edited and a line added
// after every (step+1)-th.
func changed(lines []string, step int) []string {
	out := make([]string, 0, len(lines)+len(lines)/step)
	for i, l := range lines {
		switch {
		case i%step == step/2:
			out = append(out, strings.Replace(l, "compute", "computeFast", 1))
		case i%(step+1) == 0 && i > 0:
			out = append(out, l, "\tlog.Println(\"added "+strconv.Itoa(i)+"\")")
		default:
			out = append(out, l)
		}
	}
	return out
}

func fixture(n, step, context int) *diff.File {
	a := codeLines(n)
	return diff.Compare(strings.Join(a, "\n"), strings.Join(changed(a, step), "\n"), context)
}

// listRows returns the rows the list built for this frame.
func listRows(a *app) []*ui.Node { return a.r.Find("diff").Children() }

func TestDiffRows(t *testing.T) {
	f := diff.Compare("a\nb\nc\nd\ne\nf\ng\nh\ni\nj\nk\nl\n", "a\nb\nc\nD\ne\nf\ng\nh\ni\nj\nk\nl\nm\n", 1)
	if len(f.Hunks) != 2 {
		t.Fatalf("fixture has %d hunks", len(f.Hunks))
	}
	split := false
	a := newApp(func(cx *ui.Ctx) *ui.Node {
		return ui.Col(Diff{File: f, Split: split}.Node(cx, "diff").Grow(1))
	})
	// Unified: header, c, -d, +D, e, header, l, +m.
	if got := len(listRows(a)); got != 8 {
		t.Fatalf("unified built %d rows, want 8", got)
	}
	split = true
	a.r.Draw(a.c)
	// Split: header, c, d|D, e, header, l, |m.
	if got := len(listRows(a)); got != 7 {
		t.Fatalf("split built %d rows, want 7", got)
	}
	// The gap between the hunks, f to k, expands on click; with only six
	// hidden lines one click shows them all and the header goes away.
	a.click("diff:gap:1")
	if got := len(listRows(a)); got != 12 {
		t.Fatalf("after expanding built %d rows, want 12", got)
	}
	if a.r.Find("diff:gap:1") != nil {
		t.Error("expanded gap still has a header row")
	}
	a.click("diff:gap:0")
	if got := len(listRows(a)); got != 13 {
		t.Fatalf("after expanding the top built %d rows, want 14", got)
	}
}

func TestDiffExpandsInSteps(t *testing.T) {
	f := fixture(400, 100, 3)
	var v *diffView
	a := newApp(func(cx *ui.Ctx) *ui.Node {
		v = ui.State[diffView](cx, "diff")
		return ui.Col(Diff{File: f}.Node(cx, "diff").Grow(1))
	})
	before := len(v.rows)
	hidden := v.gaps[1].Count
	a.click("diff:gap:1")
	if got := len(v.rows) - before; got != expandStep {
		t.Fatalf("one click added %d rows, want %d", got, expandStep)
	}
	if !strings.HasSuffix(v.labels[1], strconv.Itoa(hidden-expandStep)+" unchanged lines") {
		t.Errorf("label after one click = %q", v.labels[1])
	}
	for a.r.Find("diff:gap:1") != nil {
		a.click("diff:gap:1")
	}
	if v.shown[1] != hidden {
		t.Errorf("fully expanded gap shows %d of %d lines", v.shown[1], hidden)
	}
	// Changing the file forgets what was expanded.
	f = fixture(400, 100, 3)
	a.r.Draw(a.c)
	if v.shown[1] != 0 {
		t.Error("a new file kept the old expansion")
	}
}

func TestDiffParsedGapsAreNotClickable(t *testing.T) {
	files, err := diff.Parse("--- a/x\n+++ b/x\n@@ -10,3 +10,3 @@ func x() {\n a\n-b\n+c\n d\n")
	if err != nil {
		t.Fatal(err)
	}
	a := newApp(func(cx *ui.Ctx) *ui.Node {
		return ui.Col(Diff{File: files[0]}.Node(cx, "diff").Grow(1))
	})
	if got := len(listRows(a)); got != 5 {
		t.Errorf("built %d rows, want 5", got)
	}
	if a.r.Find("diff:gap:0") != nil {
		t.Error("a gap with unknown text is clickable")
	}
}

func TestDiffVirtualized(t *testing.T) {
	f := fixture(50_000, 50, 1<<30)
	calls := 0
	a := newApp(func(cx *ui.Ctx) *ui.Node {
		calls = 0
		hl := func(s string) []Span {
			calls++
			return []Span{{Start: 0, End: 2, Color: gfx.Hex(0xff0000)}}
		}
		return ui.Col(Diff{File: f, Highlight: hl}.Node(cx, "diff").Grow(1))
	})
	rows := listRows(a)
	if len(rows) == 0 || len(rows) > 400/16+2 {
		t.Fatalf("a 50k-line diff built %d rows on a 400-point window", len(rows))
	}
	if calls == 0 || calls > 2*len(rows) {
		t.Errorf("Highlight ran %d times for %d rows", calls, len(rows))
	}
	a.r.SetScrollOffset("diff", 1e9)
	a.r.Draw(a.c)
	last := listRows(a)
	if len(last) == 0 || last[len(last)-1].Frame().MaxY() > 400.5 {
		t.Fatal("scrolling to the end did not show the last row")
	}
}

func TestDiffKeyboard(t *testing.T) {
	f := fixture(2000, 50, 1<<30)
	a := newApp(func(cx *ui.Ctx) *ui.Node {
		return ui.Col(Diff{File: f}.Node(cx, "diff").Grow(1))
	})
	a.send(input.Event{Kind: input.MouseDown, Pos: geom.Point{X: 300, Y: 200}, Clicks: 1}, input.Event{Kind: input.MouseUp, Pos: geom.Point{X: 300, Y: 200}, Clicks: 1})
	if a.r.FocusedKey() != "diff" {
		t.Fatalf("clicking the diff focused %q", a.r.FocusedKey())
	}
	a.key(input.KeyPageDown, 0, "")
	if off := a.r.ScrollOffset("diff"); off < 300 {
		t.Errorf("Page Down scrolled to %v", off)
	}
	a.key(input.KeyEnd, 0, "")
	a.key(input.KeyHome, 0, "")
	if off := a.r.ScrollOffset("diff"); off != 0 {
		t.Errorf("Home scrolled to %v", off)
	}
}

func TestDiffPaints(t *testing.T) {
	f := diff.Compare("one\ntwo three\nfour\n", "one\ntwo 3\nfour\nfive\n", 3)
	for _, dark := range []bool{false, true} {
		for _, split := range []bool{false, true} {
			th := theme.For(dark, theme.Fallback())
			r := ui.NewRoot(func(cx *ui.Ctx) *ui.Node {
				return ui.Col(Diff{File: f, Split: split}.Node(cx, "diff").Grow(1))
			})
			r.SetTheme(th)
			c := gfx.NewCanvas(600, 200, 1)
			r.Draw(c)
			lk := lookFor(th)
			for _, want := range []gfx.Color{lk.add.line, lk.add.word, lk.del.line, lk.del.word, lk.hunkBg} {
				if !hasColor(c, want) {
					t.Errorf("dark %v split %v: no pixel of %v", dark, split, want)
				}
			}
			if split && !hasColor(c, lk.empty) {
				t.Errorf("dark %v: split view has no empty side", dark)
			}
			r.Draw(c)
			if !c.Damage.Empty() {
				t.Errorf("dark %v split %v: an unchanged frame repainted %v", dark, split, c.Damage)
			}
		}
	}
}

func hasColor(c *gfx.Canvas, col gfx.Color) bool {
	for i := 0; i+3 < len(c.Pix); i += 4 {
		if c.Pix[i] == col.R && c.Pix[i+1] == col.G && c.Pix[i+2] == col.B && c.Pix[i+3] == 255 {
			return true
		}
	}
	return false
}

func TestDiffHoverRepaintsOneRow(t *testing.T) {
	f := fixture(400, 100, 3)
	a := newApp(func(cx *ui.Ctx) *ui.Node {
		return ui.Col(Diff{File: f}.Node(cx, "diff").Grow(1))
	})
	a.send(input.Event{Kind: input.MouseMove, Pos: a.centre("diff:gap:0")})
	if d := a.c.Damage; d.Empty() || d.H > 30 {
		t.Errorf("hovering a hunk header repainted %v", d)
	}
}

func TestDiffNilAndEmpty(t *testing.T) {
	var f *diff.File
	a := newApp(func(cx *ui.Ctx) *ui.Node {
		return ui.Col(Diff{File: f}.Node(cx, "diff").Grow(1))
	})
	if len(listRows(a)) != 0 {
		t.Error("a nil file built rows")
	}
	f = diff.Compare("same\n", "same\n", 3)
	a.r.Draw(a.c)
	if len(listRows(a)) != 1 {
		t.Fatalf("an unchanged file built %d rows, want its one hidden-lines row", len(listRows(a)))
	}
	a.click("diff:gap:0")
	if len(listRows(a)) != 1 || a.r.Find("diff:gap:0") != nil {
		t.Error("expanding an unchanged file did not show its line")
	}
}

func TestDiffText(t *testing.T) {
	if _, cols := advance("\tab", 0, 3, 0, 100); cols != tabWidth+2 {
		t.Errorf("tab then two letters = %d columns", cols)
	}
	if _, cols := advance("日本", 0, 6, 0, 100); cols != 4 {
		t.Errorf("two wide characters = %d columns", cols)
	}
	if at, _ := advance(strings.Repeat("x", 1000), 0, 1000, 0, 10); at > 12 {
		t.Errorf("advance walked to %d past its limit", at)
	}
}
