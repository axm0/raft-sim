// Package sync replaces the standard package in raft when the baseline is
// built. Inside a testing/synctest bubble, time moves on only while every
// goroutine is blocked in a way synctest knows, and waiting for a sync.Mutex is
// not one of them. So a lock held across a slow disk write would stop the clock
// for good. These locks wait on a sync.Cond, which synctest does know.
package sync

import "sync"

type (
	WaitGroup = sync.WaitGroup
	Cond      = sync.Cond
	Locker    = sync.Locker
)

func NewCond(l Locker) *Cond { return sync.NewCond(l) }

// RWMutex prefers no one: whoever wakes first gets it.
type RWMutex struct {
	mu      sync.Mutex // never held for longer than a few instructions
	free    *sync.Cond
	writer  bool
	readers int
}

// take waits until ok, then runs f.
func (m *RWMutex) take(ok func() bool, f func()) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.free == nil {
		m.free = sync.NewCond(&m.mu)
	}
	for !ok() {
		m.free.Wait()
	}
	f()
}

// give runs f, then wakes the others.
func (m *RWMutex) give(f func() bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !f() {
		panic("sync: unlock of an unlocked mutex")
	}
	m.free.Broadcast()
}

func (m *RWMutex) Lock() {
	m.take(func() bool { return !m.writer && m.readers == 0 }, func() { m.writer = true })
}

func (m *RWMutex) Unlock() {
	m.give(func() bool { was := m.writer; m.writer = false; return was })
}

func (m *RWMutex) RLock() {
	m.take(func() bool { return !m.writer }, func() { m.readers++ })
}

func (m *RWMutex) RUnlock() {
	m.give(func() bool { m.readers--; return m.readers >= 0 })
}

// Mutex is a RWMutex without readers.
type Mutex struct{ rw RWMutex }

func (m *Mutex) Lock()   { m.rw.Lock() }
func (m *Mutex) Unlock() { m.rw.Unlock() }

// Once lets the others wait while the first call runs.
type Once struct {
	mu   Mutex
	done bool
}

func (o *Once) Do(f func()) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if !o.done {
		defer func() { o.done = true }()
		f()
	}
}
