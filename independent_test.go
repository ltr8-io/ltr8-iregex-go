package iregex_test

import (
	"fmt"
	"math/rand/v2"
	"regexp"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	iregex "github.com/ltr8-io/ltr8-iregex-go"
)

// A second reading of RFC 9485, written apart from the library: its own parser of the ABNF, and a
// matcher that computes the set of positions a part of the pattern can reach. It is slow and
// small, and the tests ask it what the library answers over small patterns and inputs.

type inode struct {
	kind     string // "lit", "any", "set", "seq", "alt", "rep"
	r        rune
	members  func(rune) bool
	children []*inode
	min, max int64 // max -1 is none.
}

type refParser struct {
	p     []rune
	i     int
	depth int
}

// normal is NormalChar of the ABNF.
func normal(r rune) bool {
	return r <= 0x27 || r == ',' || r == '-' || 0x2f <= r && r <= 0x3e || 0x40 <= r && r <= 0x5a ||
		0x5e <= r && r <= 0x7a || 0x7e <= r && r <= 0xd7ff || 0xe000 <= r
}

// singleEsc is the code point a SingleCharEsc stands for.
func singleEsc(r rune) (rune, bool) {
	switch {
	case 0x28 <= r && r <= 0x2b, r == '-', r == '.', r == '?', 0x5b <= r && r <= 0x5e,
		0x7b <= r && r <= 0x7d:
		return r, true
	case r == 'n':
		return '\n', true
	case r == 'r':
		return '\r', true
	case r == 't':
		return '\t', true
	}
	return 0, false
}

// ccChar is CCchar of the ABNF, without its escape.
func ccChar(r rune) bool {
	return r <= 0x2c || 0x2e <= r && r <= 0x5a || 0x5e <= r && r <= 0xd7ff || 0xe000 <= r
}

func (q *refParser) peek() (rune, bool) {
	if q.i < len(q.p) {
		return q.p[q.i], true
	}
	return 0, false
}

func (q *refParser) eat(r rune) bool {
	if c, ok := q.peek(); ok && c == r {
		q.i++
		return true
	}
	return false
}

func (q *refParser) regexp() (*inode, bool) {
	alt := &inode{kind: "alt"}
	for {
		seq := &inode{kind: "seq"}
		for {
			c, ok := q.peek()
			if !ok || c == '|' || c == ')' {
				break
			}
			piece, ok := q.piece()
			if !ok {
				return nil, false
			}
			seq.children = append(seq.children, piece)
		}
		alt.children = append(alt.children, seq)
		if !q.eat('|') {
			return alt, true
		}
	}
}

func (q *refParser) piece() (*inode, bool) {
	a, ok := q.atom()
	if !ok {
		return nil, false
	}
	c, ok := q.peek()
	if !ok {
		return a, true
	}
	min, max := int64(1), int64(1)
	switch c {
	case '*':
		min, max = 0, -1
	case '+':
		min, max = 1, -1
	case '?':
		min, max = 0, 1
	case '{':
		q.i++
		lo, ok := q.digits()
		if !ok {
			return nil, false
		}
		min, max = lo, lo
		if q.eat(',') {
			if c, ok := q.peek(); ok && '0' <= c && c <= '9' {
				if max, ok = q.digits(); !ok {
					return nil, false
				}
			} else {
				max = -1
			}
		}
		if max >= 0 && min > max || !q.eat('}') {
			return nil, false
		}
		q.i--
	default:
		return a, true
	}
	q.i++
	return &inode{kind: "rep", children: []*inode{a}, min: min, max: max}, true
}

func (q *refParser) digits() (int64, bool) {
	var v int64
	n := 0
	for {
		c, ok := q.peek()
		if !ok || c < '0' || c > '9' {
			break
		}
		v = min(v*10+int64(c-'0'), 1<<40)
		q.i++
		n++
	}
	return v, n > 0 && v <= 1<<31-1
}

func (q *refParser) atom() (*inode, bool) {
	c, ok := q.peek()
	if !ok {
		return nil, false
	}
	switch {
	case c == '(':
		q.i++
		if q.depth++; q.depth > 1000 {
			return nil, false
		}
		inner, ok := q.regexp()
		q.depth--
		if !ok || !q.eat(')') {
			return nil, false
		}
		return inner, true
	case c == '.':
		q.i++
		return &inode{kind: "any"}, true
	case c == '\\':
		if set, ok := q.category(); ok {
			return set, true
		}
		if q.i+1 < len(q.p) && (q.p[q.i+1] == 'p' || q.p[q.i+1] == 'P') {
			return nil, false
		}
		q.i++
		e, ok := q.peek()
		if !ok {
			return nil, false
		}
		r, ok := singleEsc(e)
		q.i++
		return &inode{kind: "lit", r: r}, ok
	case c == '[':
		return q.class()
	case normal(c):
		q.i++
		return &inode{kind: "lit", r: c}, true
	}
	return nil, false
}

