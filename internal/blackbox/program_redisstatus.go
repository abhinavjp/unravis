package blackbox

import "context"

// RedisStatusAsker asks the installed recorder program for `redis-status --json`: a read-only verb that needs no elevation and changes
// nothing. It has the same reuse and guard rules as SQLStatusAsker. The answer is raw JSON; the caller checks its shape.
type RedisStatusAsker struct {
	Elev    Elevator
	Program string
	Guard   func(program string) (release func(), err error)

	cache statusCache
}

// FreshRedisStatus marks a context so the next RedisStatus call asks the program instead of reusing a recent answer.
func FreshRedisStatus(ctx context.Context) context.Context { return FreshSQLStatus(ctx) }

// RedisStatus runs the verb with the caller's context (bounded by the caller) and returns the program's output.
func (a *RedisStatusAsker) RedisStatus(ctx context.Context) ([]byte, error) {
	return a.cache.get(ctx, func(ctx context.Context) ([]byte, error) {
		return askStatusVerb(ctx, a.Elev, a.Program, a.Guard, "redis-status")
	})
}
