package iregex

import (
	"sort"
	"strconv"
	"strings"
)

// The tree a pattern is read into. RFC 9485's grammar is the one of its section 3, whose
// productions are quoted here:
//
//	i-regexp = branch *( "|" branch )
//	branch = *piece
//	piece = atom [ quantifier ]
//	quantifier = ( "*" / "+" / "?" ) / range-quantifier
//	range-quantifier = "{" QuantExact [ "," [ QuantExact ] ] "}"
//	QuantExact = 1*%x30-39 ; '0'-'9'
//	atom = NormalChar / charClass / ( "(" i-regexp ")" )
//	charClass = "." / SingleCharEsc / charClassEsc / charClassExpr
//	charClassExpr = "[" [ "^" ] ( "-" / CCE1 ) *CCE1 [ "-" ] "]"
//	CCE1 = ( CCchar [ "-" CCchar ] ) / charClassEsc
//	catEsc = %s"\p{" charProp "}"
//	complEsc = %s"\P{" charProp "}"
//
// A pattern is an alt, a branch is a sequence of pieces, and a piece an atom and a quantifier. The
// RFC adds that charClassExpr is not allowed to match [^], and gives a range and a quantifier
// the meaning XML Schema gives them, so that "z-a" and "{2,1}" are refused.

type atomKind uint8

const (
	atomRune atomKind = iota
	atomAny
	atomClass
	atomGroup
)

type atom struct {
	kind  atomKind
	r     rune
	class *class
	group *alt
	pos   int // Where a refusal for the cost of the atom is reported.
}

// A piece is an atom repeated min to max times, max -1 being no limit. qpos is the index of its
// quantifier, or -1 where it has none.
type piece struct {
	atom     atom
	min, max int64
	qpos     int
}

// An alt is branches told apart by "|", each at the index in bars after the branch.
type alt struct {
	branches [][]piece
	bars     []int
}

type rng struct{ lo, hi rune }

// allCategories is the bits of the 29 two-letter categories.
const allCategories = 1<<29 - 1

// A class is a set of code points, or its complement. Its categories are one set of the 29, \P{..}
// being the complement of \p{..}, so that a code point's category is found once and tested once.
type class struct {
	negated bool
	ranges  []rng // Sorted and disjoint.
	mask    uint32
}

func categorySet(mask uint32, negated bool) uint32 {
	if negated {
		return ^mask & allCategories
	}
	return mask
}

func (c *class) hasRange(r rune) bool {
	i := sort.Search(len(c.ranges), func(i int) bool { return c.ranges[i].hi >= r })
	return i < len(c.ranges) && c.ranges[i].lo <= r
}

// A fault is a refusal of the grammar, before it is given its pattern.
type fault struct {
	description string
	position    int
}

const (
	maxDepth    = 1000
	maxQuantity = 1<<31 - 1
)

type frame struct {
	alt  *alt
	cur  []piece
	open int // The index of the "(", -1 for the pattern itself.
}

func (f *frame) endBranch(bar int) {
	f.alt.branches = append(f.alt.branches, f.cur)
	if bar >= 0 {
		f.alt.bars = append(f.alt.bars, bar)
	}
	f.cur = nil
}

// parse reads the pattern from the left, and refuses at the first thing it cannot read. It keeps
// its open groups on a list, so that no pattern deepens the stack.
func parse(p []rune) (*alt, *fault) {
	stack := []*frame{{alt: &alt{}, open: -1}}
	for i := 0; i < len(p); {
		top := stack[len(stack)-1]
		var a atom
		switch c := p[i]; c {
		case '|':
			top.endBranch(i)
			i++
			continue
		case ')':
			if len(stack) == 1 {
				return nil, &fault{"unexpected ')'", i}
			}
			top.endBranch(-1)
			stack = stack[:len(stack)-1]
			a = atom{kind: atomGroup, group: top.alt, pos: top.open}
			i++
		case '(':
			if len(stack) > maxDepth {
				return nil, &fault{"groups are nested too deeply", i}
			}
			stack = append(stack, &frame{alt: &alt{}, open: i})
			i++
			continue
		case '*', '+', '?', '{', '}', ']':
			return nil, &fault{"unexpected '" + string(c) + "' where an atom was expected", i}
		case '.':
			a = atom{kind: atomAny, pos: i}
			i++
		case '[':
			cl, next, f := parseClass(p, i)
			if f != nil {
				return nil, f
			}
			a = atom{kind: atomClass, class: cl, pos: i}
			i = next
		case '\\':
			e, next, f := parseEscape(p, i, false)
			if f != nil {
				return nil, f
			}
			a = e.atom(i)
			i = next
		default:
			a = atom{kind: atomRune, r: c, pos: i}
			i++
		}
		pc, next, f := quantify(p, i, a)
		if f != nil {
			return nil, f
		}
		i = next
		owner := stack[len(stack)-1]
		owner.cur = append(owner.cur, pc)
	}
	if len(stack) > 1 {
		return nil, &fault{"expected ')'", stack[len(stack)-1].open}
	}
	stack[0].endBranch(-1)
	return stack[0].alt, nil
}

