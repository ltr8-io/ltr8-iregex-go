package iregex_test

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"

	iregex "ltr8.io/iregex"
)

// The cases of the suite at the commit SUITE_PIN names, by family, as the hub's README counts them.
// A moved pin changes them, and shows here what it brings.
var wantCases = map[string]int{
	"categories-default": 176, "categories-shared": 363, "classes": 94, "code-points": 48,
	"corpus": 13524, "grammar": 154, "lengths": 211, "limits": 465, "quantifiers": 92,
	"quamina": 997, "refusals": 485,
}

const (
	wantCasesTotal = 16609
	// wantSkipped is the cases whose pattern or an input is an array of code points, which holds a
	// lone surrogate. A Go string holds none, so those are the cases the contract lets a port skip.
	wantSkipped = 3317
	// wantZeroMaxLength is the cases that state a max_length of 0, which the hub refuses and this
	// port reads as one not set (docs/differences.md of the hub, the entry the port asks for).
	wantZeroMaxLength = 2
)

// The suite's shared source, by arithmetic: the same on every host.
var shared29 = [29]string{"Lu", "Ll", "Lt", "Lm", "Lo", "Mn", "Mc", "Me", "Nd", "Nl", "No", "Pc", "Pd",
	"Ps", "Pe", "Pi", "Pf", "Po", "Zs", "Zl", "Zp", "Sm", "Sc", "Sk", "So", "Cc", "Cf", "Cn", "Co"}

// A sharedSource answers as the suite says, and fails a question asked outside a match or about a
// surrogate, as the contract lets a reader do.
type sharedSource struct {
	matching atomic.Bool
	bad      atomic.Value // The first question that should not have been asked.
}

func (s *sharedSource) answer(r rune) string {
	if !s.matching.Load() {
		s.bad.CompareAndSwap(nil, fmt.Sprintf("asked about U+%04X outside a match", r))
	}
	if 0xd800 <= r && r <= 0xdfff {
		s.bad.CompareAndSwap(nil, fmt.Sprintf("asked about the surrogate U+%04X", r))
	}
	return shared29[(int64(r)*7919+int64(r)/13)%29]
}

type result struct {
	files, cases, run, skipped, passed, zeroMax int
	perFamily                                   map[string]int
	failures                                    []string
	faults                                      []string
}

// judge asks the library every case of the suite in dir, or of the files named.
func judge(dir string, only ...string) (*result, error) {
	if readme, err := os.ReadFile(filepath.Join(dir, "README.md")); err == nil {
		listedLimits = readLimits(string(readme))
	}
	s, err := readSuite(dir, only...)
	if err != nil {
		return nil, err
	}
	res := &result{files: s.files, cases: len(s.cases), faults: s.faults, perFamily: map[string]int{}}
	for _, c := range s.cases {
		res.perFamily[strings.TrimSuffix(c.file, ".json")]++
		if c.hasLone {
			res.skipped++
			continue
		}
		res.run++
		if failure, zero := judgeCase(c); failure != "" {
			res.failures = append(res.failures, c.id+": "+failure)
		} else {
			res.passed++
			if zero {
				res.zeroMax++
			}
		}
	}
	return res, nil
}

