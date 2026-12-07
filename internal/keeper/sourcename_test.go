package keeper

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"api-audit-explorer/internal/audit"
)

// BL-892: a refusal of a chosen source name made inside the key keeper reaches this process as the same error the local store gives,
// so the HTTP layer can answer 409 (taken) or 400 (invalid) with the name codes.
func TestBL892SourceNameRefusalsCrossTheKeeperWire(t *testing.T) {
	for _, tc := range []struct {
		name string
		sent error
		is   error
		kind string
	}{
		{"taken", audit.NewSourceIDTakenError(), audit.ErrSourceIDTaken, "source-name-taken"},
		{"invalid", fmt.Errorf("%w: %w", audit.ErrInvalidInput, audit.ErrSourceIDInvalid), audit.ErrSourceIDInvalid, "source-name-invalid"},
	} {
		var we *WireError
		if !errors.As(auditWireError(tc.sent), &we) || we.Code != CodeAudit {
			t.Fatalf("%s: must cross as an audit wire error, got %v", tc.name, auditWireError(tc.sent))
		}
		if !strings.Contains(string(we.Detail), tc.kind) {
			t.Fatalf("%s: the kinds %s do not name %q", tc.name, we.Detail, tc.kind)
		}
		back := auditNative(we)
		if !errors.Is(back, tc.is) || !errors.Is(back, audit.ErrInvalidInput) {
			t.Fatalf("%s: lost on the wire: %v", tc.name, back)
		}
		if tc.is == audit.ErrSourceIDTaken && (errors.Is(back, audit.ErrSourceIDInvalid) || errors.Is(back, audit.ErrDuplicate)) {
			t.Fatalf("%s: a taken name must not turn into another refusal: %v", tc.name, back)
		}
	}
}

// The same, through the real pipe: the keeper's own repository refuses the name.
func TestBL892KeeperRefusesAChosenNameOverThePipe(t *testing.T) {
	h := newHarness(t, nil)
	ctx := context.Background()
	in := h.rememberMongo(mongoSecret)
	args := func(id, collection string) AuditAddArgs {
		return AuditAddArgs{
			ID: id, Instance: "abc123", Label: in.Label, Database: in.Database, Collection: collection,
			Connection: audit.ConnectionInput{URI: in.URI, Username: in.Username, AuthSource: in.AuthSource, TLSMode: in.TLSMode, SavedConnectionID: in.SavedConnectionID},
		}
	}
	var src audit.Source
	if err := h.client.Call(ctx, OpAuditAdd, args("norfolk-live", "events"), &src); err != nil || src.ID != "norfolk-live" {
		t.Fatalf("first add: %+v %v", src, err)
	}
	err := auditErr(h.client.Call(ctx, OpAuditAdd, args("norfolk-live", "other"), &src))
	if !errors.Is(err, audit.ErrSourceIDTaken) || !errors.Is(err, audit.ErrInvalidInput) {
		t.Fatalf("a taken name: %v", err)
	}
	err = auditErr(h.client.Call(ctx, OpAuditAdd, args("Not A Name", "other"), &src))
	if !errors.Is(err, audit.ErrSourceIDInvalid) || !errors.Is(err, audit.ErrInvalidInput) {
		t.Fatalf("an invalid name: %v", err)
	}
}

