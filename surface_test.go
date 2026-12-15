package iregex_test

import (
	"errors"
	"go/parser"
	"go/token"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	iregex "ltr8.io/iregex"
)

// unitsModule is the library's one dependency.
const unitsModule = "ltr8.io/unicode-units"

func TestZeroValues(t *testing.T) {
	var zero iregex.Regexp
	if !zero.Matches("") || zero.Matches("a") || zero.Pattern() != "" || zero.String() != "" {
		t.Error("the zero Regexp is not the empty pattern")
	}
	var none *iregex.Regexp
	if none.Pattern() != "" || none.String() != "" {
		t.Error("a nil *Regexp has a pattern")
	}
	var p iregex.Parser
	re, err := p.Parse("[a-z]{2}")
	if err != nil || !re.Matches("ab") {
		t.Errorf("the zero Parser: %v", err)
	}
	if _, err := p.Parse(strings.Repeat("a", 1025)); err == nil {
		t.Error("the zero Parser has no limit")
	}
	if _, err := p.Parse(strings.Repeat("a", 1024)); err != nil {
		t.Error(err)
	}
	var syntax iregex.SyntaxError
	var constraint iregex.ConstraintError
	var category iregex.CategoryError
	for _, s := range []string{syntax.Error(), constraint.Error(), category.Error()} {
		if s == "" {
			t.Error("the zero error says nothing")
		}
	}
}

