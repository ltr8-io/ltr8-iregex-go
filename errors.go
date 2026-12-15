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
