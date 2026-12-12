package diff

import (
	"math/rand/v2"
	"strconv"
	"strings"
	"testing"
)

// source returns n lines that look like Go code, each one distinct enough
// that the diff behaves as it would on a real file.
func source(n int) []string {
	lines := make([]string, n)
	for i := range lines {
		switch i % 8 {
		case 0:
			lines[i] = "func handler" + strconv.Itoa(i) + "(w http.ResponseWriter, r *http.Request) {"
		case 1:
			lines[i] = "\tctx, cancel := context.WithTimeout(r.Context(), " + strconv.Itoa(i%30+1) + "*time.Second)"
		case 2:
			lines[i] = "\tdefer cancel()"
		case 3:
			lines[i] = "\tv, err := store.Load(ctx, \"key-" + strconv.Itoa(i) + "\")"
		case 4:
			lines[i] = "\tif err != nil {"
		case 5:
			lines[i] = "\t\treturn"
		case 6:
			lines[i] = "\t}"
		default:
			lines[i] = "}"
		}
	}
	return lines
}

// edited returns a copy of lines with about one change in every 100 lines:
// changed, inserted and deleted lines.
func edited(lines []string, seed uint64) []string {
	r := rand.New(rand.NewPCG(seed, seed))
	out := make([]string, 0, len(lines)+len(lines)/100)
	for i, l := range lines {
		switch r.IntN(300) {
		case 0:
			out = append(out, l+" // changed")
		case 1:
			out = append(out, l, "\tlog.Printf(\"step "+strconv.Itoa(i)+"\")")
		case 2:
		default:
			out = append(out, l)
		}
	}
	return out
}

func benchCompare(b *testing.B, n int) {
	a := source(n)
	old, new := strings.Join(a, "\n"), strings.Join(edited(a, 1), "\n")
	b.SetBytes(int64(len(old) + len(new)))
	for b.Loop() {
		Compare(old, new, DefaultContext)
	}
}

func BenchmarkCompare10k(b *testing.B) { benchCompare(b, 10_000) }

func BenchmarkCompare50k(b *testing.B) { benchCompare(b, 50_000) }

func BenchmarkCompare10kUnrelated(b *testing.B) {
	a, c := source(10_000), source(10_000)
	r := rand.New(rand.NewPCG(9, 9))
	r.Shuffle(len(c), func(i, j int) { c[i], c[j] = c[j], c[i] })
	old, new := strings.Join(a, "\n"), strings.Join(c, "\n")
	for b.Loop() {
		Compare(old, new, DefaultContext)
	}
}

func BenchmarkParse10k(b *testing.B) {
	a := source(10_000)
	patch := Compare(strings.Join(a, "\n"), strings.Join(edited(a, 1), "\n"), DefaultContext).String()
	b.SetBytes(int64(len(patch)))
	for b.Loop() {
		if _, err := Parse(patch); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkWords(b *testing.B) {
	x := "\tv, err := store.Load(ctx, \"key-42\", opts...)"
	y := "\tv, err := s.store.LoadContext(ctx, \"key-42\")"
	for b.Loop() {
		Words(x, y)
	}
}
