package ui

import "github.com/0xdsqr/gesso/access"

const (
	nodeChunk = 256
	kidChunk  = 4096
	extChunk  = 128
)

var building *arena

type arena struct {
	nodes pool[Node]
	kids  pool[*Node]
	exts  pool[nodeExt]
	lists pool[listSpec]
	infos pool[access.Info]

	// scrolled holds the scrolling nodes laid out.
	scrolled []scrolled
	// far has lists build rows out of view too, for assistive technology.
	far bool
	// moving is set when the view of a board is on its way somewhere.
	moving bool
}

// scrolled is a scrolling node and how far down it was laid out.
type scrolled struct {
	key string
	off float64
}

func (a *arena) reset() {
	a.nodes.reset()
	a.kids.reset()
	a.exts.reset()
	a.lists.reset()
	a.infos.reset()
	a.scrolled, a.moving = a.scrolled[:0], false
}

func (a *arena) finish() {
	a.nodes.trim()
	a.kids.trim()
	a.exts.trim()
	a.lists.trim()
	a.infos.trim()
}

type pool[T any] struct {
	chunks [][]T
	size   int
	c, i   int
	endC   int
	endI   int
}

func (p *pool[T]) chunkSize() int {
	if p.size == 0 {
		return 64
	}
	return p.size
}

func (p *pool[T]) one() *T {
	if p.c == len(p.chunks) {
		p.chunks = append(p.chunks, make([]T, p.chunkSize()))
	}
	ch := p.chunks[p.c]
	v := &ch[p.i]
	var zero T
	*v = zero
	if p.i++; p.i == len(ch) {
		p.c, p.i = p.c+1, 0
	}
	return v
}

func (p *pool[T]) many(n int) []T {
	if n > p.chunkSize() {
		return make([]T, n)
	}
	if p.c < len(p.chunks) && p.i+n > len(p.chunks[p.c]) {
		p.c, p.i = p.c+1, 0
	}
	if p.c == len(p.chunks) {
		p.chunks = append(p.chunks, make([]T, p.chunkSize()))
	}
	s := p.chunks[p.c][p.i : p.i+n : p.i+n]
	clear(s)
	if p.i += n; p.i == len(p.chunks[p.c]) {
		p.c, p.i = p.c+1, 0
	}
	return s
}

func (p *pool[T]) reset() { p.c, p.i = 0, 0 }

func (p *pool[T]) trim() {
	c, i := p.c, p.i
	for c < p.endC || c == p.endC && i < p.endI {
		if c >= len(p.chunks) {
			break
		}
		end := len(p.chunks[c])
		if c == p.endC {
			end = p.endI
		}
		clear(p.chunks[c][i:end])
		c, i = c+1, 0
	}
	p.endC, p.endI = p.c, p.i
}

func newNode() *Node {
	if building != nil {
		return building.nodes.one()
	}
	return &Node{}
}

func newKids(n int) []*Node {
	if building != nil {
		return building.kids.many(n)
	}
	return make([]*Node, n)
}

// kids copies c into the arena, leaving out nil children.
func kids(c []*Node) []*Node {
	n := 0
	for _, k := range c {
		if k != nil {
			n++
		}
	}
	if n == 0 {
		return nil
	}
	s := newKids(n)[:0]
	for _, k := range c {
		if k != nil {
			s = append(s, k)
		}
	}
	return s
}

func newArenas() [2]arena {
	var a [2]arena
	for i := range a {
		a[i].nodes.size = nodeChunk
		a[i].kids.size = kidChunk
		a[i].exts.size = extChunk
	}
	return a
}
