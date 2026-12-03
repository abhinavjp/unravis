package keeper

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"api-audit-explorer/internal/audit"
	"api-audit-explorer/internal/store"
)

// These tests run the router over the REAL store on both sides (an in-memory store, no network), because the bug they guard against
// lives in the store's own tombstone of a removed name, which a fake repository does not have.

// realHarness is a keeper whose hosted repository is a real store, and a router whose own repository is another real store.
func realHarness(t *testing.T) (*harness, *AuditRouter, *store.Store, *store.Store) {
	t.Helper()
	h := newHarness(t, nil)
	keeperStore, localStore := store.NewInMemory(), store.NewInMemory()
	h.backend.Audit.newRepo = func() HostedRepo { return keeperStore }
	return h, NewAuditRouter(localStore, h.client), keeperStore, localStore
}

// typed is the input of a source opened in this Unravis with a typed password, on the same server as the saved link (so one collection
// has one SelectionKey on both sides).
func typed(name, collection string) audit.SourceInput {
	return audit.SourceInput{
		ID: name, URI: mongoLink.URI, Username: mongoLink.Username, AuthSource: mongoLink.AuthSource, TLSMode: mongoLink.TLSMode,
		Password: "typed", Label: "Typed", Database: "audit", Collection: collection,
	}
}

func listed(t *testing.T, repo audit.Repository) []audit.Source {
	t.Helper()
	items, err := repo.Sources(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return items
}

// A refused cross-side add must not leave a reservation of the name behind on the side that opened it: the name still belongs to the
// source that held it, and that source must be able to come back under it.
func TestBL892RefusedCrossSideAddDoesNotBlockTheNamesOwner(t *testing.T) {
	ctx := context.Background()

	t.Run("freed in the keeper, refused locally, owner returns through the keeper", func(t *testing.T) {
		h, r, keeperStore, localStore := realHarness(t)
		held := h.rememberMongo(mongoSecret)
		held.ID = "norfolk-live"
		if _, err := r.AddHeldSource(ctx, held); err != nil {
			t.Fatal(err)
		}
		if err := r.DeleteSource(ctx, "norfolk-live"); err != nil {
			t.Fatal(err)
		}
		if _, err := r.AddSource(ctx, typed("norfolk-live", "other")); !errors.Is(err, audit.ErrSourceIDTaken) {
			t.Fatalf("a different collection took the freed name: %v", err)
		}
		if items := listed(t, localStore); len(items) != 0 {
			t.Fatalf("the refused source is still open here: %+v", items)
		}
		// The owner comes back on the local side: the local store must not remember the refused name as the other collection's.
		if src, err := r.AddSource(ctx, typed("norfolk-live", "events")); err != nil || src.ID != "norfolk-live" {
			t.Fatalf("the name's owner was refused after another source was refused: %+v %v", src, err)
		}
		_ = keeperStore
	})

	t.Run("freed locally, refused in the keeper, owner returns through the keeper", func(t *testing.T) {
		h, r, keeperStore, localStore := realHarness(t)
		if _, err := r.AddSource(ctx, typed("norfolk-live", "events")); err != nil {
			t.Fatal(err)
		}
		if err := r.DeleteSource(ctx, "norfolk-live"); err != nil {
			t.Fatal(err)
		}
		other := h.rememberMongo(mongoSecret)
		other.ID, other.Collection = "norfolk-live", "other"
		if _, err := r.AddHeldSource(ctx, other); !errors.Is(err, audit.ErrSourceIDTaken) {
			t.Fatalf("a different collection took the freed name: %v", err)
		}
		if items := listed(t, keeperStore); len(items) != 0 {
			t.Fatalf("the keeper still holds the refused source: %+v", items)
		}
		owner := h.rememberMongo(mongoSecret)
		owner.ID = "norfolk-live"
		if src, err := r.AddHeldSource(ctx, owner); err != nil || src.ID != "norfolk-live" {
			t.Fatalf("the name's owner was refused after another source was refused: %+v %v", src, err)
		}
		_ = localStore
	})

	t.Run("a plain removal still reserves the name for its source", func(t *testing.T) {
		_, r, _, _ := realHarness(t)
		if _, err := r.AddSource(ctx, typed("norfolk-live", "events")); err != nil {
			t.Fatal(err)
		}
		if err := r.DeleteSource(ctx, "norfolk-live"); err != nil {
			t.Fatal(err)
		}
		if _, err := r.AddSource(ctx, typed("norfolk-live", "other")); !errors.Is(err, audit.ErrSourceIDTaken) {
			t.Fatalf("a removed name went to a different collection: %v", err)
		}
	})
}

// The discard flag crosses the keeper wire and reaches the repository's DiscardSource; a hosted repository without one still closes the
// source (the plain delete).
func TestBL892KeeperDiscardFlag(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t, nil)
	in := h.rememberMongo(mongoSecret)
	add := func(id string) {
		t.Helper()
		var src audit.Source
		a := AuditAddArgs{ID: id, Instance: "abc123", Label: in.Label, Database: in.Database, Collection: in.Collection,
			Connection: audit.ConnectionInput{URI: in.URI, Username: in.Username, AuthSource: in.AuthSource, TLSMode: in.TLSMode, SavedConnectionID: in.SavedConnectionID}}
		if err := h.client.Call(ctx, OpAuditAdd, a, &src); err != nil {
			t.Fatal(err)
		}
	}
	add("norfolk-live")
	if err := h.client.Call(ctx, OpAuditDelete, AuditIDArgs{Instance: "abc123", ID: "norfolk-live", Discard: true}, nil); err != nil {
		t.Fatal(err)
	}
	repos := h.hosted.repos()
	if len(repos) != 1 || len(repos[0].discarded) != 1 || repos[0].discarded[0] != "norfolk-live" {
		t.Fatalf("the keeper did not discard through the repository: %+v", repos)
	}

	// A hosted repository that cannot discard: the call still closes the source (the plain delete).
	h2 := newHarness(t, nil)
	plain := &fakeHosted{}
	h2.backend.Audit.newRepo = func() HostedRepo { return struct{ audit.Repository }{plain} }
	in2 := h2.rememberMongo(mongoSecret)
	var src audit.Source
	a := AuditAddArgs{ID: "norfolk-live", Instance: "abc123", Label: in2.Label, Database: in2.Database, Collection: in2.Collection,
		Connection: audit.ConnectionInput{URI: in2.URI, Username: in2.Username, AuthSource: in2.AuthSource, TLSMode: in2.TLSMode, SavedConnectionID: in2.SavedConnectionID}}
	if err := h2.client.Call(ctx, OpAuditAdd, a, &src); err != nil {
		t.Fatal(err)
	}
	if err := h2.client.Call(ctx, OpAuditDelete, AuditIDArgs{Instance: "abc123", ID: "norfolk-live", Discard: true}, nil); err != nil {
		t.Fatal(err)
	}
	if items, _ := plain.Sources(ctx); len(items) != 0 {
		t.Fatalf("a repository that cannot discard left the source open: %+v", items)
	}
}

