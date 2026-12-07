package casespike

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/casestore"
	"api-audit-explorer/internal/casestore/sqlite"
	"api-audit-explorer/internal/evidence"
	"api-audit-explorer/internal/importer"
	"api-audit-explorer/internal/masterkey"
	"api-audit-explorer/internal/sealedfile"
)

const titlePrefix = "OPS R0 synthetic title "

type unavailableProtector struct{ attempts int }

func (*unavailableProtector) Protect([]byte) ([]byte, error) {
	return nil, errors.New("key-free reader cannot protect")
}

func (p *unavailableProtector) Unprotect([]byte) ([]byte, error) {
	p.attempts++
	return nil, errors.New("key-free reader has no DPAPI key")
}

func TestOfflineCaseMetadata(t *testing.T) {
	ctx := context.Background()
	base := t.TempDir()
	const pass = "synthetic spike passphrase"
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
	root := filepath.Join(base, "cases")
	opts := sqlite.Options{Root: root, Protector: machine, MinFreeBytes: -1}
	kind := casestore.KindDPAPI
	writeOpts := opts
	writeOpts.NewCaseKind = func() string { return kind }
	writeOpts.Protectors = func(string) (sealedfile.Protector, error) { return ring, nil }
	writeOpts.KeyParams = masterkey.Params{Time: 1, Memory: 16 << 10, Threads: 1}
	writer := newStore(t, writeOpts)
	dpapiCase, err := writer.Create(ctx, titlePrefix+"machine")
	if err != nil {
		t.Fatal(err)
	}
	kind = casestore.KindMasterKey
	masterCase, err := writer.Create(ctx, titlePrefix+"master")
	if err != nil {
		t.Fatal(err)
	}
	ownCase, _, err := writer.CreateWithKey(ctx, titlePrefix+"own", "", []byte("separate case passphrase"))
	if err != nil {
		t.Fatal(err)
	}
	expected := map[casestore.CaseID]string{
		dpapiCase.ID: casestore.KindDPAPI, masterCase.ID: casestore.KindMasterKey, ownCase.ID: casestore.KindCaseKey,
	}
	for id := range expected {
		addEvent(t, writer, id)
	}
	if err := writer.CloseCase(ctx, masterCase.ID); err != nil {
		t.Fatal(err)
	}
	if err := writer.LockCaseKey(ownCase.ID); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	ring.Lock()

	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	var found int
	for _, entry := range entries {
		if entry.IsDir() {
			if _, ok := expected[casestore.CaseID(entry.Name())]; ok {
				found++
			}
		}
	}
	if found != len(expected) {
		t.Fatalf("discovered %d case directories, want %d", found, len(expected))
	}
	for id, want := range expected {
		for _, path := range []string{
			filepath.Join(root, string(id), "case.key"),
			filepath.Join(root, string(id), "manifest.dat"),
			filepath.Join(root, ".index", string(id)+".dat"),
		} {
			raw, err := os.ReadFile(path) //nolint:gosec // G304: test-only temp path
			if err != nil {
				t.Fatal(err)
			}
			got, blob, err := casestore.UnwrapSealed(raw)
			if err != nil || got != want || len(blob) == 0 || bytes.Contains(blob, []byte(titlePrefix)) {
				t.Fatalf("%s: kind=%q err=%v, want sealed %s", filepath.Base(path), got, err, want)
			}
		}
	}

	// List reads only file metadata and sealed manifests. This new store has
	// no master ring, per-case key cache, or working DPAPI protector.
	noKey := &unavailableProtector{}
	noKeyOpts := opts
	noKeyOpts.Protector = noKey
	fresh := newStore(t, noKeyOpts)
	rows, err := fresh.List(ctx)
	if err != nil || len(rows) != len(expected) {
		t.Fatalf("key-free list: rows=%d err=%v", len(rows), err)
	}
	for _, row := range rows {
		kind, ok := expected[row.ID]
		if !ok || row.Closed != nil || row.Imports != 0 || row.Bytes != 0 ||
			!row.Created.IsZero() || row.Archive != nil || row.Mark != "" || len(row.History) != 0 {
			t.Fatalf("unexpected key-free metadata: %+v", row)
		}
		switch kind {
		case casestore.KindDPAPI:
			if row.Title != "(unreadable case)" || row.OwnKey || row.KeyLocked {
				t.Fatalf("unexpected DPAPI row: %+v", row)
			}
		case casestore.KindMasterKey:
			if row.Title != "(locked)" || row.OwnKey || row.KeyLocked {
				t.Fatalf("unexpected master-key row: %+v", row)
			}
		case casestore.KindCaseKey:
			if row.Title != "(locked)" || !row.OwnKey || !row.KeyLocked || len(row.KeyEnding) != 4 {
				t.Fatalf("unexpected own-key row: %+v", row)
			}
		}
		t.Logf("key-free %s: id rediscovered, label=%q ownKey=%t keyLocked=%t endingVisible=%t, state/time/import data absent",
			kind, row.Title, row.OwnKey, row.KeyLocked, row.KeyEnding != "")
	}
	if noKey.attempts != 1 {
		t.Fatalf("expected one failed DPAPI manifest unseal, got %d", noKey.attempts)
	}
	t.Log("sealed case.key, manifest.dat and .index payloads observed for all 3 cases, each seeded with 1 event")

	// Positive control: a fresh handle with the machine protector reads the
	// DPAPI case directly. No backend, keyring or owner profile is involved.
	c, err := newStore(t, opts).Open(ctx, dpapiCase.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	imports, err := c.Imports(ctx)
	if err != nil || len(imports) != 1 {
		t.Fatalf("machine DPAPI read: imports=%+v err=%v", imports, err)
	}
	events, err := c.Events(ctx, casestore.EventQuery{Limit: 2})
	if err != nil || len(events) != 1 {
		t.Fatalf("machine DPAPI read: events=%d err=%v", len(events), err)
	}
	t.Log("fresh machine-scope reader recovered 1 import and 1 event from files")
}

func newStore(t *testing.T, opts sqlite.Options) *sqlite.Store {
	t.Helper()
	s, err := sqlite.New(opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func addEvent(t *testing.T, store *sqlite.Store, id casestore.CaseID) {
	t.Helper()
	ctx := context.Background()
	c, err := store.Open(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	const source = "ops-spike.csv"
	meta := casestore.ImportMeta{Importer: source, FileName: "synthetic.csv", HostLabel: "spike", TZRule: "utc-field",
		AckGating: true, AckText: "Synthetic fixture."}
	start := time.Date(2001, 2, 3, 4, 5, 6, 0, time.UTC)
	ev := evidence.Event{EvidenceID: evidence.EventID(string(id), source, "synthetic", 2, 0),
		Source: source, Kind: "cpu", Host: "spike", Start: start, End: start.Add(time.Second), Line: 2, TZRule: "utc-field"}
	res, err := c.Import(ctx, meta, strings.NewReader("synthetic data\n"), func(r io.Reader, emit func(evidence.Event) error) (importer.Report, error) {
		if _, err := io.Copy(io.Discard, r); err != nil {
			return importer.Report{}, err
		}
		return importer.Report{Importer: source, Rows: 1, Emitted: 1}, emit(ev)
	})
	if err != nil || res.Report.Emitted != 1 {
		t.Fatalf("seed event: result=%+v err=%v", res, err)
	}
}
