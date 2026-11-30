package blackbox

import (
	"context"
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

	mu    sync.Mutex
	at    time.Time
	cache []byte
}

// sqlStatusFreshFor is how long an answer is reused. The list screen asks on every load, and each real ask starts the recorder program
// (the guard hashes it and checks its signature), so a burst of loads shares one ask. "Check again" skips the reuse.
const sqlStatusFreshFor = 15 * time.Second

type freshKey struct{}

// FreshSQLStatus marks a context so the next SQLStatus call asks the program instead of reusing a recent answer.
func FreshSQLStatus(ctx context.Context) context.Context {
	return context.WithValue(ctx, freshKey{}, true)
}

// SQLStatus runs the verb with the caller's context (bounded by the caller) and returns the program's output.
func (a *SQLStatusAsker) SQLStatus(ctx context.Context) ([]byte, error) {
	// One ask at a time: callers that arrive while one runs wait for it and share its answer.
	a.mu.Lock()
	defer a.mu.Unlock()
	if fresh, _ := ctx.Value(freshKey{}).(bool); !fresh && a.cache != nil && time.Since(a.at) < sqlStatusFreshFor {
		return append([]byte(nil), a.cache...), nil
	}
	out, err := a.ask(ctx)
	if err == nil && len(out) > 0 {
		a.cache, a.at = append([]byte(nil), out...), time.Now()
	}
	return out, err
}

func (a *SQLStatusAsker) ask(ctx context.Context) ([]byte, error) {
	if a.Guard != nil {
		release, err := a.Guard(a.Program)
		if err != nil {
			return nil, err
		}
		if release != nil {
			defer release()
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return a.Elev.Run(ctx, a.Program, []string{"sql-status", "--json"}, false)
}