func TestOptions(t *testing.T) {
	for _, tc := range []struct {
		options iregex.ParserOptions
		ok      bool
	}{
		{iregex.ParserOptions{}, true},
		{iregex.ParserOptions{MaxLength: 1}, true},
		{iregex.ParserOptions{MaxLength: 8192}, true},
		{iregex.ParserOptions{MaxLength: 8193}, false},
		{iregex.ParserOptions{MaxLength: -1}, false},
		{iregex.ParserOptions{MinLength: -1}, false},
		{iregex.ParserOptions{MinLength: 1024}, true},
		{iregex.ParserOptions{MinLength: 1025}, false},
		{iregex.ParserOptions{MinLength: 1025, MaxLength: 8192}, true},
		{iregex.ParserOptions{MinLength: 8192, MaxLength: 8192}, true},
		{iregex.ParserOptions{MinLength: 8193, MaxLength: 8192}, false},
		{iregex.ParserOptions{MinLength: 2, MaxLength: 1}, false},
		{iregex.ParserOptions{MinLength: math.MaxInt}, false},
		{iregex.ParserOptions{MaxLength: math.MaxInt}, false},
	} {
		_, err := iregex.NewParser(tc.options)
		if (err == nil) != tc.ok {
			t.Errorf("%+v: %v", tc.options, err)
		}
		var syntax *iregex.SyntaxError
		var constraint *iregex.ConstraintError
		if err != nil && (errors.As(err, &syntax) || errors.As(err, &constraint)) {
			t.Errorf("%+v: options are refused with neither of the pattern's errors", tc.options)
		}
	}
	// What is refused is named with the value passed, and with the bound it broke.
	for _, tc := range []struct {
		options iregex.ParserOptions
		want    []string
	}{
		{iregex.ParserOptions{MaxLength: 9000}, []string{"MaxLength is 9000", "8192", "1024"}},
		{iregex.ParserOptions{MaxLength: -7}, []string{"MaxLength is -7"}},
		{iregex.ParserOptions{MinLength: -5}, []string{"MinLength is -5"}},
		{iregex.ParserOptions{MinLength: 2000, MaxLength: 1500}, []string{"MinLength is 2000", "MaxLength, which is 1500"}},
		{iregex.ParserOptions{MinLength: 3000}, []string{"MinLength is 3000", "MaxLength, which is 1024"}},
	} {
		_, err := iregex.NewParser(tc.options)
		if err == nil {
			t.Errorf("%+v: no error", tc.options)
			continue
		}
		for _, want := range tc.want {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("%+v: %q does not say %q", tc.options, err, want)
			}
		}
	}
	// A 0 is not set, where the other ports refuse it.
	parser, err := iregex.NewParser(iregex.ParserOptions{MaxLength: 0, MinLength: 1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parser.Parse(""); err == nil {
		t.Error("an empty pattern is under a MinLength of 1")
	}
	if _, err := parser.Parse(strings.Repeat("a", 1025)); err == nil {
		t.Error("a MaxLength of 0 is the default 1,024")
	}
}

func TestTheLengthIsJudgedFirstInCodePoints(t *testing.T) {
	parser, _ := iregex.NewParser(iregex.ParserOptions{MinLength: 2, MaxLength: 5})
	for _, tc := range []struct {
		pattern    string
		constraint iregex.Constraint
		ok         bool
	}{
		{")", iregex.ConstraintMinLength, false}, // Too short, whatever it holds.
		{"ab", "", true},
		{"éé", "", true},                              // Two code points, four bytes.
		{"ééééé", "", true},                           // Five code points, ten bytes.
		{"éééééé", iregex.ConstraintMaxLength, false}, // Six code points.
		{"😀😀😀😀😀", "", true},                           // Five code points, 20 bytes.
		{"😀😀😀😀😀😀", iregex.ConstraintMaxLength, false}, // Six code points.
		{"a))", "", false},
		{"))))))", iregex.ConstraintMaxLength, false},
	} {
		_, err := parser.Parse(tc.pattern)
		var constraint *iregex.ConstraintError
		switch {
		case tc.constraint != "":
			if !errors.As(err, &constraint) || constraint.Constraint != tc.constraint {
				t.Errorf("%q: %v", tc.pattern, err)
			}
		case tc.ok && err != nil:
			t.Errorf("%q: %v", tc.pattern, err)
		case !tc.ok:
			var syntax *iregex.SyntaxError
			if !errors.As(err, &syntax) {
				t.Errorf("%q: %v", tc.pattern, err)
			}
		}
	}
}

func TestAnErrorHoldsThePatternWhole(t *testing.T) {
	long := strings.Repeat("a", 100) + `\d` + strings.Repeat("b", 100)
	_, err := iregex.Parse(long)
	var syntax *iregex.SyntaxError
	if !errors.As(err, &syntax) || syntax.Pattern != long || syntax.Position != 100 {
		t.Fatalf("%v", err)
	}
	// The 64 code points from max(0, min(100-32, 202-64)) = 68, each end cut off marked.
	want := `'\d' is not a valid I-Regexp escape (at position 100 in "...` + strings.Repeat("a", 32) +
		`\d` + strings.Repeat("b", 30) + `...")`
	if syntax.Error() != want {
		t.Errorf("the excerpt:\n got %q\nwant %q", syntax.Error(), want)
	}
	// The position is in code points: no byte offset.
	_, err = iregex.Parse("é😀\\d")
	if !errors.As(err, &syntax) || syntax.Position != 2 || []rune(syntax.Pattern)[syntax.Position] != '\\' {
		t.Errorf("got %v", err)
	}
}

func TestAMatchIsSafeBetweenGoroutines(t *testing.T) {
	parser, _ := iregex.NewParser(iregex.ParserOptions{GeneralCategory: func(r rune) string {
		return []string{"Lu", "Ll", "Nd"}[int(r)%3]
	}})
	res := []*iregex.Regexp{}
	for _, pattern := range []string{`(a|b)*c`, `\p{Lu}+[0-9]?`, `[^a-c]{2,5}`, `(\p{Ll}|\p{Nd})*`} {
		for _, p := range []iregex.Parser{{}, parser} {
			re, err := p.Parse(pattern)
			if err != nil {
				t.Fatal(err)
			}
			res = append(res, re)
		}
	}
	inputs := []string{"", "abc", "ababababc", "XYZ9", "ééé", "\U0001f600\U0001f600", "a\xff"}
	want := make([][]bool, len(res))
	for i, re := range res {
		for _, in := range inputs {
			want[i] = append(want[i], re.Matches(in))
		}
	}
	var wg sync.WaitGroup
	for g := 0; g < 16; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for n := 0; n < 200; n++ {
				for i, re := range res {
					for j, in := range inputs {
						if re.Matches(in) != want[i][j] {
							t.Errorf("%q against %q changed", re.Pattern(), in)
							return
						}
					}
				}
			}
		}()
	}
	wg.Wait()
}

