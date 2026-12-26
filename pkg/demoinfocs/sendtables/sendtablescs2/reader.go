package sendtablescs2

import (
	"encoding/binary"
	"math"
	"sync"
)

// f32CacheEntry caches a pre-boxed interface{} for a given float32 bit pattern.
type f32CacheEntry struct {
	bits  uint32
	boxed interface{}
}

// reader performs read operations against a buffer
type reader struct {
	buf    []byte
	pos    uint   // in bits
	strBuf []byte // reusable buffer for readString
	// f32Cache is a direct-mapped cache of pre-boxed float32 interface{} values.
	// Indexed by (bits & f32CacheMask); same bits == same float32 value so reuse is safe.
	// Retained across pool reuse to maximise hit rate; no reset needed on newReader.
	f32Cache [512]f32CacheEntry
}

const f32CacheMask = uint32(512 - 1) // must match f32Cache array size

// cachedFloat32 returns a pre-boxed interface{} for the given float32 bit pattern,
// allocating and caching on miss. Zero is handled by the caller where possible.
func (r *reader) cachedFloat32(bits uint32) interface{} {
	// Mix high bits (exponent+sign) into the index to reduce collisions for
	// clusters of similar values (e.g., nearby positions, velocities).
	idx := (bits ^ (bits >> 16)) & f32CacheMask
	e := &r.f32Cache[idx]
	if e.bits == bits && e.boxed != nil {
		return e.boxed
	}
	v := interface{}(math.Float32frombits(bits))
	e.bits = bits
	e.boxed = v
	return v
}

var readerPool = sync.Pool{
	New: func() any { return &reader{} },
}

// newReader returns a reader for buf, reusing pooled instances where possible.
func newReader(buf []byte) *reader {
	r := readerPool.Get().(*reader)
	r.buf = buf
	r.pos = 0
	// strBuf is intentionally kept to reuse its backing array
	return r
}

// release returns the reader to the pool for reuse.
func (r *reader) release() {
	r.buf = nil
	readerPool.Put(r)
}

// remBytes calculates the number of unread bytes in the buffer
func (r *reader) remBytes() uint32 {
	return uint32(uint(len(r.buf)) - (r.pos+7)>>3) //nolint:gosec
}

// remBits calculates the number of unread bits in the buffer
func (r *reader) remBits() uint {
	return uint(len(r.buf))<<3 - r.pos
}

// The panic is in a separate noinline function to keep the hot paths small.
//
//go:noinline
func (r *reader) insufficientBufferPanic() {
	_panicf("reader: insufficient buffer (bit %d of %d)", r.pos, len(r.buf)<<3)
}

// peek returns at least the next 57 bits without consuming them.
// Bits past the end of the buffer are 0, compare with remBits() before using them.
func (r *reader) peek() uint64 {
	i := r.pos >> 3
	if i+8 <= uint(len(r.buf)) {
		return binary.LittleEndian.Uint64(r.buf[i:i+8]) >> (r.pos & 7)
	}

	return r.peekEnd()
}

//go:noinline
func (r *reader) peekEnd() uint64 {
	var x uint64
	for i, b := range r.buf[r.pos>>3:] {
		x |= uint64(b) << (i << 3)
	}

	return x >> (r.pos & 7)
}

// readBits returns the uint32 value for the given number of sequential bits
func (r *reader) readBits(n uint32) uint32 {
	x := r.peek() & (1<<n - 1)

	if uint(n) > r.remBits() {
		r.insufficientBufferPanic()
	}

	r.pos += uint(n)

	return uint32(x) //nolint:gosec
}

// readByte reads a single byte
func (r *reader) readByte() byte {
	return byte(r.readBits(8)) //nolint:gosec
}

// readBytes reads the given number of bytes
func (r *reader) readBytes(n uint32) []byte {
	// Fast path if we're byte aligned
	if r.pos&7 == 0 {
		if uint(n)<<3 > r.remBits() {
			r.insufficientBufferPanic()
		}

		start := r.pos >> 3
		r.pos += uint(n) << 3

		return r.buf[start : start+uint(n)]
	}

	buf := make([]byte, n)

	for i := uint32(0); i < n; i++ {
		buf[i] = byte(r.readBits(8))
	}

	return buf
}

// readLeUint32 reads an little-endian uint32
func (r *reader) readLeUint32() uint32 {
	return r.readBits(32)
}

// readLeUint64 reads a little-endian uint64
func (r *reader) readLeUint64() uint64 {
	return binary.LittleEndian.Uint64(r.readBytes(8))
}

