package iregex

import (
	"errors"
	"fmt"
	"strconv"

	units "ltr8.io/unicode-units"
)

const (
	// DefaultMaxLength is the MaxLength of a parser that sets none, in code points.
	DefaultMaxLength = 1024
	// MaxLengthLimit is the greatest MaxLength a parser may set. A longer pattern is read by a
	// parser of one's own.
	MaxLengthLimit = 8192
)

// ParserOptions says which patterns a [Parser] reads. Its zero value is the defaults.
type ParserOptions struct {
	// MinLength is the least length of a pattern, in code points. It is from 0 to MaxLength.
	MinLength int
	// MaxLength is the greatest, in code points. It is from 1 to [MaxLengthLimit]. A 0 is not
	// set, and means [DefaultMaxLength]: the other ports refuse a 0.
	MaxLength int
	// GeneralCategory answers \p{..} and \P{..}. Nil is the Unicode data of the Go that builds the
	// program, from package unicode.
	GeneralCategory GeneralCategorySource
}

// A Parser reads patterns. Its zero value reads with the defaults, and the host's categories. A
// Parser never changes, and many goroutines may use one at once.
type Parser struct {
	minLength, maxLength int // maxLength 0 is the default.
	source               GeneralCategorySource
}

// NewParser makes a parser. It refuses a length below 0, a MaxLength above [MaxLengthLimit], and a
// MinLength above the MaxLength, set or by default.
func NewParser(options ParserOptions) (Parser, error) {
	switch {
	case options.MaxLength < 0 || options.MaxLength > MaxLengthLimit:
		return Parser{}, fmt.Errorf("iregex: MaxLength is %d, not from 1 to %d, or 0 for %d",
			options.MaxLength, MaxLengthLimit, DefaultMaxLength)
	case options.MinLength < 0:
		return Parser{}, fmt.Errorf("iregex: MinLength is %d, below zero", options.MinLength)
	case options.MinLength > orDefault(options.MaxLength):
		return Parser{}, fmt.Errorf("iregex: MinLength is %d, above MaxLength, which is %d",
			options.MinLength, orDefault(options.MaxLength))
	}
	return Parser{options.MinLength, options.MaxLength, options.GeneralCategory}, nil
}

func orDefault(maxLength int) int {
	if maxLength == 0 {
		return DefaultMaxLength
	}
	return maxLength
}

// A Regexp is a pattern of I-Regexp, RFC 9485, that has been read. It never changes, and many
// goroutines may use one at once. Its zero value is the empty pattern, which only the empty string
// matches. A nil *Regexp is no value: Matches panics on it.
type Regexp struct {
	pattern string
	prog    *program
	source  GeneralCategorySource // A func, so that == on a Regexp does not compile.
}

// Parse reads a pattern under the defaults: at most [DefaultMaxLength] code points, and the
// categories of package unicode. It refuses with a [*SyntaxError] a pattern that is no I-Regexp,
// with a [*ConstraintError] one of a length the parser declines, and with a [*LimitError] one past
// a limit. No pattern panics.
func Parse(pattern string) (*Regexp, error) { return Parser{}.Parse(pattern) }

// Parse reads a pattern. A pattern is judged in this order, and refused for the first thing wrong:
// its length in code points, then whether it is UTF-8, then the grammar with its nesting limit,
// from the left, then the limit of 200,000 instructions on what it expands to.
func (p Parser) Parse(pattern string) (*Regexp, error) {
	if limit := p.minLength; units.ShorterThanCodePoints(pattern, int64(limit)) {
		return nil, &ConstraintError{ConstraintMinLength,
			"pattern is shorter than the minimum length of " + strconv.Itoa(limit) +
				" in code points", limit}
	}
	if limit := orDefault(p.maxLength); units.LongerThanCodePoints(pattern, int64(limit)) {
		return nil, &ConstraintError{ConstraintMaxLength,
			"pattern is longer than the maximum length of " + strconv.Itoa(limit) +
				" in code points", limit}
	}
	// A pattern that is no UTF-8 is refused at its first maximal subpart, counted in code points.
	if err := units.CheckString(pattern); err != nil {
		var bad *units.SyntaxError
		if errors.As(err, &bad) {
			at, _ := units.CodePointIndexInString(pattern, bad.Index)
			return nil, &SyntaxError{"pattern is not valid UTF-8", at}
		}
		return nil, &SyntaxError{"pattern is not valid UTF-8", 0}
	}
	// The length passed and the text is UTF-8, so no more than the limit's code points are held.
	root, f := parse([]rune(pattern))
	var prog *program
	if f == nil {
		prog, f = compile(root)
	}
	if f != nil {
		return nil, refusal(f)
	}
	return &Regexp{pattern: pattern, prog: prog, source: p.source}, nil
}

// Pattern is the pattern exactly as it was passed.
func (r *Regexp) Pattern() string {
	if r == nil {
		return ""
	}
	return r.pattern
}

// String is the pattern.
func (r *Regexp) String() string { return r.Pattern() }

func (r *Regexp) program() (*program, GeneralCategorySource) {
	if r == nil || r.prog == nil {
		return emptyProgram, nil
	}
	return r.prog, r.source
}

// Matches says whether the whole of s is in the pattern's language. It never searches within s. A
// string that holds a byte that is no UTF-8 matches nothing.
//
// The time is linear in the length of s, and the memory is the size of the pattern's program,
// whatever s is. Matches panics with a [*CategoryError] where a source of categories the caller
// passed answers something that is no category. A panic of the source itself
// is not caught. Matches panics on a nil *Regexp, as the standard library's does, so that an
// ignored error from [Parser.Parse] is seen; the zero Regexp is the empty pattern.
func (r *Regexp) Matches(s string) bool {
	if r == nil {
		panic("iregex: Matches on a nil *Regexp")
	}
	ok, _, err := r.run(s)
	if err != nil {
		panic(err)
	}
	return ok
}

func (r *Regexp) run(s string) (bool, int64, error) {
	prog, source := r.program()
	m := newMatcher(prog, source)
	ok := m.run(s)
	if m.err != nil {
		return false, m.work, m.err
	}
	return ok, m.work, nil
}
