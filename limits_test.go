package iregex_test

import (
	"errors"
	"fmt"
	"math"
	"runtime"
	"strings"
	"testing"
	"unicode/utf8"

	iregex "ltr8.io/iregex"
)

// Matching takes work in proportion to the input, at a cost for each code point that the size of
// the program bounds. The tests count the instructions a match visits, and read no clock.

func mustParse(t testing.TB, pattern string) *iregex.Regexp {
	t.Helper()
	re, err := iregex.Parse(pattern)
	if err != nil {
		t.Fatalf("%.60q: %v", pattern, err)
	}
	return re
}

func TestWorkIsLinearInTheInput(t *testing.T) {
	for _, tc := range []struct {
		pattern, unit, end string
	}{
		{`(a|aa)*b`, "a", "b"},
		{`(a*)*b`, "a", "b"},
		{`(a|a)*`, "a", ""},
		{`(a?){30}a{30}`, "a", ""},
		{`((a|b)*)*c`, "ab", "c"},
		{`[a-z]*\p{Ll}*.*`, "x", "\n"},
		{`a{1,100000}`, "a", ""},
		{`(a+)+$`, "a", "!"},
		{`a{199999}`, "a", ""},
		{`(a?){1000}`, "a", ""},
		{`[^b]{5000}`, "a", ""},
	} {
		re := mustParse(t, tc.pattern)
		size := int64(iregex.ProgramSize(re))
		var last int64
		for _, n := range []int{1000, 2000, 4000, 8000} {
			input := strings.Repeat(tc.unit, n) + tc.end
			_, work := iregex.Work(re, input)
			// Each code point costs at most the program twice over: the threads it steps and the
			// instructions their closures visit.
			if bound := int64(len([]rune(input))+1) * 2 * size; work > bound {
				t.Errorf("%q, %d units: work %d past %d", tc.pattern, n, work, bound)
			}
			// Doubling the input at most doubles the work, up to what the program adds at the start.
			if last != 0 && work > 2*last+2*size {
				t.Errorf("%q, %d units: work %d after %d", tc.pattern, n, work, last)
			}
			last = work
		}
	}
}

func TestPatternsAtTheLimitsMatchLongInputs(t *testing.T) {
	for _, tc := range []struct {
		pattern string
		input   string
		want    bool
	}{
		{"a{199999}", strings.Repeat("a", 199999), true},
		{"a{199999}", strings.Repeat("a", 199998), false},
		{"a{199999}", strings.Repeat("a", 200000), false},
		{"a{1,100000}", strings.Repeat("a", 100000), true},
		{"a{1,100000}", strings.Repeat("a", 100001), false},
		{"[a-z]{199999}", strings.Repeat("q", 199999), true},
		{"(a{1000}){199}a{999}", strings.Repeat("a", 199999), true},
		{"(a{199997})*", strings.Repeat("a", 199997*3), true},
		{"(a{199997})*", strings.Repeat("a", 199997*3+1), false},
		{"(()?){199999}", "", true},
		{"(){2147483647}", "", true},
		{"(){2147483647,}b", "b", true},
		{"(a|b|c)*", strings.Repeat("abc", 300000), true},
	} {
		re := mustParse(t, tc.pattern)
		got, work := iregex.Work(re, tc.input)
		if got != tc.want {
			t.Errorf("%.30s against %d bytes: got %v", tc.pattern, len(tc.input), got)
		}
		if bound := int64(len(tc.input)+1) * 2 * int64(iregex.ProgramSize(re)); work > bound {
			t.Errorf("%.30s: work %d past %d", tc.pattern, work, bound)
		}
	}
}

func TestTheProgramIsAtMostTheLimit(t *testing.T) {
	for pattern, size := range map[string]int{
		"": 1, "a": 2, "a{199999}": 200000, "a{1,100000}": 200000, "(a{199997})*": 200000,
		"a|b": 5, "a|b|c": 8, "a?": 3, "a*": 4, "a+": 5, "a{2,}": 6, "(){5}": 1, "(a{0}){9}b": 2,
		"a{3}": 4, "a{0,3}": 7, "a{2,3}": 5, "[a-z]{2}": 3, "(a|b){2}": 9,
	} {
		if got := iregex.ProgramSize(mustParse(t, pattern)); got != size {
			t.Errorf("%q: %d instructions, want %d", pattern, got, size)
		}
	}
}

