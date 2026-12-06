package sqlite

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"api-audit-explorer/internal/casestore"
	"api-audit-explorer/internal/casestore/storetest"
	"api-audit-explorer/internal/masterkey"
	"api-audit-explorer/internal/sealedfile"
)

// roFixture is a cases folder built with the production code: one case of each kind, all stores closed.
type roFixture struct {
	root                    string
	prot                    sealedfile.Protector
	dpapi, master, ownKeyed casestore.CaseID
}

const (
	roDPAPITitle  = "RO dpapi case title"
	roMasterTitle = "RO master case title"
	roOwnTitle    = "RO own key case title"
)

func buildRoFixture(t *testing.T) roFixture {
	t.Helper()
	ctx := context.Background()
	kr := rewrapKeyring(t, "correct horse battery")
	root := filepath.Join(t.TempDir(), "cases")
	p := storetest.RandomProtector()
	mkind := casestore.KindDPAPI
	s := newStoreAt(t, root, p, func(o *Options) {
		o.Protectors = keyringLookup(kr)
		o.NewCaseKind = func() string { return mkind }
		o.KeyParams = masterkey.Params{Time: 1, Memory: 16 << 10, Threads: 1}
	})
	f := roFixture{root: root, prot: p}
	d := mustCreate(t, s, roDPAPITitle)
	c := mustOpen(t, s, d.ID)
	mustImport(t, c, "one", 3)
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	f.dpapi = d.ID
	mkind = casestore.KindMasterKey
	m := mustCreate(t, s, roMasterTitle)
	f.master = m.ID
	own, _, err := s.CreateWithKey(ctx, roOwnTitle, "", []byte("separate case passphrase"))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.LockCaseKey(own.ID); err != nil {
		t.Fatal(err)
	}
	f.ownKeyed = own.ID
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	kr.Lock()
	return f
}

type roFile struct {
	dir   bool
	size  int64
	mtime int64
	sum   string
	mode  fs.FileMode
}