var categoryNames = strings.Fields("L Lu Ll Lt Lm Lo M Mn Mc Me N Nd Nl No P Pc Pd Ps Pe Pi Pf Po " +
	"Z Zs Zl Zp S Sm Sc Sk So C Cc Cf Cn Co")

// category reads \p{..} or \P{..} at the backslash, and leaves q.i alone where there is none.
func (q *refParser) category() (*inode, bool) {
	if q.i+2 >= len(q.p) || q.p[q.i] != '\\' || q.p[q.i+2] != '{' ||
		q.p[q.i+1] != 'p' && q.p[q.i+1] != 'P' {
		return nil, false
	}
	negated := q.p[q.i+1] == 'P'
	end := q.i + 3
	for end < len(q.p) && q.p[end] != '}' {
		end++
	}
	if end == len(q.p) {
		return nil, false
	}
	name := string(q.p[q.i+3 : end])
	found := false
	for _, n := range categoryNames {
		found = found || n == name
	}
	if !found {
		return nil, false
	}
	q.i = end + 1
	return &inode{kind: "set", members: func(r rune) bool { return refCategory(name, r) != negated }}, true
}

// refCategory is the host's category by package unicode's tables, as the standard names them. It
// derives Cn another way than the library, which reads unicode.Cn: Cn is what none of the other
// categories holds, and C is Cc, Cf, Cn and Co, everything that is no letter, mark, number,
// punctuation, symbol or separator, but the surrogates. The two agree, or the tests fail.
func refCategory(name string, r rune) bool {
	inLetterToSymbol := unicode.In(r, unicode.L, unicode.M, unicode.N, unicode.P, unicode.S, unicode.Z)
	switch name {
	case "Cn":
		return !inLetterToSymbol && !unicode.In(r, unicode.Cc, unicode.Cf, unicode.Co, unicode.Cs)
	case "C":
		return !inLetterToSymbol && !unicode.Is(unicode.Cs, r)
	}
	return unicode.Is(unicode.Categories[name], r)
}

func (q *refParser) class() (*inode, bool) {
	q.i++
	negated := q.eat('^')
	type span struct {
		lo, hi rune
		cat    func(rune) bool
	}
	var spans []span
	// CCE1 = ( CCchar [ "-" CCchar ] ) / charClassEsc
	cce := func() (span, bool) {
		if c, _ := q.peek(); c == '\\' {
			if set, ok := q.category(); ok {
				return span{cat: set.members}, true
			}
		}
		lo, ok := q.ccchar()
		if !ok {
			return span{}, false
		}
		if c, ok := q.peek(); ok && c == '-' && q.i+1 < len(q.p) && q.p[q.i+1] != ']' {
			q.i++
			hi, ok := q.ccchar()
			if !ok || hi < lo {
				return span{}, false
			}
			return span{lo: lo, hi: hi}, true
		}
		return span{lo: lo, hi: lo}, true
	}
	if q.eat('-') {
		spans = append(spans, span{lo: '-', hi: '-'})
	} else {
		first, ok := cce()
		if !ok {
			return nil, false
		}
		spans = append(spans, first)
	}
	for {
		c, ok := q.peek()
		switch {
		case !ok:
			return nil, false
		case c == ']':
		case c == '-' && q.i+1 < len(q.p) && q.p[q.i+1] == ']':
			spans = append(spans, span{lo: '-', hi: '-'})
			q.i++
			continue
		default:
			s, ok := cce()
			if !ok {
				return nil, false
			}
			spans = append(spans, s)
			continue
		}
		break
	}
	q.i++
	// The RFC's ban on [^] needs no rule here: the "^" is taken as the negation, and "]" is no
	// CCchar, so the class has no member.
	return &inode{kind: "set", members: func(r rune) bool {
		in := false
		for _, s := range spans {
			if s.cat != nil && s.cat(r) || s.cat == nil && s.lo <= r && r <= s.hi {
				in = true
			}
		}
		return in != negated
	}}, true
}

func (q *refParser) ccchar() (rune, bool) {
	c, ok := q.peek()
	switch {
	case !ok:
		return 0, false
	case c == '\\':
		q.i++
		e, ok := q.peek()
		if !ok {
			return 0, false
		}
		r, ok := singleEsc(e)
		q.i++
		return r, ok
	case ccChar(c):
		q.i++
		return c, true
	}
	return 0, false
}

