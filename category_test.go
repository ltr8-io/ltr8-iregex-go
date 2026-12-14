package iregex_test

import (
	"errors"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"unicode"
	"unicode/utf8"

	iregex "github.com/ltr8-io/ltr8-iregex-go"
)

// One code point of each category, each the same in every Unicode version from 15.0, the one of
// Go 1.26, on.
var stable = map[string]rune{
	"Lu": 'A', "Ll": 'a', "Lt": 0x01c5, "Lm": 0x02b0, "Lo": 0x05d0, "Mn": 0x0300, "Mc": 0x0903,
	"Me": 0x20dd, "Nd": '0', "Nl": 0x2160, "No": 0xb2, "Pc": '_', "Pd": '-', "Ps": '(', "Pe": ')',
	"Pi": 0xab, "Pf": 0xbb, "Po": '!', "Zs": ' ', "Zl": 0x2028, "Zp": 0x2029, "Sm": '+', "Sc": '$',
	"Sk": '^', "So": 0xa9, "Cc": 7, "Cf": 0xad, "Cn": 0xffff, "Co": 0xe000,
}

func TestEveryCategoryAnswersRightlyByTheHost(t *testing.T) {
	if len(stable) != 29 {
		t.Fatalf("the table holds %d categories", len(stable))
	}
	for name, sample := range stable {
		for _, form := range []string{`\p{` + name + `}`, `\P{` + name + `}`} {
			re, err := iregex.Parse(form)
			if err != nil {
				t.Fatal(err)
			}
			want := form[1] == 'p'
			if got := re.Matches(string(sample)); got != want {
				t.Errorf("%s against U+%04X: got %v", form, sample, got)
			}
			// A class holds it alike, and so does a negated one.
			in, err := iregex.Parse("[" + form + "]")
			if err != nil {
				t.Fatal(err)
			}
			out, err := iregex.Parse("[^" + form + "]")
			if err != nil {
				t.Fatal(err)
			}
			if in.Matches(string(sample)) != want || out.Matches(string(sample)) == want {
				t.Errorf("[%s] and [^%s] against U+%04X", form, form, sample)
			}
			// The other 28 categories are told apart from it.
			for other, r := range stable {
				if other == name {
					continue
				}
				if re.Matches(string(r)) == want {
					t.Errorf("%s against U+%04X, which is %s", form, r, other)
				}
			}
		}
		// And the group of its letter, which holds it and the others of the letter alone.
		group, err := iregex.Parse(`\p{` + name[:1] + `}`)
		if err != nil {
			t.Fatal(err)
		}
		for other, r := range stable {
			if want := other[0] == name[0]; group.Matches(string(r)) != want {
				t.Errorf(`\p{%s} against U+%04X, which is %s`, name[:1], r, other)
			}
		}
	}
}

func TestTheHostCategoriesPartitionTheScalarValues(t *testing.T) {
	groups := map[byte]*unicode.RangeTable{'L': unicode.L, 'M': unicode.M, 'N': unicode.N,
		'P': unicode.P, 'S': unicode.S, 'Z': unicode.Z}
	for r := rune(0); r <= unicode.MaxRune; r++ {
		if 0xd800 <= r && r <= 0xdfff {
			continue
		}
		var in []string
		for _, name := range iregex.Categories() {
			if iregex.InHostCategory(r, name) {
				in = append(in, name)
			}
		}
		if len(in) != 1 {
			t.Fatalf("U+%04X is in %v", r, in)
		}
		// The group is what package unicode says of it, and C is what is left but the surrogates.
		for letter, table := range groups {
			if got := iregex.InHostCategory(r, string(letter)); got != unicode.Is(table, r) {
				t.Fatalf("U+%04X in %c: %v", r, letter, got)
			}
			if got := in[0][0] == letter; got != unicode.Is(table, r) {
				t.Fatalf("U+%04X is %s, and %c is %v", r, in[0], letter, unicode.Is(table, r))
			}
		}
		if (in[0] == "Cn") != (!unicode.In(r, unicode.L, unicode.M, unicode.N, unicode.P, unicode.S, unicode.Z) &&
			!unicode.In(r, unicode.Cc, unicode.Cf, unicode.Co)) {
			t.Fatalf("U+%04X is %s", r, in[0])
		}
	}
	// Cn is the unassigned and the noncharacters, in every plane.
	for _, r := range []rune{0x378, 0xfdd0, 0xfffe, 0xffff, 0x1fffe, 0x50000, 0xe0080, 0x10ffff} {
		if !iregex.InHostCategory(r, "Cn") {
			t.Errorf("U+%04X is not Cn", r)
		}
	}
}

