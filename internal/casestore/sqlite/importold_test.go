package sqlite

import (
	"context"
	"crypto/sha256"
	"os"
	"path/filepath"
	"testing"

	"api-audit-explorer/internal/casestore"
	"api-audit-explorer/internal/casestore/storetest"
)

// folderHashes is every file in dir with its content hash, to show a folder was only read.
func folderHashes(t *testing.T, dir string) map[string][32]byte {
	t.Helper()
	out := map[string][32]byte{}
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, rerr := os.ReadFile(p)
		if rerr != nil {
			return rerr
		}
		rel, _ := filepath.Rel(dir, p)
		out[rel] = sha256.Sum256(b)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestImportOldCasesCopiesAndLeavesTheOldFolderAlone(t *testing.T) {
	ctx := context.Background()
	oldProt := storetest.RandomProtector()
	oldRoot := filepath.Join(t.TempDir(), "old")
	old := newStoreAt(t, oldRoot, oldProt)
	a := mustCreate(t, old, "Payroll slowdown")
	ca := mustOpen(t, old, a.ID)
	mustImport(t, ca, "one", 3)
	if err := ca.Close(); err != nil {
		t.Fatal(err)
	}
	b := mustCreate(t, old, "Second case")
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}
	// A folder that is not a case, and a case whose database is gone, are not copied and not harmed.
	if err := os.WriteFile(filepath.Join(oldRoot, "notes.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(oldRoot, string(b.ID), dbName)); err != nil {
		t.Fatal(err)
	}
	before := folderHashes(t, oldRoot)

	shared, _ := newTestStore(t)
	res, err := shared.ImportOldCases(ctx, oldRoot, oldProt)
	if err != nil {
		t.Fatal(err)
	}
	byOld := map[string]OldCaseResult{}
	for _, r := range res {
		byOld[r.OldID] = r
	}
	if len(res) != 2 || byOld[string(a.ID)].Status != OldCopied || byOld[string(b.ID)].Status != OldSkipped || byOld[string(b.ID)].Reason == "" {
		t.Fatalf("results: %+v", res)
	}
	got := byOld[string(a.ID)]
	if got.Title != "Payroll slowdown" || got.NewID == "" || got.NewID == string(a.ID) {
		t.Fatalf("copied case: %+v", got)
	}
	c := mustOpen(t, shared, casestore.CaseID(got.NewID))
	if _, events, _ := counts(t, c); events != 3 {
		t.Fatalf("the copy has %d events, want 3", events)
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	if c.Info().Closed != nil {
		t.Fatal("a copied case must stay open, not start the retention clock")
	}
	if after := folderHashes(t, oldRoot); len(after) != len(before) {
		t.Fatalf("old folder changed: %d files, was %d", len(after), len(before))
	} else {
		for k, v := range before {
			if after[k] != v {
				t.Fatalf("old file %s changed", k)
			}
		}
	}

	// A second run copies nothing new.
	again, err := shared.ImportOldCases(ctx, oldRoot, oldProt)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range again {
		if r.OldID == string(a.ID) && r.Status != OldAlready {
			t.Fatalf("second run: %+v", r)
		}
	}
	list, err := shared.List(ctx)
	if err != nil || len(list) != 1 {
		t.Fatalf("shared list %v, %v", list, err)
	}
}

func TestImportOldCasesSkipsACaseSealedForAnotherAccount(t *testing.T) {
	oldProt := storetest.RandomProtector()
	oldRoot := filepath.Join(t.TempDir(), "old")
	old := newStoreAt(t, oldRoot, oldProt)
	mustCreate(t, old, "Not yours")
	_ = old.Close()
	shared, _ := newTestStore(t)
	res, err := shared.ImportOldCases(context.Background(), oldRoot, storetest.RandomProtector())
	if err != nil || len(res) != 1 || res[0].Status != OldSkipped || res[0].Reason == "" {
		t.Fatalf("%+v, %v", res, err)
	}
	if list, _ := shared.List(context.Background()); len(list) != 0 {
		t.Fatalf("nothing should be added: %v", list)
	}
}

func TestImportOldCasesNoOldFolder(t *testing.T) {
	shared, _ := newTestStore(t)
	res, err := shared.ImportOldCases(context.Background(), filepath.Join(t.TempDir(), "none"), storetest.RandomProtector())
	if err != nil || res != nil {
		t.Fatalf("%+v, %v", res, err)
	}
}

func TestImportOldCasesSkipsAnOwnPasswordCaseByCodeAndDoesNotOfferIt(t *testing.T) {
	ctx := context.Background()
	oldProt := storetest.RandomProtector()
	oldRoot := filepath.Join(t.TempDir(), "old")
	old := newStoreAt(t, oldRoot, oldProt)
	keyed, _, err := old.CreateWithKey(ctx, "Secret title", "", []byte("a long enough pass phrase 123"))
	if err != nil {
		t.Fatal(err)
	}
	plain := mustCreate(t, old, "Plain one")
	_ = old.Close()

	shared, _ := newTestStore(t)
	if n := shared.OldCasesLeft(oldRoot); n != 1 {
		t.Fatalf("offered %d, want only the plain case", n)
	}
	res, err := shared.ImportOldCases(ctx, oldRoot, oldProt)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range res {
		switch r.OldID {
		case string(keyed.ID):
			if r.Status != OldSkipped || r.Title == "" || r.Title == "Secret title" || r.Reason == "" {
				t.Fatalf("keyed case: %+v", r)
			}
		case string(plain.ID):
			if r.Status != OldCopied {
				t.Fatalf("plain case: %+v", r)
			}
		}
	}
}
