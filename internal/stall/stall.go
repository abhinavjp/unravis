// Package stall ends a read by silence, not by its total time (BL-814): a context that lives as long as data keeps arriving.
package stall

import (
	"context"
	"sync"
	"time"
)

type key struct{}

// Context ends with context.DeadlineExceeded after idle without a Touch, so callers word it as the time limit it replaces. It ends with
// its parent as any context does, and it has no Deadline of its own: how long a read that keeps moving takes is not known.
type Context struct {
	context.Context
	idle  time.Duration
	done  chan struct{}
	timer *time.Timer

	mu  sync.Mutex
	err error
}

// With returns a context that ends after idle with nothing received. The caller must call cancel.
func With(parent context.Context, idle time.Duration) (context.Context, context.CancelFunc) {
	c := &Context{Context: parent, idle: idle, done: make(chan struct{})}
	c.mu.Lock()
	c.timer = time.AfterFunc(idle, func() { c.finish(context.DeadlineExceeded) })
	c.mu.Unlock()
	stop := context.AfterFunc(parent, func() { c.finish(parent.Err()) })
	return c, func() {
		stop()
		c.finish(context.Canceled)
	}
}

func (c *Context) finish(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.err != nil {
		return
	}
	c.err = err
	c.timer.Stop()
	close(c.done)
}

// Done is closed when the read stalled, was cancelled, or its parent ended.
func (c *Context) Done() <-chan struct{} { return c.done }

// Err is DeadlineExceeded for a stall.
func (c *Context) Err() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.err
}

// Value finds the context itself for Touch, else asks the parent.
func (c *Context) Value(k any) any {
	if k == (key{}) {
		return c
	}
	return c.Context.Value(k)
}

// Touch says that data arrived: every stall context ctx is made from starts its clock again. It does nothing on any other context.
func Touch(ctx context.Context) {
	for {
		c, ok := ctx.Value(key{}).(*Context)
		if !ok {
			return
		}
		c.mu.Lock()
		if c.err == nil {
			c.timer.Reset(c.idle)
		}
		c.mu.Unlock()
		ctx = c.Context
	}
}