// An escape is a code point, or a category.
type escape struct {
	r       rune
	isCat   bool
	mask    uint32
	negated bool
}

func (e escape) atom(pos int) atom {
	if e.isCat {
		return atom{kind: atomClass, class: &class{mask: categorySet(e.mask, e.negated)}, pos: pos}
	}
	return atom{kind: atomRune, r: e.r, pos: pos}
}

// parseEscape reads the escape whose backslash is at i.
func parseEscape(p []rune, i int, inClass bool) (escape, int, *fault) {
	if i+1 >= len(p) {
		if inClass {
			return escape{}, 0, &fault{"trailing '\\' in character class", i}
		}
		return escape{}, 0, &fault{"trailing '\\' escape", i}
	}
	c := p[i+1]
	switch c {
	case '(', ')', '*', '+', '-', '.', '?', '[', '\\', ']', '^', '{', '|', '}':
		return escape{r: c}, i + 2, nil
	case 'n':
		return escape{r: '\n'}, i + 2, nil
	case 'r':
		return escape{r: '\r'}, i + 2, nil
	case 't':
		return escape{r: '\t'}, i + 2, nil
	case 'p', 'P':
		if i+2 >= len(p) || p[i+2] != '{' {
			return escape{}, 0, &fault{"expected '{'", i}
		}
		end := i + 3
		for end < len(p) && p[end] != '}' {
			end++
		}
		if end == len(p) {
			return escape{}, 0, &fault{"expected '}'", i}
		}
		name := p[i+3 : end]
		mask, ok := categoryMasks[string(name)]
		if !ok {
			return escape{}, 0, &fault{"'\\" + string(c) + "{" + quoteName(name) +
				"}' is not a valid I-Regexp Unicode category", i}
		}
		return escape{isCat: true, mask: mask, negated: c == 'P'}, end + 1, nil
	}
	return escape{}, 0, &fault{"'\\" + showRune(c) + "' is not a valid I-Regexp escape", i}
}

// quoteName shows the first 16 code points of a category name a description quotes.
func quoteName(name []rune) string {
	const most = 16
	var b strings.Builder
	for k, r := range name {
		if k == most {
			b.WriteString("...")
			break
		}
		b.WriteString(showRune(r))
	}
	return b.String()
}

// quantify reads the quantifier after the atom that ends at i, if there is one.
func quantify(p []rune, i int, a atom) (piece, int, *fault) {
	pc := piece{atom: a, min: 1, max: 1, qpos: -1}
	if i >= len(p) {
		return pc, i, nil
	}
	switch p[i] {
	case '*':
		pc.min, pc.max, pc.qpos = 0, -1, i
		return pc, i + 1, nil
	case '+':
		pc.min, pc.max, pc.qpos = 1, -1, i
		return pc, i + 1, nil
	case '?':
		pc.min, pc.max, pc.qpos = 0, 1, i
		return pc, i + 1, nil
	case '{':
		return rangeQuantifier(p, i, pc)
	}
	return pc, i, nil
}

// number reads the digits at i. A value past maxQuantity is reported as maxQuantity+1.
func number(p []rune, i int) (value int64, next int, ok bool) {
	next = i
	for next < len(p) && '0' <= p[next] && p[next] <= '9' {
		if value <= maxQuantity {
			value = value*10 + int64(p[next]-'0')
		}
		next++
	}
	return min(value, maxQuantity+1), next, next > i
}