// A match holds a few lists the size of the program, whatever the input: its allocation does not
// grow with the input.
func TestAMatchHoldsBoundedMemory(t *testing.T) {
	for _, pattern := range []string{`(a|b)*c`, `\p{L}*`, `(a?){300}`, `[^x]{1,5000}`} {
		re := mustParse(t, pattern)
		allocated := func(input string) uint64 {
			var before, after runtime.MemStats
			runtime.GC()
			runtime.ReadMemStats(&before)
			re.Matches(input)
			runtime.ReadMemStats(&after)
			return after.TotalAlloc - before.TotalAlloc
		}
		short := allocated(strings.Repeat("ab", 8))
		// What a match may take is four lists of the program's size, of 4 bytes an instruction,
		// and not a multiple of it: the growth alone below would not see lists too large.
		if ceiling := uint64(16*iregex.ProgramSize(re) + 2048); short > ceiling {
			t.Errorf("%q: %d bytes for a program of %d instructions, over %d", pattern, short,
				iregex.ProgramSize(re), ceiling)
		}
		long := allocated(strings.Repeat("ab", 500000))
		if long > short+4096 {
			t.Errorf("%q: %d bytes for 16 characters, %d for a million", pattern, short, long)
		}
	}
}

func TestNothingIsRecursedDeeperThanTheNestingLimit(t *testing.T) {
	deep := func(n int) string { return strings.Repeat("(", n) + "a" + strings.Repeat(")", n) }
	parser, _ := iregex.NewParser(iregex.ParserOptions{MaxLength: 8192})
	re, err := parser.Parse(deep(1000))
	if err != nil || !re.Matches("a") {
		t.Errorf("1,000 groups deep: %v", err)
	}
	for _, n := range []int{1001, 4000} {
		_, err := parser.Parse(deep(n))
		limit, ok := errors.AsType[*iregex.LimitError](err)
		if !ok || limit.Limit != iregex.LimitNesting || limit.Bound != 1000 ||
			limit.Description != "groups are nested too deeply" || limit.Position != 1000 {
			t.Errorf("%d deep: %v", n, err)
		}
	}
	// Nesting that closes again is no depth, however long.
	if _, err := parser.Parse(strings.Repeat("(a)", 2700)); err != nil {
		t.Error(err)
	}
	// And a long run of alternatives and pieces is the tree and no more.
	if _, err := parser.Parse(strings.Repeat("a|", 4000) + "a"); err != nil {
		t.Error(err)
	}
}

func TestACopyOfNothingCostsTheQuantityNothing(t *testing.T) {
	// A body of 4,000 empty groups and one character, repeated as far as the limit allows, is made
	// from one copy of the body and 199,997 copies of its one instruction.
	body := strings.Repeat("()", 3990) + "a"
	parser, err := iregex.NewParser(iregex.ParserOptions{MaxLength: 8192})
	if err != nil {
		t.Fatal(err)
	}
	re, err := parser.Parse(fmt.Sprintf("(%s){199998}", body))
	if err != nil {
		t.Fatalf("%.60v", err)
	}
	if got := iregex.ProgramSize(re); got != 199999 {
		t.Errorf("%d instructions", got)
	}
	// A body that makes nothing is copied no number of times, whatever the quantity: the copies
	// made are counted, and a loop over 2,147,483,647 would be seen there and not on a clock.
	for _, pattern := range []string{"(){2147483647}", "(){2147483647,}",
		"(){2147483647}a"} {
		re := mustParse(t, pattern)
		if copies := iregex.Copies(re); copies > int64(iregex.ProgramSize(re)) {
			t.Errorf("%q: %d copies for a program of %d instructions", pattern, copies,
				iregex.ProgramSize(re))
		}
	}
}