// refParse reads a whole pattern, or says that it is none.
func refParse(pattern string) (*inode, bool) {
	if !utf8.ValidString(pattern) {
		return nil, false
	}
	q := &refParser{p: []rune(pattern)}
	n, ok := q.regexp()
	return n, ok && q.i == len(q.p)
}

// ends is where a match of n may stop, for each position it may start at.
func (n *inode) ends(in []rune, from []bool) []bool {
	out := make([]bool, len(in)+1)
	switch n.kind {
	case "lit", "any", "set":
		for i, ok := range from {
			if !ok || i == len(in) {
				continue
			}
			r := in[i]
			switch n.kind {
			case "lit":
				out[i+1] = r == n.r
			case "any":
				out[i+1] = r != '\n' && r != '\r'
			default:
				out[i+1] = n.members(r)
			}
		}
	case "seq":
		cur := from
		for _, c := range n.children {
			cur = c.ends(in, cur)
		}
		return append([]bool(nil), cur...)
	case "alt":
		for _, c := range n.children {
			for i, ok := range c.ends(in, from) {
				out[i] = out[i] || ok
			}
		}
	case "rep":
		cur := from
		step := func() { cur = n.children[0].ends(in, cur) }
		same := func(a, b []bool) bool {
			for i := range a {
				if a[i] != b[i] {
					return false
				}
			}
			return true
		}
		// A set that stops changing stays so, and one that moves right empties within len(in)+1
		// steps, so no count of repeats takes more than that many.
		var k int64
		for ; k < n.min; k++ {
			prev := cur
			step()
			if same(prev, cur) {
				break
			}
		}
		copy(out, cur)
		for k = n.min; n.max < 0 || k < n.max; k++ {
			prev := cur
			step()
			for i, ok := range cur {
				out[i] = out[i] || ok
			}
			if same(prev, cur) {
				break
			}
		}
	}
	return out
}

func (n *inode) matches(s string) bool {
	in := []rune(s)
	from := make([]bool, len(in)+1)
	from[0] = true
	return n.ends(in, from)[len(in)]
}

// A generator of patterns near the grammar, some valid and some not.

var atoms = []string{"a", "b", "c", "é", "😀", ".", `\.`, `\n`, `\-`, `\p{L}`, `\P{Lu}`, `\p{Nd}`,
	`\p{C}`, `\p{Cn}`, "[ab]", "[^a]", "[a-c]", "[-a]", "[a-]", `[\p{Ll}b]`, "[é-😀]", `[\n\r]`}

func randomPattern(rng *rand.Rand, depth int) string {
	var b strings.Builder
	branches := 1 + rng.IntN(3)
	if depth > 0 {
		branches = 1 + rng.IntN(2)
	}
	for br := 0; br < branches; br++ {
		if br > 0 {
			b.WriteByte('|')
		}
		for pieces := rng.IntN(4); pieces > 0; pieces-- {
			if depth < 3 && rng.IntN(5) == 0 {
				b.WriteString("(" + randomPattern(rng, depth+1) + ")")
			} else {
				b.WriteString(atoms[rng.IntN(len(atoms))])
			}
			switch rng.IntN(9) {
			case 0:
				b.WriteByte('*')
			case 1:
				b.WriteByte('+')
			case 2:
				b.WriteByte('?')
			case 3:
				lo := rng.IntN(3)
				fmt.Fprintf(&b, "{%d,%d}", lo, lo+rng.IntN(3))
			case 4:
				fmt.Fprintf(&b, "{%d,}", rng.IntN(3))
			case 5:
				fmt.Fprintf(&b, "{%d}", rng.IntN(4))
			}
		}
	}
	return b.String()
}

const noise = "ab(|)*+?{},-.[]^\\pPL1é😀\n"

// mutate makes a pattern wrong, or right in another way, by a few edits of its code points.
func mutate(rng *rand.Rand, pattern string) string {
	r := []rune(pattern)
	alphabet := []rune(noise)
	for edits := 1 + rng.IntN(3); edits > 0; edits-- {
		i := 0
		if len(r) > 0 {
			i = rng.IntN(len(r) + 1)
		}
		switch rng.IntN(3) {
		case 0:
			r = append(r[:i], append([]rune{alphabet[rng.IntN(len(alphabet))]}, r[i:]...)...)
		case 1:
			if i < len(r) {
				r = append(r[:i], r[i+1:]...)
			}
		default:
			if i < len(r) {
				r[i] = alphabet[rng.IntN(len(alphabet))]
			}
		}
	}
	return string(r)
}