// A name freed in this Unravis's own repository is not handed to a different source through the keeper (and the reverse), because the
// keeper and the local store each only remember the names they removed themselves.
func TestBL892NameFreedOnOneSideIsNotHandedToADifferentSourceOnTheOther(t *testing.T) {
	ctx := context.Background()

	t.Run("removed locally, asked for through the keeper", func(t *testing.T) {
		h := newHarness(t, nil)
		r := NewAuditRouter(&fakeHosted{prefix: "local"}, h.client)
		if _, err := r.AddSource(ctx, audit.SourceInput{ID: "norfolk-live", Password: "typed", Label: "Norfolk", Database: "audit", Collection: "events"}); err != nil {
			t.Fatal(err)
		}
		if err := r.DeleteSource(ctx, "norfolk-live"); err != nil {
			t.Fatal(err)
		}
		in := h.rememberMongo(mongoSecret)
		in.ID = "norfolk-live"
		in.Collection = "other"
		if _, err := r.AddHeldSource(ctx, in); !errors.Is(err, audit.ErrSourceIDTaken) {
			t.Fatalf("a different collection took the freed name: %v", err)
		}
		for _, repo := range h.hosted.repos() {
			if items, _ := repo.Sources(ctx); len(items) != 0 {
				t.Fatalf("the keeper still holds %+v after the refusal", items)
			}
		}
		in.Collection = "events"
		if src, err := r.AddHeldSource(ctx, in); err != nil || src.ID != "norfolk-live" {
			t.Fatalf("the same collection could not come back under its name: %+v %v", src, err)
		}
	})

	t.Run("removed from the keeper, asked for locally", func(t *testing.T) {
		h := newHarness(t, nil)
		local := &fakeHosted{prefix: "local"}
		r := NewAuditRouter(local, h.client)
		in := h.rememberMongo(mongoSecret)
		in.ID = "norfolk-live"
		if _, err := r.AddHeldSource(ctx, in); err != nil {
			t.Fatal(err)
		}
		if err := r.DeleteSource(ctx, "norfolk-live"); err != nil {
			t.Fatal(err)
		}
		other := audit.SourceInput{ID: "norfolk-live", Password: "typed", Label: "Other", Database: in.Database, Collection: "other"}
		if _, err := r.AddSource(ctx, other); !errors.Is(err, audit.ErrSourceIDTaken) {
			t.Fatalf("a different collection took the freed name: %v", err)
		}
		if items, _ := local.Sources(ctx); len(items) != 0 {
			t.Fatalf("the local repository still holds %+v after the refusal", items)
		}
		other.Collection = in.Collection
		if src, err := r.AddSource(ctx, other); err != nil || src.ID != "norfolk-live" {
			t.Fatalf("the same collection could not come back under its name: %+v %v", src, err)
		}
	})

	t.Run("a removed source without a chosen name leaves nothing behind", func(t *testing.T) {
		h := newHarness(t, nil)
		// A generated id is 32 lowercase hex characters (the fake repository's own ids are shorter, so the source is placed directly).
		const generated = "0123456789abcdef0123456789abcdef"
		local := &fakeHosted{prefix: "local", sources: []audit.Source{{ID: generated, SelectionKey: "audit/events"}}}
		r := NewAuditRouter(local, h.client)
		if err := r.DeleteSource(ctx, generated); err != nil {
			t.Fatal(err)
		}
		if len(r.retired) != 0 {
			t.Fatalf("the router remembers %v for a source that had no chosen name", r.retired)
		}
	})
}

// Two requests for one name at the same time, one through the keeper and one local: exactly one is opened.
func TestBL892TwoConcurrentAddsOfOneNameOpenOnlyOne(t *testing.T) {
	h := newHarness(t, nil)
	ctx := context.Background()
	for i := 0; i < 5; i++ {
		r := NewAuditRouter(&fakeHosted{prefix: "local"}, h.client)
		name := fmt.Sprintf("norfolk-%d", i)
		held := h.rememberMongo(mongoSecret)
		held.ID, held.Collection = name, "held"
		var wg sync.WaitGroup
		errs := make([]error, 2)
		wg.Add(2)
		go func() {
			defer wg.Done()
			_, errs[0] = r.AddHeldSource(ctx, held)
		}()
		go func() {
			defer wg.Done()
			_, errs[1] = r.AddSource(ctx, audit.SourceInput{ID: name, Password: "typed", Label: "L", Database: "audit", Collection: "local"})
		}()
		wg.Wait()
		ok := 0
		for _, err := range errs {
			if err == nil {
				ok++
			} else if !errors.Is(err, audit.ErrSourceIDTaken) {
				t.Fatalf("round %d: the refused add said %v, want the name is taken", i, err)
			}
		}
		items, _ := r.Sources(ctx)
		if ok != 1 || len(items) != 1 {
			t.Fatalf("round %d: %d adds succeeded and %d sources are open, want 1 and 1", i, ok, len(items))
		}
		_ = r.Close(ctx)
	}
}
