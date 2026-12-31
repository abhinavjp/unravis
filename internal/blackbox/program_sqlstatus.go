package blackbox

import (
	"context"
	"errors"
	"sync"
	"time"
)

// SQLStatusAsker asks the installed recorder program for `sql-status --json`: a read-only verb that needs no elevation and changes
// nothing. It is the one source of the SQL words the app shows, so the app and the recorder cannot disagree about where SQL recording
// stands. The answer is raw JSON; the caller checks its shape.
type SQLStatusAsker struct {
	Elev    Elevator
	Program string
	Guard   func(program string) (release func(), err error)

	cache statusCache
}

// statusFreshFor is how long an answer is reused. The list screen asks on every load, and each real ask starts the recorder program
// (the guard hashes it and checks its signature), so a burst of loads shares one ask. "Check again" skips the reuse.
const statusFreshFor = 15 * time.Second

type freshKey struct{}

// FreshSQLStatus marks a context so the next SQLStatus call asks the program instead of reusing a recent answer.
func FreshSQLStatus(ctx context.Context) context.Context {
	return context.WithValue(ctx, freshKey{}, true)
}

// SQLStatus runs the verb with the caller's context (bounded by the caller) and returns the program's output.
func (a *SQLStatusAsker) SQLStatus(ctx context.Context) ([]byte, error) {
	return a.cache.get(ctx, func(ctx context.Context) ([]byte, error) {
		return askStatusVerb(ctx, a.Elev, a.Program, a.Guard, "sql-status")
	})
}

// statusCache is the one-ask-at-a-time and short-reuse part shared by the status askers.
type statusCache struct {
	mu    sync.Mutex
	at    time.Time
	cache []byte
	err   error // the last ask failed; reused as an answer is, so a program that cannot answer is not started on every load (BL-1676)
}

func (c *statusCache) get(ctx context.Context, ask func(context.Context) ([]byte, error)) ([]byte, error) {
	// One ask at a time: callers that arrive while one runs wait for it and share its answer.
	c.mu.Lock()
	defer c.mu.Unlock()
	if fresh, _ := ctx.Value(freshKey{}).(bool); !fresh && (c.cache != nil || c.err != nil) && time.Since(c.at) < statusFreshFor {
		return append([]byte(nil), c.cache...), c.err
	}
	out, err := ask(ctx)
	switch {
	case err == nil && len(out) > 0:
		c.cache, c.err, c.at = append([]byte(nil), out...), nil, time.Now()
	case err != nil && !errors.Is(ctx.Err(), context.Canceled): // a caller that left says nothing about the program
		c.cache, c.err, c.at = nil, err, time.Now()
	}
	return out, err
}

// askStatusVerb runs `<verb> --json` without elevation, after the guard has approved the program.
func askStatusVerb(ctx context.Context, elev Elevator, program string, guard func(string) (func(), error), verb string, extra ...string) ([]byte, error) {
	if guard != nil {
		release, err := guard(program)
		if err != nil {
			return nil, err
		}
		if release != nil {
			defer release()
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return elev.Run(ctx, program, append([]string{verb, "--json"}, extra...), false)
}
