// Package atomic replaces sync/atomic in rewritten code. Each operation is a
// scheduling point, so races between plain atomic reads and writes are explored.
package atomic

import (
	"sync/atomic"

	"raftsim/detrt"
)

func LoadInt32(p *int32) int32             { detrt.Yield(); return *p }
func LoadInt64(p *int64) int64             { detrt.Yield(); return *p }
func LoadUint32(p *uint32) uint32          { detrt.Yield(); return *p }
func LoadUint64(p *uint64) uint64          { detrt.Yield(); return *p }
func StoreInt32(p *int32, v int32)         { detrt.Yield(); *p = v }
func StoreInt64(p *int64, v int64)         { detrt.Yield(); *p = v }
func StoreUint32(p *uint32, v uint32)      { detrt.Yield(); *p = v }
func StoreUint64(p *uint64, v uint64)      { detrt.Yield(); *p = v }
func AddInt32(p *int32, d int32) int32     { detrt.Yield(); *p += d; return *p }
func AddInt64(p *int64, d int64) int64     { detrt.Yield(); *p += d; return *p }
func AddUint32(p *uint32, d uint32) uint32 { detrt.Yield(); *p += d; return *p }
func AddUint64(p *uint64, d uint64) uint64 { detrt.Yield(); *p += d; return *p }
func CompareAndSwapInt32(p *int32, o, n int32) bool {
	return atomic.CompareAndSwapInt32(yielded(p), o, n)
}
func CompareAndSwapUint32(p *uint32, o, n uint32) bool {
	return atomic.CompareAndSwapUint32(yielded(p), o, n)
}
func CompareAndSwapUint64(p *uint64, o, n uint64) bool {
	return atomic.CompareAndSwapUint64(yielded(p), o, n)
}

func yielded[T any](p T) T { detrt.Yield(); return p }

type Bool struct{ v bool }

func (b *Bool) Load() bool       { detrt.Yield(); return b.v }
func (b *Bool) Store(v bool)     { detrt.Yield(); b.v = v }
func (b *Bool) Swap(v bool) bool { detrt.Yield(); v, b.v = b.v, v; return v }
func (b *Bool) CompareAndSwap(o, n bool) bool {
	detrt.Yield()
	ok := b.v == o
	if ok {
		b.v = n
	}
	return ok
}

type number[T int32 | int64 | uint32 | uint64] struct{ v T }

func (x *number[T]) Load() T    { detrt.Yield(); return x.v }
func (x *number[T]) Store(v T)  { detrt.Yield(); x.v = v }
func (x *number[T]) Add(d T) T  { detrt.Yield(); x.v += d; return x.v }
func (x *number[T]) Swap(v T) T { detrt.Yield(); v, x.v = x.v, v; return v }
func (x *number[T]) CompareAndSwap(o, n T) bool {
	detrt.Yield()
	ok := x.v == o
	if ok {
		x.v = n
	}
	return ok
}

type (
	Int32  = number[int32]
	Int64  = number[int64]
	Uint32 = number[uint32]
	Uint64 = number[uint64]
)

type Value struct{ v atomic.Value }

func (x *Value) Load() any   { detrt.Yield(); return x.v.Load() }
func (x *Value) Store(v any) { detrt.Yield(); x.v.Store(v) }
