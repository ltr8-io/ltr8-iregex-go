package iregex_test

import (
	"errors"
	"strings"
	"testing"

	iregex "ltr8.io/iregex"
)

// A Go string may be any bytes, which no case of the suite states. The hub's README, A string that
// is no UTF-8, says what is answered, and these tests hold it.

func TestAPatternThatIsNoUTF8IsRefusedAtTheFirstBadByte(t *testing.T) {
	for _, tc := range []struct {
		name, pattern string
		position      int
		message       string
	}{
		{"the hub's example", "a\xc3\xa9\xff(", 2, `pattern is not valid UTF-8 (at position 2)`},
		{"alone", "\xff", 0, `pattern is not valid UTF-8 (at position 0)`},
		{"an encoded surrogate is three bytes", "a\xed\xa0\x80", 1,
			`pattern is not valid UTF-8 (at position 1)`},
		{"an overlong form", "ab\xc0\x80", 2, `pattern is not valid UTF-8 (at position 2)`},
		{"a sequence cut short", "\U0001f600\xf0\x9f", 1, "pattern is not valid UTF-8 (at position 1)"},
		{"past U+10FFFF", "x\xf4\x90\x80\x80", 1, `pattern is not valid UTF-8 (at position 1)`},
		{"before an error of the grammar", ")\xff", 1, `pattern is not valid UTF-8 (at position 1)`},
		{"after an error of the grammar", "\xff)", 0, `pattern is not valid UTF-8 (at position 0)`},
		{"in a class", "[a-\xff]", 3, `pattern is not valid UTF-8 (at position 3)`},
		{"in a category name", "\\p{L\xff}", 4, `pattern is not valid UTF-8 (at position 4)`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := iregex.Parse(tc.pattern)
			var syntax *iregex.SyntaxError
			if !errors.As(err, &syntax) {
				t.Fatalf("got %v, want a syntax error", err)
			}
			if syntax.Description != "pattern is not valid UTF-8" || syntax.Position != tc.position ||
				syntax.Error() != tc.message {
				t.Errorf("got %q at %d, %q; want position %d, %q", syntax.Description, syntax.Position,
					syntax.Error(), tc.position, tc.message)
			}
		})
	}
}

func TestTheReplacementCharacterWrittenAsItsOwnBytesIsOrdinary(t *testing.T) {
	re, err := iregex.Parse("a\xef\xbf\xbd.")
	if err != nil {
		t.Fatal(err)
	}
	if !re.Matches("a\ufffdb") || re.Matches("a\xffb") || re.Matches("a\xef\xbf") {
		t.Error("U+FFFD in a pattern or an input is one code point, and a bad byte is none")
	}
}

func TestAnInputThatIsNoUTF8MatchesNothing(t *testing.T) {
	for _, pattern := range []string{".*", "[^a]*", `\P{L}*`, "(|a|[\x00-\U0010ffff])*", ""} {
		re, err := iregex.Parse(pattern)
		if err != nil {
			t.Fatal(err)
		}
		for _, input := range []string{"\xff", "a\xff", "\xffa", "\xed\xa0\x80", "\xc0\x80", "\xf4\x90\x80\x80",
			"\xe2\x82", "ab\xc3", strings.Repeat("a", 100) + "\xff"} {
			if re.Matches(input) {
				t.Errorf("%q matched %q", pattern, input)
			}
		}
	}
	// The same pattern takes the input as soon as it is UTF-8.
	re, _ := iregex.Parse(".*")
	if !re.Matches("a\u00e9\U0001f600") || re.Matches("a\n") {
		t.Error(". takes a code point, and no line break")
	}
}

func TestAnInputThatIsNoUTF8IsNeverAskedAbout(t *testing.T) {
	asked := map[rune]int{}
	parser, err := iregex.NewParser(iregex.ParserOptions{GeneralCategory: func(r rune) string {
		asked[r]++
		return "Ll"
	}})
	if err != nil {
		t.Fatal(err)
	}
	re, err := parser.Parse(`\p{Ll}*`)
	if err != nil {
		t.Fatal(err)
	}
	if re.Matches("ab\xed\xa0\x80c") {
		t.Fatal("matched")
	}
	for r := range asked {
		if r != 'a' && r != 'b' {
			t.Errorf("the source was asked about %U", r)
		}
	}
}

func TestAMessageHoldsNoByteOfAPatternThatIsNoUTF8(t *testing.T) {
	// 40 bad bytes then 40 characters: each bad byte is one code point, and the message is the
	// description and the position, with no quotation of the bytes.
	pattern := strings.Repeat("\xff", 40) + strings.Repeat("a", 40)
	_, err := iregex.Parse(pattern)
	var syntax *iregex.SyntaxError
	if !errors.As(err, &syntax) {
		t.Fatal(err)
	}
	if want := "pattern is not valid UTF-8 (at position 0)"; syntax.Error() != want {
		t.Errorf("got %q, want %q", syntax.Error(), want)
	}
	// Each maximal subpart is one code point before the first bad one.
	_, err = iregex.Parse("\xe2\x82a\u00e9\xed\xa0\x80")
	if !errors.As(err, &syntax) || syntax.Position != 0 {
		t.Errorf("got %v", err)
	}
	_, err = iregex.Parse("a\u00e9\U0001f600\xed\xa0\x80")
	if !errors.As(err, &syntax) || syntax.Position != 3 {
		t.Errorf("got %v", err)
	}
}

func TestALengthIsJudgedBeforeTheBytes(t *testing.T) {
	parser, err := iregex.NewParser(iregex.ParserOptions{MaxLength: 3})
	if err != nil {
		t.Fatal(err)
	}
	_, err = parser.Parse("ab\xff\xff")
	var constraint *iregex.ConstraintError
	if !errors.As(err, &constraint) || constraint.Constraint != iregex.ConstraintMaxLength {
		t.Fatalf("got %v, want the constraint error of the length in code points", err)
	}
	if want := "pattern is longer than the maximum length of 3 in code points"; constraint.Error() != want {
		t.Errorf("got %q, want %q", constraint.Error(), want)
	}
	// Code points are counted, so "é" is one, and each bad subpart is one.
	for _, pattern := range []string{"é\xff", "éé", "😀😀😀", "\xe2\x82\xe2\x82"} {
		_, err := parser.Parse(pattern)
		var syntax *iregex.SyntaxError
		wantSyntax := pattern != "éé" && pattern != "😀😀😀"
		if wantSyntax != errors.As(err, &syntax) || (!wantSyntax && err != nil) {
			t.Errorf("%q: got %v", pattern, err)
		}
	}
}
