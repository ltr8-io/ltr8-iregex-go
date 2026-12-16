// Package iregex parses a pattern of I-Regexp, RFC 9485, and matches whole strings against it in
// time linear in the string.
//
// I-Regexp is a small dialect: literals, ".", character classes, Unicode general categories,
// groups, alternation and quantifiers. It has no captures, back-references, lookaround or
// anchors, so every pattern is a regular language. A pattern is compiled to an automaton and
// matched with no backtracking. The package never uses package regexp.
//
// A pattern is at most 1,024 bytes of UTF-8 by default, and a [Parser] may raise that to 8,192.
// Parse refuses a pattern with a [*SyntaxError], a [*ConstraintError] or a [*LimitError], each a
// [ParserError]; no pattern panics.
//
// This is the Go port of ltr8-iregex, a library that refuses and matches alike in several
// languages: https://github.com/ltr8-io/ltr8-iregex.
package iregex