func TestAParsedPatternDoesNotChange(t *testing.T) {
	pattern := []byte("a+b")
	re, err := iregex.Parse(string(pattern))
	if err != nil {
		t.Fatal(err)
	}
	pattern[0] = 'z'
	if !re.Matches("aab") || re.Matches("zab") || re.Pattern() != "a+b" {
		t.Error("a pattern was changed by its caller's bytes")
	}
}

// The library depends on nothing outside the standard library, and never on package regexp, which
// is a laxer superset of I-Regexp. The tests may use it as a second opinion.
func TestNoDependencyAndNoRegexp(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		checked++
		src, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, spec := range src.Imports {
			path, _ := strconv.Unquote(spec.Path.Value)
			if path == unitsModule {
				continue // The one dependency, for the length and the maximal subpart.
			}
			if strings.Contains(path, ".") || strings.HasPrefix(path, "regexp") || path == "unsafe" ||
				strings.HasPrefix(path, "reflect") {
				t.Errorf("%s imports %s", file, path)
			}
		}
	}
	if checked < 8 {
		t.Errorf("only %d source files were read", checked)
	}
	mod, err := os.ReadFile("go.mod")
	if err != nil {
		t.Fatal(err)
	}
	// One require, of ltr8-unicode-units by a pseudo-version, and no replace: the module that a
	// consumer builds is the one go.mod names and not one beside this directory.
	requires := regexp.MustCompile(`(?m)^\s*(?:require\s+)?(\S+)\s+(v\S+)\s*$`).FindAllStringSubmatch(
		strings.ReplaceAll(string(mod), "\r", ""), -1)
	if len(requires) != 1 || requires[0][1] != unitsModule ||
		!regexp.MustCompile(`^v0\.0\.0-\d{14}-[0-9a-f]{12}$`).MatchString(requires[0][2]) {
		t.Errorf("go.mod requires %v, not %s at a pseudo-version alone", requires, unitsModule)
	}
	for _, word := range []string{"replace", "exclude", "retract", "toolchain", "godebug", "tool "} {
		if strings.Contains(string(mod), word) {
			t.Errorf("go.mod holds %q", word)
		}
	}
}

func TestTheCategoriesAreTheHubs(t *testing.T) {
	got := iregex.Categories()
	if len(got) != 29 || !slices.Equal(got, shared29[:]) {
		t.Errorf("got %v", got)
	}
	got[0] = "changed"
	if iregex.Categories()[0] != "Lu" {
		t.Error("Categories shares its slice")
	}
}

func TestAnIgnoredErrorIsSeenAsANilPanic(t *testing.T) {
	re, err := iregex.Parse(`\d`) // Refused, and the error ignored by the caller below.
	if err == nil || re != nil {
		t.Fatalf("got %v, %v", re, err)
	}
	for _, s := range []string{"", "a"} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("Matches(%q) on a nil *Regexp did not panic", s)
				}
			}()
			re.Matches(s)
		}()
	}
}

// Two Regexps that answer alike may differ inside, so that == on them is no question to ask: it
// does not compile, which reflect reads as a type that is not comparable.
func TestARegexpIsNotComparable(t *testing.T) {
	if reflect.TypeFor[iregex.Regexp]().Comparable() {
		t.Error("two Regexps can be compared with ==")
	}
	if !reflect.TypeFor[*iregex.Regexp]().Comparable() {
		t.Error("a pointer to a Regexp is a pointer")
	}
}
