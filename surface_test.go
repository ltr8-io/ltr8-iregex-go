package iregex_test

import (
	"errors"
	"go/parser"
	"go/token"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	iregex "github.com/ltr8-io/ltr8-iregex-go"
)

func TestZeroValues(t *testing.T) {
	var zero iregex.Regexp
	var none *iregex.Regexp
	for name, re := range map[string]*iregex.Regexp{"zero": &zero, "nil": none} {
		if !re.Matches("") || re.Matches("a") || re.Pattern() != "" || re.String() != "" {
			t.Errorf("%s is not the empty pattern", name)
		}
		if ok, err := re.MatchesErr(""); !ok || err != nil {
			t.Errorf("%s: %v, %v", name, ok, err)
		}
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

func TestTheLengthIsJudgedFirstInBytes(t *testing.T) {
	parser, _ := iregex.NewParser(iregex.ParserOptions{MinLength: 2, MaxLength: 5})
	for _, tc := range []struct {
		pattern    string
		constraint iregex.Constraint
		ok         bool
	}{
		{")", iregex.ConstraintMinLength, false}, // Too short, whatever it holds.
		{"ab", "", true},
		{"éé", "", true},                           // Four bytes.
		{"ééé", iregex.ConstraintMaxLength, false}, // Six bytes, three code points.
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
	if want := `'\d' is not a valid I-Regexp escape (at position 100 in "` + strings.Repeat("a", 32) +
		`\d` + strings.Repeat("b", 30) + `...")`; !strings.Contains(syntax.Error(), "...") ||
		len(syntax.Error()) > len(want)+8 {
		t.Errorf("the excerpt: %q", syntax.Error())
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
	if err != nil || strings.Contains(string(mod), "require") {
		t.Errorf("go.mod: %v", err)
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
