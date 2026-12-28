package profile

// Match is a search: which stacks have a function that matches it.
type Match struct {
	Stacks []bool // for each StackID
}

// Stack reports whether a stack matches. With no search, a nil m, every
// stack does, one with no frames too. Under a search NoStack never does.
func (m *Match) Stack(s StackID) bool {
	if m == nil {
		return true
	}
	return s != NoStack && m.Stacks[s]
}
