package iregex_test

import (
	"strconv"
	"strings"
	"testing"

	iregex "ltr8.io/iregex"
	units "ltr8.io/unicode-units"
)

// The costs the README states of the length, which `go test -run '^$' -bench Length` measures. No
// test reads a clock: these run only where asked for.

func BenchmarkLength(b *testing.B) {
	for _, w := range widths {
		for _, limit := range []int{1024, 8192} {
			pattern := strings.Repeat(w.unit, limit)
			parser := parserOf(b, 0, limit)
			name := w.name + "/" + strconv.Itoa(limit)
			b.Run("judged/"+name, func(b *testing.B) {
				b.SetBytes(int64(len(pattern)))
				for range b.N {
					units.LongerThanCodePoints(pattern, int64(limit))
				}
			})
			b.Run("parsed/"+name, func(b *testing.B) {
				b.ReportAllocs()
				for range b.N {
					if _, err := parser.Parse(pattern); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
	// Refused unread, and refused after a read of the band.
	for _, n := range []int{4*1024 + 1, 1025} {
		pattern := strings.Repeat("a", n)
		b.Run("refused/"+strconv.Itoa(n), func(b *testing.B) {
			for range b.N {
				if _, err := iregex.Parse(pattern); err == nil {
					b.Fatal("accepted")
				}
			}
		})
	}
}
