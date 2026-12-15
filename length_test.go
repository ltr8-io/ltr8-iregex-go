package iregex_test

import (
	"errors"
	"math/rand/v2"
	"strconv"
	"strings"
	"testing"

	iregex "ltr8.io/iregex"
)

// A pattern's length is its code points, however many octets of UTF-8 each takes, and each maximal
// subpart of octets that are no UTF-8 is one (the hub's README, The length of a pattern). The
// tests count the code points of a text by their own reading of Table 3-7, apart from the
// library's, and read no clock.

// widths are one code point of each width of UTF-8, none of which has a meaning in a pattern.
var widths = []struct {
	name, unit string
	octets     int
}{{"one octet", "a", 1}, {"two octets", "é", 2}, {"three octets", "€", 3}, {"four octets", "😀", 4}}

// parserOf makes a parser of the options, which are valid, or fails.
func parserOf(t testing.TB, min, max int) iregex.Parser {
	t.Helper()
	p, err := iregex.NewParser(iregex.ParserOptions{MinLength: min, MaxLength: max})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// refusedFor is the constraint a pattern is refused for, "" where its length is no fault, and the
// description of a syntax error, "syntax", where it is another.
func refusedFor(t testing.TB, err error) iregex.Constraint {
	t.Helper()
	if err == nil {
		return ""
	}
	if constraint, ok := errors.AsType[*iregex.ConstraintError](err); ok {
		return constraint.Constraint
	}
	if _, ok := errors.AsType[*iregex.SyntaxError](err); ok {
		return "syntax"
	}
	t.Fatalf("an error of neither kind: %v", err)
	return ""
}

func TestTheDefaultAndTheUpperBoundCountCodePointsOfEveryWidth(t *testing.T) {
	for _, limit := range []int{1024, 8192} {
		parser := parserOf(t, 0, limit)
		for _, w := range widths {
			t.Run(strconv.Itoa(limit)+" of "+w.name, func(t *testing.T) {
				for _, n := range []int{limit - 1, limit, limit + 1} {
					pattern := strings.Repeat(w.unit, n)
					_, err := parser.Parse(pattern)
					want := iregex.Constraint("")
					if n > limit {
						want = iregex.ConstraintMaxLength
					}
					if got := refusedFor(t, err); got != want {
						t.Errorf("%d code points of %d octets: %q, want %q", n, len(pattern), got, want)
					}
					if limit == 1024 {
						// The default is the same limit, set or not.
						if _, err := iregex.Parse(pattern); refusedFor(t, err) != want {
							t.Errorf("%d code points by default: %v", n, err)
						}
					}
				}
			})
		}
	}
	_, err := iregex.Parse(strings.Repeat("😀", 1025))
	constraint, ok := errors.AsType[*iregex.ConstraintError](err)
	if !ok || constraint.Description != "pattern is longer than the maximum length of 1024 in code points" {
		t.Errorf("got %v", err)
	}
	_, err = parserOf(t, 1025, 2000).Parse(strings.Repeat("😀", 1024))
	constraint, ok = errors.AsType[*iregex.ConstraintError](err)
	if !ok || constraint.Constraint != iregex.ConstraintMinLength ||
		constraint.Description != "pattern is shorter than the minimum length of 1025 in code points" {
		t.Errorf("got %v", err)
	}
}

// A text of n octets holds from n/4, rounded up, to n code points. Within max octets it passes
// with no read, past 4 × max it is refused with none, and between the two it is read.
func TestTheBandBetweenTheLimitAndFourTimesItIsRead(t *testing.T) {
	for _, limit := range []int{1024, 8192} {
		parser := parserOf(t, 0, limit)
		for _, tc := range []struct {
			name    string
			pattern string
			want    iregex.Constraint
		}{
			{"the limit's octets of one octet", strings.Repeat("a", limit), ""},
			{"one octet past", strings.Repeat("a", limit+1), iregex.ConstraintMaxLength},
			{"two octets, the limit's code points", strings.Repeat("é", limit), ""},
			{"two octets, one code point past", strings.Repeat("é", limit+1), iregex.ConstraintMaxLength},
			{"three octets, the limit's code points", strings.Repeat("€", limit), ""},
			{"three octets, one code point past", strings.Repeat("€", limit+1), iregex.ConstraintMaxLength},
			{"four octets, the limit's code points: 4 × the limit in octets", strings.Repeat("😀", limit), ""},
			{"four octets, one code point past: 4 × the limit and four", strings.Repeat("😀", limit+1), iregex.ConstraintMaxLength},
			{"4 × the limit in octets, of one octet", strings.Repeat("a", 4*limit), iregex.ConstraintMaxLength},
			{"4 × the limit and one octets", strings.Repeat("a", 4*limit+1), iregex.ConstraintMaxLength},
			{"a mixture of the limit's code points, in octets from the limit to 4 ×",
				strings.Repeat("a", limit/4) + strings.Repeat("é", limit/4) + strings.Repeat("€", limit/4) +
					strings.Repeat("😀", limit/4), ""},
			{"the same with one code point more",
				strings.Repeat("a", limit/4+1) + strings.Repeat("é", limit/4) + strings.Repeat("€", limit/4) +
					strings.Repeat("😀", limit/4), iregex.ConstraintMaxLength},
		} {
			t.Run(strconv.Itoa(limit)+" "+tc.name, func(t *testing.T) {
				_, err := parser.Parse(tc.pattern)
				if got := refusedFor(t, err); got != tc.want {
					t.Errorf("%d octets: %q, want %q (%v)", len(tc.pattern), got, tc.want, err)
				}
			})
		}
	}
}

func TestTheLeastLengthCountsCodePointsToo(t *testing.T) {
	for _, w := range widths {
		for _, least := range []int{1, 1024, 8192} {
			parser := parserOf(t, least, 8192)
			for _, n := range []int{least - 1, least} {
				_, err := parser.Parse(strings.Repeat(w.unit, n))
				want := iregex.Constraint("")
				if n < least {
					want = iregex.ConstraintMinLength
				}
				if got := refusedFor(t, err); got != want {
					t.Errorf("%d of %s under a least of %d: %q, want %q", n, w.name, least, got, want)
				}
			}
		}
	}
}

// Each maximal subpart of octets that are no UTF-8 is one code point, and one is as long as the
// octets it holds: C0 80 is two, ED A0 80 three, E2 82 one and F0 9F 98 one.
func TestIllFormedOctetsCountOneAMaximalSubpart(t *testing.T) {
	for _, tc := range []struct {
		name, unit string
		points     int
	}{
		{"a byte that starts no sequence", "\xff", 1},
		{"a continuation byte alone", "\x80", 1},
		{"a sequence cut short at two octets", "\xe2\x82", 1},
		{"a sequence cut short at three octets", "\xf0\x9f\x98", 1},
		{"a lead byte alone", "\xe2", 1},
		{"an overlong form", "\xc0\x80", 2},
		{"an encoded surrogate", "\xed\xa0\x80", 3},
		{"past U+10FFFF", "\xf4\x90\x80\x80", 4},
		{"a sequence cut short, then a character", "\xe2\x82a", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// n subparts at the limit of the default and of 8,192, and one past it.
			for _, limit := range []int{1024, 8192} {
				parser := parserOf(t, 0, limit)
				atLimit := strings.Repeat(tc.unit, limit/tc.points)
				if rest := limit % tc.points; rest > 0 {
					// Whole units to the limit, then single bad bytes for the rest.
					atLimit += strings.Repeat("\xff", rest)
				}
				_, err := parser.Parse(atLimit)
				syntax, ok := errors.AsType[*iregex.SyntaxError](err)
				if !ok || syntax.Description != "pattern is not valid UTF-8" || syntax.Position != 0 {
					t.Errorf("%d code points at a limit of %d: %v", limit, limit, err)
				}
				if _, err := parser.Parse(atLimit + "\xff"); refusedFor(t, err) != iregex.ConstraintMaxLength {
					t.Errorf("one past a limit of %d: %v", limit, err)
				}
			}
		})
	}

	// The count's own edges: the octets alone would say otherwise.
	parser := parserOf(t, 0, 3)
	for _, tc := range []struct {
		pattern string
		want    iregex.Constraint
	}{
		{"\xe2\x82\xe2\x82\xe2\x82", "syntax"},                           // Six octets, three subparts.
		{"\xe2\x82\xe2\x82\xe2\x82\xe2\x82", iregex.ConstraintMaxLength}, // Four subparts.
		{"a\xed\xa0\x80", iregex.ConstraintMaxLength},                    // Four: a, and three.
		{"a\xf0\x9f\x98", "syntax"},                                      // Two.
		{"\xf0\x9f\x98\xf0\x9f\x98\xf0\x9f\x98", "syntax"},               // Three.
		{"é\xe2\x82😀", "syntax"},                                         // Three code points.
	} {
		if got := refusedFor(t, func() error { _, err := parser.Parse(tc.pattern); return err }()); got != tc.want {
			t.Errorf("%q under a limit of 3: %q, want %q", tc.pattern, got, tc.want)
		}
	}

	// The same under a least: two subparts are two.
	least := parserOf(t, 2, 8)
	if _, err := least.Parse("\xe2\x82"); refusedFor(t, err) != iregex.ConstraintMinLength {
		t.Errorf("E2 82 is one code point, under a least of 2: %v", err)
	}
	if _, err := least.Parse("\xff\xff"); refusedFor(t, err) != "syntax" {
		t.Errorf("FF FF is two: %v", err)
	}
}

