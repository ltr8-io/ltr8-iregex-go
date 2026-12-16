package iregex_test

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	iregex "ltr8.io/iregex"
)

// secret holds code points that no description of the library holds.
const secret = "☃\U0001f600‮\né"

// A pattern for each refusing path, @ where the planted characters stand.
var refusals = []struct{ pattern, description string }{
	{"*@", "unexpected character where an atom was expected"},
	{"@)", "unexpected closing parenthesis"},
	{"(@", "expected a closing parenthesis"},
	{"@\\", "trailing backslash"},
	{"@\\@", "invalid I-Regexp escape"},
	{"\\p@", "expected an opening brace"},
	{"@\\p{L", "expected a closing brace"},
	{"\\p{@}", "invalid I-Regexp Unicode category"},
	{"[@", "unterminated character class"},
	{"@[]", "empty character class"},
	{"[@[]", "invalid character inside a character class"},
	{"[@--]", "invalid character inside a character class"},
	{"[@\\", "trailing backslash in character class"},
	{"[\U0001f600-☃]", "character range is out of order"},
	{"@a{", "expected a decimal quantity"},
	{"@a{2", "expected a closing brace"},
	{"@a{2147483648}", "quantifier is too large"},
	{"@a{2,1}", "quantifier bounds are out of order"},
	{"@a{200000}", "pattern expands to too many states to compile"},
	{"@\xff", "pattern is not valid UTF-8"},
}

func holdsNothing(t *testing.T, label string, err error) {
	t.Helper()
	for _, shown := range []string{err.Error(), fmt.Sprintf("%v", err), fmt.Sprintf("%+v", err),
		fmt.Sprintf("%#v", err), fmt.Sprintf("%q", err)} {
		for _, r := range secret {
			if strings.ContainsRune(shown, r) || strings.Contains(shown, fmt.Sprintf("%U", r)) ||
				strings.Contains(shown, fmt.Sprintf("\\u%04X", r)) || strings.Contains(shown, fmt.Sprintf("\\u%04x", r)) {
				t.Errorf("%s: %q holds %q", label, shown, r)
			}
		}
		if strings.Contains(shown, `\xff`) || strings.Contains(shown, `\xFF`) || strings.ContainsRune(shown, 0xfffd) {
			t.Errorf("%s: %q holds a byte of the pattern", label, shown)
		}
	}
	if errors.Unwrap(err) != nil {
		t.Errorf("%s: the refusal wraps %v", label, errors.Unwrap(err))
	}
	// Only the description is text: no other field of a refusal is a string, a slice or a pointer.
	value := reflect.Indirect(reflect.ValueOf(err))
	for i := range value.NumField() {
		field := value.Type().Field(i)
		switch field.Type.Kind() {
		case reflect.String:
			if field.Name != "Description" && field.Name != "Constraint" && field.Name != "Limit" {
				t.Errorf("%s: the field %s is text", label, field.Name)
			}
		case reflect.Int, reflect.Int64:
		default:
			t.Errorf("%s: the field %s is of kind %s", label, field.Name, field.Type.Kind())
		}
	}
}

func TestEveryRefusalHoldsNothingOfThePattern(t *testing.T) {
	parser, err := iregex.NewParser(iregex.ParserOptions{MaxLength: 8192})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range refusals {
		pattern := strings.ReplaceAll(tc.pattern, "@", secret)
		_, err := parser.Parse(pattern)
		var syntax *iregex.SyntaxError
		var limit *iregex.LimitError
		if errors.As(err, &limit) {
			// The same description and position as a syntax error has, in a kind of its own.
			if limit.Description != tc.description || limit.Error() !=
				fmt.Sprintf("%s (at position %d)", limit.Description, limit.Position) {
				t.Errorf("%q: %v, want the description %q", tc.pattern, limit, tc.description)
			}
			holdsNothing(t, tc.pattern, limit)
			continue
		}
		if !errors.As(err, &syntax) {
			t.Errorf("%q: got %v, want a syntax error", tc.pattern, err)
			continue
		}
		if syntax.Description != tc.description {
			t.Errorf("%q: description %q, want %q", tc.pattern, syntax.Description, tc.description)
		}
		if want := fmt.Sprintf("%s (at position %d)", syntax.Description, syntax.Position); syntax.Error() != want {
			t.Errorf("%q: message %q, want %q", tc.pattern, syntax.Error(), want)
		}
		holdsNothing(t, tc.pattern, syntax)
	}
	nested := secret + strings.Repeat("(", 1001) + "a" + strings.Repeat(")", 1001)
	_, err = parser.Parse(nested)
	var limit *iregex.LimitError
	if !errors.As(err, &limit) || limit.Description != "groups are nested too deeply" {
		t.Fatalf("got %v", err)
	}
	holdsNothing(t, "nested", limit)
}

func TestARefusalOfALengthHoldsNothingOfThePattern(t *testing.T) {
	_, err := iregex.Parse(strings.Repeat(secret, 1024))
	var constraint *iregex.ConstraintError
	if !errors.As(err, &constraint) || constraint.Error() != constraint.Description ||
		constraint.Description != "pattern is longer than the maximum length of 1024 in code points" {
		t.Fatalf("got %v", err)
	}
	holdsNothing(t, "long", constraint)
	parser, _ := iregex.NewParser(iregex.ParserOptions{MinLength: 100})
	_, err = parser.Parse(secret)
	if !errors.As(err, &constraint) || constraint.Error() !=
		"pattern is shorter than the minimum length of 100 in code points" {
		t.Fatalf("got %v", err)
	}
	holdsNothing(t, "short", constraint)
}
