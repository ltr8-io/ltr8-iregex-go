# Changelog

What each version of `ltr8.io/iregex` changed. Its `MAJOR.MINOR` is the project's, the same in every
port; its patch is this port's own.

## Unreleased

- Added: `*LimitError`, the refusal of a pattern past a limit no option moves: an expansion to more
  than 200,000 instructions, groups nested more than 1,000 deep, and a quantifier's count past 2^31
  - 1. It holds the `Limit` (`LimitExpansion`, `LimitNesting`, `LimitQuantity`), its `Bound` as an
  `int64`, and the `Description` and `Position` of a syntax error. The three were a `*SyntaxError`.
  A caller that switches over the kinds of refusal keeps a default arm. (`Refs
  ltr8-io/ltr8-iregex#38`)
- Added: `ParserError`, an interface that `*SyntaxError`, `*ConstraintError` and `*LimitError` alone
  implement, the target of `errors.As` for any, and `ConstraintError.Bound`, the `MinLength` or
  `MaxLength` that a pattern was held to, in code points. The conformance suite is pinned to the
  hub's `main` of 2026-12-16, whose README lists the three limits. (`Refs ltr8-io/ltr8-iregex#38`)
- Added: I-Regexp, RFC 9485, for Go. `iregex.Parse` reads a pattern against the RFC's grammar and
  `Regexp.Matches` tests whether a whole string is in its language, in time linear in the string,
  with no backtracking. A pattern is at most 1,024 code points by default, and a `Parser`
  raises that to 8,192. A pattern is refused with a `*SyntaxError` or a `*ConstraintError`, whose
  position, description and message are the project's.
- Added: a source of general categories, `GeneralCategorySource`, for `\p{..}` and `\P{..}`. The
  default is package unicode's, so the Unicode version is the Go's: 15.0 on Go 1.26 and 17.0 on Go
  1.27.
- A string that is no UTF-8 matches nothing, and a pattern that is none is refused at its first
  maximal subpart of octets that are none, at the position counted in code points before it.
- A pattern's length counts code points, and not the octets of its UTF-8, with the figures
  unchanged: 1,024 by default, 8,192 at most, and a `MinLength` of 0. A pattern of 1,024 code points
  is within the default whatever their width, and one of 1,025 ASCII octets is refused. A pattern's
  octets that are no UTF-8 count one for each maximal subpart (Unicode, section 3.9), where each
  byte counted one. The descriptions of a `*ConstraintError` say "in code points" where they said
  "in UTF-8 bytes".
- A refusal holds nothing of the pattern ([#31](https://github.com/ltr8-io/ltr8-iregex/issues/31)).
  `(*SyntaxError).Error()` is the description and the position, as in `invalid I-Regexp escape (at
  position 0)`, and `(*ConstraintError).Error()` is its description alone. `SyntaxError.Pattern` and
  `ConstraintError.Pattern` do not exist. A description names the kind of fault and no character, so
  the hub's set is used: `unexpected closing parenthesis`, `expected a closing parenthesis`,
  `expected an opening brace`, `expected a closing brace`, `trailing backslash`, `trailing
  backslash in character class`, `unexpected character where an atom was expected`, `invalid
  character inside a character class`, `invalid I-Regexp escape`, `invalid I-Regexp Unicode
  category`, `character range is out of order` and `quantifier bounds are out of order`. A caller
  that shows the pattern with the refusal quotes it itself, with `units.Quote`.
- The message of a `*CategoryError` escapes the source's answer by the units library's set, as every
  port's quotation does, where it wrote its own escapes: a byte that is no UTF-8 shows as U+FFFD
  where it showed as `\xNN`, and the code point is named by `units.CodePointName`.
- The package depends on ltr8-unicode-units-go (`ltr8.io/unicode-units`, `v1.0.0`), for the length,
  the first octet that is no UTF-8 and the name of a code point, and on nothing else. It is fetched
  from its repository, with `GOPRIVATE=github.com/ltr8-io/*,ltr8.io/*`.
