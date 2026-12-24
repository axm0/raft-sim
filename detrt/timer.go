package detrt

import (
	"container/heap"
	"time"
)

type timer struct {
	when  time.Duration
	seq   uint64
	fire  func()
	index int
}

type timerHeap []*timer

func (h timerHeap) Len() int { return len(h) }
func (h timerHeap) Less(i, j int) bool {
	if h[i].when != h[j].when {
		return h[i].when < h[j].when
	}
	return h[i].seq < h[j].seq
}
func (h timerHeap) Swap(i, j int) {
	h[i], h[j] = h[j], h[i]
	h[i].index, h[j].index = i, j
}
func (h *timerHeap) Push(x any) {
	t := x.(*timer)
	t.index = len(*h)
	*h = append(*h, t)
}
func (h *timerHeap) Pop() any {
	old := *h
	t := old[len(old)-1]
	old[len(old)-1] = nil
	*h = old[:len(old)-1]
	t.index = -1
	return t
}

func addTimer(d time.Duration, fire func()) *timer {
	s.seq++
	t := &timer{when: s.now + max(d, 0), seq: s.seq, fire: fire}
	heap.Push(&s.timers, t)
	return t
}

func (t *timer) cancel() bool {
	if t.index < 0 {
		return false
	}
	heap.Remove(&s.timers, t.index)
	return true
}

// Now is the current virtual wall-clock time.
func Now() time.Time { return Epoch.Add(s.now) }

// Sleep pauses the current goroutine for d of virtual time.
func Sleep(d time.Duration) {
	g := s.cur
	addTimer(d, func() { s.ready(g) })
	s.park()
}

// Timer mirrors time.Timer.
type Timer struct {
	C *Chan[time.Time]
	t *timer
	f func()
}

func (t *Timer) arm(d time.Duration) {
	t.t = addTimer(d, func() {
		if t.f != nil {
			t.f()
			return
		}
		t.C.trySend(Now())
	})
}

// NewTimer mirrors time.NewTimer.
func NewTimer(d time.Duration) *Timer {
	t := &Timer{C: MakeChan[time.Time](1)}
	t.arm(d)
	return t
}

// AfterFunc mirrors time.AfterFunc.
func AfterFunc(d time.Duration, f func()) *Timer {
	group := s.cur.group
	t := &Timer{f: func() { spawn(group, f) }}
	t.arm(d)
	return t
}

// Stop mirrors (*time.Timer).Stop.
func (t *Timer) Stop() bool {
	if t.C != nil {
		t.C.buf = nil
	}
	return t.t.cancel()
}

// Reset mirrors (*time.Timer).Reset.
func (t *Timer) Reset(d time.Duration) bool {
	active := t.Stop()
	t.arm(d)
	return active
}

// Ticker mirrors time.Ticker.
type Ticker struct {
	C *Chan[time.Time]
	t *timer
}

// NewTicker mirrors time.NewTicker.
func NewTicker(d time.Duration) *Ticker {
	t := &Ticker{C: MakeChan[time.Time](1)}
	var tick func()
	tick = func() {
		t.C.trySend(Now())
		t.t = addTimer(d, tick)
	}
	t.t = addTimer(d, tick)
	return t
}

// Stop mirrors (*time.Ticker).Stop.
func (t *Ticker) Stop() { t.t.cancel() }
