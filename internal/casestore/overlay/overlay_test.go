package overlay

import (
	"context"
	"errors"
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

func TestAnEarlierCaseWithItsOwnPasswordIsListedLockedAndUnlocksInPlace(t *testing.T) {
	ctx := context.Background()
	s, _, old := newPair(t)
	a, _, err := old.CreateWithKey(ctx, "Locked earlier", "0123456789abcdef0123456789abcdef", []byte("a long enough password 1"))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.LockCaseKey(a.ID); err != nil {
		t.Fatal(err)
	}
	list, err := s.List(ctx)
	if err != nil || len(list) != 1 || list[0].ID != a.ID {
		t.Fatalf("the locked earlier case must be listed: %v %v", list, err)
	}
	if info, err := s.CaseKey(a.ID); err != nil || !info.Has || !info.Locked {
		t.Fatalf("CaseKey = %+v, %v", info, err)
	}
	if _, err := s.Open(ctx, a.ID); !errors.Is(err, casestore.ErrCaseLocked) {
		t.Fatalf("a locked case must not open: %v", err)
	}
	if err := s.UnlockCase(ctx, a.ID, []byte("wrong password here 99")); err == nil {
		t.Fatal("a wrong password must be refused")
	}
	if err := s.UnlockCase(ctx, a.ID, []byte("a long enough password 1")); err != nil {
		t.Fatalf("unlock: %v", err)
	}
	c, err := s.Open(ctx, a.ID)
	if err != nil || c.Info().Title != "Locked earlier" {
		t.Fatalf("open after unlock: %v", err)
	}
	_ = c.Close()
}

// Every CaseKeyer call that names a case goes to the store that holds it: an earlier case's key can be checked, changed and removed,
// and an earlier case without a key can be given one, in place.
func TestCaseKeyCallsOnAnEarlierCaseGoToTheEarlierStore(t *testing.T) {
	ctx := context.Background()
	s, shared, old := newPair(t)
	pw, pw2 := []byte("a long enough password 1"), []byte("another long password 22")
	a, _, err := old.CreateWithKey(ctx, "Keyed earlier", "0123456789abcdef0123456789abcdef", pw)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UnlockCase(ctx, a.ID, pw); err != nil {
		t.Fatalf("unlock: %v", err)
	}
	if check, err := s.CaseKeyCheck(a.ID); err != nil || check == "" {
		t.Fatalf("CaseKeyCheck of an unlocked earlier case = %q, %v", check, err)
	}
	if _, _, err := s.CaseArchiveKey(a.ID); !errors.Is(err, ErrEarlierCase) {
		t.Fatalf("an earlier case is never archived, so it has no archive key: %v", err)
	}
	if _, err := s.CaseProtectors(a.ID)(casestore.KindCaseKey); err != nil {
		t.Fatalf("CaseProtectors of an unlocked earlier case: %v", err)
	}
	if err := s.ChangeCaseKey(ctx, a.ID, pw, pw2); err != nil {
		t.Fatalf("ChangeCaseKey on an earlier case: %v", err)
	}
	if err := s.RemoveCaseKey(ctx, a.ID, pw2); err != nil {
		t.Fatalf("RemoveCaseKey on an earlier case: %v", err)
	}
	if info, err := s.CaseKey(a.ID); err != nil || info.Has {
		t.Fatalf("after remove CaseKey = %+v, %v", info, err)
	}
	b, err := old.Create(ctx, "Plain earlier")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetCaseKey(ctx, b.ID, pw); err != nil {
		t.Fatalf("SetCaseKey on an earlier case: %v", err)
	}
	if info, err := s.CaseKey(b.ID); err != nil || !info.Has {
		t.Fatalf("after set CaseKey = %+v, %v", info, err)
	}
	if list, _ := shared.List(ctx); len(list) != 0 {
		t.Fatalf("the shared store gained cases: %v", list)
	}
}

// A case id in neither store goes to the shared store and is not found there.
func TestCaseKeyCallsOnAnUnknownCaseAreNotFound(t *testing.T) {
	ctx := context.Background()
	s, _, _ := newPair(t)
	if err := s.SetCaseKey(ctx, casestore.CaseID("abcdefghijklmnopqrstuvwxyz"), []byte("a long enough password 1")); !errors.Is(err, casestore.ErrNotFound) {
		t.Fatalf("SetCaseKey on an unknown case = %v, want ErrNotFound", err)
	}
}
