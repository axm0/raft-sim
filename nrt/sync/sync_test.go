package sync

import (
	"testing"
	"testing/synctest"
	"time"
)

// With the standard locks this test hangs the bubble.
func TestLockHeldWhileTimePasses(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var mu Mutex
		var rw RWMutex
		var wg WaitGroup
		n := 0
		for range 5 {
			wg.Go(func() {
				mu.Lock()
				defer mu.Unlock()
				was := n
				time.Sleep(time.Second)
				n = was + 1
			})
			wg.Go(func() {
				rw.RLock()
				defer rw.RUnlock()
				time.Sleep(time.Second)
			})
		}
		start := time.Now()
		wg.Wait()
		if d := time.Since(start); n != 5 || d != 5*time.Second {
			t.Errorf("%d updates in %v", n, d)
		}
	})
}

func TestWriterIsAlone(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var rw RWMutex
		var wg WaitGroup
		inside := 0
		for range 4 {
			wg.Go(func() {
				rw.Lock()
				defer rw.Unlock()
				inside++
				time.Sleep(time.Second)
				if inside != 1 {
					t.Error("writer not alone")
				}
				inside--
			})
			wg.Go(func() {
				rw.RLock()
				defer rw.RUnlock()
				time.Sleep(time.Second)
				if inside != 0 {
					t.Error("reader beside a writer")
				}
			})
		}
		wg.Wait()
	})
}