// judgeCase returns what differed, and whether the case is one judged by the rule for a MaxLength
// of 0.
func judgeCase(c suiteCase) (failure string, zeroMax bool) {
	var source *sharedSource
	options := iregex.ParserOptions{
		MinLength: int(c.options["min_length"]),
		MaxLength: int(c.options["max_length"]),
	}
	if c.shared {
		source = &sharedSource{}
		options.GeneralCategory = source.answer
	}
	parser, err := iregex.NewParser(options)
	if c.refused != nil && c.refused.kind == "options" {
		if v, ok := c.options["max_length"]; ok && v == 0 {
			// The hub refuses a max_length of 0, and this port reads it as one not set: the parser
			// is made, and it holds the default length.
			if err != nil {
				return "a MaxLength of 0 was refused: " + err.Error(), true
			}
			if _, err := parser.Parse(strings.Repeat("a", iregex.DefaultMaxLength)); err != nil {
				return "a MaxLength of 0 is not the default: " + err.Error(), true
			}
			if _, err := parser.Parse(strings.Repeat("a", iregex.DefaultMaxLength+1)); err == nil {
				return "a MaxLength of 0 allowed more than the default", true
			}
			return "", true
		}
		if err == nil {
			return "options that make no parser made one", false
		}
		return "", false
	}
	if err != nil {
		return "options refused: " + err.Error(), false
	}
	re, err := parser.Parse(c.pattern.s)
	switch {
	case c.refused != nil && c.refused.kind == "syntax" && listedLimits[c.refused.description] != "":
		var limit *iregex.LimitError
		if !errors.As(err, &limit) {
			return fmt.Sprintf("expected a limit error, got %v", err), false
		}
		return compareLimit(limit, c.refused), false
	case c.refused != nil && c.refused.kind == "syntax":
		var syntax *iregex.SyntaxError
		if !asSyntax(err, &syntax) {
			return fmt.Sprintf("expected a syntax error, got %v", err), false
		}
		return compare(syntax, c.refused), false
	case c.refused != nil:
		var constraint *iregex.ConstraintError
		if !asConstraint(err, &constraint) {
			return fmt.Sprintf("expected a constraint error, got %v", err), false
		}
		var diffs []string
		if string(constraint.Constraint) != c.refused.constraint {
			diffs = append(diffs, fmt.Sprintf("constraint %q, want %q", constraint.Constraint, c.refused.constraint))
		}
		if constraint.Description != c.refused.description {
			diffs = append(diffs, fmt.Sprintf("description %q, want %q", constraint.Description, c.refused.description))
		}
		if constraint.Error() != c.refused.message {
			diffs = append(diffs, fmt.Sprintf("message %q, want %q", constraint.Error(), c.refused.message))
		}
		return strings.Join(diffs, "; "), false
	}
	if err != nil {
		return fmt.Sprintf("a pattern that parses was refused: %v", err), false
	}
	if source != nil {
		source.matching.Store(true)
		defer source.matching.Store(false)
	}
	for _, in := range c.matches {
		if got := re.Matches(in.s); !got {
			return fmt.Sprintf("%q does not match, and should", in.s), false
		}
	}
	for _, in := range c.rejects {
		if got := re.Matches(in.s); got {
			return fmt.Sprintf("%q matches, and should not", in.s), false
		}
	}
	if source != nil {
		if bad := source.bad.Load(); bad != nil {
			return bad.(string), false
		}
	}
	return "", false
}

// listedLimits are the descriptions that the hub's README lists under "The limits", each with the
// limit that a port names it by. A case refused for one is a *iregex.LimitError.
var listedLimits = map[string]string{}

// limitNames is the port's limit for each description that the README may list.
var limitNames = map[string]iregex.Limit{
	"pattern expands to too many states to compile": iregex.LimitExpansion,
	"groups are nested too deeply":                  iregex.LimitNesting,
	"quantifier is too large":                       iregex.LimitQuantity,
}

// readLimits reads the README's table of Refusal, Reads, What it holds and Bound, whose refusals
// are the descriptions of the limits.
func readLimits(readme string) map[string]string {
	limits := map[string]string{}
	_, after, ok := strings.Cut(readme, "\n## The limits\n")
	if !ok {
		return limits
	}
	section, _, _ := strings.Cut(after, "\n## ")
	for _, m := range regexp.MustCompile("(?m)^\\| `([^`]+)` \\| `pattern` \\| [^|]+ \\| [^|]+ \\|$").FindAllStringSubmatch(section, -1) {
		limits[m[1]] = string(limitNames[m[1]])
	}
	return limits
}

