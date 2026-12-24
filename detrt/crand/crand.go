// Package rand (import path crand) replaces crypto/rand in rewritten code.
package rand

import (
	"io"
	"math/big"

	"raftsim/detrt"
)

type reader struct{}

func (reader) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = byte(detrt.Rand().Uint32())
	}
	return len(p), nil
}

var Reader io.Reader = reader{}

func Read(p []byte) (int, error) { return Reader.Read(p) }

func Int(_ io.Reader, limit *big.Int) (*big.Int, error) {
	if !limit.IsInt64() {
		return new(big.Int).SetUint64(detrt.Rand().Uint64N(limit.Uint64())), nil
	}
	return big.NewInt(detrt.Rand().Int64N(limit.Int64())), nil
}