func TestACallersSourceAnswersEachCategory(t *testing.T) {
	for _, name := range iregex.Categories() {
		parser, err := iregex.NewParser(iregex.ParserOptions{GeneralCategory: func(rune) string { return name }})
		if err != nil {
			t.Fatal(err)
		}
		for _, other := range iregex.Categories() {
			for _, c := range []struct {
				form string
				same bool // Whether the source's category is the one the form takes in.
			}{
				{`\p{` + other + `}`, true}, {`\P{` + other + `}`, false},
				{`[\p{` + other + `}]`, true}, {`[^\P{` + other + `}]`, true},
				{`[^\p{` + other + `}]`, false}, {`[\P{` + other + `}]`, false},
			} {
				re, err := parser.Parse(c.form)
				if err != nil {
					t.Fatal(err)
				}
				// Every code point has the category the source says, so "x" stands for any.
				if got, want := re.Matches("x"), (other == name) == c.same; got != want {
					t.Errorf("source %s, %s: got %v", name, c.form, got)
				}
			}
		}
		for _, group := range []string{"L", "M", "N", "P", "Z", "S", "C"} {
			re, err := parser.Parse(`\p{` + group + `}`)
			if err != nil {
				t.Fatal(err)
			}
			if got, want := re.Matches("x"), name[:1] == group; got != want {
				t.Errorf("source %s, \\p{%s}: got %v", name, group, got)
			}
		}
	}
}

func TestASourceIsAskedOnlyWhileMatchingAndAboutCodePoints(t *testing.T) {
	var asked []rune
	var matching atomic.Bool
	parser, err := iregex.NewParser(iregex.ParserOptions{GeneralCategory: func(r rune) string {
		if !matching.Load() {
			t.Errorf("asked about %U outside a match", r)
		}
		asked = append(asked, r)
		switch r {
		case 'A':
			return "Lu"
		case 0x1f600:
			return "So"
		}
		return "Ll"
	}})
	if err != nil {
		t.Fatal(err)
	}
	re, err := parser.Parse(`\p{Lu}[\p{Ll}\P{Lu}]x*\P{Nd}`)
	if err != nil {
		t.Fatal(err)
	}
	if len(asked) != 0 {
		t.Fatalf("asked %v while parsing", asked)
	}
	matching.Store(true)
	if !re.Matches("A\U0001f600xxé") {
		t.Error("the string does not match")
	}
	matching.Store(false)
	for _, r := range asked {
		if 0xd800 <= r && r <= 0xdfff || !slices.Contains([]rune("A\U0001f600é"), r) && r != 'x' {
			t.Errorf("asked about %U", r)
		}
	}
	// One question for a place in the string where a test of a category is live, however many tests
	// the place holds: the class holds two at the second place, and \P{Nd} and x* are live at the
	// third and the fourth.
	if want := []rune("A\U0001f600xxé"); !slices.Equal(asked, want) {
		t.Errorf("asked about %q, want %q", string(asked), string(want))
	}
}

func TestAMatchGoesOnNoFurtherAfterABadAnswer(t *testing.T) {
	calls := 0
	parser, _ := iregex.NewParser(iregex.ParserOptions{GeneralCategory: func(rune) string {
		calls++
		return "Letter"
	}})
	// The thread for a is alive when the first answer is bad, and would go on asking at each place.
	re, _ := parser.Parse(`(\p{L}|a)+`)
	if ok, err := matchOrError(re, strings.Repeat("a", 100)); ok || err == nil {
		t.Errorf("got %v, %v", ok, err)
	}
	if calls != 1 {
		t.Errorf("the source was asked %d times after its first bad answer", calls)
	}
}

