// Package rand replaces the global functions of math/rand in rewritten code.
package rand

import "raftsim/detrt"

func Seed(int64)                      {}
func Int() int                        { return detrt.Rand().Int() }
func Intn(n int) int                  { return detrt.Rand().IntN(n) }
func Int63() int64                    { return detrt.Rand().Int64() }
func Int63n(n int64) int64            { return detrt.Rand().Int64N(n) }
func Int31n(n int32) int32            { return detrt.Rand().Int32N(n) }
func Uint32() uint32                  { return detrt.Rand().Uint32() }
func Uint64() uint64                  { return detrt.Rand().Uint64() }
func Float64() float64                { return detrt.Rand().Float64() }
func Perm(n int) []int                { return detrt.Rand().Perm(n) }
func Shuffle(n int, f func(i, j int)) { detrt.Rand().Shuffle(n, f) }
