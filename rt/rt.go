// Package rt is what the harness needs from its runtime. It has two builds:
// the deterministic scheduler (tag sim) and the ordinary Go scheduler inside a
// testing/synctest bubble (tag native).
package rt

import (
	"math/rand/v2"
	"time"
)

// Rand is a seeded generator.
type Rand = rand.Rand

// NewRand returns the generator for one independent stream of a seed.
func NewRand(seed, stream uint64) *Rand { return rand.New(rand.NewPCG(seed, stream)) }

// Options configure one run.
type Options struct {
	Seed        uint64
	SwitchEvery float64
	StallEvery  float64
	StallMax    time.Duration
	SlowEvery   float64
	SlowPause   time.Duration
	SlowFor     time.Duration
	Trace       func(string)
	OnPanic     func(group int, value any, stack string)
}

// Result describes one finished run.
type Result struct {
	Hash    uint64
	Steps   uint64
	Virtual time.Duration
	Stuck   bool
}
