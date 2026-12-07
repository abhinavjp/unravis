package store

import (
	"context"
	"crypto/tls"
	"errors"
	"regexp"
	"strings"
	"testing"

	"api-audit-explorer/internal/audit"
)

func newNamedTestStore() *Store {
	return newStore(func(context.Context, string, *tls.Config) (clientHandle, error) { return &fakeClient{}, nil })
}

func named(id, uri, db, collection string) audit.SourceInput {
	in := input(uri, db, collection)
	in.ID = id
	return in
}

var generatedID = regexp.MustCompile(`^[0-9a-f]{32}$`)

// BL-892: a source can be created with a stable name (slug) instead of a random id.
func TestBL892AddSourceWithChosenNameKeepsItAsTheID(t *testing.T) {
	s := newNamedTestStore()
	src, err := s.AddSource(context.Background(), named("norfolk-live", "mongodb://host", "norfolk", "audit"))
	if err != nil {
		t.Fatal(err)
	}
	if src.ID != "norfolk-live" {
		t.Fatalf("ID = %q, want norfolk-live", src.ID)
	}
	items, err := s.Sources(context.Background())
	if err != nil || len(items) != 1 || items[0].ID != "norfolk-live" {
		t.Fatalf("Sources = %+v, %v", items, err)
	}
	// The id is usable by every read path that leases a source by id.
	if _, release, err := s.leaseSource("norfolk-live"); err != nil {
		t.Fatalf("leaseSource: %v", err)
	} else {
		release()
	}
}

func TestAddSourceWithoutNameKeepsRandomID(t *testing.T) {
	s := newNamedTestStore()
	src, err := s.AddSource(context.Background(), input("mongodb://host", "db", "audit"))
	if err != nil {
		t.Fatal(err)
	}
	if !generatedID.MatchString(src.ID) {
		t.Fatalf("ID = %q, want 32 hex characters as before", src.ID)
	}
}

func TestAddSourceRefusesAChosenNameAnotherSourceHolds(t *testing.T) {
	s := newNamedTestStore()
	if _, err := s.AddSource(context.Background(), named("norfolk-live", "mongodb://host", "norfolk", "audit")); err != nil {
		t.Fatal(err)
	}
	_, err := s.AddSource(context.Background(), named("norfolk-live", "mongodb://host", "other", "audit"))
	if !errors.Is(err, audit.ErrSourceIDTaken) || !errors.Is(err, audit.ErrInvalidInput) {
		t.Fatalf("err = %v, want ErrSourceIDTaken and ErrInvalidInput", err)
	}
	if errors.Is(err, audit.ErrDuplicate) {
		t.Fatal("a taken name must not read as an already-open collection")
	}
	if !strings.Contains(err.Error(), "name already used by another source") {
		t.Fatalf("message = %q", err)
	}
	items, _ := s.Sources(context.Background())
	if len(items) != 1 {
		t.Fatalf("%d sources after the refusal, want 1", len(items))
	}
}

func TestAddSourceRefusesInvalidChosenNames(t *testing.T) {
	s := newNamedTestStore()
	bad := []string{
		"ab", strings.Repeat("a", 49), "Norfolk-Live", "norfolk live", "norfolk_live", "-norfolk", "norfolk-", "nor--folk",
		"norfolk/live", "..", "schema", "stats", "demo-west", "demo", "null",
		"sql-held", "blackbox", // lanes of the tracing screen that are not audit sources
		"0123456789abcdef0123456789abcdef", // the shape of a generated id
		"nörfolk",
	}
	for _, id := range bad {
		_, err := s.AddSource(context.Background(), named(id, "mongodb://host", "db", "audit"))
		if !errors.Is(err, audit.ErrSourceIDInvalid) || !errors.Is(err, audit.ErrInvalidInput) {
			t.Errorf("name %q: err = %v, want ErrSourceIDInvalid", id, err)
		}
	}
	if items, _ := s.Sources(context.Background()); len(items) != 0 {
		t.Fatalf("%d sources opened by invalid names", len(items))
	}
	for _, id := range []string{"abc", "norfolk-live", "a1-b2-c3", strings.Repeat("a", 48), "customer-42"} {
		if err := audit.ValidateSourceID(id); err != nil {
			t.Errorf("name %q refused: %v", id, err)
		}
	}
}

func TestChosenNameIsNeverReusedForADifferentSource(t *testing.T) {
	ctx := context.Background()
	s := newNamedTestStore()
	if _, err := s.AddSource(ctx, named("norfolk-live", "mongodb://host", "norfolk", "audit")); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteSource(ctx, "norfolk-live"); err != nil {
		t.Fatal(err)
	}
	// A different customer may not take the name over, even though nothing holds it now.
	if _, err := s.AddSource(ctx, named("norfolk-live", "mongodb://host", "suffolk", "audit")); !errors.Is(err, audit.ErrSourceIDTaken) {
		t.Fatalf("different source reused the name: err = %v", err)
	}
	if _, err := s.AddSource(ctx, named("norfolk-live", "mongodb://other-host", "norfolk", "audit")); !errors.Is(err, audit.ErrSourceIDTaken) {
		t.Fatalf("same database on another server reused the name: err = %v", err)
	}
	// The same source may come back under its own name.
	src, err := s.AddSource(ctx, named("norfolk-live", "mongodb://host", "norfolk", "audit"))
	if err != nil || src.ID != "norfolk-live" {
		t.Fatalf("same source re-added: %+v, %v", src, err)
	}
}

