package iregex_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A reader that passed a wrong answer would hold the library to nothing. Each test plants one in a
// copy of the cases, and the reader must fail it, where it passes the cases as they are.
func plant(t *testing.T, file, old, replacement string) *result {
	t.Helper()
	src := suiteDir(t)
	dir := t.TempDir()
	raw, err := os.ReadFile(filepath.Join(src, file))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), old) {
		t.Fatalf("%s holds no %q to change", file, old)
	}
	control, err := judge(src, file)
	if err != nil || len(control.failures) != 0 || len(control.faults) != 0 {
		t.Fatalf("%s fails before anything is planted: %v", file, err)
	}
	changed := strings.Replace(string(raw), old, replacement, 1)
	if err := os.WriteFile(filepath.Join(dir, file), []byte(changed), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := judge(dir, file)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestAPlantedWrongAnswerFailsTheReader(t *testing.T) {
	for _, tc := range []struct {
		name, file, old, replacement string
		failures, faults             bool
	}{
		{"a position", "refusals.json", `"position": 1,`, `"position": 2,`, true, false},
		{"a description", "refusals.json", `"description": "unexpected closing parenthesis"`, `"description": "unexpected opening parenthesis"`, true, false},
		{"a message", "refusals.json", `"message": "unexpected closing parenthesis (at position`, `"message": "unexpected closing parenthesis (in position`, true, false},
		{"a string that does not match", "grammar.json", `"matches": ["`, `"matches": ["planted-no-match", "`, true, false},
		{"a string that matches", "grammar.json", `"rejects": ["a"]`, `"rejects": [""]`, true, false},
		{"a refusal said to be accepted", "refusals.json", `"refused": {"description": "unexpected closing parenthesis", "position": 1, "message": "unexpected closing parenthesis (at position 1)"}`, `"accepted": {"matches": [], "rejects": []}`, true, false},
		{"an accepted pattern said to be refused", "grammar.json", `"accepted": {"matches": ["abc"], "rejects": ["ab", "abcd"]}`, `"refused": {"description": "unexpected closing parenthesis", "position": 1, "message": "unexpected closing parenthesis"}`, true, false},
		{"an accepted pattern said to be refused for its length", "grammar.json", `"accepted": {"matches": ["abc"], "rejects": ["ab", "abcd"]}`, `"refused": {"constraint": "MAX_LENGTH", "description": "pattern is longer", "message": "pattern is longer"}`, true, false},
		{"a string that does not match, the last of them", "grammar.json", `"matches": ["a", "b", "c"]`, `"matches": ["a", "b", "c", "d"]`, true, false},
		{"a string that matches, the last of them", "grammar.json", `"rejects": ["", "ab", "d"]`, `"rejects": ["", "ab", "d", "a"]`, true, false},
		{"a limit", "limits.json", `"position": 1,`, `"position": 0,`, true, false},
		{"a constraint", "lengths.json", `"constraint": "MAX_LENGTH"`, `"constraint": "MIN_LENGTH"`, true, false},
		{"a length refusal's description", "lengths.json", `"description": "pattern is longer than the maximum length of 1024`, `"description": "pattern is longer than the maximum length of 1025`, true, false},
		{"a length refusal's message", "lengths.json", `"message": "pattern is longer than the maximum length of 1024`, `"message": "pattern is longer than the maximum length of 1025`, true, false},
		{"options that make a parser", "lengths.json", `"options": {"max_length": -1}, "refused": {"options": true}`, `"options": {"max_length": 1}, "refused": {"options": true}`, true, false},
		{"a key twice", "classes.json", `{"id": `, `{"id": "classes.planted", "id": `, false, true},
		{"a byte past ASCII", "classes.json", `"about": "`, "\"about\": \"é", false, true},
		{"a family that is not the file's", "classes.json", `{"family": "classes"`, `{"family": "class"`, false, true},
		{"a key the contract does not name", "classes.json", `{"id": `, `{"planted": 1, "id": `, false, true},
		{"a category source that is no 'shared'", "categories-shared.json", `"categories": "shared"`, `"categories": null`, false, true},
		{"a number that is no integer", "limits.json", `"position": 1,`, `"position": 1.0,`, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := plant(t, tc.file, tc.old, tc.replacement)
			if tc.failures && len(res.failures) == 0 {
				t.Error("the reader passed a wrong answer")
			}
			if tc.faults && len(res.faults) == 0 {
				t.Error("the reader passed a fault of the suite")
			}
			if !tc.failures && len(res.failures) != 0 && !tc.faults {
				t.Errorf("unexpected failures %v", res.failures)
			}
		})
	}
}
