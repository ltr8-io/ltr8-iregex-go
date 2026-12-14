package iregex_test

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"
	"unicode"

	iregex "github.com/ltr8-io/ltr8-iregex-go"
)

// The README's examples are these, and they run as tests.

func Example() {
	sku, err := iregex.Parse("[A-Z]{3}-[0-9]{4}")
	if err != nil {
		panic(err)
	}
	fmt.Println(sku.Matches("ABC-1234"))
	fmt.Println(sku.Matches("ABC-1234 ")) // The whole string must match.
	fmt.Println(sku.Matches("ref ABC-1234"))
	// Output:
	// true
	// false
	// false
}

func ExampleParse_refused() {
	_, err := iregex.Parse(`\d{4}`)

	if syntax, ok := errors.AsType[*iregex.SyntaxError](err); ok {
		fmt.Println(syntax.Position)
		fmt.Println(syntax.Description)
		fmt.Println(syntax)
	}
	// Output:
	// 0
	// '\d' is not a valid I-Regexp escape
	// '\d' is not a valid I-Regexp escape (at position 0 in "\d{4}")
}

func ExampleSyntaxError_position() {
	_, err := iregex.Parse("\U0001f600\\d")

	syntax, _ := errors.AsType[*iregex.SyntaxError](err)
	fmt.Println(syntax.Position)                                  // Code points, no bytes.
	fmt.Println(string([]rune(syntax.Pattern)[syntax.Position:])) // From the backslash on.
	// Output:
	// 1
	// \d
}

func ExampleParser() {
	parser, err := iregex.NewParser(iregex.ParserOptions{MaxLength: 4096}) // up to 4,096 bytes
	if err != nil {
		panic(err)
	}
	long := strings.Repeat("a|", 1500) + "b" // 3,001 bytes, past the default of 1,024.
	re, err := parser.Parse(long)
	fmt.Println(re.Matches("b"), err)

	_, err = iregex.Parse(long)
	if refusal, ok := errors.AsType[*iregex.ConstraintError](err); ok {
		fmt.Println(refusal.Constraint)
		fmt.Println(refusal.Description)
	}
	// Output:
	// true <nil>
	// MAX_LENGTH
	// pattern is longer than the maximum length of 1024 in UTF-8 bytes
}

func ExampleParserOptions_generalCategory() {
	// A source that judges by one Unicode version on every Go: here, a table of the caller's own.
	vowels := func(r rune) string {
		if strings.ContainsRune("aeiou", r) {
			return "Lu"
		}
		return "Ll"
	}
	parser, err := iregex.NewParser(iregex.ParserOptions{GeneralCategory: vowels})
	if err != nil {
		panic(err)
	}
	re, _ := parser.Parse(`\p{Lu}\p{Ll}*`)
	fmt.Println(re.Matches("abc"), re.Matches("bca"))
	// Output:
	// true false
}

func ExampleRegexp_Matches_badSource() {
	broken := func(rune) string { return "Letter" }
	parser, _ := iregex.NewParser(iregex.ParserOptions{GeneralCategory: broken})
	re, _ := parser.Parse(`\p{L}+`)

	defer func() {
		var bad *iregex.CategoryError
		fmt.Println(errors.As(recover().(error), &bad))
		fmt.Println(bad)
	}()
	re.Matches("é")
	// Output:
	// true
	// the general category source returned 'Letter' for U+00E9, which is not a two-letter general category other than Cs
}

func ExampleRegexp_Matches_notUTF8() {
	re, _ := iregex.Parse(".*")
	fmt.Println(re.Matches("café"), re.Matches("caf\xe9")) // Latin-1 is no UTF-8.
	// Output:
	// true false
}

func ExampleParse_notUTF8() {
	_, err := iregex.Parse("a\xc3\xa9\xff(")
	fmt.Println(err)
	// Output:
	// pattern is not valid UTF-8 (at position 2 in "aé\xFF(")
}

// A source is a function of a code point. This one calls every letter of the Greek script a Lu, and
// every other code point a Cn, to show the shape.
func ExampleGeneralCategorySource() {
	var source iregex.GeneralCategorySource = func(r rune) string {
		if unicode.Is(unicode.Greek, r) {
			return "Lu"
		}
		return "Cn"
	}
	parser, _ := iregex.NewParser(iregex.ParserOptions{GeneralCategory: source})
	re, _ := parser.Parse(`\p{L}+`)
	fmt.Println(re.Matches("αβ"), re.Matches("ab"))
	// Output:
	// true false
}

func TestReadmeExamplesAreRun(t *testing.T) {
	source, err := os.ReadFile("example_test.go")
	if err != nil {
		t.Fatal(err)
	}
	readme, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatal(err)
	}
	blocks := regexp.MustCompile("(?s)```go\n(.*?)```").FindAllStringSubmatch(string(readme), -1)
	if len(blocks) < 5 {
		t.Errorf("the README has %d examples", len(blocks))
	}
	unindented := regexp.MustCompile(`(?m)^[\t ]+`)
	run := unindented.ReplaceAllString(string(source), "")
	for _, block := range blocks {
		if strings.HasPrefix(block[1], "import ") { // The import line is no example to run.
			continue
		}
		if !strings.Contains(run, unindented.ReplaceAllString(block[1], "")) {
			t.Errorf("no example test has this of the README:\n%s", block[1])
		}
	}
}
