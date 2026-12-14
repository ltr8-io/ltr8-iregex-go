package iregex

import (
	"strings"
	"unicode/utf8"
)

// An elem is one code point of a pattern, or one byte of it that is no UTF-8. Each counts as one
// where a message cuts a long pattern and where a position counts.
type elem struct {
	r   rune
	bad bool // r is then the byte
}

type decoded struct {
	elems []elem
	more  bool // The text goes on past the limit asked for.
}

// decode reads at most limit elements, or all of s where limit is negative.
func decode(s string, limit int) decoded {
	var d decoded
	for i := 0; i < len(s); {
		if limit >= 0 && len(d.elems) == limit {
			d.more = true
			break
		}
		r, w := utf8.DecodeRuneInString(s[i:])
		d.elems = append(d.elems, elem{r: r, bad: r == utf8.RuneError && w == 1})
		if d.elems[len(d.elems)-1].bad {
			d.elems[len(d.elems)-1].r = rune(s[i])
		}
		i += w
	}
	return d
}

const hexDigits = "0123456789ABCDEF"

func upperHex(v uint32, width int) string {
	var buf [8]byte
	n := len(buf)
	for ; v != 0 || n > len(buf)-width; v >>= 4 {
		n--
		buf[n] = hexDigits[v&15]
	}
	return string(buf[n:])
}

// A control character, a line separator and a bidirectional control are written as an escape, so
// that a pattern cannot break, forge or reorder a line of a log.
func needsEscape(r rune) bool {
	switch {
	case r < 0x20, 0x7f <= r && r <= 0x9f:
		return true
	case r == 0x2028, r == 0x2029, r == 0x061c, r == 0x200e, r == 0x200f:
		return true
	case 0x202a <= r && r <= 0x202e, 0x2066 <= r && r <= 0x2069:
		return true
	}
	return false
}

func writeElem(b *strings.Builder, e elem) {
	switch {
	case e.bad:
		b.WriteString(`\x`)
		b.WriteString(upperHex(uint32(e.r), 2))
	case needsEscape(e.r):
		b.WriteString(`\u`)
		b.WriteString(upperHex(uint32(e.r), 4))
	default:
		b.WriteRune(e.r)
	}
}

// showRune is a code point as a description quotes it.
func showRune(r rune) string {
	var b strings.Builder
	writeElem(&b, elem{r: r})
	return b.String()
}

const shownLength = 64

// showWindow writes the pattern whole where it is at most 64 elements, and otherwise the 64 from
// max(0, min(position-32, length-64)), with "..." where the pattern goes on. more says that elems
// is a prefix of a longer pattern whose length is not known: only a view from the start is asked.
func showWindow(b *strings.Builder, elems []elem, position int, more bool) {
	start, end := 0, len(elems)
	if len(elems) > shownLength {
		start = max(0, min(position-shownLength/2, len(elems)-shownLength))
		end = start + shownLength
	}
	if start > 0 {
		b.WriteString("...")
	}
	for _, e := range elems[start:end] {
		writeElem(b, e)
	}
	if end < len(elems) || more {
		b.WriteString("...")
	}
}
