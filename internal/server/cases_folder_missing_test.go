package server

import (
	"bytes"
	"context"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"api-audit-explorer/internal/casestore"
	"api-audit-explorer/internal/casestore/sqlite"
	"api-audit-explorer/internal/casestore/storetest"
	"api-audit-explorer/internal/importer"
)

// BL-1332: the case list answered 500 without a cause once its folder was gone,
// for as long as the app ran. It now says what is wrong, and answers again when
// the folder is back.
func TestBL1332CaseListNamesAMissingFolderAndRecovers(t *testing.T) {
	root := filepath.Join(t.TempDir(), "cases")
	store, err := sqlite.New(sqlite.Options{Root: root, Protector: storetest.RandomProtector(), MinFreeBytes: -1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if _, err := store.Create(context.Background(), "Kept case"); err != nil {
		t.Fatal(err)
	}
	e := &caseEnv{t: t}
	e.h = New(&fakeRepository{}, testAssets(), testToken, false, WithCases(store, mustHosts(t, hostsDoc), importer.NewRegistry()))

	if err := os.Rename(root, root+"-away"); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		res := e.get("/api/cases")
		if res.Code != http.StatusServiceUnavailable || !strings.Contains(res.Body.String(), `"reason":"cases-folder-missing"`) {
			t.Fatalf("list without the folder: %d %s", res.Code, res.Body)
		}
	}
	if err := os.Rename(root+"-away", root); err != nil {
		t.Fatal(err)
	}
	if res := e.get("/api/cases"); res.Code != http.StatusOK || !strings.Contains(res.Body.String(), "Kept case") {
		t.Fatalf("list with the folder back: %d %s", res.Code, res.Body)
	}
}

type listFails struct {
	casestore.Store
	err error
}

func (s listFails) List(context.Context) ([]casestore.CaseInfo, error) { return nil, s.err }

// Any other failure of the list stays a 500, but the log holds the system's own
// reason, without the path.
func TestBL1332CaseListFailureLeavesItsCauseInTheLog(t *testing.T) {
	logs := &bytes.Buffer{}
	fail := &fs.PathError{Op: "open", Path: "/home/someone/private/cases", Err: syscall.EMFILE} // winok: a made-up path inside an error, never opened
	h := New(&fakeRepository{}, testAssets(), testToken, false, WithLogger(bufLogger(logs)),
		WithCases(listFails{casestore.NewMemory(), fail}, mustHosts(t, hostsDoc), importer.NewRegistry()))
	e := &caseEnv{t: t, h: h}
	if res := e.get("/api/cases"); res.Code != http.StatusInternalServerError {
		t.Fatalf("status %d", res.Code)
	}
	if got := logs.String(); !strings.Contains(got, syscall.EMFILE.Error()) || strings.Contains(got, "private") {
		t.Fatalf("log: %s", got)
	}
}
