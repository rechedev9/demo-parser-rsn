package sendtablescs2

import (
	"math/rand"
	"testing"

	"github.com/stretchr/testify/assert"
)

// The lookup table must decode the same operations as the tree, up to the last bit of the data.
func TestReadFieldPathOp_MatchesTree(t *testing.T) {
	rng := rand.New(rand.NewSource(1)) //nolint:gosec

	for size := 1; size < 40; size++ {
		data := make([]byte, size)
		rng.Read(data)

		got := newReader(data)
		bit := 0

		for {
			node := fpHuffNodes[0]
			for node.left >= 0 && bit < size*8 {
				if data[bit/8]>>(bit%8)&1 == 1 {
					node = fpHuffNodes[node.right]
				} else {
					node = fpHuffNodes[node.left]
				}
				bit++
			}

			if node.left >= 0 {
				assert.Panics(t, func() { readFieldPathOp(got) })
				break
			}

			assert.Equal(t, int(node.value), readFieldPathOp(got))
			got.unreadWholeBytes()
			assert.Equal(t, bit, int(got.pos*8-got.bitCount))
			assert.Less(t, got.bitCount, uint32(8))
		}

		got.release()
	}
}
