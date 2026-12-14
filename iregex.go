package iregex

import (
	"errors"
	"fmt"
	"strconv"
	"unicode/utf8"
)

const (
	// DefaultMaxLength is the MaxLength of a parser that sets none, in bytes of UTF-8.
	DefaultMaxLength = 1024
	// MaxLengthLimit is the greatest MaxLength a parser may set. A longer pattern is read by a
	// parser of one's own.
	MaxLengthLimit = 8192
)

// ParserOptions says which patterns a [Parser] reads. Its zero value is the defaults.
type ParserOptions struct {
	// MinLength is the least length of a pattern, in bytes of UTF-8. It is from 0 to MaxLength.
	MinLength int
	// MaxLength is the greatest, in bytes of UTF-8. It is from 1 to [MaxLengthLimit]. A 0 is not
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
		return Parser{}, errors.New("iregex: MinLength is below zero")
	case options.MinLength > orDefault(options.MaxLength):
		return Parser{}, fmt.Errorf("iregex: MinLength is above MaxLength, %d",
			orDefault(options.MaxLength))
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
// goroutines may use one at once. Its zero value, like a nil *Regexp, is the empty pattern, which
// only the empty string matches.
type Regexp struct {
	_       [0]func() // Two that answer alike may differ inside.
	pattern string
	prog    *program
	source  GeneralCategorySource
}

// Parse reads a pattern under the defaults: at most [DefaultMaxLength] bytes, and the categories
// of package unicode. It refuses with a [*SyntaxError] a pattern that is no I-Regexp, and with a
// [*ConstraintError] one of a length the parser declines. No pattern panics.
func Parse(pattern string) (*Regexp, error) { return Parser{}.Parse(pattern) }

// Parse reads a pattern. A pattern is judged in this order, and refused for the first thing wrong:
// its length in bytes, then whether it is UTF-8, then the grammar with its nesting limit, from the
// left, then the limit of 200,000 instructions on what it expands to.
func (p Parser) Parse(pattern string) (*Regexp, error) {
	if limit := p.minLength; len(pattern) < limit {
		return nil, &ConstraintError{ConstraintMinLength,
			"pattern is shorter than the minimum length of " + strconv.Itoa(limit) +
				" in UTF-8 bytes", pattern}
	}
	if limit := orDefault(p.maxLength); len(pattern) > limit {
		return nil, &ConstraintError{ConstraintMaxLength,
			"pattern is longer than the maximum length of " + strconv.Itoa(limit) +
				" in UTF-8 bytes", pattern}
	}
	runes := make([]rune, 0, len(pattern))
	for i := 0; i < len(pattern); {
		r, w := utf8.DecodeRuneInString(pattern[i:])
		if r == utf8.RuneError && w == 1 {
			return nil, &SyntaxError{"pattern is not valid UTF-8", len(runes), pattern}
		}
		runes = append(runes, r)
		i += w
	}
	root, f := parse(runes)
	var prog *program
	if f == nil {
		prog, f = compile(root)
	}
	if f != nil {
		return nil, &SyntaxError{f.description, f.position, pattern}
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
// passed answers something that is no category, and never otherwise; [Regexp.MatchesErr] returns
// that error instead. A panic of the source itself is not caught.
func (r *Regexp) Matches(s string) bool {
	ok, err := r.MatchesErr(s)
	if err != nil {
		panic(err)
	}
	return ok
}

// MatchesErr is [Regexp.Matches] where a bad answer of a source of categories is the returned
// error, a [*CategoryError], and the verdict is then false.
func (r *Regexp) MatchesErr(s string) (bool, error) {
	ok, _, err := r.run(s)
	return ok, err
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