// roSnapshot is the whole tree under root: path, size, mtime in ns, mode, SHA-256 of the content, and the DACL of the root and of each
// case folder (Windows).
func roSnapshot(t *testing.T, root string) map[string]roFile {
	t.Helper()
	out := map[string]roFile{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		fi, err := os.Lstat(path)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		e := roFile{dir: d.IsDir(), size: fi.Size(), mtime: fi.ModTime().UnixNano(), mode: fi.Mode()}
		if d.IsDir() {
			e.sum = aclText(t, path)
		} else {
			b, err := os.ReadFile(path) //nolint:gosec // G304: test reads its own temp tree
			if err != nil {
				return err
			}
			h := sha256.Sum256(b)
			e.sum = hex.EncodeToString(h[:])
		}
		out[rel] = e
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func roDiff(a, b map[string]roFile) []string {
	var d []string
	for k, v := range a {
		if w, ok := b[k]; !ok {
			d = append(d, "gone: "+k)
		} else if v != w {
			d = append(d, fmt.Sprintf("changed: %s %+v -> %+v", k, v, w))
		}
	}
	for k := range b {
		if _, ok := a[k]; !ok {
			d = append(d, "new: "+k)
		}
	}
	sort.Strings(d)
	return d
}

func TestReadOnlyWritesNothing(t *testing.T) {
	ctx := context.Background()
	f := buildRoFixture(t)
	before := roSnapshot(t, f.root)

	r, err := NewReadOnly(Options{Root: f.root, Protector: f.prot})
	if err != nil {
		t.Fatal(err)
	}
	rows, err := r.List(ctx)
	if err != nil || len(rows) != 3 {
		t.Fatalf("List = %d rows, %v", len(rows), err)
	}
	for _, id := range []casestore.CaseID{f.dpapi, f.master, f.ownKeyed} {
		_, _ = r.Entry(ctx, id)
		r.Kinds(id)
	}
	if _, err := r.Entry(ctx, casestore.CaseID("aaaaaaaaaaaaaaaaaaaaaaaaaa")); !errors.Is(err, casestore.ErrNotFound) {
		t.Fatalf("Entry of an unknown id = %v, want ErrNotFound", err)
	}
	after := roSnapshot(t, f.root)
	if d := roDiff(before, after); len(d) > 0 {
		t.Fatalf("a read changed the tree: %s", strings.Join(d, "; "))
	}
	for p := range after {
		for _, bad := range []string{".lock", "-wal", "-shm", ".tmp", "case.db-journal"} {
			if strings.HasSuffix(p, bad) {
				t.Errorf("a read made %s", p)
			}
		}
	}
}

// The snapshot has to be able to see a write, or the test above proves nothing.
func TestReadOnlySnapshotSeesAWrite(t *testing.T) {
	f := buildRoFixture(t)
	before := roSnapshot(t, f.root)
	if err := os.WriteFile(filepath.Join(f.root, string(f.dpapi), "x.lock"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if len(roDiff(before, roSnapshot(t, f.root))) == 0 {
		t.Fatal("the snapshot did not see a new file")
	}
}

func TestNewReadOnlyOnAMissingRootIsNotFoundAndMakesNothing(t *testing.T) {
	root := filepath.Join(t.TempDir(), "cases")
	_, err := NewReadOnly(Options{Root: root, Protector: storetest.RandomProtector()})
	if !errors.Is(err, casestore.ErrNotFound) {
		t.Fatalf("NewReadOnly on a missing root = %v, want ErrNotFound", err)
	}
	if _, err := os.Stat(root); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the root was made: %v", err)
	}
	if _, err := NewReadOnly(Options{Protector: storetest.RandomProtector()}); err == nil {
		t.Fatal("an empty root was accepted")
	}
}

func TestNewReadOnlyRefusesARootThatIsAFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "cases")
	if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := NewReadOnly(Options{Root: p, Protector: storetest.RandomProtector()}); !errors.Is(err, casestore.ErrReparsePoint) {
		t.Fatalf("a file as the root = %v, want ErrReparsePoint", err)
	}
}

func TestNewReadOnlyDoesNotChangeAnExistingEmptyRoot(t *testing.T) {
	root := filepath.Join(t.TempDir(), "cases")
	if err := os.Mkdir(root, 0o755); err != nil { //nolint:gosec // G301: test temp folder
		t.Fatal(err)
	}
	before := roSnapshot(t, root)
	aclBefore := aclText(t, root)
	r, err := NewReadOnly(Options{Root: root, Protector: storetest.RandomProtector()})
	if err != nil {
		t.Fatal(err)
	}
	if rows, err := r.List(context.Background()); err != nil || len(rows) != 0 {
		t.Fatalf("List of an empty root = %v, %v", rows, err)
	}
	if d := roDiff(before, roSnapshot(t, root)); len(d) > 0 || aclText(t, root) != aclBefore {
		t.Fatalf("an empty root was changed: %v", d)
	}
}

// A dpapi case is read; a master-key case and a case with its own key are locked, with nothing of theirs in the row.
func TestReadOnlyAnswersByKind(t *testing.T) {
	ctx := context.Background()
	f := buildRoFixture(t)
	r, err := NewReadOnly(Options{Root: f.root, Protector: f.prot})
	if err != nil {
		t.Fatal(err)
	}
	rows, err := r.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	by := map[casestore.CaseID]casestore.CaseInfo{}
	for _, row := range rows {
		by[row.ID] = row
	}
	d := by[f.dpapi]
	if d.Title != roDPAPITitle || d.Created.IsZero() || d.Imports != 1 || d.Bytes <= 0 {
		t.Errorf("dpapi row = %+v", d)
	}
	if k, m := r.Kinds(f.dpapi); k != casestore.KindDPAPI || m != casestore.KindDPAPI {
		t.Errorf("dpapi kinds = %q %q", k, m)
	}
	m := by[f.master]
	if m.Title != "(locked)" || !m.Created.IsZero() || m.Imports != 0 || m.Bytes != 0 || m.Closed != nil {
		t.Errorf("master row = %+v", m)
	}
	if k, _ := r.Kinds(f.master); k != casestore.KindMasterKey {
		t.Errorf("master kind = %q", k)
	}
	o := by[f.ownKeyed]
	if !o.OwnKey || !o.KeyLocked || !o.Created.IsZero() || o.Imports != 0 || o.Bytes != 0 {
		t.Errorf("own key row = %+v", o)
	}
	if k, _ := r.Kinds(f.ownKeyed); k != casestore.KindCaseKey {
		t.Errorf("own key kind = %q", k)
	}
	if _, err := r.Entry(ctx, f.ownKeyed); !errors.Is(err, casestore.ErrCaseLocked) {
		t.Errorf("Entry of the own key case = %v, want ErrCaseLocked", err)
	}
	if e, err := r.Entry(ctx, f.dpapi); err != nil || len(e.History) == 0 {
		t.Errorf("Entry of the dpapi case = %+v, %v", e, err)
	}
	if e, err := r.Entry(ctx, f.master); err != nil || e.Title != "(locked)" {
		t.Errorf("Entry of the master case = %+v, %v", e, err)
	}
	if k, m := r.Kinds(casestore.CaseID("../../x")); k != "" || m != "" {
		t.Errorf("Kinds of a path = %q %q", k, m)
	}
	// The title of a locked case is not in its file in plain either (so a read of the file could not give it).
	for id, title := range map[casestore.CaseID]string{f.master: roMasterTitle, f.ownKeyed: roOwnTitle} {
		if b, _ := os.ReadFile(filepath.Join(f.root, string(id), manifestName)); bytes.Contains(b, []byte(title)) {
			t.Errorf("title in plain in %s", id)
		}
	}
}
