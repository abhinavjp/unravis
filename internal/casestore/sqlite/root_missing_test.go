package sqlite

import (
	"errors"
	"io/fs"
	"os"
	"strings"
	"testing"

	"api-audit-explorer/internal/casestore"
)

// BL-1332: the cases folder can go away under a running store (a temp cleaner, a
// person, a drive). The store names that, never shows it as "no cases", and works
// again once the folder is back.
func TestBL1332CasesFolderGoneIsNamedAndRecovers(t *testing.T) {
	s, root := newTestStore(t)
	id := mustCreate(t, s, "kept").ID
	away := root + "-away"
	if err := os.Rename(root, away); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		list, err := s.List(cctx)
		if !errors.Is(err, casestore.ErrRootMissing) || !errors.Is(err, fs.ErrNotExist) || list != nil {
			t.Fatalf("List without the folder = %v, %v, want ErrRootMissing", list, err)
		}
		if strings.Contains(err.Error(), root) {
			t.Fatalf("the error names the folder: %v", err)
		}
	}
	if _, err := s.Create(cctx, "new one"); !errors.Is(err, casestore.ErrRootMissing) {
		t.Fatalf("Create without the folder: %v, want ErrRootMissing", err)
	}
	if err := os.Rename(away, root); err != nil {
		t.Fatal(err)
	}
	list, err := s.List(cctx)
	if err != nil || len(list) != 1 || list[0].ID != id {
		t.Fatalf("List with the folder back = %v, %v", list, err)
	}
}