func TestRemovedRandomIDIsNotHandedOutAsAChosenNameAndIsNotRemembered(t *testing.T) {
	ctx := context.Background()
	s := newNamedTestStore()
	src, err := s.AddSource(ctx, input("mongodb://host", "db", "audit"))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteSource(ctx, src.ID); err != nil {
		t.Fatal(err)
	}
	// A generated id has the shape of 32 hex characters, which a chosen name may not have, so it is refused as an invalid name ...
	if _, err := s.AddSource(ctx, named(src.ID, "mongodb://host", "elsewhere", "audit")); !errors.Is(err, audit.ErrSourceIDInvalid) {
		t.Fatalf("a removed random id as a chosen name: err = %v, want ErrSourceIDInvalid", err)
	}
	// ... so nothing has to be remembered for it: only the names a person chose are kept after a source is removed.
	if n := len(s.retired); n != 0 {
		t.Fatalf("%d removed ids remembered for a source with a random id, want 0", n)
	}
	chosen, err := s.AddSource(ctx, named("norfolk-live", "mongodb://host", "norfolk", "audit"))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteSource(ctx, chosen.ID); err != nil {
		t.Fatal(err)
	}
	if _, kept := s.retired["norfolk-live"]; !kept || len(s.retired) != 1 {
		t.Fatalf("remembered names = %v, want only norfolk-live", s.retired)
	}
}

func TestLegacyRandomIDsStillWorkNextToChosenNames(t *testing.T) {
	ctx := context.Background()
	s := newNamedTestStore()
	legacy, err := s.AddSource(ctx, input("mongodb://host", "legacy", "audit"))
	if err != nil {
		t.Fatal(err)
	}
	chosen, err := s.AddSource(ctx, named("norfolk-live", "mongodb://host", "norfolk", "audit"))
	if err != nil {
		t.Fatal(err)
	}
	items, _ := s.Sources(ctx)
	if len(items) != 2 {
		t.Fatalf("%d sources, want 2", len(items))
	}
	for _, id := range []string{legacy.ID, chosen.ID} {
		if _, release, err := s.leaseSource(id); err != nil {
			t.Fatalf("leaseSource(%q): %v", id, err)
		} else {
			release()
		}
	}
	if err := s.DeleteSource(ctx, legacy.ID); err != nil {
		t.Fatal(err)
	}
}

// The store lives in memory: after a restart the same name comes back through the saved link (see the sourcelinks and server tests),
// and a fresh store holds no tombstones, so the name is free for the source that owns it.
func TestChosenNameComesBackInAFreshStore(t *testing.T) {
	ctx := context.Background()
	first := newNamedTestStore()
	if _, err := first.AddSource(ctx, named("norfolk-live", "mongodb://host", "norfolk", "audit")); err != nil {
		t.Fatal(err)
	}
	second := newNamedTestStore()
	src, err := second.AddSource(ctx, named("norfolk-live", "mongodb://host", "norfolk", "audit"))
	if err != nil || src.ID != "norfolk-live" {
		t.Fatalf("fresh store: %+v, %v", src, err)
	}
}

// A source that was opened and then refused straight away is discarded, not removed: its name is not reserved for it, so the source the
// name really belongs to can still be opened under it. A plain removal does reserve the name.
func TestDiscardedSourceDoesNotReserveItsName(t *testing.T) {
	ctx := context.Background()
	s := newNamedTestStore()
	if _, err := s.AddSource(ctx, named("norfolk-live", "mongodb://host", "suffolk", "audit")); err != nil {
		t.Fatal(err)
	}
	if err := s.DiscardSource(ctx, "norfolk-live"); err != nil {
		t.Fatal(err)
	}
	if items, _ := s.Sources(ctx); len(items) != 0 {
		t.Fatalf("%d sources still open after the discard", len(items))
	}
	if n := len(s.retired); n != 0 {
		t.Fatalf("a discarded source left %d reservations", n)
	}
	if src, err := s.AddSource(ctx, named("norfolk-live", "mongodb://host", "norfolk", "audit")); err != nil || src.ID != "norfolk-live" {
		t.Fatalf("the name's owner was refused after a discard: %+v, %v", src, err)
	}
	if err := s.DeleteSource(ctx, "norfolk-live"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddSource(ctx, named("norfolk-live", "mongodb://host", "suffolk", "audit")); !errors.Is(err, audit.ErrSourceIDTaken) {
		t.Fatalf("a removed name went to a different source: %v", err)
	}
	if err := s.DiscardSource(ctx, "no-such-source"); !errors.Is(err, audit.ErrNotFound) {
		t.Fatalf("discarding an unknown source: %v", err)
	}
}
