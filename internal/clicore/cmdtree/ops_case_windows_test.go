//go:build windows

package cmdtree

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"api-audit-explorer/internal/casestore"
	"api-audit-explorer/internal/casestore/sqlite"
	"api-audit-explorer/internal/evidence"
	"api-audit-explorer/internal/importer"
	"api-audit-explorer/internal/masterkey"
	"api-audit-explorer/internal/sealedfile"
)

// A real cases folder, made with the production code and the machine-scope DPAPI protector (what a reader run by another account on
// this PC can unseal), one case of each kind. Every store is closed before the reader looks.
type realCases struct {
	root                  string
	dpapi, master, own    casestore.CaseID
	dpapiT, masterT, ownT string
}

func buildRealCases(t *testing.T) realCases {
	t.Helper()
	ctx := context.Background()
	base := t.TempDir()
	const pass = "synthetic passphrase for the ops case test"
	if err := masterkey.Setup(base, []byte(pass)); err != nil {
		t.Fatal(err)
	}
	ring, err := masterkey.Unlock(base, []byte(pass))
	if err != nil {
		t.Fatal(err)
	}
	defer ring.Lock()
	machine, err := sealedfile.LocalMachine()
	if err != nil {
		t.Fatal(err)
	}
	rc := realCases{root: filepath.Join(base, "cases"), dpapiT: "OPS R3 dpapi title", masterT: "OPS R3 master title", ownT: "OPS R3 own key title"}
	kind := casestore.KindDPAPI
	s, err := sqlite.New(sqlite.Options{Root: rc.root, Protector: machine, MinFreeBytes: -1,
		NewCaseKind: func() string { return kind },
		Protectors:  func(string) (sealedfile.Protector, error) { return ring, nil },
		KeyParams:   masterkey.Params{Time: 1, Memory: 16 << 10, Threads: 1}})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	d, err := s.Create(ctx, rc.dpapiT)
	if err != nil {
		t.Fatal(err)
	}
	rc.dpapi = d.ID
	realImport(t, s, d.ID)
	kind = casestore.KindMasterKey
	m, err := s.Create(ctx, rc.masterT)
	if err != nil {
		t.Fatal(err)
	}
	rc.master = m.ID
	o, _, err := s.CreateWithKey(ctx, rc.ownT, "", []byte("separate case passphrase"))
	if err != nil {
		t.Fatal(err)
	}
	rc.own = o.ID
	if err := s.LockCaseKey(o.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	return rc
}

func realImport(t *testing.T, s *sqlite.Store, id casestore.CaseID) {
	t.Helper()
	ctx := context.Background()
	c, err := s.Open(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	const source = "ops-case.csv"
	start := time.Date(2001, 2, 3, 4, 5, 6, 0, time.UTC)
	ev := evidence.Event{EvidenceID: evidence.EventID(string(id), source, "synthetic", 2, 0), Source: source, Kind: "cpu", Host: "h", Start: start, End: start.Add(time.Second), Line: 2, TZRule: "utc-field"}
	meta := casestore.ImportMeta{Importer: source, FileName: "synthetic.csv", HostLabel: "h", TZRule: "utc-field", AckGating: true, AckText: "Synthetic fixture."}
	res, err := c.Import(ctx, meta, strings.NewReader("synthetic data\n"), func(r io.Reader, emit func(evidence.Event) error) (importer.Report, error) {
		if _, err := io.Copy(io.Discard, r); err != nil {
			return importer.Report{}, err
		}
		return importer.Report{Importer: source, Rows: 1, Emitted: 1}, emit(ev)
	})
	if err != nil || res.Report.Emitted != 1 {
		t.Fatalf("seed import: %+v %v", res, err)
	}
}

// snapshotTree is every path under root with its size, mtime (ns), a SHA-256 of the content, and the DACL (SDDL) of the root and of each folder.
func snapshotTree(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		fi, err := os.Lstat(p)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		line := fmt.Sprintf("%s|dir=%v|size=%d|mtime=%d|mode=%v", rel, d.IsDir(), fi.Size(), fi.ModTime().UnixNano(), fi.Mode())
		if d.IsDir() {
			sd, err := windows.GetNamedSecurityInfo(p, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
			if err != nil {
				return err
			}
			line += "|sddl=" + sd.String()
		} else {
			b, err := os.ReadFile(p) //nolint:gosec // G304: test-only path under a temp directory
			if err != nil {
				return err
			}
			h := sha256.Sum256(b)
			line += "|sha=" + hex.EncodeToString(h[:])
		}
		out = append(out, line)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(out)
	return out
}

// recordingCases wraps the real read-only view and records every call.
type recordingCases struct {
	inner   opsCaseSource
	entries []casestore.CaseID
	kinds   []casestore.CaseID
	reads   []casestore.CaseID
	lists   int
}

func (r *recordingCases) List(ctx context.Context) ([]casestore.CaseInfo, error) {
	r.lists++
	return r.inner.List(ctx)
}
func (r *recordingCases) Entry(ctx context.Context, id casestore.CaseID) (casestore.CaseInfo, error) {
	r.entries = append(r.entries, id)
	return r.inner.Entry(ctx, id)
}
func (r *recordingCases) Kinds(id casestore.CaseID) (string, string) {
	r.kinds = append(r.kinds, id)
	return r.inner.Kinds(id)
}

func (r *recordingCases) ReadEvents(ctx context.Context, id casestore.CaseID, q sqlite.EventsRead) (sqlite.EventsResult, error) {
	r.reads = append(r.reads, id)
	return r.inner.ReadEvents(ctx, id, q)
}

func useRealCases(t *testing.T, rc realCases) (*recordingCases, *[]string) {
	t.Helper()
	oldRoot, oldOpen := casesRoot, opsCaseOpen
	t.Cleanup(func() { casesRoot, opsCaseOpen = oldRoot, oldOpen })
	rec := &recordingCases{}
	var roots []string
	casesRoot = func() (string, error) { return rc.root, nil }
	opsCaseOpen = func(root string) (opsCaseSource, error) {
		roots = append(roots, root)
		ro, err := sqlite.NewReadOnly(sqlite.Options{Root: root}) // the real default: the machine-scope DPAPI protector
		if err != nil {
			return nil, err
		}
		rec.inner = ro
		return rec, nil
	}
	return rec, &roots
}

// The whole product path on a real folder of all three kinds: the tree (files, sizes, mtimes, content hashes and the folder ACLs) is
// the same before and after `ops case list` and `ops case show` of every case, and nothing new appears (no lock, wal or shm file).
func TestOpsCaseCommandsWriteNothingOnARealCasesFolder(t *testing.T) {
	rc := buildRealCases(t)
	e := newOpsEnv(t).seed()
	rec, roots := useRealCases(t, rc)
	before := snapshotTree(t, rc.root)

	var outs []string
	r := run(t, nil, "ops", "case", "list", "--include-archived", "--json")
	if r.code != 0 {
		t.Fatalf("list: %+v", r)
	}
	outs = append(outs, r.out)
	codes := map[casestore.CaseID]int{}
	for _, id := range []casestore.CaseID{rc.dpapi, rc.master, rc.own} {
		s := run(t, nil, "ops", "case", "show", string(id), "--json")
		codes[id] = s.code
		outs = append(outs, s.out)
	}
	after := snapshotTree(t, rc.root)
	if strings.Join(before, "\n") != strings.Join(after, "\n") {
		t.Fatalf("the cases folder changed:\nbefore:\n%s\nafter:\n%s", strings.Join(before, "\n"), strings.Join(after, "\n"))
	}
	for _, l := range after {
		for _, bad := range []string{".lock", "-wal", "-shm", "-journal"} {
			if strings.Contains(strings.SplitN(l, "|", 2)[0], bad) {
				t.Errorf("a read made %s", l)
			}
		}
	}
	if codes[rc.dpapi] != 0 || codes[rc.master] != 4 || codes[rc.own] != 4 {
		t.Errorf("exit codes = %v, want dpapi 0, masterkey 4, casekey 4", codes)
	}

	// The only folder the reader opened is the root; the only ids it asked about are cases it had listed.
	for _, root := range *roots {
		if root != rc.root {
			t.Errorf("opened %q", root)
		}
	}
	for _, id := range append(append([]casestore.CaseID{}, rec.entries...), rec.kinds...) {
		if id != rc.dpapi && id != rc.master && id != rc.own {
			t.Errorf("asked about %q", id)
		}
	}

	// A dpapi case is readable; the others say locked and nothing else, and their titles are nowhere in any answer.
	list := caseData(t, outs[0])["cases"].([]any)
	by := map[string]map[string]any{}
	for _, x := range list {
		row := x.(map[string]any)
		by[row["id"].(string)] = row
	}
	dp := by[string(rc.dpapi)]
	if dp["kind"] != "dpapi" || dp["state"] != "open" || dp["locked"] != false || dp["imports"] != float64(1) || dp["bytes"].(float64) <= 0 ||
		dp["title"].(map[string]any)["text"] != rc.dpapiT || dp["created"] == nil {
		t.Errorf("dpapi row = %v", dp)
	}
	for id, kind := range map[casestore.CaseID]string{rc.master: "masterkey", rc.own: "casekey"} {
		row := by[string(id)]
		if keysOf(row) != "id,kind,locked,state" || row["kind"] != kind || row["locked"] != true || row["state"] != "locked" {
			t.Errorf("%s row = %v", kind, row)
		}
	}
	all := strings.Join(outs, "\n")
	for _, title := range []string{rc.masterT, rc.ownT} {
		if strings.Contains(all, title) {
			t.Errorf("the title %q is in an answer", title)
		}
	}
	if d := caseData(t, outs[2]); keysOf(d) != "id,kind,locked" {
		t.Errorf("locked show = %v", d)
	}
	if recs := e.records(); len(recs) != 4 {
		t.Errorf("%d audit lines, want 4", len(recs))
	}
}

// Without the change the real constructor would make the folder: a missing cases folder stays missing, and the answer is the fixed words.
func TestOpsCaseOnAMissingCasesFolderMakesNothing(t *testing.T) {
	newOpsEnv(t)
	root := filepath.Join(t.TempDir(), "profile", "APIAuditExplorer", "cases")
	oldRoot := casesRoot
	t.Cleanup(func() { casesRoot = oldRoot })
	casesRoot = func() (string, error) { return root, nil }
	r := run(t, nil, "ops", "case", "list", "--json")
	if r.code != 5 || errMessage(t, r) != "No cases were found in the shared install of this PC." {
		t.Fatalf("%+v", r)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(filepath.Dir(root)), "APIAuditExplorer")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("a folder was made: %v", err)
	}
	if _, err := os.Stat(root); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the cases folder was made: %v", err)
	}
	if strings.Contains(r.err, "profile") {
		t.Errorf("a path was echoed: %s", r.err)
	}
}

// The whole product path for the DATABASE verbs on a real folder (a dpapi case with one event, a master-key case and a case with its own
// key): `case series`, `case events` and `audit` read the one event, the locked cases answer locked, the tree (files, sizes, mtimes,
// hashes, folder ACLs) is identical afterwards and nothing new appears (no lock, wal, shm or journal file).
func TestOpsCaseDatabaseVerbsReadARealCasesFolderAndWriteNothing(t *testing.T) {
	rc := buildRealCases(t)
	newOpsEnv(t).seed()
	rec, _ := useRealCases(t, rc)
	before := snapshotTree(t, rc.root)
	win := []string{"--from", "2001-02-03T04:00:00Z", "--to", "2001-02-03T05:00:00Z", "--json"}

	ev := run(t, nil, append([]string{"ops", "case", "events", string(rc.dpapi)}, win...)...)
	if ev.code != 0 {
		t.Fatalf("events: %+v", ev)
	}
	rows := caseData(t, ev.out)["events"].([]any)
	if len(rows) != 1 {
		t.Fatalf("events = %v", rows)
	}
	row := rows[0].(map[string]any)
	if row["kind"] != "other" || row["source"] != "other" || row["start"] != "2001-02-03T04:05:06.000Z" {
		t.Errorf("event row = %v", row)
	}
	if _, has := row["host"]; has {
		t.Errorf("the host is printed without --include-text: %v", row)
	}
	withText := run(t, nil, append([]string{"ops", "case", "events", string(rc.dpapi), "--include-text"}, win...)...)
	if h, _ := caseData(t, withText.out)["events"].([]any)[0].(map[string]any)["host"].(map[string]any); h == nil || h["untrusted"] != true {
		t.Errorf("--include-text host = %v", withText.out)
	}

	se := run(t, nil, append([]string{"ops", "case", "series", string(rc.dpapi)}, win...)...)
	if se.code != 0 {
		t.Fatalf("series: %+v", se)
	}
	if d := caseData(t, se.out); d["total"] != float64(1) || len(d["cells"].([]any)) != 1 {
		t.Errorf("series = %v", d)
	}

	for _, id := range []casestore.CaseID{rc.master, rc.own} {
		l := run(t, nil, append([]string{"ops", "case", "events", string(id)}, win...)...)
		if l.code != 4 {
			t.Errorf("events of a locked case: exit %d, want 4: %+v", l.code, l)
		}
		if d := caseData(t, l.out); keysOf(d) != "id,kind,locked" {
			t.Errorf("locked answer = %v", d)
		}
		if strings.Contains(l.out, rc.masterT) || strings.Contains(l.out, rc.ownT) {
			t.Errorf("a locked title is in the answer: %s", l.out)
		}
	}

	au := run(t, nil, append([]string{"ops", "audit"}, win...)...)
	if au.code != 0 {
		t.Fatalf("audit: %+v", au)
	}
	d := caseData(t, au.out)
	outcomes := map[string]string{}
	for _, c := range d["cases"].([]any) {
		m := c.(map[string]any)
		outcomes[m["id"].(string)] = m["outcome"].(string)
	}
	if outcomes[string(rc.dpapi)] != "read" || outcomes[string(rc.master)] != "locked" || outcomes[string(rc.own)] != "locked" || len(d["events"].([]any)) != 1 {
		t.Errorf("audit outcomes = %v, events = %v", outcomes, d["events"])
	}

	after := snapshotTree(t, rc.root)
	if strings.Join(before, "\n") != strings.Join(after, "\n") {
		t.Fatalf("the cases folder changed:\nbefore:\n%s\nafter:\n%s", strings.Join(before, "\n"), strings.Join(after, "\n"))
	}
	for _, l := range after {
		for _, bad := range []string{".lock", "-wal", "-shm", "-journal", ".tmp"} {
			if strings.Contains(strings.SplitN(l, "|", 2)[0], bad) {
				t.Errorf("a read made %s", l)
			}
		}
	}
	for _, id := range rec.reads {
		if id != rc.dpapi && id != rc.master && id != rc.own {
			t.Errorf("read an event of %q", id)
		}
	}
}
