// Package sync (import path hsync) replaces the standard package in the test
// harness. A harness lock is an atomic section: no goroutine switch happens
// while it is held, so killing a node can never leave a shared lock held.
package sync

import "raftsim/detrt"

type Mutex struct{ held bool }

func (m *Mutex) Lock() {
	if m.held {
		panic("harness lock is not reentrant")
	}
	detrt.Enter()
	m.held = true
}

func (m *Mutex) Unlock() {
	m.held = false
	detrt.Exit()
}
