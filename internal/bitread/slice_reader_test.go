package bitread

import (
	"bytes"
	"io"
	"math/rand"
	"testing"

	"github.com/stretchr/testify/assert"
)

// SliceReader must read exactly what BitReader reads, at every bit offset.
func TestSliceReader_MatchesBitReader(t *testing.T) {
	rng := rand.New(rand.NewSource(1)) //nolint:gosec

	for offset := 0; offset < 8; offset++ {
		for n := 0; n < 70; n++ {
			data := make([]byte, 128)
			rng.Read(data)

			want := NewSmallBitReader(bytes.NewReader(data))
			got := NewSliceReader(data)

			assert.Equal(t, want.ReadInt(offset), got.ReadInt(offset))
			assert.Equal(t, want.ReadUBitInt(), got.ReadUBitInt())
			assert.Equal(t, want.ReadVarInt32(), got.ReadVarInt32())

			out := make([]byte, n)
			got.ReadBytesInto(out)
			assert.Equal(t, want.ReadBytes(n), out)

			assert.Equal(t, want.ReadInt(32), got.ReadInt(32))
			assert.Equal(t, len(data)*8-want.ActualPosition(), got.RemainingBits())
		}
	}
}

func TestSliceReader_ReadsToTheLastBit(t *testing.T) {
	r := NewSliceReader([]byte{0xff, 0x01, 0x80})
	assert.Equal(t, uint(0x7), r.ReadInt(3))

	out := make([]byte, 2)
	r.ReadBytesInto(out)
	assert.Equal(t, []byte{0x3f, 0x00}, out)

	assert.Equal(t, uint(0x10), r.ReadInt(5))
	assert.Zero(t, r.RemainingBits())
}

func TestSliceReader_PastTheEndPanics(t *testing.T) {
	r := NewSliceReader([]byte{1, 2})
	r.ReadInt(1)

	assert.PanicsWithValue(t, io.ErrUnexpectedEOF, func() { r.ReadBytesInto(make([]byte, 2)) })
	assert.PanicsWithValue(t, io.ErrUnexpectedEOF, func() { r.ReadInt(16) })
}
