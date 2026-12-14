package iregex

// The tests of package iregex_test see the public surface alone, and these are the few places they
// look inside: the work a match does, the size of a program, and the host's categories.

// Work is the instructions a match visits, which the tests hold to the size of the input.
func Work(r *Regexp, s string) (bool, int64) {
	ok, work, _ := r.run(s)
	return ok, work
}

// ProgramSize is the instructions of the automaton.
func ProgramSize(r *Regexp) int {
	prog, _ := r.program()
	return len(prog.insts)
}

// Copies is the times a body was copied to make the program.
func Copies(r *Regexp) int64 {
	prog, _ := r.program()
	return prog.copies
}

// InHostCategory says whether the host's data puts r in the category or group a pattern may name.
func InHostCategory(r rune, name string) bool {
	id, _ := defaultCategory(r)
	return categoryMasks[name]&(1<<id) != 0
}

// MatchAfterGeneration is a match whose counter of generations stands at gen where it starts, and
// whose marks all hold stale, as those of a match that has run for 2^32 steps would.
func MatchAfterGeneration(r *Regexp, s string, gen, stale uint32) bool {
	prog, source := r.program()
	m := newMatcher(prog, source)
	m.gen = gen
	for i := range m.mark {
		m.mark[i] = stale
	}
	return m.run(s)
}
