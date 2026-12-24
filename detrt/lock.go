package detrt

import "sync"

// Mutex mirrors sync.Mutex.
type Mutex struct {
	held  bool
	waitq []*gor
}

func (m *Mutex) Lock() {
	Yield()
	for m.held {
		m.waitq = append(m.waitq, s.cur)
		s.park()
	}
	m.held = true
}

func (m *Mutex) TryLock() bool {
	Yield()
	ok := !m.held
	m.held = true
	return ok
}

func (m *Mutex) Unlock() {
	if !m.held {
		panic("sync: unlock of unlocked mutex")
	}
	m.held = false
	m.waitq = wakeAll(m.waitq)
}

func wakeAll(q []*gor) []*gor {
	for _, g := range q {
		s.ready(g)
	}
	return q[:0]
}

// RWMutex mirrors sync.RWMutex, including that a waiting writer blocks new
// readers.
type RWMutex struct {
	writer  bool
	pending int
	readers int
	waitq   []*gor
}

func (m *RWMutex) block() {
	m.waitq = append(m.waitq, s.cur)
	s.park()
}

func (m *RWMutex) Lock() {
	Yield()
	m.pending++
	for m.writer || m.readers > 0 {
		m.block()
	}
	m.pending--
	m.writer = true
}

func (m *RWMutex) Unlock() {
	if !m.writer {
		panic("sync: Unlock of unlocked RWMutex")
	}
	m.writer = false
	m.waitq = wakeAll(m.waitq)
}

func (m *RWMutex) RLock() {
	Yield()
	for m.writer || m.pending > 0 {
		m.block()
	}
	m.readers++
}

func (m *RWMutex) RUnlock() {
	if m.readers <= 0 {
		panic("sync: RUnlock of unlocked RWMutex")
	}
	m.readers--
	m.waitq = wakeAll(m.waitq)
}

// WaitGroup mirrors sync.WaitGroup.
type WaitGroup struct {
	n     int
	waitq []*gor
}

func (w *WaitGroup) Add(n int) {
	Yield()
	w.n += n
	if w.n < 0 {
		panic("sync: negative WaitGroup counter")
	}
	if w.n == 0 {
		w.waitq = wakeAll(w.waitq)
	}
}

func (w *WaitGroup) Done() { w.Add(-1) }

func (w *WaitGroup) Wait() {
	Yield()
	for w.n > 0 {
		w.waitq = append(w.waitq, s.cur)
		s.park()
	}
}

func (w *WaitGroup) Go(f func()) {
	w.Add(1)
	Go(func() { defer w.Done(); f() })
}

// Once mirrors sync.Once.
type Once struct {
	m    Mutex
	done bool
}

func (o *Once) Do(f func()) {
	o.m.Lock()
	defer o.m.Unlock()
	if !o.done {
		defer func() { o.done = true }()
		f()
	}
}

// Cond mirrors sync.Cond.
type Cond struct {
	L     sync.Locker
	waitq []*gor
}

func (c *Cond) Wait() {
	c.waitq = append(c.waitq, s.cur)
	c.L.Unlock()
	s.park()
	c.L.Lock()
}

func (c *Cond) Broadcast() { Yield(); c.waitq = wakeAll(c.waitq) }

func (c *Cond) Signal() {
	Yield()
	for len(c.waitq) > 0 {
		g := c.waitq[0]
		c.waitq = c.waitq[1:]
		if !g.dead {
			s.ready(g)
			return
		}
	}
}
