package sendtablescs2

// maxFieldElements is more than any CS2 array or vector holds. A damaged demo asks for billions,
// and running out of memory ends the process instead of failing the parse.
const maxFieldElements = 1 << 16

type fieldState struct {
	state []any
}

func newFieldState() *fieldState {
	return &fieldState{
		state: make([]any, 8, 16),
	}
}

func (s *fieldState) get(fp *fieldPath) any {
	x := s
	z := 0

	for i := 0; i <= fp.last; i++ {
		z = fp.path[i]
		if len(x.state) < z+1 {
			return nil
		}
		if i == fp.last {
			return x.state[z]
		}
		if _, ok := x.state[z].(*fieldState); !ok {
			return nil
		}
		x = x.state[z].(*fieldState)
	}

	return nil
}

func (s *fieldState) set(fp *fieldPath, v any) {
	x := s

	for i := 0; i < fp.last; i++ {
		slot := x.slot(fp.path[i])

		next, ok := (*slot).(*fieldState)
		if !ok {
			next = newFieldState()
			*slot = next
		}

		x = next
	}

	slot := x.slot(fp.path[fp.last])
	if _, ok := (*slot).(*fieldState); !ok {
		*slot = v
	}
}

// slot returns a pointer to the value at index z, which is only valid until the state grows.
func (s *fieldState) slot(z int) *any {
	if z >= len(s.state) {
		s.grow(z)
	}

	return &s.state[z]
}

func (s *fieldState) grow(z int) {
	if z >= maxFieldElements {
		_panicf("invalid field index %d", z)
	}

	if z+2 > cap(s.state) {
		newSlice := make([]any, z+1, max(z+2, len(s.state)*2))
		copy(newSlice, s.state)
		s.state = newSlice
	} else {
		// Re-slice to update the length without allocating new memory
		s.state = s.state[:z+1]
	}
}

func max(a, b int) int { //nolint:revive
	if a > b {
		return a
	}

	return b
}