// readVarUint64 reads an unsigned 32-bit varint
func (r *reader) readVarUint32() uint32 {
	bits := r.peek()         // the longest one has 40 bits
	x := uint32(bits & 0x7F) //nolint:gosec
	n := uint(8)

	for bits&0x80 != 0 && n < 40 {
		bits >>= 8
		x |= uint32(bits&0x7F) << (n / 8 * 7) //nolint:gosec
		n += 8
	}

	if n > r.remBits() {
		r.insufficientBufferPanic()
	}

	r.pos += n

	return x
}

// readVarInt64 reads a signed 32-bit varint
func (r *reader) readVarInt32() int32 {
	ux := r.readVarUint32()
	x := int32(ux >> 1) //nolint:gosec
	if ux&1 != 0 {
		x = ^x
	}
	return x
}

// readVarUint64 reads an unsigned 64-bit varint
func (r *reader) readVarUint64() uint64 {
	var x, s uint64
	for i := 0; ; i++ {
		b := r.readByte()
		if b < 0x80 {
			if i > 9 || i == 9 && b > 1 {
				_panicf("read overflow: varint overflows uint64")
			}
			return x | uint64(b)<<s
		}
		x |= uint64(b&0x7f) << s
		s += 7
	}
}

// readBoolean reads and interprets a single bit as true or false.
func (r *reader) readBoolean() bool {
	i := r.pos >> 3
	if i >= uint(len(r.buf)) {
		r.insufficientBufferPanic()
	}
	b := r.buf[i]>>(r.pos&7)&1 == 1
	r.pos++
	return b
}

// readUBitVar reads a variable length uint32 with encoding in last to bits of 6 bit group
func (r *reader) readUBitVar() uint32 {
	ret := r.readBits(6)

	switch ret & 0x30 {
	case 16:
		ret = (ret & 15) | (r.readBits(4) << 4)

	case 32:
		ret = (ret & 15) | (r.readBits(8) << 4)

	case 48:
		ret = (ret & 15) | (r.readBits(28) << 4)
	}

	return ret
}

// readUBitVarFP reads a variable length uint32 encoded using fieldpath encoding
func (r *reader) readUBitVarFP() uint32 {
	if r.readBoolean() {
		return r.readBits(2)
	}
	if r.readBoolean() {
		return r.readBits(4)
	}
	if r.readBoolean() {
		return r.readBits(10)
	}
	if r.readBoolean() {
		return r.readBits(17)
	}
	return r.readBits(31)
}

func (r *reader) readUBitVarFieldPath() int {
	return int(r.readUBitVarFP())
}

// readString reads a null terminated string
func (r *reader) readString() string {
	r.strBuf = r.strBuf[:0]
	for {
		b := r.readByte()
		if b == 0 {
			break
		}
		r.strBuf = append(r.strBuf, b)
	}

	return string(r.strBuf)
}

// readCoord reads a coord as a float32
func (r *reader) readCoord() float32 {
	value := float32(0.0)

	intval := r.readBits(1)
	fractval := r.readBits(1)
	signbit := false

	if intval != 0 || fractval != 0 {
		signbit = r.readBoolean()

		if intval != 0 {
			intval = r.readBits(14) + 1
		}

		if fractval != 0 {
			fractval = r.readBits(5)
		}

		value = float32(intval) + float32(fractval)*(1.0/(1<<5))

		// Fixup the sign if negative.
		if signbit {
			value = -value
		}
	}

	return value
}

// readAngle reads a bit angle of the given size
func (r *reader) readAngle(n uint32) float32 {
	return float32(r.readBits(n)) * float32(360.0) / float32(int(1<<n))
}

// readNormal reads a normalized float vector
func (r *reader) readNormal() float32 {
	isNeg := r.readBoolean()
	len := r.readBits(11) //nolint:revive
	ret := float32(len) * float32(1.0/(float32(1<<11)-1.0))

	if isNeg {
		return -ret
	} else { //nolint:revive
		return ret
	}
}

// read3BitNormal reads a normalized float vector
func (r *reader) read3BitNormal() [3]float32 {
	var ret [3]float32

	hasX := r.readBoolean()
	hasY := r.readBoolean()

	if hasX {
		ret[0] = r.readNormal()
	}

	if hasY {
		ret[1] = r.readNormal()
	}

	negZ := r.readBoolean()
	prodsum := ret[0]*ret[0] + ret[1]*ret[1]

	if prodsum < 1.0 {
		ret[2] = float32(math.Sqrt(float64(1.0 - prodsum)))
	} else {
		ret[2] = 0.0
	}

	if negZ {
		ret[2] = -ret[2]
	}

	return ret
}