// A refused source that cannot be closed again is logged, not swallowed, and the rollback does not depend on the caller's context.
func TestBL892RollbackFailureIsLoggedAndSurvivesACancelledRequest(t *testing.T) {
	var buf bytes.Buffer
	var mu sync.Mutex
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(writerFunc(func(p []byte) (int, error) {
		mu.Lock()
		defer mu.Unlock()
		return buf.Write(p)
	}), nil)))
	defer slog.SetDefault(old)

	local := &failingDelete{fakeHosted: fakeHosted{prefix: "local"}}
	h := newHarness(t, nil)
	r := NewAuditRouter(local, h.client)
	r.retired["norfolk-live"] = "audit/events"
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // the request that is refused is already out of time
	_, err := r.AddSource(ctx, audit.SourceInput{ID: "norfolk-live", Password: "typed", Label: "L", Database: "audit", Collection: "other"})
	if !errors.Is(err, audit.ErrSourceIDTaken) {
		t.Fatalf("want the name is taken, got %v", err)
	}
	if local.sawDeadline != true {
		t.Fatalf("the rollback ran without a deadline of its own")
	}
	if local.ctxErr != nil {
		t.Fatalf("the rollback inherited the caller's cancellation: %v", local.ctxErr)
	}
	mu.Lock()
	logged := buf.String()
	mu.Unlock()
	if !strings.Contains(logged, "could not be closed again") || !strings.Contains(logged, "norfolk-live") {
		t.Fatalf("the failed rollback was not logged: %q", logged)
	}
}

type writerFunc func([]byte) (int, error)

func (w writerFunc) Write(p []byte) (int, error) { return w(p) }

// failingDelete is a local repository whose close of a source fails.
type failingDelete struct {
	fakeHosted
	sawDeadline bool
	ctxErr      error
}

func (f *failingDelete) DiscardSource(ctx context.Context, id string) error {
	_, f.sawDeadline = ctx.Deadline()
	f.ctxErr = ctx.Err()
	return errors.New("the repository could not close the source")
}

// A removal waits for a named add that is in flight, so the name cannot be freed and handed on before the router wrote it down.
func TestBL892RouterDeleteWaitsForNamedAdds(t *testing.T) {
	h := newHarness(t, nil)
	r := NewAuditRouter(&fakeHosted{prefix: "local"}, h.client)
	if _, err := r.AddSource(context.Background(), audit.SourceInput{ID: "norfolk-live", Password: "typed", Label: "L", Database: "audit", Collection: "events"}); err != nil {
		t.Fatal(err)
	}
	r.named.Lock()
	done := make(chan error, 1)
	go func() { done <- r.DeleteSource(context.Background(), "norfolk-live") }()
	select {
	case err := <-done:
		t.Fatalf("a removal went through while a named add held the name lock: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	r.named.Unlock()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the removal never finished")
	}
}

// A repository that answers an add under a different id than the one asked for is closed again and reported plainly.
func TestBL892RouterRefusesANameThatWasNotKept(t *testing.T) {
	h := newHarness(t, nil)
	local := &renamingRepo{fakeHosted: fakeHosted{prefix: "local"}}
	r := NewAuditRouter(local, h.client)
	_, err := r.AddSource(context.Background(), audit.SourceInput{ID: "norfolk-live", Password: "typed", Label: "L", Database: "audit", Collection: "events"})
	if !errors.Is(err, errNameNotKept) {
		t.Fatalf("want the name-not-kept error, got %v", err)
	}
	if items, _ := local.Sources(context.Background()); len(items) != 0 {
		t.Fatalf("the source opened under another name is still open: %+v", items)
	}
}

// renamingRepo ignores a chosen name, as an older repository would.
type renamingRepo struct{ fakeHosted }

func (f *renamingRepo) AddSource(ctx context.Context, in audit.SourceInput) (audit.Source, error) {
	in.ID = ""
	return f.fakeHosted.AddSource(ctx, in)
}
