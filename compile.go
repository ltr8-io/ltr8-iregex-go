package iregex

// The automaton: a program of instructions that a match steps through all at once. Its size is
// what a pattern expands to, and is limited, so that no pattern costs a match more than the limit
// at each character of the input.
//
// The instructions are counted as the suite's README says, in The size of a pattern: what each
// construct costs, the order they are charged in, and the place each is charged to. The compiler
// charges as that table does, and refuses at the place the first instruction past the limit is
// charged to.

type opcode uint8

const (
	opRune  opcode = iota // consumes the code point r
	opAny                 // consumes any code point but a line feed and a carriage return
	opClass               // consumes a code point of classes[x]
	opSplit               // goes to x and to y
	opJmp                 // goes to x
	opMatch
)

type inst struct {
	op   opcode
	r    rune
	x, y int32
}

// maxInstructions is the limit on a program, its final accepting instruction included.
const maxInstructions = 200_000

type program struct {
	insts   []inst
	classes []*class
	// copies is the times a body was copied while the program was made, which the tests hold to the
	// size of the program: a body that makes nothing is copied no number of times.
	copies int64
}

var emptyProgram = &program{insts: []inst{{op: opMatch}}}

type compiler struct {
	prog    []inst
	classes []*class
	// cost is what the pattern has been charged so far. Each instruction is charged where it is
	// made, and a copy of a part of the program where the quantifier that asks for it stands, so
	// that a refusal names the first construct that takes the program past the limit. The cost of
	// the accepting instruction is charged first. A copy is charged before it is made, and so
	// no copy that crosses the limit is made.
	cost    int64
	failed  bool
	failPos int
	copies  int64
}

// compile makes the program of a tree, or says where its expansion passes the limit.
func compile(root *alt) (*program, *fault) {
	c := &compiler{cost: 1}
	c.emitAlt(root)
	if c.failed {
		return nil, &fault{"pattern expands to too many states to compile", c.failPos}
	}
	c.prog = append(c.prog, inst{op: opMatch})
	if int64(len(c.prog)) != c.cost {
		panic("iregex: the instructions made and the cost charged disagree")
	}
	return &program{insts: c.prog, classes: c.classes, copies: c.copies}, nil
}

func (c *compiler) charge(n int64, pos int) bool {
	if c.failed {
		return false
	}
	c.cost += n
	if c.cost > maxInstructions {
		c.failed, c.failPos = true, pos
		return false
	}
	return true
}

func (c *compiler) add(in inst) int {
	c.prog = append(c.prog, in)
	return len(c.prog) - 1
}

func (c *compiler) emitAlt(a *alt) {
	var jumps []int
	last := len(a.branches) - 1
	for k, branch := range a.branches {
		if k == last {
			c.emitBranch(branch)
			break
		}
		bar := a.bars[k]
		if !c.charge(1, bar) {
			return
		}
		split := c.add(inst{op: opSplit, x: int32(len(c.prog) + 1)})
		c.emitBranch(branch)
		if !c.charge(1, bar) {
			return
		}
		jumps = append(jumps, c.add(inst{op: opJmp}))
		c.prog[split].y = int32(len(c.prog))
	}
	for _, j := range jumps {
		c.prog[j].x = int32(len(c.prog))
	}
}

func (c *compiler) emitBranch(pieces []piece) {
	for i := range pieces {
		if c.failed {
			return
		}
		c.emitPiece(&pieces[i])
	}
}

func (c *compiler) emitAtom(a *atom) {
	switch a.kind {
	case atomGroup:
		c.emitAlt(a.group)
		return
	}
	if !c.charge(1, a.pos) {
		return
	}
	switch a.kind {
	case atomRune:
		c.add(inst{op: opRune, r: a.r})
	case atomAny:
		c.add(inst{op: opAny})
	case atomClass:
		c.classes = append(c.classes, a.class)
		c.add(inst{op: opClass, x: int32(len(c.classes) - 1)})
	}
}

// copyOf appends a copy of the instructions from s to e, whose jumps stay within them or leave by
// going to e.
func (c *compiler) copyOf(s, e int) {
	c.copies++
	shift := int32(len(c.prog) - s)
	for k := s; k < e; k++ {
		in := c.prog[k]
		switch in.op {
		case opSplit:
			in.x, in.y = in.x+shift, in.y+shift
		case opJmp:
			in.x += shift
		}
		c.prog = append(c.prog, in)
	}
}

// optionalCopies makes count copies of the body that stands at s to e, each one that may be left
// out, and each reachable only by going through the one before it, so that x{0,3} is (x(x(x)?)?)?.
// Each costs a split and the body. The splits of the chain, those of before it too, leave it by
// going to its end, so that the threads a match holds are few where the copies are many. splits
// are the splits of the chain made so far.
func (c *compiler) optionalCopies(count int64, s, e int, q int, splits []int) {
	if !c.charge(count*int64(1+e-s), q) {
		return
	}
	for ; count > 0; count-- {
		splits = append(splits, c.add(inst{op: opSplit, x: int32(len(c.prog) + 1)}))
		c.copyOf(s, e)
	}
	for _, split := range splits {
		c.prog[split].y = int32(len(c.prog))
	}
}

func (c *compiler) requiredCopies(count int64, s, e int, q int) {
	if size := int64(e - s); size == 0 || count == 0 || !c.charge(count*size, q) {
		return
	}
	for ; count > 0; count-- {
		c.copyOf(s, e)
	}
}

// emitPiece makes the first copy of a piece's atom as the tree is walked, and the others by
// copying its instructions, so that making a program costs the tree and the instructions, and
// never a quantity.
func (c *compiler) emitPiece(p *piece) {
	q := p.qpos
	switch {
	case p.max == 0:
		return
	case q < 0:
		c.emitAtom(&p.atom)
	case p.min == 0 && p.max < 0: // x*
		if !c.charge(1, q) {
			return
		}
		split := c.add(inst{op: opSplit, x: int32(len(c.prog) + 1)})
		c.emitAtom(&p.atom)
		if !c.charge(1, q) {
			return
		}
		c.add(inst{op: opJmp, x: int32(split)})
		c.prog[split].y = int32(len(c.prog))
	case p.min == 0: // x?, and the first of x{0,m}
		if !c.charge(1, q) {
			return
		}
		split := c.add(inst{op: opSplit, x: int32(len(c.prog) + 1)})
		s := len(c.prog)
		c.emitAtom(&p.atom)
		if p.max > 1 && !c.failed {
			c.optionalCopies(p.max-1, s, len(c.prog), q, []int{split})
		} else {
			c.prog[split].y = int32(len(c.prog))
		}
	default:
		s := len(c.prog)
		c.emitAtom(&p.atom)
		if c.failed {
			return
		}
		e := len(c.prog)
		c.requiredCopies(p.min-1, s, e, q)
		if p.max < 0 { // x{n,}, as n copies and x*
			if !c.charge(int64(2+e-s), q) {
				return
			}
			split := c.add(inst{op: opSplit, x: int32(len(c.prog) + 1)})
			c.copyOf(s, e)
			c.add(inst{op: opJmp, x: int32(split)})
			c.prog[split].y = int32(len(c.prog))
			return
		}
		if p.max > p.min && !c.failed {
			c.optionalCopies(p.max-p.min, s, e, q, nil)
		}
	}
}