func compareLimit(e *iregex.LimitError, want *refusal) string {
	var diffs []string
	if e.Limit != limitNames[want.description] {
		diffs = append(diffs, fmt.Sprintf("limit %q, want %q", e.Limit, limitNames[want.description]))
	}
	if e.Bound != map[iregex.Limit]int64{iregex.LimitExpansion: 200000, iregex.LimitNesting: 1000, iregex.LimitQuantity: 1<<31 - 1}[e.Limit] {
		diffs = append(diffs, fmt.Sprintf("bound %d", e.Bound))
	}
	if e.Description != want.description {
		diffs = append(diffs, fmt.Sprintf("description %q, want %q", e.Description, want.description))
	}
	if e.Position != want.position {
		diffs = append(diffs, fmt.Sprintf("position %d, want %d", e.Position, want.position))
	}
	if e.Error() != want.message {
		diffs = append(diffs, fmt.Sprintf("message %q, want %q", e.Error(), want.message))
	}
	return strings.Join(diffs, "; ")
}

func compare(e *iregex.SyntaxError, want *refusal) string {
	var diffs []string
	if e.Description != want.description {
		diffs = append(diffs, fmt.Sprintf("description %q, want %q", e.Description, want.description))
	}
	if e.Position != want.position {
		diffs = append(diffs, fmt.Sprintf("position %d, want %d", e.Position, want.position))
	}
	if e.Error() != want.message {
		diffs = append(diffs, fmt.Sprintf("message %q, want %q", e.Error(), want.message))
	}
	return strings.Join(diffs, "; ")
}

// suiteDir is the suite that scripts/fetch-suite.sh makes. A suite that is not there, or is at
// another commit than SUITE_PIN names, fails the tests, and is never skipped.
func suiteDir(t testing.TB) string {
	t.Helper()
	pin, err := os.ReadFile("SUITE_PIN")
	if err != nil {
		t.Fatalf("SUITE_PIN: %v", err)
	}
	have, err := os.ReadFile(filepath.Join(".suite", "PIN"))
	if err != nil {
		t.Fatalf("the hub's suite is not here; scripts/fetch-suite.sh fetches it: %v", err)
	}
	if strings.TrimSpace(string(have)) != strings.TrimSpace(string(pin)) {
		t.Fatalf(".suite/ is at %s, and SUITE_PIN names %s; scripts/fetch-suite.sh moves it",
			strings.TrimSpace(string(have)), strings.TrimSpace(string(pin)))
	}
	return filepath.Join(".suite", "cases")
}

func report(t *testing.T, res *result) {
	t.Helper()
	for _, f := range res.faults {
		t.Errorf("a fault of the suite: %s", f)
	}
	for i, f := range res.failures {
		if i == 25 {
			t.Errorf("... and %d more", len(res.failures)-i)
			break
		}
		t.Errorf("failed %s", f)
	}
}

// Every case of the suite runs and passes, but those of a lone surrogate, which a Go string cannot
// hold. The counts are asserted, so a change of the pin shows what it brings.
func TestHub(t *testing.T) {
	res, err := judge(suiteDir(t))
	if err != nil {
		t.Fatal(err)
	}
	report(t, res)
	t.Logf("files %d, cases %d, run %d, passed %d, skipped %d, judged by the rule for a MaxLength of 0 %d",
		res.files, res.cases, res.run, res.passed, res.skipped, res.zeroMax)
	if want := map[string]string{"pattern expands to too many states to compile": "EXPANSION",
		"groups are nested too deeply": "NESTING", "quantifier is too large": "QUANTITY"}; !maps.Equal(listedLimits, want) {
		t.Errorf("the README's limits are %v, want %v", listedLimits, want)
	}
	if res.files != len(wantCases) || res.cases != wantCasesTotal {
		t.Errorf("read %d files and %d cases, want %d and %d", res.files, res.cases, len(wantCases), wantCasesTotal)
	}
	for family, want := range wantCases {
		if res.perFamily[family] != want {
			t.Errorf("%s holds %d cases, want %d", family, res.perFamily[family], want)
		}
	}
	if res.skipped != wantSkipped || res.run != wantCasesTotal-wantSkipped || res.passed != res.run {
		t.Errorf("skipped %d, run %d, passed %d; want %d, %d, all of them", res.skipped, res.run, res.passed,
			wantSkipped, wantCasesTotal-wantSkipped)
	}
	if res.zeroMax != wantZeroMaxLength {
		t.Errorf("%d cases judged by the rule for a MaxLength of 0, want %d", res.zeroMax, wantZeroMaxLength)
	}
}
