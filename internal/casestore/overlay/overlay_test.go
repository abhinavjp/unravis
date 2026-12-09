package overlay

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"api-audit-explorer/internal/casestore"
	"api-audit-explorer/internal/casestore/sqlite"
	"api-audit-explorer/internal/casestore/storetest"
)

func newPair(t *testing.T) (*Store, *sqlite.Store, *sqlite.Store) {
	t.Helper()
	dir := t.TempDir()
	old, err := sqlite.New(sqlite.Options{Root: filepath.Join(dir, "old"), Protector: storetest.RandomProtector(), MinFreeBytes: -1})
	if err != nil {
		t.Fatal(err)
	}
	shared, err := sqlite.New(sqlite.Options{Root: filepath.Join(dir, "shared"), Protector: storetest.RandomProtector(), MinFreeBytes: -1, KeepRootACL: true})
	if err != nil {
		t.Fatal(err)
	}
	s := New(shared, old)
	t.Cleanup(func() { _ = s.Close() })
	return s, shared, old
}

func TestListJoinsBothAndEachCallGoesToItsOwnStore(t *testing.T) {
	ctx := context.Background()
	s, shared, old := newPair(t)
	a, err := old.Create(ctx, "Earlier case")
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.Create(ctx, "New case")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := shared.Open(ctx, a.ID); err == nil {
		t.Fatal("the shared store must not hold the earlier case")
	}
	list, err := s.List(ctx)
	if err != nil || len(list) != 2 {
		t.Fatalf("list %v, %v", list, err)
	}
	titles := map[string]bool{}
	for _, c := range list {
		titles[c.Title] = true
	}
	if !titles["Earlier case"] || !titles["New case"] {
		t.Fatalf("titles %v", titles)
	}
	if !s.IsOld(a.ID) || s.IsOld(b.ID) {
		t.Fatal("IsOld wrong")
	}
	if n := s.OldCount(ctx); n != 1 {
		t.Fatalf("OldCount %d", n)
	}
	c, err := s.Open(ctx, a.ID)
	if err != nil || c.Info().Title != "Earlier case" {
		t.Fatalf("open earlier: %v", err)
	}
	_ = c.Close()
	// An archive-side call on the earlier case lands on the earlier store.
	if err := s.AddHistory(ctx, a.ID, casestore.HistoryRestoredFromFile, "x"); err != nil {
		t.Fatalf("AddHistory on earlier case: %v", err)
	}
	// Erasing an earlier case erases it there and leaves the shared one alone.
	if err := s.Erase(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	if list, _ := s.List(ctx); len(list) != 1 || list[0].Title != "New case" {
		t.Fatalf("after erase: %v", list)
	}
}

func TestNoEarlierStoreBehavesAsTheSharedStore(t *testing.T) {
	ctx := context.Background()
	shared, err := sqlite.New(sqlite.Options{Root: filepath.Join(t.TempDir(), "s"), Protector: storetest.RandomProtector(), MinFreeBytes: -1, KeepRootACL: true})
	if err != nil {
		t.Fatal(err)
	}
	s := New(shared, nil)
	defer func() { _ = s.Close() }()
	if _, err := s.Create(ctx, "Only"); err != nil {
		t.Fatal(err)
	}
	if list, err := s.List(ctx); err != nil || len(list) != 1 {
		t.Fatalf("%v %v", list, err)
	}
	if s.OldCount(ctx) != 0 || s.IsOld("aaaaaaaaaaaaaaaaaaaaaaaaaa") {
		t.Fatal("no earlier store means none")
	}
}

func TestAnEarlierFolderThatIsGoneNeverHidesTheSharedCases(t *testing.T) {
	ctx := context.Background()
	s, _, old := newPair(t)
	if _, err := old.Create(ctx, "Earlier"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Create(ctx, "Shared one"); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(old.Root()); err != nil {
		t.Fatal(err)
	}
	list, err := s.List(ctx)
	if err != nil || len(list) != 1 || list[0].Title != "Shared one" {
		t.Fatalf("%v %v", list, err)
	}
}

func TestKeyKindAndRewrapAskTheStoreThatHoldsTheCase(t *testing.T) {
	ctx := context.Background()
	s, _, old := newPair(t)
	a, err := old.Create(ctx, "Earlier")
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.Create(ctx, "New")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []casestore.CaseID{a.ID, b.ID} {
		kind, err := s.CaseKind(id)
		if err != nil || kind != casestore.KindDPAPI {
			t.Fatalf("CaseKind(%s) = %q, %v", id, kind, err)
		}
		if s.NeedsRewrap(id) {
			t.Fatalf("NeedsRewrap(%s)", id)
		}
	}
}
