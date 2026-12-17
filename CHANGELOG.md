# Changelog

What each version of `ltr8.io/iregex` changed. Its `MAJOR.MINOR` is the project's, the same in every
port; its patch is this port's own.

## 1.1.0 - 2026-12-17

The first release of this port, which joins the project at 1.1.0. It reads I-Regexp, RFC 9485, and
matches a string against a pattern in time linear in the string, with no backtracking. The module
requires `ltr8.io/unicode-units` v1.0.1, of the ltr8 family, and nothing else.

- **Parse and match.** `iregex.Parse` reads a pattern against the RFC's grammar, and
  `Regexp.Matches` tests whether a whole string is in its language. A pattern is at most 1,024
  code points by default, and a `Parser` raises that to 8,192; its `MinLength` is 0 by default.
  A code point counts one whatever its width, and each maximal subpart of octets that are no UTF-8
  counts one (Unicode, section 3.9).
- **Categories.** `GeneralCategorySource` answers the general category for `\p{..}` and `\P{..}`.
  The default is package unicode's, so the Unicode version is the Go's: 15.0 on Go 1.26 and 17.0 on
  Go 1.27. The message of a `*CategoryError` escapes the source's answer by the units library's
  set, and names a code point by `units.CodePointName`.
- **Text that is no UTF-8.** A string that is no UTF-8 matches nothing. A pattern that is none is
  refused at its first maximal subpart of octets that are none, at the position counted in code
  points before it.
- **The refusals** are a `ParserError`, an interface that `*SyntaxError`, `*ConstraintError` and
  `*LimitError` alone implement, the target of `errors.As`. A later version may add a kind, so a
  switch over it has a `default`.
- **Limits that no option moves.** A `*LimitError` is a pattern past a limit: an expansion to more
  than 200,000 instructions, groups nested more than 1,000 deep, or a quantifier's count past
  2^31 - 1. It holds the `Limit` (`LimitExpansion`, `LimitNesting`, `LimitQuantity`), its `Bound`
  as an `int64`, and the `Description` and `Position` of a syntax error.
- **Constraints.** A `*ConstraintError` holds the `Bound`, the `MinLength` or `MaxLength` that the
  pattern was held to, in code points, and its descriptions say "in code points".
- **A refusal holds nothing of the pattern**
  ([#31](https://github.com/ltr8-io/ltr8-iregex/issues/31)). `(*SyntaxError).Error()` is the
  description and the position, as in `invalid I-Regexp escape (at position 0)`, and
  `(*ConstraintError).Error()` is its description alone. Neither error has a `Pattern` field. A
  description names the kind of fault and no character, so the hub's set is used: `unexpected
  closing parenthesis`, `expected a closing parenthesis`, `expected an opening brace`, `expected a
  closing brace`, `trailing backslash`, `trailing backslash in character class`, `unexpected
  character where an atom was expected`, `invalid character inside a character class`, `invalid
  I-Regexp escape`, `invalid I-Regexp Unicode category`, `character range is out of order` and
  `quantifier bounds are out of order`. A caller that shows the pattern with the refusal quotes it
  itself, with `units.Quote`.

The conformance suite is read at the hub's v1.1.0
([#38](https://github.com/ltr8-io/ltr8-iregex/issues/38)).