func TestABadAnswerIsACategoryError(t *testing.T) {
	for _, answer := range []string{"Cs", "L", "C", "lu", "LU", "", "Lux", "Lu ", "Xx", "\xff", "Zz", "LC"} {
		parser, err := iregex.NewParser(iregex.ParserOptions{GeneralCategory: func(rune) string { return answer }})
		if err != nil {
			t.Fatal(err)
		}
		re, err := parser.Parse(`[a-z]|\p{L}`)
		if err != nil {
			t.Fatal(err)
		}
		ok, err := matchOrError(re, "é")
		var bad *iregex.CategoryError
		if !errors.As(err, &bad) || ok || bad.Rune != 'é' || bad.Answer != answer {
			t.Errorf("%q: got %v, %v", answer, ok, err)
			continue
		}
		shown := strings.ReplaceAll(answer, "\xff", `\xFF`) // A byte that is no UTF-8 is an escape.
		if want := "the general category source returned '" + shown + "' for U+00E9, " +
			"which is not a two-letter general category other than Cs"; bad.Error() != want {
			t.Errorf("message %q, want %q", bad.Error(), want)
		}
		func() {
			defer func() {
				p, _ := recover().(*iregex.CategoryError)
				if p == nil || p.Answer != answer {
					t.Errorf("%q: Matches panicked with %v", answer, p)
				}
			}()
			re.Matches("é")
		}()
		// A pattern with no category never asks.
		plain, _ := parser.Parse(`[a-z]`)
		if ok, err := matchOrError(plain, "a"); !ok || err != nil {
			t.Errorf("a: %v, %v", ok, err)
		}
	}
}

func TestASourceThatPanicsIsNotCaught(t *testing.T) {
	parser, _ := iregex.NewParser(iregex.ParserOptions{GeneralCategory: func(rune) string { panic("the source's own") }})
	re, _ := parser.Parse(`\p{L}`)
	defer func() {
		if recover() != "the source's own" {
			t.Error("the source's panic was changed or swallowed")
		}
	}()
	re.Matches("a")
}

func TestAMessageForALongAnswerIsCutAtACharacter(t *testing.T) {
	const tail = "' for U+1F600, which is not a two-letter general category other than Cs"
	const head = "the general category source returned '"
	for _, tc := range []struct{ answer, shown string }{
		{strings.Repeat("x", 100) + "\n", strings.Repeat("x", 64) + "..."},
		{strings.Repeat("x", 64), strings.Repeat("x", 64)},
		{strings.Repeat("x", 65), strings.Repeat("x", 64) + "..."},
		// Each é is two bytes, and the cut is after 64 of them, never between the two.
		{strings.Repeat("é", 70), strings.Repeat("é", 64) + "..."},
		{"x\n\u202e\xff", `x\u000A\u202E\xFF`},
		{"", ""},
	} {
		e := &iregex.CategoryError{Rune: 0x1f600, Answer: tc.answer}
		if got, want := e.Error(), head+tc.shown+tail; got != want {
			t.Errorf("%q: got %q, want %q", tc.answer, got, want)
		}
		if !utf8.ValidString(e.Error()) {
			t.Errorf("%q: the message is no UTF-8", tc.answer)
		}
	}
}

func TestACategoryTestIsWork(t *testing.T) {
	_, plain := iregex.Work(mustParse(t, "[a]"), "a")
	_, categorised := iregex.Work(mustParse(t, `\p{L}`), "a")
	if categorised <= plain {
		t.Errorf("a category test cost %d, a character %d", categorised, plain)
	}
}

// matchOrError is Matches with the panic of a bad answer turned into the error it carries.
func matchOrError(re *iregex.Regexp, s string) (ok bool, err error) {
	defer func() {
		if p := recover(); p != nil {
			bad, isBad := p.(*iregex.CategoryError)
			if !isBad {
				panic(p)
			}
			ok, err = false, bad
		}
	}()
	return re.Matches(s), nil
}
