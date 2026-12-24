// Package nrt is the native counterpart of detrt.Go: it starts a goroutine
// under the ordinary Go scheduler, and when it panics reports which simulated
// server it belonged to instead of ending the process. The baseline build uses
// it; scheduling itself is left alone.
package nrt

import (
	"bytes"
	"runtime"
	"runtime/debug"
	"sync"
)

// OnPanic receives panics from goroutines started here.
var OnPanic func(group int, value any, stack string)

var groups sync.Map // goroutine id -> group

func self() string {
	var buf [40]byte
	id, _, _ := bytes.Cut(buf[len("goroutine "):runtime.Stack(buf[:], false)], []byte(" "))
	return string(id)
}

// Go starts f in the group of its creator.
func Go(f func()) {
	group, _ := groups.Load(self())
	g, _ := group.(int)
	GoGroup(g, f)
}

// GoGroup starts f in the given group.
func GoGroup(group int, f func()) {
	go func() {
		id := self()
		groups.Store(id, group)
		defer func() {
			groups.Delete(id)
			if v := recover(); v != nil {
				OnPanic(group, v, string(debug.Stack()))
			}
		}()
		f()
	}()
}
