package sendtablescs2

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestFieldState_RefusesAnIndexNoArrayReaches(t *testing.T) {
	s := newFieldState()

	s.set(&fieldPath{path: [7]int{maxFieldElements - 1}}, 1)
	assert.Equal(t, 1, s.get(&fieldPath{path: [7]int{maxFieldElements - 1}}))
	assert.Panics(t, func() { s.set(&fieldPath{path: [7]int{maxFieldElements}}, 1) })
	assert.Panics(t, func() { s.set(&fieldPath{path: [7]int{0, 1 << 40}, last: 1}, 1) })
}
