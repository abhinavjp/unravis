package blackbox

import "context"

// MongoStatusAsker asks the installed recorder program for `mongo-status --json`: a read-only verb that needs no elevation and changes
// nothing. It has the same reuse and guard rules as SQLStatusAsker. The answer is raw JSON; the caller checks its shape.
type MongoStatusAsker struct {
	Elev    Elevator
	Program string
	Guard   func(program string) (release func(), err error)

	cache statusCache
}

// FreshMongoStatus marks a context so the next MongoStatus call asks the program instead of reusing a recent answer.
func FreshMongoStatus(ctx context.Context) context.Context { return FreshSQLStatus(ctx) }

// MongoStatus runs the verb with the caller's context (bounded by the caller) and returns the program's output.
func (a *MongoStatusAsker) MongoStatus(ctx context.Context) ([]byte, error) {
	return a.cache.get(ctx, func(ctx context.Context) ([]byte, error) {
		return askStatusVerb(ctx, a.Elev, a.Program, a.Guard, "mongo-status")
	})
}