// A class's categories are one set, and a character's category is found once, so a step costs what
// the program's size bounds, however many categories its classes name.
func TestAStepCostsTheProgramNotTheCategoriesItsClassesName(t *testing.T) {
	pattern := "([^" + strings.Repeat(`\p{Cn}`, 165) + "]?){99999}" // 1,003 code points, no option.
	if n := utf8.RuneCountInString(pattern); n != 1003 {
		t.Fatalf("the pattern is %d code points", n)
	}
	parser, err := iregex.NewParser(iregex.ParserOptions{})
	if err != nil {
		t.Fatal(err)
	}
	re, err := parser.Parse(pattern)
	if err != nil {
		t.Fatal(err)
	}
	size := int64(iregex.ProgramSize(re))
	if size < 150000 {
		t.Fatalf("the program has %d instructions: the pattern is no longer the worst case", size)
	}
	// What a step may cost: each instruction visited once as it is added and once as it is read,
	// and a category found by at most the 29 tables, once.
	ceiling := 2*size + 29
	_, one := iregex.Work(re, "a")
	_, three := iregex.Work(re, "aaa")
	if step := (three - one) / 2; step > ceiling {
		t.Errorf("a step costs %d, over %d for a program of %d instructions", step, ceiling, size)
	}
	// The same on a character of the last category tried, and on a string of other kinds.
	_, other := iregex.Work(re, "aé\U0001f600\U000e0080")
	if other > 4*ceiling+one {
		t.Errorf("four steps cost %d", other)
	}
}

// The counter of generations of a match wraps after 2^32 code points, and the marks it clears then
// are the ones an old generation left. A mark that is left would stop the match at an instruction
// that nothing has reached in this generation.
func TestTheMarksAreClearedWhenTheGenerationsWrap(t *testing.T) {
	re := mustParse(t, "(a|b)*c")
	for _, gen := range []uint32{math.MaxUint32 - 3, math.MaxUint32 - 1, math.MaxUint32} {
		for _, input := range []string{"c", "abc", "ababababc", "ab"} {
			want := input != "ab"
			if got := iregex.MatchAfterGeneration(re, input, gen, 1); got != want {
				t.Errorf("generation %d, %q: got %v", gen, input, got)
			}
		}
	}
}

// Every refusal of a parse is a ParserError, of one of three types, and a limit holds its figure.
func TestAParserErrorIsOneOfThree(t *testing.T) {
	parser, err := iregex.NewParser(iregex.ParserOptions{MinLength: 3, MaxLength: 8192})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		pattern string
		want    string
		bound   int64
	}{
		{"[ab", "*iregex.SyntaxError", 0},
		{"ab", "*iregex.ConstraintError", 3},
		{strings.Repeat("(", 1001) + "a" + strings.Repeat(")", 1001), "*iregex.LimitError", 1000},
		{"a{2147483648}", "*iregex.LimitError", 1<<31 - 1},
		{"(a{1000}){1000}", "*iregex.LimitError", 200000},
	} {
		_, err := parser.Parse(tc.pattern)
		pe, ok := errors.AsType[iregex.ParserError](err)
		if !ok || fmt.Sprintf("%T", pe) != tc.want {
			t.Errorf("%.20q: %T, want %s", tc.pattern, pe, tc.want)
			continue
		}
		switch e := pe.(type) {
		case *iregex.LimitError:
			if e.Bound != tc.bound {
				t.Errorf("%.20q: bound %d, want %d", tc.pattern, e.Bound, tc.bound)
			}
		case *iregex.ConstraintError:
			if int64(e.Bound) != tc.bound {
				t.Errorf("%.20q: bound %d, want %d", tc.pattern, e.Bound, tc.bound)
			}
		}
	}
	_, err = parser.Parse(strings.Repeat("a", 8193))
	if c, ok := errors.AsType[*iregex.ConstraintError](err); !ok || c.Bound != 8192 {
		t.Errorf("%v", err)
	}
}
