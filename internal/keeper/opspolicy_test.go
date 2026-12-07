package keeper

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"api-audit-explorer/internal/history"
)

// OPS-R4b-1: the AI-readable policy and its operations.

func newTestPolicy(t *testing.T) (*OpsPolicy, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "opspolicy.dat")
	return NewOpsPolicy(path, xorProtector{}), path
}

func TestOpsPolicyMarkLookupAndGeneration(t *testing.T) {
	p, _ := newTestPolicy(t)
	if marks, gen, err := p.Marks(); err != nil || len(marks) != 0 || gen != 0 {
		t.Fatalf("a new policy is empty: %v %d %v", marks, gen, err)
	}
	h := newHarness(t, nil)
	rec, err := NewMongoStore(h.client).Remember("Audit prod", mongoLink, "events", true)
	if err != nil {
		t.Fatal(err)
	}
	gen, err := p.Mark(OpsMark{LinkID: rec.ID, Fingerprint: LinkFingerprint(rec), Database: "audit", Collection: "events", Ops: []string{"requests", "analyze"}})
	if err != nil || gen != 1 {
		t.Fatalf("mark: %d %v", gen, err)
	}
	m, _, ok, err := p.Lookup(rec)
	if err != nil || !ok || m.Database != "audit" || strings.Join(m.Ops, ",") != "analyze,requests" {
		t.Fatalf("lookup: %+v %v %v", m, ok, err)
	}
	// A rewritten link (another address) is no longer the marked one, though its id is the same.
	changed := rec
	changed.URI = "mongodb://other.example.test:27017"
	if _, _, ok, _ := p.Lookup(changed); ok {
		t.Fatal("a rewritten link must read as unmarked")
	}
	changed = rec
	changed.Username = "someone-else"
	if _, _, ok, _ := p.Lookup(changed); ok {
		t.Fatal("another user must read as unmarked")
	}
	renamed := rec
	renamed.Label = "Renamed"
	if _, _, ok, _ := p.Lookup(renamed); !ok {
		t.Fatal("a rename keeps the mark")
	}
	if gen, err := p.Unmark(rec.ID); err != nil || gen != 2 {
		t.Fatalf("unmark: %d %v", gen, err)
	}
	if _, _, ok, _ := p.Lookup(rec); ok {
		t.Fatal("unmarked must read as unmarked")
	}
}

func TestOpsPolicyFailsClosed(t *testing.T) {
	p, path := newTestPolicy(t)
	if _, err := p.Mark(OpsMark{LinkID: "a", Fingerprint: "f", Database: "d", Collection: "c", Ops: []string{"requests"}}); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{"garbage": []byte("not sealed at all"), "empty": {}} {
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		if _, _, err := p.Marks(); err != ErrPolicyUnavailable {
			t.Errorf("%s: want unavailable, got %v", name, err)
		}
		if _, _, ok, err := p.Lookup(history.Recent{ID: "a"}); ok || err != ErrPolicyUnavailable {
			t.Errorf("%s: lookup must refuse: %v %v", name, ok, err)
		}
		if _, err := p.Mark(OpsMark{LinkID: "b", Fingerprint: "f", Database: "d", Collection: "c", Ops: []string{"requests"}}); err != ErrPolicyUnavailable {
			t.Errorf("%s: a damaged policy must not be overwritten silently: %v", name, err)
		}
	}
	// An operation outside the typed list, a duplicate and an empty list are refused.
	p2, _ := newTestPolicy(t)
	for name, ops := range map[string][]string{"raw find": {"find"}, "aggregate": {"aggregate"}, "empty": nil, "duplicate": {"analyze", "analyze"}} {
		if _, err := p2.Mark(OpsMark{LinkID: "a", Fingerprint: "f", Database: "d", Collection: "c", Ops: ops}); err != ErrPolicyInvalid {
			t.Errorf("%s: want invalid, got %v", name, err)
		}
	}
}

func TestOpsMarkOperationsAreForAnAdministratorOnly(t *testing.T) {
	h := newHarness(t, nil)
	h.backend.Policy, _ = newTestPolicy(t)
	h.backend.registerOpsPolicy(h.server)
	rec, err := NewMongoStore(h.client).Remember("Audit prod", mongoLink, "events", true)
	if err != nil {
		t.Fatal(err)
	}
	args := OpsMarkArgs{ID: rec.ID, Database: "audit", Collection: "events", Ops: []string{"requests"}}
	call := func(c Caller, op string, a any, out any) error {
		return NewClient(h.l.Dialer(c)).Call(context.Background(), op, a, out)
	}
	person := Caller{SID: testSID, Name: `PC\analyst`, PID: 1, Session: 1}
	admin := Caller{SID: "S-1-5-21-9-9-9-500", Name: `PC\admin`, PID: 2, Session: 1, Elevated: true}
	for name, c := range map[string]Caller{
		"an ordinary person":    person,
		"SYSTEM":                {SID: "S-1-5-18", PID: 3, Session: 0, Elevated: true},
		"SYSTEM interactive":    {SID: "S-1-5-18", PID: 4, Session: 1, Elevated: true},
		"an admin in session 0": {SID: "S-1-5-21-9-9-9-500", PID: 5, Session: 0, Elevated: true},
	} {
		if wireCode(call(c, OpOpsMark, args, nil)) != CodeRefused {
			t.Errorf("%s may not mark", name)
		}
		if wireCode(call(c, OpOpsUnmark, IDArgs{ID: rec.ID}, nil)) != CodeRefused {
			t.Errorf("%s may not unmark", name)
		}
	}
	var rep OpsMarkReply
	if err := call(admin, OpOpsMark, args, &rep); err != nil || rep.Generation != 1 {
		t.Fatalf("admin mark: %+v %v", rep, err)
	}
	// Unknown link, and a bad operation.
	if wireCode(call(admin, OpOpsMark, OpsMarkArgs{ID: "missing", Database: "a", Collection: "b", Ops: []string{"requests"}}, nil)) != CodeNotFound {
		t.Error("a link that is not saved cannot be marked")
	}
	if wireCode(call(admin, OpOpsMark, OpsMarkArgs{ID: rec.ID, Database: "a", Collection: "b", Ops: []string{"aggregate"}}, nil)) != CodeInvalid {
		t.Error("a raw aggregate cannot be marked")
	}
	// An ordinary person may list; SYSTEM may not.
	var list OpsMarksReply
	if err := call(person, OpOpsMarks, nil, &list); err != nil || len(list.Marks) != 1 || !list.Marks[0].Current || list.Marks[0].Label != "Audit prod" {
		t.Fatalf("list: %+v %v", list, err)
	}
	if wireCode(call(Caller{SID: "S-1-5-18", PID: 6, Session: 0}, OpOpsMarks, nil, nil)) != CodeRefused {
		t.Error("SYSTEM may not list")
	}
	// A saved link that is gone shows as stale (a link whose content changed has another id, so it was never marked; the unit test above
	// covers the same-id case through the fingerprint).
	if err := h.backend.Mongo.Delete(rec.ID); err != nil {
		t.Fatal(err)
	}
	if err := call(person, OpOpsMarks, nil, &list); err != nil {
		t.Fatal(err)
	}
	for _, m := range list.Marks {
		if m.ID == rec.ID && m.Current {
			t.Error("a deleted link must show as stale")
		}
	}
	h.noSecrets()
}
