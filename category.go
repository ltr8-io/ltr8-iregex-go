package iregex

import "unicode"

// A GeneralCategorySource answers the General_Category of a code point as its two-letter alias:
// "Lu", "Nd", "Cn" and so on, those of [Categories]. It is asked only while a pattern is matched,
// when a \p{..} or \P{..}, alone or in a class, is tested against a code point of the input, and
// never about a surrogate. It must be pure, answer for every Unicode scalar value, and be safe to
// call from every goroutine a [Regexp] that uses it is shared by.
//
// An answer that is no two-letter category, "Cs" and the one-letter groups among them, is a
// [*CategoryError].
type GeneralCategorySource func(r rune) string

// Categories lists the 29 two-letter general categories a source may answer, in the order of the
// hub's shared source.
func Categories() []string {
	out := make([]string, len(categoryNames))
	copy(out, categoryNames[:])
	return out
}

var categoryNames = [29]string{"Lu", "Ll", "Lt", "Lm", "Lo", "Mn", "Mc", "Me", "Nd", "Nl", "No",
	"Pc", "Pd", "Ps", "Pe", "Pi", "Pf", "Po", "Zs", "Zl", "Zp", "Sm", "Sc", "Sk", "So", "Cc", "Cf",
	"Cn", "Co"}

const cn = 27 // The index of "Cn", which no table of package unicode holds.

// The tables of package unicode for the categories, indexed as categoryNames. Cn has none: it is
// what no other holds.
var categoryTables = [29]*unicode.RangeTable{unicode.Lu, unicode.Ll, unicode.Lt, unicode.Lm,
	unicode.Lo, unicode.Mn, unicode.Mc, unicode.Me, unicode.Nd, unicode.Nl, unicode.No, unicode.Pc,
	unicode.Pd, unicode.Ps, unicode.Pe, unicode.Pi, unicode.Pf, unicode.Po, unicode.Zs, unicode.Zl,
	unicode.Zp, unicode.Sm, unicode.Sc, unicode.Sk, unicode.So, unicode.Cc, unicode.Cf, nil,
	unicode.Co}

// categoryMasks maps each of the 36 names a pattern may use to the set of categories it covers,
// one bit for each of categoryNames. It is never written after init.
var categoryMasks = func() map[string]uint32 {
	m := map[string]uint32{}
	groups := map[byte]uint32{}
	for i, name := range categoryNames {
		m[name] = 1 << i
		groups[name[0]] |= 1 << i
	}
	for letter, mask := range groups {
		m[string(letter)] = mask
	}
	return m
}()

// categoryIDs maps an alias a source answers to its index.
var categoryIDs = func() map[string]int {
	m := map[string]int{}
	for i, name := range categoryNames {
		m[name] = i
	}
	return m
}()

// inDefault says whether the host's Unicode data puts r in any of the categories of mask.
func inDefault(r rune, mask uint32) bool {
	for i := range categoryTables {
		if mask&(1<<i) == 0 || i == cn {
			continue
		}
		if unicode.Is(categoryTables[i], r) {
			return true
		}
	}
	if mask&(1<<cn) == 0 {
		return false
	}
	// Cn is what no table holds. A surrogate is Cs, and is never asked.
	for i, table := range categoryTables {
		if i != cn && unicode.Is(table, r) {
			return false
		}
	}
	return true
}
