# Changelog

What each version of `ltr8.io/iregex` changed. The versions are the project's,
the same in every port.

## Unreleased

- Added: I-Regexp, RFC 9485, for Go. `iregex.Parse` reads a pattern against the RFC's grammar and
  `Regexp.Matches` tests whether a whole string is in its language, in time linear in the string,
  with no backtracking. A pattern is at most 1,024 bytes of UTF-8 by default, and a `Parser`
  raises that to 8,192. A pattern is refused with a `*SyntaxError` or a `*ConstraintError`, whose
  position, description and message are the project's.
- Added: a source of general categories, `GeneralCategorySource`, for `\p{..}` and `\P{..}`. The
  default is package unicode's, so the Unicode version is the Go's: 15.0 on Go 1.26 and 17.0 on Go
  1.27.
- A string that is no UTF-8 matches nothing, and a pattern that is none is refused at its first bad
  byte.
- A pattern's length counts code points, and not the octets of its UTF-8, with the figures
  unchanged: 1,024 by default, 8,192 at most, and a `MinLength` of 0. A pattern of 1,024 code points
  is within the default whatever their width, and so is one of up to 4,096 octets. A pattern's
  octets that are no UTF-8 count one for each maximal subpart (Unicode, section 3.9), where each
  byte counted one. The descriptions of a `*ConstraintError` say "in code points" where they said
  "in UTF-8 bytes". A message that cuts a long pattern counts a maximal subpart as one code point
  too.
- The package depends on ltr8-unicode-units-go (`ltr8.io/unicode-units`), for the length and for
  the maximal subparts, and on nothing else. Until it is released it is fetched from its
  repository, with `GOPRIVATE=github.com/ltr8-io/*,ltr8.io/*`.