func randomInput(rng *rand.Rand) string {
	letters := []string{"a", "b", "c", "é", "😀", "-", "\n", "1", "A", "͸", "", ".", "\a", "\U000e0080", "\uffff"}
	var b strings.Builder
	for n := rng.IntN(7); n > 0; n-- {
		b.WriteString(letters[rng.IntN(len(letters))])
	}
	return b.String()
}

// compareWithReference holds the library to the second reading for one pattern and some inputs.
// It reports a disagreement of what is accepted, or of what a pattern matches.
func compareWithReference(pattern string, inputs []string) error {
	re, err := iregex.Parse(pattern)
	node, refOK := refParse(pattern)
	if err != nil {
		var syntax *iregex.SyntaxError
		if asSyntax(err, &syntax) &&
			(strings.Contains(syntax.Description, "nested") || strings.Contains(syntax.Description, "expands")) {
			return nil // The reading of the limits is the library's alone.
		}
		if refOK {
			return fmt.Errorf("refused %q (%v), and the reference accepts it", pattern, err)
		}
		return nil
	}
	if !refOK {
		return fmt.Errorf("accepted %q, and the reference refuses it", pattern)
	}
	for _, in := range inputs {
		if got, want := re.Matches(in), node.matches(in); got != want {
			return fmt.Errorf("%q against %q: got %v, the reference says %v", pattern, in, got, want)
		}
	}
	return nil
}

func TestRandomPatternsAgainstTheReference(t *testing.T) {
	rng := rand.New(rand.NewPCG(9485, 1))
	var accepted, refused int
	for n := 0; n < 20000; n++ {
		pattern := randomPattern(rng, 0)
		if n%2 == 1 {
			pattern = mutate(rng, pattern)
		}
		inputs := make([]string, 6)
		for i := range inputs {
			inputs[i] = randomInput(rng)
		}
		if err := compareWithReference(pattern, inputs); err != nil {
			t.Fatal(err)
		}
		if _, err := iregex.Parse(pattern); err == nil {
			accepted++
		} else {
			refused++
		}
	}
	if accepted < 5000 || refused < 3000 {
		t.Errorf("the draw is lopsided: %d accepted, %d refused", accepted, refused)
	}
}

// A third opinion where one is cheap: package regexp reads what the two agree is an I-Regexp, once
// its "." is made to leave out a carriage return too. It judges nothing: where it differs, the
// two readings above decide.
func TestRandomPatternsAgainstTheStandardLibrary(t *testing.T) {
	rng := rand.New(rand.NewPCG(9485, 2))
	compared, ofOther := 0, 0
	for n := 0; n < 5000; n++ {
		pattern := randomPattern(rng, 0)
		re, err := iregex.Parse(pattern)
		if err != nil {
			continue
		}
		if strings.Contains(pattern, ".") {
			continue // RE2's "." takes a carriage return, so the pattern is left to the readings above.
		}
		std, err := regexp.Compile(`^(?:` + pattern + `)$`)
		if err != nil {
			continue
		}
		for i := 0; i < 6; i++ {
			in := randomInput(rng)
			if got, want := re.Matches(in), std.MatchString(in); got != want {
				t.Errorf("%q against %q: got %v, package regexp says %v", pattern, in, got, want)
			}
		}
		compared++
		if strings.Contains(pattern, `{C`) {
			ofOther++
		}
	}
	if compared < 1000 || ofOther < 20 {
		t.Errorf("only %d patterns were compared, %d of them naming a category of Other", compared, ofOther)
	}
}

func FuzzAgainstTheReference(f *testing.F) {
	for _, seed := range []string{"", "a", "(a|b)*c", `[a-c]{2,3}`, `\p{L}+`, `[^a-c\p{Nd}]`, "a{2,1}", "[]", `\`, "(", "é.😀",
		"\xff", "a\xc3", `[a-\p{L}]`} {
		f.Add(seed, "ab")
	}
	f.Fuzz(func(t *testing.T, pattern, input string) {
		re, err := iregex.Parse(pattern)
		if err != nil {
			var syntax *iregex.SyntaxError
			var constraint *iregex.ConstraintError
			switch {
			case asSyntax(err, &syntax):
				if syntax.Position < 0 || syntax.Position > utf8.RuneCountInString(pattern) {
					t.Fatalf("position %d of %q", syntax.Position, pattern)
				}
				_ = syntax.Error()
			case asConstraint(err, &constraint):
				_ = constraint.Error()
			default:
				t.Fatalf("an error of no type: %v", err)
			}
		} else {
			_ = re.Matches(input)
		}
		if !utf8.ValidString(pattern) || !utf8.ValidString(input) || len(pattern) > 40 || len(input) > 24 {
			return
		}
		if err := compareWithReference(pattern, []string{input, "", "a", "ab"}); err != nil {
			t.Fatal(err)
		}
	})
}
