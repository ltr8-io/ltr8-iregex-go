# ltr8-iregex-go — RFC 9485 I-Regexp

A Go package, `iregex`: `parse.go` reads a pattern into a tree, `compile.go` compiles the tree to a
program and limits how far it expands, and `match.go` matches whole strings against the program
without backtracking. `iregex.go` is the public surface, `errors.go` the three errors, `category.go`
the general categories. It depends on the standard library and on ltr8-unicode-units-go, for what a
text's units answer (The one dependency). Never delegate to package `regexp`, not even to scan: it
is a laxer superset of I-Regexp and takes more than the RFC does. Tests may use it as a second
opinion, and it never judges.

`README.md` is the account a consumer reads. Outstanding work is the hub's issues, and this
repository keeps no list of its own.

This repository is the Go port of the ltr8-iregex project, one library in several languages,
managed from its hub, `../ltr8-iregex`
([ltr8-io/ltr8-iregex](https://github.com/ltr8-io/ltr8-iregex)), whose `CLAUDE.md` describes the
flow across repositories. The Java, TypeScript and Python ports are the others, and every port
refuses and matches alike. The hub holds what every port shares:

- the issues, for every port: this repository takes none;
- `conformance/` — the project's conformance suite, `conformance/cases/`, which the tests here
  read at the hub commit `SUITE_PIN` names, and the differential harness that compares two ports'
  answers, `conformance/differential/`;
- `docs/differences.md` — the differences between ports that are deliberate, in one list;
- `docs/surface.md` — each public name in each language;
- `docs/adding-a-port.md` — how a port joins the project;
- `docs/releasing.md` — the rules every release keeps.

Of the project's rules, three bear on every change here:

- **No port is the reference; RFC 9485 is.** Two ports that differ are settled by reading the RFC,
  and never by what another port answers. The conformance suite finds a disagreement; it does not
  say which port is wrong.
- **A change starts from an issue at the hub**, which a commit and a pull request name as
  `Refs ltr8-io/ltr8-iregex#N` and never close. A change of prose alone, the README, `CLAUDE.md` or
  a comment, needs no issue. Issues are off in this repository, and third parties cannot open pull
  requests here (`CONTRIBUTING.md`): a change is made in every port at once.
- **The `MAJOR.MINOR` is the project's**, the same in every port, and the patch is this port's own.
  No file of the build holds this module's version:
  a Go module's version is its tag, and the owner agrees one first.

## History

The library was written from RFC 9485 and the hub's conformance suite, at its commit `69afcc9`,
and from no other port's code. Its answers that the suite does not state, and what it does
differently from the other ports, are in the README and below (Its design in Go).

## The one dependency

The package depends on ltr8-unicode-units-go (the module `ltr8.io/unicode-units`) for what a text's
units answer. It uses `LongerThanCodePoints` and `ShorterThanCodePoints` for the length of a pattern
in code points, which read no octet where the length in octets settles it; `CheckString` and
`CodePointIndexInString` to refuse a pattern that is no UTF-8 at its position in code points;
`ByteIndexInString` and `Escape` to cut and show a bad source's answer; and `CodePointName` to name
a code point in that message. `go.mod` requires `ltr8.io/unicode-units v1.0.1`, the released
version, with no `replace`, and nothing else: that module has no dependency, so `go.sum` holds it
alone. CI and the differential harness fetch it from its repository, with
`GOPRIVATE=github.com/ltr8-io/*,ltr8.io/*` and no proxy: ltr8.io serves the go-import for it. **No
Go tag is made until a minor or major version has every port of ltr8-iregex ready, or a patch has
this port ready**.

The hub's differential harness builds this port with the dependency: its `run.py`, in
`conformance/differential/`, sets `GOPRIVATE`, `GOFLAGS=-mod=mod` and `GOWORK=off`, and replaces
`ltr8.io/iregex` by this directory, whose `go.mod` then names the units module for it.

The library keeps no copy of what the units library answers, and holds no quotation: a refusal
holds nothing of the pattern, so no message shows any of it. The answer of a bad category source is
shown by units' `Escape`.

## Build

**This list is the CI job, in order** (`.github/workflows/ci.yml`).

```bash
export GOPRIVATE='github.com/ltr8-io/*,ltr8.io/*'   # every go command, as CI sets it
./scripts/fetch-suite.sh           # the conformance suite, into .suite/, at SUITE_PIN
test -z "$(gofmt -l .)"
go mod tidy -diff
go vet ./...
go test ./...
go test -race ./...
go test -run '^$' -fuzz '^FuzzAgainstTheReference$' -fuzztime 30s -fuzzminimizetime 10x .
GOARCH=386 go test ./...           # where an int has 32 bits; it runs on x86 alone
```

CI runs the job on Go 1.26.0, the oldest `go.mod` admits, with Unicode 15.0, and on the newest
released 1.27, each with its own Unicode data. `GOTOOLCHAIN=go1.26.0 go test ./...` runs another Go
than the one installed. `GOOS=linux GOARCH=386 go vet ./...` checks the 32-bit build on any machine.

The tests hold the port to the project's conformance suite, the hub's `conformance/cases/` at the
commit `SUITE_PIN` names. `suite_test.go` reads it by that directory's `README.md` and knows nothing
of the library, and `hub_test.go` judges every case. `scripts/fetch-suite.sh`, from any directory,
copies the suite into `.suite/`, which git ignores and nothing built carries: from the sibling
checkout `../ltr8-iregex` when it holds the commit, read from the commit and not the working tree,
and otherwise from GitHub, with no token. **A suite that is not fetched, or is at another commit
than `SUITE_PIN`, fails the tests**, and is never skipped. `-fuzz` writes a text it finds at fault
to `testdata/fuzz/`, which is committed with the fix.

## Shipping a change

All work goes through a pull request: a branch off `main`, a pull request against `main`, and
nothing committed to `main` directly. `main` is protected: it requires a pull request and the checks
`Go 1.26` and `Go 1.27`. A commit to a branch waits for nothing. A pull request of code is assessed
by an agent that did not write it. The manager merges it.

Before a pull request, run these and report the results:

1. **The CI job, every step and in its order** (Build), on both versions of Go. Count the cases the
   suite's reader ran, and those it skipped.
2. **A fix's test fails without the fix.** Undo the change in the working tree, run the new test,
   watch it fail, restore.
3. **Comments in every edited file say why, never what** (Conventions).
4. **`README.md`, `CHANGELOG.md` and the invariants below say what the library now does.**
5. **A change to the surface is a change to the hub's `docs/surface.md` too**, and a difference
   from the other ports is an entry of its `docs/differences.md`.

A commit ends with `Refs ltr8-io/ltr8-iregex#N`, where the hub has an issue, then the co-author
line. CI is matched to the head commit: `gh run list --commit "$(git rev-parse HEAD)"`.

## Releasing

A release waits for the owner's word. **A tag `vX.Y.Z` is the release**: there is no registry to
hold it for a review, and Go's module proxy keeps for good the first copy it is asked for. So no tag
is made here before that word, and **nothing asks the proxy or pkg.go.dev for this module**: no
`go get`, `go install`, `go list -m` or `go mod download` of its path.
`GOPRIVATE=github.com/ltr8-io/*,ltr8.io/*` is set in every command, and stays until the standards'
setup notes take it out. A Go port is tagged with a minor or major version only when every port of
the project is ready, and with a patch when it is ready itself. The steps are the hub's and the
standards' `docs/port-setup.md`, Go.

## Conventions

- Go 1.26.0, and one dependency, ltr8-unicode-units-go, which the tests use too. No `unsafe`, no
  `reflect`.
- **A comment says why, never what.** Present tense, current contract: no dates, no "used to", no
  "no longer". An edit deletes the comments it makes untrue. A doc comment of the public surface is
  the one place a comment says what.
- A behaviour is pinned by a test that asserts results exactly.
- No literal control, BOM, NEL, LS or PS character in source or tests: an escape.
- Prose wraps at 100 columns, tables and URLs apart. `gofmt` wraps no line, so the length of a
  comment is checked by hand.
- An internal contradiction (the cost charged and the instructions made disagreeing) is an explicit
  `panic` with a message that no input can reach.

## Invariants

Each is easy to break silently; the test that holds it is named.

- **A refusal of a parse is a `ParserError` of one of three types**, and a limit holds its figure
  (`TestAParserErrorIsOneOfThree`). The three limits are the README's list of them, read by the
  reader (`TestHub`).
- **Every case of the hub's suite runs and passes**, but those that hold a lone surrogate, which a
  Go string cannot hold, and the counts are asserted (`TestHub`): 16,609 cases in 11 files, 3,317
  skipped by the contract's rule for arrays, 13,292 run. Two of the cases run are held to the
  port's rule for a `MaxLength` of 0 instead of the hub's, which refuses it (below).
  `suite_test.go` reads a hub's suite and knows nothing of the library.
- **The reader fails what is wrong**: a planted wrong position, description, message, verdict,
  constraint or option, and each fault of the suite's shape, fail it
  (`TestAPlantedWrongAnswerFailsTheReader`).
- **No pattern and no string panics**, and every refusal has a position within the pattern
  (`FuzzAgainstTheReference`, `TestRandomPatternsAgainstTheReference`).
- **The grammar is read a second way**, apart from the library: `independent_test.go` holds a
  parser of RFC 9485's ABNF and a matcher by sets of positions, and asks both what the library
  accepts and matches, over random patterns, mutated ones and fuzzed ones. Package `regexp` is a
  third opinion over the patterns it reads alike (`TestRandomPatternsAgainstTheStandardLibrary`).
- **The length is judged first, in code points**, then UTF-8, then the grammar, then the expansion
  (`TestTheLengthIsJudgedFirstInCodePoints`, `TestALengthIsJudgedBeforeTheBytes`, the suite's
  `lengths` family). A code point counts one at any width, at 1,024 and at 8,192, and a pattern of
  at most `MaxLength` octets is within the limit and one of more than 4 × `MaxLength` is refused,
  both unread, so only the band between is read
  (`TestTheDefaultAndTheUpperBoundCountCodePointsOfEveryWidth`,
  `TestTheBandBetweenTheLimitAndFourTimesItIsRead`, `TestTheLeastLengthCountsCodePointsToo`).
- **Octets that are no UTF-8 count one for each maximal subpart** (Unicode, section 3.9), in the
  length: `E2 82` is one, `C0 80` two and `ED A0 80` three
  (`TestIllFormedOctetsCountOneAMaximalSubpart`, `TestRandomTextIsRefusedAtItsCountOfCodePoints`,
  which counts by a reading of Table 3-7 of its own). A pattern holding such octets is refused at
  the first, whatever else is wrong, at the position in code points before it; an input holding
  them matches nothing; the message shows no octet of the pattern (`utf8_test.go`).
- **The expansion limit is 200,000 instructions, the accepting one included**, charged where each
  instruction and each copy is made, so that a refusal names the construct that crosses it. The
  count is the suite's README's, in The size of a pattern, and What is read before what. The
  suite's `limits` and `quantifiers` families and `TestTheProgramIsAtMostTheLimit`. The program has
  exactly the instructions charged (`compile` panics otherwise).
- **A copy of an atom is made by moving the first copy's instructions, never by walking the tree
  again**, and a copy of an atom that makes nothing adds nothing but the split of an optional one:
  making a program costs the tree and the instructions, never a quantity
  (`TestACopyOfNothingCostsTheQuantityNothing`, the suite's `(){2147483647}`). Optional copies are
  nested, so that the threads a match holds are few where the copies are many
  (`TestWorkIsLinearInTheInput`, `a{1,100000}`).
- **Matching is linear in the string**, at most twice the program at each code point
  (`TestWorkIsLinearInTheInput`, `TestPatternsAtTheLimitsMatchLongInputs`). The tests count the
  instructions visited, with `export_test.go`, and read no clock.
- **A match holds bounded memory**: its allocation does not grow with the string
  (`TestAMatchHoldsBoundedMemory`).
- **Recursion is bounded by the nesting limit of 1,000**, and the parser keeps its open groups on a
  list (`TestNothingIsRecursedDeeperThanTheNestingLimit`).
- **The source of categories is asked only while matching, once at most for a code point at a
  place, and never about a surrogate or a byte that is no UTF-8**
  (`TestASourceIsAskedOnlyWhileMatchingAndAboutCodePoints`,
  `TestAnInputThatIsNoUTF8IsNeverAskedAbout`).
  The suite's shared source fails a question outside a match (`TestHub`).
- **All 29 categories answer rightly, `Cn` included**: one category for every scalar value, the
  groups as `unicode` has them, and `Cn` the table `unicode.Cn`
  (`TestEveryCategoryAnswersRightlyByTheHost`, `TestTheHostCategoriesPartitionTheScalarValues`).
- **A source's answer that is no two-letter category other than `Cs` is a `*CategoryError`**,
  panicked by `Matches`, which has no error to return; the source's own panic is not caught
  (`TestABadAnswerIsACategoryError`, `TestASourceThatPanicsIsNotCaught`).
- **The zero value of each exported type is of use**, the zero `Regexp` is the empty pattern, and
  `Matches` on a nil `*Regexp` panics, as the standard library's does, so that an ignored error
  is seen (`TestZeroValues`, `TestAnIgnoredErrorIsSeenAsANilPanic`).
- **A `Regexp` and a `Parser` never change and are safe between goroutines**; the race detector runs
  in CI (`TestAMatchIsSafeBetweenGoroutines`, `TestAParsedPatternDoesNotChange`).
- **No dependency but ltr8-unicode-units, required at a released version with no `replace`, and no
  `regexp` in the library** (`TestNoDependencyAndNoRegexp`).
- **The README's examples are the example tests** (`TestReadmeExamplesAreRun`).

## Its design in Go

These are this port's own choices, in Go's idiom. A difference that changes an answer is the
hub's to record, in its `docs/differences.md`.

- The package is `iregex` and its type `Regexp`, so that `iregex.IRegex` does not stutter. A
  `Parser` made by `NewParser(ParserOptions{…})` is the Java's and the TypeScript's, and the zero
  `Parser` and the function `Parse` read under the defaults.
- A category source is `func(rune) string` answering the two-letter alias, as the TypeScript's
  does. The default is package `unicode`'s tables, `unicode.Cn` for `Cn`.
- A class's categories are read into one set of the 29 when the pattern is parsed, `\P` as the
  complement of `\p`, and a code point's category is found once at a place in the string, however
  many tests of a category are live there. A step then costs what the program's size bounds, and
  never the number of categories a class names
  (`TestAStepCostsTheProgramNotTheCategoriesItsClassesName`).
- A bad answer is a `*CategoryError`. Go has no exception and `Matches` answers a boolean, so
  `Matches` panics with the error, as the standard library panics where a caller breaks a
  function's contract. There is no second method that returns it: a method can be added later and
  not removed.
- A `MaxLength` of 0 is one not set, as in ltr8-number-go: options are a struct whose 0 is the
  default. The hub's suite refuses it, so two cases are held to this rule (`TestHub`).
- A length is the pattern's code points, by `units.LongerThanCodePoints` and
  `units.ShorterThanCodePoints` on the string: the Go has no read of a `[]byte`, so the `Bytes`
  forms are not used.
- A pattern or a string that is no UTF-8 is answered as the hub's README, A string that is no UTF-8,
  says.
- A `Regexp` cannot be compared with `==`, for it holds the source, a func, which makes the type
  not comparable (`TestARegexpIsNotComparable` holds it, whatever the field is that does so).
- The matcher is a Pike simulation of the program by sets of instructions, whose lists are the
  size of the program, with no path by bits for a small program.
