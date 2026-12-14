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

// InHostCategory says whether the host's data puts r in the category or group a pattern may name.
func InHostCategory(r rune, name string) bool {
	return inDefault(r, categoryMasks[name])
}
