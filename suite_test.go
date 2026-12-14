package iregex_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// This file reads the conformance suite of the hub by the contract its conformance/cases/README.md
// states, and judges each case with the library. It is the reader that README asks of a port.

// A text is a text value of a case: a string, or the code points of one that holds a lone
// surrogate, which a Go string cannot hold. A text of the second kind is not asked.
type text struct {
	s     string
	lone  bool
	valid bool
}

type refusal struct {
	kind        string // "syntax", "constraint" or "options"
	description string
	position    int
	message     string
	constraint  string
}

type suiteCase struct {
	id, file  string
	pattern   text
	shared    bool
	options   map[string]int64
	refused   *refusal
	matches   []text
	rejects   []text
	hasAccept bool
	hasLone   bool
}

type suite struct {
	files  int
	cases  []suiteCase
	faults []string
}

var (
	caseName = regexp.MustCompile(`^[a-z0-9-]+(\.[a-z0-9-]+)*$`)
	integer  = regexp.MustCompile(`^-?(0|[1-9][0-9]*)$`)
)

func isSurrogate(r int64) bool { return 0xd800 <= r && r <= 0xdfff }

// readSuite reads every file of dir, or those named. What the contract does not describe is a
// fault, listed beside the cases that are well formed.
func readSuite(dir string, only ...string) (*suite, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	s := &suite{}
	ids := map[string]bool{}
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".json") || len(only) > 0 && !slices.Contains(only, name) {
			continue
		}
		if !entry.Type().IsRegular() {
			s.fault("%s: no regular file", name)
			continue
		}
		s.files++
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, err
		}
		s.readFile(name, raw, ids)
	}
	if s.files == 0 {
		s.fault("the suite holds no file")
	}
	if len(s.cases) == 0 {
		s.fault("the suite holds no case")
	}
	return s, nil
}

func (s *suite) fault(format string, args ...any) {
	s.faults = append(s.faults, fmt.Sprintf(format, args...))
}

func (s *suite) readFile(name string, raw []byte, ids map[string]bool) {
	if bytes.HasPrefix(raw, []byte("\xef\xbb\xbf")) {
		s.fault("%s: a byte order mark", name)
		return
	}
	for i, b := range raw {
		if b != '\n' && (b < 0x20 || b > 0x7e) {
			s.fault("%s: byte %d is neither printable ASCII nor a line feed", name, i)
			return
		}
	}
	if err := strictJSON(raw); err != nil {
		s.fault("%s: %v", name, err)
		return
	}
	file, err := object(raw, []string{"family", "about", "cases"}, nil)
	if err != nil {
		s.fault("%s: %v", name, err)
		return
	}
	family := strings.TrimSuffix(name, ".json")
	var got, about string
	var cases []json.RawMessage
	if err := errors.Join(json.Unmarshal(file["family"], &got), json.Unmarshal(file["about"], &about),
		json.Unmarshal(file["cases"], &cases)); err != nil {
		s.fault("%s: %v", name, err)
		return
	}
	if got != family {
		s.fault("%s: its family is %q", name, got)
		return
	}
	for i, line := range cases {
		c, err := readCase(line, family)
		c.file = name
		if err == nil && ids[c.id] {
			err = errors.New("an id that appears twice")
		}
		if err != nil {
			s.fault("%s: case %d, %q: %v", name, i+1, c.id, err)
			continue
		}
		ids[c.id] = true
		s.cases = append(s.cases, c)
	}
}

