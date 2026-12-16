package iregex

import (
	"strconv"

	units "ltr8.io/unicode-units"
)

// A SyntaxError is the refusal of a pattern that is no I-Regexp. It holds nothing of the pattern,
// so it is safe to log whatever the pattern holds. A caller that shows the pattern with the refusal
// quotes it itself, with [units.Quote].
//
// The Description and the message are the same text in every port of the library.
type SyntaxError struct {
	// Description is the reason alone, the kind of fault and no character of the pattern, such as
	// "invalid I-Regexp escape".
	Description string
	// Position is the index of the construct refused, counted in code points from the start of the
	// pattern: no byte offset. A supplementary character before it counts as one, so for a pattern
	// of valid UTF-8, []rune(pattern)[Position] is the first code point of the construct, or
	// Position is the length of the pattern in code points where it is cut short.
	//
	// A pattern that is not valid UTF-8 is refused at its first maximal subpart of octets that are
	// none, and Position counts the code points before it.
	Position int
}

// Error is the message: the description and the position, as in "invalid I-Regexp escape (at
// position 0)".
func (e *SyntaxError) Error() string {
	return e.Description + " (at position " + strconv.Itoa(e.Position) + ")"
}

// A Constraint names the option that refused a pattern for its length. A minor version may add a
// constraint, so a switch over a Constraint has a default.
type Constraint string

const (
	// ConstraintMinLength: the pattern is shorter than MinLength.
	ConstraintMinLength Constraint = "MIN_LENGTH"
	// ConstraintMaxLength: the pattern is longer than MaxLength.
	ConstraintMaxLength Constraint = "MAX_LENGTH"
)

// A ConstraintError is the refusal of a pattern for its length. The pattern is not malformed: the
// library declines it, so this is no [*SyntaxError], and it has no position. It holds nothing of
// the pattern.
type ConstraintError struct {
	Constraint Constraint
	// Description is the reason alone: "pattern is longer than the maximum length of 1024 in code
	// points".
	Description string
	// Bound is the MinLength or the MaxLength, in code points, that the pattern was held to. It is
	// the option's figure and nothing of the pattern. A caller that builds the error sets Bound,
	// since Go's zero value is 0, and -1 means none.
	Bound int
}

// A Limit is a bound that no option moves: a caller must store the pattern another way, or use
// another reader. Its text is the project's. A minor version may add one, so a switch over a Limit
// has a default.
type Limit string

const (
	// LimitExpansion: the pattern expands to more than 200,000 instructions, which no automaton
	// of this library holds.
	LimitExpansion Limit = "EXPANSION"
	// LimitNesting: more than 1,000 groups are open at once.
	LimitNesting Limit = "NESTING"
	// LimitQuantity: the count of a quantifier is past 2^31 - 1.
	LimitQuantity Limit = "QUANTITY"
)

// A LimitError is the refusal of a pattern that is past a [Limit]. The pattern is no more
// malformed than a [*ConstraintError]'s is, and the error has the description and the position of
// a [*SyntaxError]. It holds nothing of the pattern, so it is safe to log.
type LimitError struct {
	// Limit is the limit that the pattern is past.
	Limit Limit
	// Bound is the limit's figure: 200,000 instructions, 1,000 groups or 2^31 - 1.
	Bound int64
	// Description is the reason alone, as a [SyntaxError]'s is: "groups are nested too deeply".
	Description string
	// Position is the index of the construct refused, counted in code points from the start of the
	// pattern, as a [SyntaxError]'s is.
	Position int
}

// Error is the message: the description and the position, as a [*SyntaxError]'s is.
func (e *LimitError) Error() string {
	return e.Description + " (at position " + strconv.Itoa(e.Position) + ")"
}

// A ParserError is a refusal of a read: a [*SyntaxError], a [*ConstraintError] or a [*LimitError],
// and no other type implements it. A caller finds any with errors.As and a pointer to a
// ParserError. A later version may add a kind of refusal, so a type switch over a ParserError has
// a default.
type ParserError interface {
	error
	parserError()
}

func (*SyntaxError) parserError()     {}
func (*ConstraintError) parserError() {}
func (*LimitError) parserError()      {}

// The descriptions of the three limits, which the grammar and the compiler give as faults.
const (
	expansionDescription = "pattern expands to too many states to compile"
	nestingDescription   = "groups are nested too deeply"
	quantityDescription  = "quantifier is too large"
)

// refusal is the error of a fault: a [LimitError] where its description is a limit's, and a
// [SyntaxError] else.
func refusal(f *fault) error {
	switch f.description {
	case expansionDescription:
		return &LimitError{LimitExpansion, maxInstructions, f.description, f.position}
	case nestingDescription:
		return &LimitError{LimitNesting, maxDepth, f.description, f.position}
	case quantityDescription:
		return &LimitError{LimitQuantity, maxQuantity, f.description, f.position}
	}
	return &SyntaxError{f.description, f.position}
}

// Error is the description.
func (e *ConstraintError) Error() string { return e.Description }

// A CategoryError reports that a source of general categories answered something that is no
// category, while a match asked it. Only a source the caller passed can cause it.
type CategoryError struct {
	// Rune is the code point that the source was asked about.
	Rune rune
	// Answer is what the source gave, which is no two-letter general category other than "Cs".
	Answer string
}

// Error names the code point and the answer, in single quotes. The answer is shown as the first 64
// code points of it, escaped as a quotation escapes text, and "..." where it goes on.
func (e *CategoryError) Error() string {
	answer, more := e.Answer, false
	if at, err := units.ByteIndexInString(answer, shownLength); err == nil && at < len(answer) {
		answer, more = answer[:at], true
	}
	name, err := units.CodePointName(e.Rune)
	if err != nil {
		name = "an invalid code point"
	}
	shown := units.Escape(answer)
	if more {
		shown += "..."
	}
	return "the general category source returned '" + shown + "' for " + name +
		", which is not a two-letter general category other than Cs"
}

// shownLength is the code points of a source's answer that a message shows.
const shownLength = 64