func rangeQuantifier(p []rune, q int, pc piece) (piece, int, *fault) {
	lo, i, ok := number(p, q+1)
	if !ok {
		return pc, 0, &fault{"expected a decimal quantity", q}
	}
	if lo > maxQuantity {
		return pc, 0, &fault{"quantifier is too large", q}
	}
	hi := lo
	if i < len(p) && p[i] == ',' {
		if i+1 < len(p) && p[i+1] == '}' {
			hi, i = -1, i+1
		} else {
			if hi, i, ok = number(p, i+1); !ok {
				return pc, 0, &fault{"expected a decimal quantity", q}
			}
			if hi > maxQuantity {
				return pc, 0, &fault{"quantifier is too large", q}
			}
		}
	}
	if hi >= 0 && lo > hi {
		return pc, 0, &fault{"quantifier {" + strconv.FormatInt(lo, 10) + "," +
			strconv.FormatInt(hi, 10) + "} is out of order", q}
	}
	if i >= len(p) || p[i] != '}' {
		return pc, 0, &fault{"expected '}'", q}
	}
	pc.min, pc.max, pc.qpos = lo, hi, q
	return pc, i + 1, nil
}

// parseClass reads the class whose "[" is at open.
func parseClass(p []rune, open int) (*class, int, *fault) {
	cl := &class{}
	unterminated := &fault{"unterminated character class", open}
	i := open + 1
	if i < len(p) && p[i] == '^' {
		cl.negated = true
		i++
	}
	if i >= len(p) {
		return nil, 0, unterminated
	}
	if p[i] == ']' {
		return nil, 0, &fault{"empty character class", open}
	}
	first := true
	for {
		if i >= len(p) {
			return nil, 0, unterminated
		}
		c := p[i]
		if c == ']' {
			break
		}
		if c == '-' {
			// A "-" is a member where it opens the class or closes it.
			if !first {
				if i+1 >= len(p) {
					return nil, 0, unterminated
				}
				if p[i+1] != ']' {
					return nil, 0, &fault{"'-' is not valid inside a character class", i}
				}
			}
			cl.ranges = append(cl.ranges, rng{'-', '-'})
			i++
			first = false
			continue
		}
		first = false
		at := i
		lo, next, isCat, f := classChar(p, i)
		if f != nil {
			return nil, 0, f
		}
		if isCat != nil {
			cl.mask |= categorySet(isCat.mask, isCat.negated)
			i = next
			continue
		}
		i = next
		if i < len(p) && p[i] == '-' {
			if i+1 >= len(p) {
				return nil, 0, unterminated
			}
			if p[i+1] != ']' {
				if p[i+1] == '-' {
					return nil, 0, &fault{"'-' is not valid inside a character class", i + 1}
				}
				// A category is no end of a range, and is read as an escape that is none.
				if p[i+1] == '\\' && i+2 < len(p) && (p[i+2] == 'p' || p[i+2] == 'P') {
					return nil, 0, &fault{"'\\" + string(p[i+2]) + "' is not a valid I-Regexp escape", i + 1}
				}
				hi, after, _, f := classChar(p, i+1)
				if f != nil {
					return nil, 0, f
				}
				if hi < lo {
					return nil, 0, &fault{"character range '" + showRune(lo) + "-" + showRune(hi) +
						"' is out of order", at}
				}
				cl.ranges = append(cl.ranges, rng{lo, hi})
				i = after
				continue
			}
		}
		cl.ranges = append(cl.ranges, rng{lo, lo})
	}
	cl.ranges = mergeRanges(cl.ranges)
	return cl, i + 1, nil
}

// classChar reads a member of a class at i: a code point, an escape, or a category escape.
func classChar(p []rune, i int) (r rune, next int, cat *escape, f *fault) {
	switch p[i] {
	case '\\':
		e, next, f := parseEscape(p, i, true)
		if f != nil {
			return 0, 0, nil, f
		}
		if e.isCat {
			return 0, next, &e, nil
		}
		return e.r, next, nil, nil
	case '[':
		return 0, 0, nil, &fault{"'[' is not valid inside a character class", i}
	}
	return p[i], i + 1, nil, nil
}

func mergeRanges(rs []rng) []rng {
	sort.Slice(rs, func(a, b int) bool { return rs[a].lo < rs[b].lo })
	out := rs[:0]
	for _, r := range rs {
		if n := len(out); n > 0 && r.lo <= out[n-1].hi+1 {
			out[n-1].hi = max(out[n-1].hi, r.hi)
		} else {
			out = append(out, r)
		}
	}
	return out
}
