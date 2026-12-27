package demoinfocs

import (
	"bytes"
	"encoding/binary"
	"testing"

	"github.com/golang/snappy"
	"github.com/stretchr/testify/assert"
)

func TestDecodeSnappy(t *testing.T) {
	plain := bytes.Repeat([]byte{'a'}, 1<<20)

	got, err := decodeSnappy(nil, snappy.Encode(nil, plain))
	assert.NoError(t, err)
	assert.Equal(t, plain, got)

	_, err = decodeSnappy(nil, append(binary.AppendUvarint(nil, 1<<32-1), 0, 'a'))
	assert.ErrorIs(t, err, snappy.ErrCorrupt)
}