// strictJSON holds a document to RFC 8259 as the contract has it: no key twice, no number but an
// integer, a value after the object only as a final line feed, and no lone surrogate in a string.
func strictJSON(raw []byte) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	type level struct {
		keys   map[string]bool
		object bool
		key    bool // The next string is a key.
	}
	var stack []level
	end := -1 // Where the first value ends.
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		closing := tok == json.Delim('}') || tok == json.Delim(']')
		if len(stack) > 0 && !closing {
			top := &stack[len(stack)-1]
			if top.object && top.key {
				key := tok.(string)
				if top.keys[key] {
					return fmt.Errorf("a key %q twice", key)
				}
				top.keys[key] = true
				top.key = false
				continue
			}
			if top.object {
				top.key = true
			}
		}
		switch t := tok.(type) {
		case json.Delim:
			switch t {
			case '{':
				stack = append(stack, level{keys: map[string]bool{}, object: true, key: true})
			case '[':
				stack = append(stack, level{})
			default:
				stack = stack[:len(stack)-1]
				if len(stack) == 0 && end < 0 {
					end = int(dec.InputOffset())
				}
			}
		case json.Number:
			if !integer.MatchString(t.String()) {
				return fmt.Errorf("a number that is no integer: %s", t)
			}
		}
	}
	if end < 0 || string(raw[end:]) != "\n" {
		return errors.New("the object is not followed by a line feed alone")
	}
	if err := loneEscapes(raw); err != nil {
		return err
	}
	return nil
}

// loneEscapes finds a lone surrogate written as an escape inside a string. encoding/json reads it
// as U+FFFD, so the text is read here.
func loneEscapes(raw []byte) error {
	inString := false
	for i := 0; i < len(raw); i++ {
		switch {
		case !inString:
			inString = raw[i] == '"'
		case raw[i] == '"':
			inString = false
		case raw[i] == '\\':
			if raw[i+1] != 'u' {
				i++
				continue
			}
			v, _ := strconv.ParseUint(string(raw[i+2:i+6]), 16, 32)
			i += 5
			switch {
			case 0xd800 <= v && v <= 0xdbff:
				w := uint64(0)
				if i+6 < len(raw) && raw[i+1] == '\\' && raw[i+2] == 'u' {
					w, _ = strconv.ParseUint(string(raw[i+3:i+7]), 16, 32)
				}
				if w < 0xdc00 || w > 0xdfff {
					return errors.New("a string that holds a lone surrogate")
				}
				i += 6
			case 0xdc00 <= v && v <= 0xdfff:
				return errors.New("a string that holds a lone surrogate")
			}
		}
	}
	return nil
}

// object reads a JSON object that holds every key required, and no key but those and the optional.
// encoding/json would take a key of another case for a field of a struct.
func object(raw json.RawMessage, required, optional []string) (map[string]json.RawMessage, error) {
	var members map[string]json.RawMessage
	if err := json.Unmarshal(raw, &members); err != nil {
		return nil, err
	}
	for _, key := range required {
		if _, ok := members[key]; !ok {
			return nil, fmt.Errorf("no key %q", key)
		}
	}
	for key := range members {
		if !slices.Contains(required, key) && !slices.Contains(optional, key) {
			return nil, fmt.Errorf("a key %q, which the contract does not name", key)
		}
	}
	return members, nil
}

func readInt(raw json.RawMessage) (int64, error) {
	if !integer.Match(raw) {
		return 0, fmt.Errorf("%s is no integer", raw)
	}
	return strconv.ParseInt(string(raw), 10, 64)
}

