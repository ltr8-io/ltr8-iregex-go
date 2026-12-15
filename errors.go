package iregex

import (
	"strconv"
	"strings"
)

// A SyntaxError is the refusal of a pattern that is no I-Regexp. It carries the pattern whole, so
// it is not safe to put in front of a user who must not see it; Error shows an excerpt that a log
// can hold whatever the pattern is.
//
// The Description and the message are the same text in every port of the library.
type SyntaxError struct {
	// Description is the reason alone, such as "'\d' is not a valid I-Regexp escape".
	Description string
	// Position is the index of the construct refused, counted in code points from the start of the
	// pattern: no byte offset. A supplementary character before it counts as one, so for a pattern
	// of valid UTF-8, []rune(Pattern)[Position] is the first code point of the construct, or
	// Position is the length of the pattern in code points where it is cut short.
	//
	// A pattern that is not valid UTF-8 is refused at the first byte that is none, and Position
	// counts the code points before it.
	Position int
	// Pattern is the pattern exactly as it was passed.
	Pattern string
}

// Error is the message: the description, the position and the pattern as shown. A pattern longer
// than 64 code points is shown as the 64 around the position, each end cut off marked "...", and
// a control character, U+2028, U+2029, a bidirectional control, and each byte that is no UTF-8 are
// written as an escape.
func (e *SyntaxError) Error() string {
	var b strings.Builder
	b.WriteString(e.Description)
	b.WriteString(" (at position ")
	b.WriteString(strconv.Itoa(e.Position))
	b.WriteString(` in "`)
	shown := decode(e.Pattern, -1)
	showWindow(&b, shown.elems, e.Position, shown.more)
	b.WriteString(`")`)
	return b.String()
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
// library declines it, so this is no [*SyntaxError], and it has no position.
type ConstraintError struct {
	Constraint Constraint
	// Description is the reason alone: "pattern is longer than the maximum length of 1024 in code
	// points".
	Description string
	// Pattern is the pattern exactly as it was passed.
	Pattern string
}

// Error is the description and the pattern as shown, from its start: whole where it is at most 64
// code points long, and otherwise its first 64 and "...".
func (e *ConstraintError) Error() string {
	var b strings.Builder
	b.WriteString(e.Description)
	b.WriteString(` (in "`)
	shown := decode(e.Pattern, 64)
	showWindow(&b, shown.elems, 0, shown.more)
	b.WriteString(`")`)
	return b.String()
}

// A CategoryError reports that a source of general categories answered something that is no
// category, while a match asked it. Only a source the caller passed can cause it.
type CategoryError struct {
	// Rune is the code point that the source was asked about.
	Rune rune
	// Answer is what the source gave, which is no two-letter general category other than "Cs".
	Answer string
}

// Error names the code point and the answer, in single quotes. The answer is shown as a pattern is
// in a message: at most 64 code points, each byte that is no UTF-8 and each control character as an
// escape, and "..." where it goes on. It is never cut between the bytes of a character.
func (e *CategoryError) Error() string {
	var b strings.Builder
	b.WriteString("the general category source returned '")
	d := decode(e.Answer, shownLength)
	for _, el := range d.elems {
		writeElem(&b, el)
	}
	if d.more {
		b.WriteString("...")
	}
	b.WriteString("' for U+" + upperHex(uint32(e.Rune), 4) +
		", which is not a two-letter general category other than Cs")
	return b.String()
}
