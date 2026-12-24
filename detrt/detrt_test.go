package detrt

import (
	"fmt"
	"reflect"
	"testing"
	"time"
)

func run(seed uint64, f func()) Result {
	return Run(Options{Seed: seed, SwitchEvery: 3}, f)
}

// seeds runs f under many schedules.
func seeds(t *testing.T, f func(fail func(string, ...any))) {
	t.Helper()
	for seed := range uint64(200) {
		if r := run(seed, func() { f(t.Errorf) }); r.Deadlock {
			t.Fatalf("seed %d deadlocked", seed)
		}
	}
}

func TestSameSeedSameHash(t *testing.T) {
	work := func() {
		c := MakeChan[int](0)
		for i := range 5 {
			Go(func() { Sleep(time.Duration(i) * time.Millisecond); c.Send(i) })
		}
		for range 5 {
			Event(fmt.Sprint(c.Recv()))
		}
	}
	seen := map[uint64]bool{}
	for seed := range uint64(50) {
		a, b := run(seed, work), run(seed, work)
		if a != b {
			t.Fatalf("seed %d: %+v then %+v", seed, a, b)
		}
		seen[a.Hash] = true
	}
	if len(seen) < 25 {
		t.Errorf("only %d different schedules from 50 seeds", len(seen))
	}
}

// The point of the scheduler: an unprotected read-modify-write must lose
// updates under some seeds, and a mutex must prevent that under all.
func TestFindsLostUpdate(t *testing.T) {
	count := func(seed uint64, lock bool) (n int) {
		run(seed, func() {
			var mu Mutex
			var wg WaitGroup
			for range 2 {
				wg.Go(func() {
					for range 5 {
						if lock {
							mu.Lock()
						}
						x := n
						Yield()
						n = x + 1
						if lock {
							mu.Unlock()
						}
					}
				})
			}
			wg.Wait()
		})
		return n
	}
	lost := 0
	for seed := range uint64(100) {
		if count(seed, false) < 10 {
			lost++
		}
		if n := count(seed, true); n != 10 {
			t.Fatalf("seed %d: mutex let %d updates through", seed, n)
		}
	}
	if lost == 0 {
		t.Error("no seed lost an update")
	}
}

func TestChannelOrderAndClose(t *testing.T) {
	for _, size := range []int{0, 1, 3} {
		seeds(t, func(fail func(string, ...any)) {
			c := MakeChan[int](size)
			Go(func() {
				for i := range 6 {
					c.Send(i)
				}
				c.Close()
			})
			var got []int
			for {
				v, ok := c.Recv2()
				if !ok {
					break
				}
				got = append(got, v)
			}
			if !reflect.DeepEqual(got, []int{0, 1, 2, 3, 4, 5}) {
				fail("size %d: got %v", size, got)
			}
		})
	}
}

func TestSelectTakesEachValueOnce(t *testing.T) {
	seeds(t, func(fail func(string, ...any)) {
		a, b := MakeChan[int](0), MakeChan[int](1)
		Go(func() { a.Send(1) })
		Go(func() { b.Send(2) })
		sum := 0
		for range 2 {
			ra, rb := a.CaseRecv(), b.CaseRecv()
			if Select(false, ra, rb) == 0 {
				sum += ra.V
			} else {
				sum += rb.V
			}
		}
		if sum != 3 {
			fail("sum %d", sum)
		}
		if i := Select(true, a.CaseRecv(), b.CaseRecv()); i != -1 {
			fail("empty channels: took case %d", i)
		}
	})
}

func TestTimersFireInOrder(t *testing.T) {
	seeds(t, func(fail func(string, ...any)) {
		start := Now()
		long, short := NewTimer(2*time.Second), NewTimer(time.Second)
		stopped := NewTimer(time.Millisecond)
		if !stopped.Stop() {
			fail("Stop on a running timer returned false")
		}
		a, b, c := long.C.CaseRecv(), short.C.CaseRecv(), stopped.C.CaseRecv()
		if i := Select(false, a, b, c); i != 1 {
			fail("case %d fired first", i)
		}
		long.C.Recv()
		if d := Now().Sub(start); d < 2*time.Second || d > 2*time.Second+time.Millisecond {
			fail("took %v of virtual time", d)
		}
	})
}

func TestReadersExcludeWriter(t *testing.T) {
	seeds(t, func(fail func(string, ...any)) {
		var mu RWMutex
		var wg WaitGroup
		readers, writers := 0, 0
		for range 3 {
			wg.Go(func() {
				mu.RLock()
				readers++
				Yield()
				if writers != 0 {
					fail("reader beside a writer")
				}
				readers--
				mu.RUnlock()
			})
			wg.Go(func() {
				mu.Lock()
				writers++
				Yield()
				if readers != 0 || writers != 1 {
					fail("writer not alone")
				}
				writers--
				mu.Unlock()
			})
		}
		wg.Wait()
	})
}

func TestKillStopsAGroup(t *testing.T) {
	seeds(t, func(fail func(string, ...any)) {
		ticks := 0
		GoGroup(7, func() {
			Go(func() { // children join the group
				for {
					Sleep(time.Millisecond)
					ticks++
				}
			})
			Block()
		})
		Sleep(10 * time.Millisecond)
		Kill(7)
		was := ticks
		Sleep(10 * time.Millisecond)
		if was == 0 || ticks != was {
			fail("ticks %d, then %d after Kill", was, ticks)
		}
	})
}

func TestDeadlockIsReported(t *testing.T) {
	if r := run(1, func() { MakeChan[int](0).Recv() }); !r.Deadlock {
		t.Error("a receive that nobody serves did not count as a deadlock")
	}
}