// The position of a pattern that is no UTF-8 counts the code points before the first maximal
// subpart, whatever the subparts before the limit are.
func TestThePositionOfIllFormedOctetsIsTheCodePointsBefore(t *testing.T) {
	pattern := strings.Repeat("é", 500) + "😀" + "\xe2\x82" + "a" + "\xff"
	_, err := parserOf(t, 0, 600).Parse(pattern)
	syntax, ok := errors.AsType[*iregex.SyntaxError](err)
	if !ok || syntax.Position != 501 {
		t.Errorf("got %v", err)
	}
}

// refSubparts counts the code points of s, a maximal subpart of ill-formed octets one, by Table
// 3-7 of the Unicode Standard, read here apart from the library.
func refSubparts(s string) int {
	count := 0
	for i := 0; i < len(s); {
		count++
		b := s[i]
		var ranges [][2]byte
		cont := [2]byte{0x80, 0xBF}
		switch {
		case b < 0x80:
		case 0xC2 <= b && b <= 0xDF:
			ranges = [][2]byte{cont}
		case b == 0xE0:
			ranges = [][2]byte{{0xA0, 0xBF}, cont}
		case b == 0xED:
			ranges = [][2]byte{{0x80, 0x9F}, cont}
		case 0xE1 <= b && b <= 0xEF:
			ranges = [][2]byte{cont, cont}
		case b == 0xF0:
			ranges = [][2]byte{{0x90, 0xBF}, cont, cont}
		case 0xF1 <= b && b <= 0xF3:
			ranges = [][2]byte{cont, cont, cont}
		case b == 0xF4:
			ranges = [][2]byte{{0x80, 0x8F}, cont, cont}
		}
		i++
		for _, r := range ranges {
			if i >= len(s) || s[i] < r[0] || s[i] > r[1] {
				break
			}
			i++
		}
	}
	return count
}

