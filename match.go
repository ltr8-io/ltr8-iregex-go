package iregex

import (
	"math"
	"unicode/utf8"
)

// A matcher holds the live threads of one match. Its memory is a few lists the size of the
// program, whatever the input.
type matcher struct {
	prog  *program
	fn    GeneralCategorySource
	clist []int32 // The consuming instructions that the code points so far have reached.
	nlist []int32
	mark  []uint32
	stack []int32
	gen   uint32
	hit   bool // The accepting instruction was reached by the list being built.
	err   *CategoryError
	work  int64 // Instructions visited, which the tests hold to the size of the input.

	// The source's answer for the code point at askedAt, so that one is asked once.
	askedAt int
	askedID int
}

func newMatcher(p *program, fn GeneralCategorySource) *matcher {
	n := len(p.insts)
	return &matcher{
		prog:    p,
		fn:      fn,
		clist:   make([]int32, 0, n),
		nlist:   make([]int32, 0, n),
		mark:    make([]uint32, n),
		askedAt: -1,
	}
}

// add follows the jumps from pc, and puts each instruction that consumes a code point into nlist.
func (m *matcher) add(pc int32) {
	m.stack = append(m.stack[:0], pc)
	for len(m.stack) > 0 {
		pc := m.stack[len(m.stack)-1]
		m.stack = m.stack[:len(m.stack)-1]
		if m.mark[pc] == m.gen {
			continue
		}
		m.mark[pc] = m.gen
		m.work++
		in := &m.prog.insts[pc]
		switch in.op {
		case opJmp:
			m.stack = append(m.stack, in.x)
		case opSplit:
			m.stack = append(m.stack, in.y, in.x)
		case opMatch:
			m.hit = true
		default:
			m.nlist = append(m.nlist, pc)
		}
	}
}

func (m *matcher) nextGeneration() {
	if m.gen == math.MaxUint32 {
		clear(m.mark)
		m.gen = 0
	}
	m.gen++
	m.nlist = m.nlist[:0]
	m.hit = false
}

// run says whether the whole of s is in the language. A byte that is no UTF-8 ends the match.
func (m *matcher) run(s string) bool {
	m.nextGeneration()
	m.add(0)
	m.clist, m.nlist = m.nlist, m.clist
	for i, at := 0, 0; i < len(s); at++ {
		r, w := rune(s[i]), 1
		if r >= utf8.RuneSelf {
			r, w = utf8.DecodeRuneInString(s[i:])
			if r == utf8.RuneError && w == 1 {
				return false
			}
		}
		m.nextGeneration()
		for _, pc := range m.clist {
			in := &m.prog.insts[pc]
			var ok bool
			switch in.op {
			case opRune:
				ok = in.r == r
			case opAny:
				ok = r != '\n' && r != '\r'
			case opClass:
				ok = m.inClass(m.prog.classes[in.x], r, at)
			}
			if m.err != nil {
				return false
			}
			if ok {
				m.add(pc + 1)
			}
		}
		m.work += int64(len(m.clist))
		m.clist, m.nlist = m.nlist, m.clist
		if len(m.clist) == 0 && !m.hit {
			return false
		}
		i += w
	}
	return m.hit
}

func (m *matcher) inClass(c *class, r rune, at int) bool {
	in := c.hasRange(r)
	if !in && c.mask != 0 {
		in = m.holds(c.mask, r, at)
	}
	return in != c.negated
}

// holds says whether the category of r is one of mask's. The category is found once for the code
// point at a place, however many tests of a category stand live there.
func (m *matcher) holds(mask uint32, r rune, at int) bool {
	if m.askedAt != at {
		id, ok := m.category(r)
		if !ok {
			return false
		}
		m.askedAt, m.askedID = at, id
	}
	return mask&(1<<m.askedID) != 0
}

// category is the index of r's category in categoryNames: the caller's source's answer, or the
// first table of package unicode that holds r.
func (m *matcher) category(r rune) (int, bool) {
	if m.fn == nil {
		id, tests := defaultCategory(r)
		m.work += int64(tests)
		return id, true
	}
	m.work++
	answer := m.fn(r)
	id, ok := categoryIDs[answer]
	if !ok {
		m.err = &CategoryError{Rune: r, Answer: answer}
	}
	return id, ok
}
