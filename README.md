# ltr8-iregex-go

`iregex` is a Go implementation of I-Regexp, the interoperable regular expression format of
[RFC 9485](https://www.rfc-editor.org/rfc/rfc9485). It parses a pattern against the RFC's grammar and
tests whether a whole string matches it.

I-Regexp is a deliberately small dialect: literals, `.`, character classes, Unicode general
categories (`\p{Lu}`), grouping, alternation and quantifiers. It has no captures, back-references,
lookaround or anchors, so every pattern is a regular language. That is what lets this library match
in time linear in the input, with no backtracking, at a cost per code point that the size of the
compiled pattern bounds (see [Rules a newcomer meets](#rules-a-newcomer-meets)).

It is not package `regexp`, and does not wrap it. `regexp` accepts much that I-Regexp refuses,
takes a carriage return with its `.`, and reads `^` and `$` as anchors; this
library refuses everything outside the RFC's grammar. It does not search within a string, capture
groups or replace text.

It is the Go port of the ltr8-iregex project, whose hub is
[ltr8-io/ltr8-iregex](https://github.com/ltr8-io/ltr8-iregex). Every port refuses and matches
alike, by RFC 9485 and the project's conformance suite. The documentation of the ltr8 libraries is
published at https://ltr8.io.

Nothing is released yet.

## Requirements

Go 1.26 or later. The package uses the standard library and one module of the ltr8 family,
ltr8-unicode-units-go (`ltr8.io/unicode-units`), which counts a pattern's length in code points and
finds where the octets of a pattern that is no UTF-8 are cut. **The dependency is the released
version**: `go.mod` requires `ltr8.io/unicode-units v1.0.0`, with no `replace`. It is fetched from
its repository, which `ltr8.io` names by a `go-import` tag, with
`GOPRIVATE=github.com/ltr8-io/*,ltr8.io/*` and never from a proxy: `go get`, `go mod download` and
`go list -m` of an `ltr8.io` path take that variable too. That module depends on nothing, so
`go.sum` holds it alone.

The package's name is `iregex`, the last element of its import path:

```go
import iregex "ltr8.io/iregex"
```

## A first look

```go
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
```

A pattern outside I-Regexp is refused when it is parsed:

```go
_, err := iregex.Parse(`\d{4}`)

if syntax, ok := errors.AsType[*iregex.SyntaxError](err); ok {
	fmt.Println(syntax.Position)
	fmt.Println(syntax.Description)
	fmt.Println(syntax)
}
// Output:
// 0
// invalid I-Regexp escape
// invalid I-Regexp escape (at position 0)
```

## The public surface

| Task | Name |
|---|---|
| Parse a pattern | `iregex.Parse(pattern)`, answering a `*Regexp` and an `error` |
| Parse with a least or a greatest length, or your categories | `iregex.NewParser(iregex.ParserOptions{…})`, then `parser.Parse(pattern)` |
| Test a whole string | `(*Regexp).Matches(s)` |
| Get the pattern back | `(*Regexp).Pattern()`, and `String()` |
| Where and why a pattern was refused | `(*SyntaxError).Position`, `Description`, `Error()` |
| Why a pattern's length was refused | `(*ConstraintError).Constraint`, `Bound`, `Description`, `Error()` |
| A pattern past a limit | `(*LimitError).Limit`, `Bound`, `Position`, `Description`, `Error()` |
| Any refusal of a parse | `ParserError`, an interface that the three error types alone implement |
| The type of a source of categories | `GeneralCategorySource`, `func(rune) string` |
| The 29 categories a source answers | `iregex.Categories()` |

The syntax tree and the compiled automaton are not published.

What Go asks of a value besides:

- Both refusals are pointers to their types, which `errors.As` and `errors.AsType` find. Neither is
  a version of the other.
- A `Regexp` is immutable and may be used by many goroutines at once, as may a `Parser`. Their zero
  values are of use: the zero `Parser` reads under the defaults, and the zero `Regexp` is the empty
  pattern, which only the empty string matches. A nil `*Regexp` is no value: `Matches` panics on
  it, as the standard library's does, so that an ignored error from `Parse` is seen. A `Regexp`
  cannot be compared with `==`: two that answer alike may differ inside.
- Nothing panics on any pattern or any string. `Matches` panics for two reasons alone: a nil
  `*Regexp`, and a source of categories that you pass answered something that is no category (see
  [Supplying the categories](#supplying-the-categories)).

## The length of a pattern

| What is parsed | Greatest length by default | Upper bound |
|---|---:|---:|
| A pattern | 1,024 | 8,192 |

The limit is this library's, and not RFC 9485's, which gives a pattern no greatest length. It
protects a program that takes patterns from elsewhere and sets no limit of its own. A length is the
pattern's in code points, whatever the language of the port, so that every port refuses the same
patterns: a code point counts one, whether UTF-8 takes one octet or four for it, and in a pattern
that is no UTF-8 each maximal subpart of the octets that are none counts one (Unicode, section
3.9). It is `utf8.RuneCountInString(pattern)` for a pattern that is UTF-8, and no `len`. A caller
who needs longer patterns says so when the parser is made:

```go
parser, err := iregex.NewParser(iregex.ParserOptions{MaxLength: 4096}) // up to 4,096 code points
if err != nil {
	panic(err)
}
long := strings.Repeat("a|", 1500) + "b" // 3,001 code points, past the default of 1,024.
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
// pattern is longer than the maximum length of 1024 in code points
```

- `MaxLength` is from 1 to 8,192, and `MinLength`, 0 by default, from 0 to the `MaxLength`. **A
  `MaxLength` of 0 is one that is not set**, and means 1,024: the other ports take no zero, and
  refuse it. Any other value that makes no parser is an ordinary error from `NewParser`.
- **A pattern of a refused length is not malformed**, so its refusal is another error.
  `*ConstraintError` names the option that refused it, `ConstraintMinLength` or
  `ConstraintMaxLength` (the text `MIN_LENGTH` or `MAX_LENGTH`, as in every port), and has no
  position. Its `Bound` is the `MinLength` or the `MaxLength` that the pattern was held to, in code
  points. A minor version may add a constraint; a caller that matches every constraint keeps a
  default arm.
- **A pattern past a limit no option moves is no syntax error.** A pattern that expands to more than
  200,000 instructions, nests more than 1,000 groups, or has a quantifier's count past 2^31 - 1 is
  refused with a `*LimitError`, whose `Limit` is `LimitExpansion`, `LimitNesting` or `LimitQuantity`
  (the text `EXPANSION`, `NESTING`, `QUANTITY`), whose `Bound` is that figure as an `int64`, and
  which has the `Description` and the `Position` of a syntax error. A caller who needs such a
  pattern reads it another way. The three errors are each a `ParserError`, so `errors.As` with a
  `ParserError` finds any refusal, and a caller keeps a default arm: a minor version may add a
  kind.
- **A text of `n` octets holds from `n / 4` to `n` code points**, so a pattern of at most
  `MaxLength` octets is within the limit unread, and one of more than 4 × `MaxLength` octets is
  refused unread. Only a pattern between is read, and no further than the code point past the
  limit. The most the limit admits is 4 × `MaxLength` octets: 4,096 by default and 32,768 at the
  upper bound. A pattern of 1,024 code points is within the default, whether it is `a` or U+1F600
  that is repeated.
- **What the length costs**, measured on an Apple M3 Max and Go 1.27.5 with
  `go test -run '^$' -bench Length`, and varying about a tenth from run to run: 1,024 or 8,192
  ASCII code points are judged in about 2.5 ns, the length alone settling it; 1,024 of two to four
  octets in 3.4 to 8.8 µs and 8,192 in 28 to 65 µs, read at 470 to 600 MB/s; a pattern of 4,097
  octets is refused in about 70 ns, and one of 1,025 ASCII octets in about 0.8 µs, after a read.
  A parse of a pattern at the limit takes 60 to 106 µs and 177 KB for 1,024 code points and 0.7 to
  0.8 ms and 2.5 MB for 8,192, whatever the width, so the length is under a sixth of it.
- **The length is judged first**, then whether the pattern is UTF-8, then the grammar, and then the
  two fixed limits on [how far a pattern expands and how deeply it nests](#rules-a-newcomer-meets).
  No option raises those.
- **A pattern past 8,192 is not read by this library**, and no value lifts the limit. It takes a
  parser of one's own.
- A string given to `Matches` has no limit.

## Conformance to RFC 9485

- **The grammar is RFC 9485's**, and every pattern is checked against it, which the RFC calls a
  checking implementation. Everything outside the grammar is a syntax error, never reinterpreted:
  the escapes `\d`, `\w`, `\s` and their complements, `\b`, back-references, `(?:` and lookaround,
  non-greedy quantifiers, character-class subtraction (`[a-z-[aeiou]]`), Unicode blocks
  (`\p{IsGreek}`), the short form `\pL`, and an empty class `[]`.
- **A range or quantifier out of order is refused too.** The grammar alone admits `[z-a]` and
  `a{2,1}`, but the RFC gives a pattern the meaning XML Schema gives its regular expressions, and
  XML Schema makes a range whose start is above its end invalid and defines a quantifier `{n,m}`
  only where `n` is at most `m`.
- **The categories are the Unicode general categories the RFC's grammar lists**, case-sensitive:
  `L`, `M`, `N`, `P`, `Z`, `S`, `C` and their two-letter subcategories, except `Cs`, which the RFC
  does not admit, 36 names in all.
- **Matching is whole-string.** The RFC defines one operation, whether a whole string matches a
  pattern, so a pattern is never searched for within the input, and `^` and `$` are ordinary
  literal characters.
- **`.` matches any character except line feed and carriage return.**
- **Matching is by code point**, so `.` matches one supplementary character.
- **A string that is no UTF-8 matches nothing.** A Go string is any bytes. RFC 9485 matches
  sequences of Unicode scalar values, and a byte at which no well-formed UTF-8 sequence begins is
  none: the longest start of a well-formed sequence that the bytes hold is one maximal subpart, so
  `E2 82` before an `a` is one, and each byte of an overlong form, of an encoded surrogate and of a
  value past U+10FFFF counts on its own, so `ED A0 80`, the encoding a lone surrogate would have,
  is three. U+FFFD written as its own three bytes is an ordinary code point. Matching reads the
  string from its start, so a source of categories is asked about the code points before the first
  bad byte, and never about the byte.
- **A pattern that is no UTF-8 is refused as a syntax error** with the description `pattern is not
  valid UTF-8`, at the first maximal subpart of octets that are none, whatever else in the pattern
  is wrong, even before it. Its position counts the code points before that subpart, each earlier
  subpart one. The message shows no octet of the pattern:

  ```go
  _, err := iregex.Parse("a\xc3\xa9\xff(")
  fmt.Println(err)
  // Output:
  // pattern is not valid UTF-8 (at position 2)
  ```

- **The Unicode version is the Go's.** See
  [Unicode general categories](#unicode-general-categories).

## Unicode general categories

`\p{Name}` matches a character in the category, `\P{Name}` one outside it, and either may stand in
a class. These are the 36 names admitted. A one-letter group covers the subcategories it lists, and
a two-letter name is also what a [category source](#supplying-the-categories) answers.

| Name | Unicode name | Covers | Example |
|---|---|---|---|
| `L` | Letter | `Lu` `Ll` `Lt` `Lm` `Lo` | `A` |
| `Lu` | Uppercase_Letter | | `A` |
| `Ll` | Lowercase_Letter | | `a` |
| `Lt` | Titlecase_Letter | | U+01C5 |
| `Lm` | Modifier_Letter | | U+02B0 |
| `Lo` | Other_Letter | | U+05D0 |
| `M` | Mark | `Mn` `Mc` `Me` | U+0300 |
| `Mn` | Nonspacing_Mark | | U+0300 |
| `Mc` | Spacing_Mark | | U+0903 |
| `Me` | Enclosing_Mark | | U+20DD |
| `N` | Number | `Nd` `Nl` `No` | `0` |
| `Nd` | Decimal_Number | | `0` |
| `Nl` | Letter_Number | | U+2160 |
| `No` | Other_Number | | U+00B2 |
| `P` | Punctuation | `Pc` `Pd` `Ps` `Pe` `Pi` `Pf` `Po` | `!` |
| `Pc` | Connector_Punctuation | | `_` |
| `Pd` | Dash_Punctuation | | `-` |
| `Ps` | Open_Punctuation | | `(` |
| `Pe` | Close_Punctuation | | `)` |
| `Pi` | Initial_Punctuation | | U+00AB |
| `Pf` | Final_Punctuation | | U+00BB |
| `Po` | Other_Punctuation | | `!` |
| `Z` | Separator | `Zs` `Zl` `Zp` | U+0020 |
| `Zs` | Space_Separator | | U+0020 |
| `Zl` | Line_Separator | | U+2028 |
| `Zp` | Paragraph_Separator | | U+2029 |
| `S` | Symbol | `Sm` `Sc` `Sk` `So` | `+` |
| `Sm` | Math_Symbol | | `+` |
| `Sc` | Currency_Symbol | | `$` |
| `Sk` | Modifier_Symbol | | `^` |
| `So` | Other_Symbol | | U+00A9 |
| `C` | Other | `Cc` `Cf` `Cn` `Co` | U+0007 |
| `Cc` | Control | | U+0007 |
| `Cf` | Format | | U+00AD |
| `Cn` | Unassigned | | U+FFFF |
| `Co` | Private_Use | | U+E000 |

`Cs` (Surrogate) is not admitted: RFC 9485's character ranges leave the surrogates out, and a
Go string that is UTF-8 holds none. So `C` covers `Cc`, `Cf`, `Cn` and `Co`, and no `\p{..}` or
`\P{..}` meets a surrogate. Nor is `LC` (Cased_Letter) admitted. Any other name, a script such as
`\p{Greek}` included, is refused.

### The Unicode version moves with the Go

Where no source is passed, `\p{..}` is answered by package `unicode`, which carries one version of
the Unicode Character Database, `unicode.Version`: 15.0.0 on Go 1.26 and 17.0.0 on Go 1.27. A later
version assigns code points an earlier one leaves unassigned, and now and then moves an assigned
code point to another category. So a string one build refuses, another on a newer Go accepts, and
the reverse for a pattern that names `Cn` or a negated category. A pattern holding no `\p{..}` or
`\P{..}` answers the same on every Go. Where two programs must agree on a pattern that does, build
them with the same Go, or give both the same source.

`Cn` is package `unicode`'s own table `unicode.Cn`, the unassigned code points and the
noncharacters, with the surrogates left out, as the standard library's `regexp` reads `\p{Cn}`.

### Supplying the categories

`ParserOptions.GeneralCategory` takes a function from a code point, a `rune`, to its general
category, answered as the two-letter alias the Unicode Character Database gives it: `"Lu"`, `"Nd"`,
`"Cn"` and so on, those that `iregex.Categories()` lists. A caller who must judge by one Unicode
version on every Go passes a function of this shape. The library carries no table of its own.

The function must be pure and total over every Unicode scalar value, and safe to call from every
goroutine that a `Regexp` it judges for is shared by. It is called only while matching, only when a
`\p{..}` or `\P{..}`, alone or in a class, is tested against a code point of the string, once at
most for one code point at one place in the string, and never for a surrogate or a byte that is no
UTF-8.

**An answer that is no two-letter category other than `Cs`** is a refusal of the source, not of the
pattern. It is `"Cs"`, a one-letter group such as `"L"`, and any other string, the empty one too.
`Matches` answers a boolean and has no error to return, so it panics with a `*CategoryError` that
names the code point and the answer. Only a source you passed can cause it, and no pattern and no
string can. The panic is a bug in the source, as a bad `less` function is in `sort`.

```go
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
```

A panic of the function itself propagates unchanged.

## Rules a newcomer meets

- **Parse once, match many.** `Parse` validates the pattern and compiles it to an automaton that
  every `Matches` reuses. A `Regexp` holds nothing a match changes, so it may be shared between
  goroutines, and a source of categories may itself match.
- **Errors come only from parsing.** `Matches` raises none of `*SyntaxError`, `*ConstraintError` and
  `*LimitError`. `Position` is the index, counted in code points from 0, of the first code point of
  the construct refused: the `\` of an escape, the `[` of a class, the `(` of a group, the first
  character of a class range, the quantifier of a piece. A construct cut short by the end of the
  pattern is reported at its start. `Description` is the reason alone, the kind of fault and no
  character of the pattern; `Error()` adds the position.
- **`Position` is no byte offset.** It counts code points, as every port does, so
  `[]rune(pattern)[err.Position]` is the first character of the construct refused, a
  supplementary character before it counting as one and a multi-byte one too. For a pattern that
  is no UTF-8, it counts the code points before the first bad byte.

  ```go
  pattern := "\U0001f600\\d"
  _, err := iregex.Parse(pattern)

  syntax, _ := errors.AsType[*iregex.SyntaxError](err)
  fmt.Println(syntax.Position)                           // Code points, no bytes.
  fmt.Println(string([]rune(pattern)[syntax.Position:])) // From the backslash on.
  // Output:
  // 1
  // \d
  ```

- **A refusal holds nothing of the pattern, so it can be logged whatever the pattern.** `Error()` is
  the description and the position, as in `invalid I-Regexp escape (at position 0)`, and a refusal
  for a length is its description alone. No field holds an octet of the pattern or a value made from
  it. The description is from a fixed set, each naming the kind of fault. A caller that shows the
  pattern with the refusal quotes it itself, with `units.Quote` of `ltr8.io/unicode-units`.
- **A pattern that expands too far is refused at parse.** A bounded quantifier is compiled by
  repeating its atom, and the automaton may hold at most 200,000 instructions, the final accepting
  one included. A character, `.`, a class or a category escape is one instruction, so `a{199999}`
  is the longest run of one character, and `a{200000}`, `a{0,1000000}` and `(a{1000}){1000}` are
  refused ("pattern expands to too many states to compile") at the construct whose repetition
  crosses the limit. What each construct costs, in what order, and where a refusal is placed are
  the suite's README's, in
  [The size of a pattern](https://github.com/ltr8-io/ltr8-iregex/blob/main/conformance/cases/README.md#the-size-of-a-pattern).
  The limit is fixed. A quantity above 2,147,483,647 is refused too.
- **A pattern that nests too deeply is refused at parse.** Groups nest at most 1,000 deep; a deeper
  pattern is refused ("groups are nested too deeply") at the `(` that passes the limit. The limit is
  fixed, and bounds the depth of the library's own recursion.
- **Matching is linear in the string, at a cost per code point the expansion limit bounds.** There
  is no backtracking, so no pattern makes matching worse than linear, but each code point may take
  a step through every instruction of the automaton, up to 200,000 of them. A typical field pattern
  costs a few dozen. A caller that takes both patterns and strings from untrusted sources must
  therefore bound the length of the string too, as it must bound a pattern's cost, which this
  library does at 200,000.
- **A parsed `Regexp` keeps its program, 16 bytes an instruction.** The largest, `a{199999}` of
  200,000 instructions, keeps 3.7 MB, measured on Go 1.27 after a collection; `(a|b){1000}c` of
  4,002 keeps 79 KB; a usual field pattern keeps a few hundred bytes. Parsing allocates more than it
  keeps, while the program grows and is copied for a repeated atom: 18 MB in all for `a{199999}`,
  260 KB for `(a|b){1000}c`. The memory is garbage once the parse returns, so a program that
  parses patterns from untrusted sources should bound their number as it bounds their length.
- **A match holds a few lists the size of the program**, whatever the length of the string: about
  four megabytes for the largest program, and a few hundred bytes for a usual pattern. Nothing is
  kept from one call to the next.
- **Nothing is remembered.** Where no source is passed, `unicode` answers each time a category is
  tested. Neither the library nor a `Regexp` keeps an answer, or anything else, from one call to
  the next.
- **A string with a byte that is no UTF-8 matches nothing, and a pattern with one is refused**
  (Conformance, above).

## Building

```sh
export GOPRIVATE='github.com/ltr8-io/*,ltr8.io/*'   # ltr8-unicode-units, from its repository
./scripts/fetch-suite.sh    # the project's conformance suite, into .suite/, at SUITE_PIN
test -z "$(gofmt -l .)"
go mod tidy -diff
go vet ./...
go test ./...
go test -race ./...
go test -run '^$' -fuzz '^FuzzAgainstTheReference$' -fuzztime 30s -fuzzminimizetime 10x .
GOARCH=386 go test ./...    # where an int has 32 bits; it runs on x86 alone
```

The tests include the project's conformance suite, which `scripts/fetch-suite.sh` fetches from the
hub into `.suite/`, at the hub commit the file `SUITE_PIN` names; without it they fail, saying to
run the script, and never skip.

## Issues and contributions

This library is the Go port of the ltr8-iregex project, whose hub is
[ltr8-io/ltr8-iregex](https://github.com/ltr8-io/ltr8-iregex). Every port refuses and matches alike,
and the ports agree on `MAJOR.MINOR`, and the patch is each port's own: every port at one
`MAJOR.MINOR` gives the same behaviour. Alike is defined by the project's conformance suite, kept at
the hub: this library passes every case of it, at the hub commit its file `SUITE_PIN` names, but the
cases that hold a lone surrogate, which no Go string can hold, and for the
[differences the hub lists](https://github.com/ltr8-io/ltr8-iregex/blob/main/docs/differences.md).
The project's documentation is published at https://ltr8.io.

A problem with this library is reported at the hub's
[issues](https://github.com/ltr8-io/ltr8-iregex/issues). Pull requests are not accepted here: the
ports must stay in conformance, so a change is made by the project across every port at once, from
an issue at the hub, which a pull request to one port cannot do. The hub's
[CONTRIBUTING.md](https://github.com/ltr8-io/ltr8-iregex/blob/main/CONTRIBUTING.md) gives the
policy in full.

## Origin

ltr8-iregex was written for [TSON](https://tson.io) (Typed Schema Object Notation), whose schemas
constrain text with I-Regexp patterns. Like every port of the project, this one knows nothing of
TSON and is useful without it.

## Licence

Copyright (c) 2026, [Litterat Pty Ltd](https://litterat.io).

Apache License 2.0; see [LICENSE](LICENSE).

The grammar is [RFC 9485](https://www.rfc-editor.org/rfc/rfc9485)'s, and the comments of `parse.go`
quote ABNF productions from its section 3. Those productions carry the RFC's own terms:

> Copyright (c) 2023 IETF Trust and the persons identified as authors of the code. All rights
> reserved.
>
> Redistribution and use in source and binary forms, with or without modification, is permitted
> pursuant to, and subject to the license terms contained in, the Revised BSD License set forth in
> Section 4.c of the IETF Trust's Legal Provisions Relating to IETF Documents
> (https://trustee.ietf.org/license-info).

[NOTICE](NOTICE) holds that notice.