func readCase(raw json.RawMessage, family string) (suiteCase, error) {
	var c suiteCase
	members, err := object(raw, []string{"id", "pattern"},
		[]string{"categories", "options", "refused", "accepted"})
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal(members["id"], &c.id); err != nil {
		return c, err
	}
	if name, ok := strings.CutPrefix(c.id, family+"."); !ok || !caseName.MatchString(name) {
		return c, errors.New("an id that is not of its family")
	}
	if cat, ok := members["categories"]; ok {
		if string(cat) != `"shared"` {
			return c, fmt.Errorf("categories is %s", cat)
		}
		c.shared = true
	}
	if opts, ok := members["options"]; ok {
		m, err := object(opts, nil, []string{"min_length", "max_length"})
		if err != nil {
			return c, fmt.Errorf("options: %w", err)
		}
		if len(m) == 0 {
			return c, errors.New("options hold no key")
		}
		c.options = map[string]int64{}
		for k, v := range m {
			n, err := readInt(v)
			if err != nil || n < -1<<31 || n > 1<<31-1 {
				return c, fmt.Errorf("options: %s is %s", k, v)
			}
			c.options[k] = n
		}
	}
	if c.pattern, err = readText(members["pattern"]); err != nil {
		return c, fmt.Errorf("pattern: %w", err)
	}
	c.hasLone = c.pattern.lone
	_, hasRefused := members["refused"]
	_, hasAccepted := members["accepted"]
	if hasRefused == hasAccepted {
		return c, errors.New("a case that holds both or neither of refused and accepted")
	}
	if hasRefused {
		if c.refused, err = readRefusal(members["refused"]); err != nil {
			return c, fmt.Errorf("refused: %w", err)
		}
		return c, nil
	}
	acc, err := object(members["accepted"], []string{"matches", "rejects"}, nil)
	if err != nil {
		return c, fmt.Errorf("accepted: %w", err)
	}
	c.hasAccept = true
	for key, dst := range map[string]*[]text{"matches": &c.matches, "rejects": &c.rejects} {
		var items []json.RawMessage
		if err := json.Unmarshal(acc[key], &items); err != nil {
			return c, fmt.Errorf("%s: %w", key, err)
		}
		for _, item := range items {
			t, err := readText(item)
			if err != nil {
				return c, fmt.Errorf("%s: %w", key, err)
			}
			c.hasLone = c.hasLone || t.lone
			*dst = append(*dst, t)
		}
	}
	return c, nil
}

func readRefusal(raw json.RawMessage) (*refusal, error) {
	var members map[string]json.RawMessage
	if err := json.Unmarshal(raw, &members); err != nil {
		return nil, err
	}
	keys := func(want ...string) bool {
		if len(members) != len(want) {
			return false
		}
		for _, k := range want {
			if _, ok := members[k]; !ok {
				return false
			}
		}
		return true
	}
	r := &refusal{}
	var err error
	switch {
	case keys("options"):
		if string(members["options"]) != "true" {
			return nil, errors.New("options is not true")
		}
		r.kind = "options"
	case keys("description", "position", "message"):
		r.kind = "syntax"
		pos, perr := readInt(members["position"])
		if perr != nil || pos < 0 {
			return nil, fmt.Errorf("a position, %s", members["position"])
		}
		r.position = int(pos)
		err = errors.Join(json.Unmarshal(members["description"], &r.description),
			json.Unmarshal(members["message"], &r.message))
	case keys("constraint", "description", "message"):
		r.kind = "constraint"
		err = errors.Join(json.Unmarshal(members["constraint"], &r.constraint),
			json.Unmarshal(members["description"], &r.description),
			json.Unmarshal(members["message"], &r.message))
		if r.constraint != "MIN_LENGTH" && r.constraint != "MAX_LENGTH" {
			return nil, fmt.Errorf("a constraint %q", r.constraint)
		}
	default:
		return nil, errors.New("a refusal of none of the three forms")
	}
	return r, err
}

// readText reads a text value: a string, or an array of code points that holds a lone surrogate.
func readText(raw json.RawMessage) (text, error) {
	if len(raw) == 0 {
		return text{}, errors.New("no text")
	}
	switch raw[0] {
	case '"':
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return text{}, err
		}
		return text{s: s, valid: true}, nil
	case '[':
		var items []json.RawMessage
		if err := json.Unmarshal(raw, &items); err != nil {
			return text{}, err
		}
		points := make([]int64, len(items))
		lone := false
		for i, item := range items {
			n, err := readInt(item)
			if err != nil || n < 0 || n > utf8.MaxRune {
				return text{}, fmt.Errorf("%s is no code point", item)
			}
			points[i] = n
			lone = lone || isSurrogate(n)
			if i > 0 && 0xd800 <= points[i-1] && points[i-1] <= 0xdbff && 0xdc00 <= n && n <= 0xdfff {
				return text{}, errors.New("an array that holds a surrogate pair")
			}
		}
		if !lone {
			return text{}, errors.New("an array that holds no lone surrogate")
		}
		return text{lone: true}, nil
	}
	return text{}, fmt.Errorf("a text value of the wrong kind: %s", raw)
}
