// Package context replaces the standard package in rewritten code. It covers
// the small part hashicorp/raft uses: cancellation and timeouts, no values.
package context

import (
	"context"
	"time"

	"raftsim/detrt"
)

var (
	Canceled         = context.Canceled
	DeadlineExceeded = context.DeadlineExceeded
)

type Context interface {
	Done() *detrt.Chan[struct{}]
	Err() error
}

type CancelFunc = context.CancelFunc

type ctx struct {
	done     *detrt.Chan[struct{}]
	err      error
	children []*ctx
}

func (c *ctx) Done() *detrt.Chan[struct{}] { return c.done }
func (c *ctx) Err() error                  { detrt.Yield(); return c.err }

func (c *ctx) cancel(err error) {
	if c.err != nil {
		return
	}
	c.err = err
	c.done.Close()
	for _, ch := range c.children {
		ch.cancel(err)
	}
}

func Background() Context { return &ctx{} }
func TODO() Context       { return &ctx{} }

func WithCancel(parent Context) (Context, CancelFunc) {
	p := parent.(*ctx)
	c := &ctx{done: detrt.MakeChan[struct{}](0), err: nil}
	p.children = append(p.children, c)
	if p.err != nil {
		c.cancel(p.err)
	}
	return c, func() { c.cancel(Canceled) }
}

func WithTimeout(parent Context, d time.Duration) (Context, CancelFunc) {
	c, _ := WithCancel(parent)
	t := detrt.AfterFunc(d, func() { c.(*ctx).cancel(DeadlineExceeded) })
	return c, func() { t.Stop(); c.(*ctx).cancel(Canceled) }
}
