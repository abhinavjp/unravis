package blackbox

import (
	"runtime"
	"testing"
	"weak"
)

// WO05-F04: the binding state used to live in a process-wide table keyed by the resolver, which nothing ever cleared, so a
// resolver (with its process caches) stayed reachable after its run. It is now a field of the resolver and goes with it.
func TestResolverBindStateDoesNotOutliveTheResolver(t *testing.T) {
	wp := func() weak.Pointer[Resolver] {
		r := NewResolver()
		r.mu.Lock()
		bs := r.bindState()
		bs.status["pool"] = targetNotFound
		if r.bindState() != bs {
			t.Error("bindState must return the same state on every call")
		}
		r.mu.Unlock()
		return weak.Make(r)
	}()
	for i := 0; i < 5 && wp.Value() != nil; i++ {
		runtime.GC()
	}
	if wp.Value() != nil {
		t.Fatal("a resolver nothing refers to is still reachable: its binding state keeps it alive")
	}
}
