// Package sync replaces the standard package in rewritten code.
package sync

import (
	"sync"

	"raftsim/detrt"
)

type (
	Mutex     = detrt.Mutex
	RWMutex   = detrt.RWMutex
	WaitGroup = detrt.WaitGroup
	Once      = detrt.Once
	Cond      = detrt.Cond
	Locker    = sync.Locker
)

func NewCond(l Locker) *Cond { return &Cond{L: l} }
