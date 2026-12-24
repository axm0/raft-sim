//go:build native

package rt

import (
	"fmt"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"raftsim/nrt"
)

// Deterministic reports whether a seed fixes the whole run.
const Deterministic = false

var (
	mu    sync.Mutex
	trace func(string)
	start time.Time
)

// Run gives the baseline virtual time through testing/synctest, so that it is
// as fast as the simulator. It calls done from inside the bubble, because a
// bubble with goroutines left over cannot end normally.
func Run(o Options, main func()) (res Result) {
	trace = o.Trace
	nrt.OnPanic = o.OnPanic
	defer func() {
		if v := recover(); v != nil && res.Virtual == 0 {
			panic(v)
		}
	}()
	synctest.Test(&testing.T{}, func(*testing.T) {
		start = time.Now()
		main()
		res.Virtual = time.Since(start)
	})
	return res
}

func Go(group int, f func()) { nrt.GoGroup(group, f) }
func Kill(int)               {}
func Calm()                  {}
func Atomic(f func())        { f() }

func Event(text string) {
	if trace != nil {
		mu.Lock()
		defer mu.Unlock()
		trace(fmt.Sprintf("%d %s", time.Since(start), text))
	}
}
