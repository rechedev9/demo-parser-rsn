package sendtablescs2

import (
	"math/rand"
	"testing"

	"github.com/stretchr/testify/assert"
)

// Every read must give the same bits as reading them one at a time, and panic at the end of the data.
func TestReader_MatchesSingleBits(t *testing.T) {
	rng := rand.New(rand.NewSource(1)) //nolint:gosec

	for round := 0; round < 2000; round++ {
		data := make([]byte, 1+rng.Intn(30))
		rng.Read(data)

		r := newReader(data)
		bit := uint32(0)
		size := uint32(len(data)) * 8 //nolint:gosec

		bits := func(n uint32) (x uint32) {
			for i := uint32(0); i < n; i++ {
				x |= uint32(data[bit/8]>>(bit%8)&1) << i
				bit++
			}

			return x
		}

		for {
			n := uint32(rng.Intn(33)) //nolint:gosec
			if bit+n > size {
				assert.Panics(t, func() { r.readBits(n) })
				break
			}

			assert.Equal(t, bits(n), r.readBits(n))

			if bit < size {
				assert.Equal(t, bits(1) == 1, r.readBoolean())
			}

			assert.Equal(t, (size-bit)/8, r.remBytes())
		}

		r.release()
	}
}

func TestReader_ReadVarUint32(t *testing.T) {
	tests := []struct {
		in   []byte
		want uint32
		left uint32
	}{
		{in: []byte{0x05, 0xFF}, want: 5, left: 1},
		{in: []byte{0xAC, 0x02}, want: 300},
		{in: []byte{0xFF, 0xFF, 0xFF, 0xFF, 0x0F}, want: 0xFFFFFFFF},
		{in: []byte{0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0x01}, want: 0xFFFFFFFF, left: 1}, // never longer than 5 bytes
	}

	for _, tc := range tests {
		r := newReader(tc.in)
		assert.Equal(t, tc.want, r.readVarUint32())
		assert.Equal(t, tc.left, r.remBytes())
	}

	assert.Panics(t, func() { newReader([]byte{0x80}).readVarUint32() })
	assert.Panics(t, func() { newReader(nil).readBoolean() })
}