func TestRandomTextIsRefusedAtItsCountOfCodePoints(t *testing.T) {
	// The octets that begin and continue each kind of sequence, and the edges of Table 3-7.
	pool := []byte("a\x00\x7f\x80\x8f\x90\x9f\xa0\xbf\xc0\xc1\xc2\xdf\xe0\xe1\xec\xed\xee\xef\xf0\xf1\xf3\xf4" +
		"\xf5\xff")
	rng := rand.New(rand.NewPCG(31, 15))
	for range 20000 {
		var b strings.Builder
		for range rng.IntN(30) {
			if rng.IntN(4) == 0 {
				b.WriteString([]string{"é", "€", "😀", " "}[rng.IntN(4)])
			} else {
				b.WriteByte(pool[rng.IntN(len(pool))])
			}
		}
		text := b.String()
		points := refSubparts(text)
		limit := 1 + rng.IntN(30)
		least := rng.IntN(limit + 1)
		_, err := parserOf(t, least, limit).Parse(text)
		want := iregex.Constraint("")
		switch {
		case points > limit:
			want = iregex.ConstraintMaxLength
		case points < least:
			want = iregex.ConstraintMinLength
		}
		got := refusedFor(t, err)
		if want != "" && got != want || want == "" && got == iregex.ConstraintMaxLength || want == "" && got == iregex.ConstraintMinLength {
			t.Fatalf("%q is %d code points, under %d to %d: %q, want %q", text, points, least, limit, got, want)
		}
	}
}

// A message cuts a long pattern by elements, and a maximal subpart is one, as a code point is,
// though it is shown as each of its octets.
func TestAMessageCountsEachMaximalSubpartAsOneCodePoint(t *testing.T) {
	pattern := strings.Repeat("\xe2\x82", 40) + strings.Repeat("a", 40)
	_, err := iregex.Parse(pattern)
	syntax, ok := errors.AsType[*iregex.SyntaxError](err)
	if !ok {
		t.Fatal(err)
	}
	want := `pattern is not valid UTF-8 (at position 0 in "` + strings.Repeat(`\xE2\x82`, 40) +
		strings.Repeat("a", 24) + `...")`
	if syntax.Error() != want {
		t.Errorf("got %q, want %q", syntax.Error(), want)
	}
	// A subpart at the end of the window is shown whole, and one cut short at the end of the
	// pattern is shown as it is.
	_, err = iregex.Parse("a\xf0\x9f\x98")
	syntax, _ = errors.AsType[*iregex.SyntaxError](err)
	if syntax == nil || syntax.Error() != `pattern is not valid UTF-8 (at position 1 in "a\xF0\x9F\x98")` {
		t.Errorf("got %v", err)
	}
}

// A subpart of three octets is shown whole and counts one, so the window of 64 is the same as for
// one of two.
func TestAMessageCountsASubpartOfThreeOctetsAsOne(t *testing.T) {
	pattern := strings.Repeat("\xf0\x9f\x98", 40) + strings.Repeat("a", 40)
	_, err := iregex.Parse(pattern)
	syntax, ok := errors.AsType[*iregex.SyntaxError](err)
	if !ok {
		t.Fatal(err)
	}
	want := `pattern is not valid UTF-8 (at position 0 in "` + strings.Repeat(`\xF0\x9F\x98`, 40) +
		strings.Repeat("a", 24) + `...")`
	if syntax.Error() != want {
		t.Errorf("got %q, want %q", syntax.Error(), want)
	}
}
