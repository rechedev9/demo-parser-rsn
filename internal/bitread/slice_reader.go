package bitread

import (
	"encoding/binary"
	"io"
)

// SliceReader reads bits from a byte slice that is fully in memory.
// Unlike BitReader it has no buffer to refill, so unaligned byte runs are copied 8 bytes at a time.
// Reading past the end panics with io.ErrUnexpectedEOF, same as BitReader.
type SliceReader struct {
	buf []byte
	pos int // in bits
}

// NewSliceReader returns a SliceReader for buf, which must not change while the reader is in use.
func NewSliceReader(buf []byte) SliceReader {
	return SliceReader{buf: buf}
}

// RemainingBits returns the number of unread bits.
func (r *SliceReader) RemainingBits() int {
	return len(r.buf)<<3 - r.pos
}

// ReadInt reads the next n bits as an unsigned int.
// Undefined for n > 32.
func (r *SliceReader) ReadInt(n int) uint {
	if n > r.RemainingBits() {
		panic(io.ErrUnexpectedEOF)
	}

	var val uint64

	rest := r.buf[r.pos>>3:]
	if len(rest) >= 8 {
		val = binary.LittleEndian.Uint64(rest)
	} else {
		for i, b := range rest {
			val |= uint64(b) << (i << 3)
		}
	}

	res := val >> (r.pos & 7) & (1<<n - 1)
	r.pos += n

	return uint(res)
}

// ReadVarInt32 reads a variable size unsigned int (max 32-bit).
func (r *SliceReader) ReadVarInt32() uint32 {
	var res uint32

	for count := 0; count != maxVarInt32Bytes; count++ {
		b := uint32(r.ReadInt(8)) //nolint:gosec // 8 bits
		res |= (b & 0x7f) << (7 * count)

		if b&0x80 == 0 {
			break
		}
	}

	return res
}

// ReadUBitInt reads a uint of 4, 8, 12 or 32 bits, see BitReader.ReadUBitInt().
func (r *SliceReader) ReadUBitInt() uint {
	res := r.ReadInt(6)

	switch res & (16 | 32) {
	case 16:
		res = (res & 15) | (r.ReadInt(4) << 4)
	case 32:
		res = (res & 15) | (r.ReadInt(8) << 4)
	case 48:
		res = (res & 15) | (r.ReadInt(32-4) << 4)
	}

	return res
}

// ReadBytesInto fills out with the next len(out) bytes.
func (r *SliceReader) ReadBytesInto(out []byte) {
	n := len(out)
	if n > r.RemainingBits()>>3 {
		panic(io.ErrUnexpectedEOF)
	}

	src := r.buf[r.pos>>3:]
	shift := r.pos & 7
	r.pos += n << 3

	if shift == 0 {
		copy(out, src)
		return
	}

	i := 0
	for ; i+8 <= n && i+8 < len(src); i += 8 {
		v := binary.LittleEndian.Uint64(src[i:])>>shift | uint64(src[i+8])<<(64-shift)
		binary.LittleEndian.PutUint64(out[i:], v)
	}

	// The remaining bits check above guarantees src[n], because the last byte is unaligned.
	for ; i < n; i++ {
		out[i] = src[i]>>shift | src[i+1]<<(8-shift)
	}
}
