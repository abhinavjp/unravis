package keeper

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
)

// BL-1007: one mark may list several databases.

var opsAdmin = Caller{SID: "S-1-5-21-9-9-9-500", Name: `PC\admin`, PID: 2, Session: 1, Elevated: true}

func opsCall(h *harness, c Caller, op string, args, out any) error {
	return NewClient(h.l.Dialer(c)).Call(context.Background(), op, args, out)
}

func opsDBHarness(t *testing.T) (*harness, string) {
	t.Helper()
	h := opsHarness(t, true)
	rec, err := NewMongoStore(h.client).Remember("Audit prod", withPassword(mongoLink, mongoSecret), "events", true)
	if err != nil {
		t.Fatal(err)
	}
	return h, rec.ID
}

func opsReadDB(h *harness, id, database string) error {
	rc, err := h.sys().Open(context.Background(), OpOpsRead, OpsReadArgs{ID: id, Op: "analyze", Database: database}, nil)
	if err != nil {
		return err
	}
	return rc.Close()
}

func TestOpsSeveralDatabasesReadOnlyTheListedOnes(t *testing.T) {
	h, id := opsDBHarness(t)
	args := OpsMarkArgs{ID: id, Databases: []string{"pay_uk", "pay_de"}, Collection: "events", Ops: []string{"analyze"}}
	if err := opsCall(h, opsAdmin, OpOpsMark, args, nil); err != nil {
		t.Fatal(err)
	}
	for _, db := range []string{"pay_uk", "pay_de"} {
		if err := opsReadDB(h, id, db); err != nil {
			t.Fatalf("%s: %v", db, err)
		}
		repos := h.hosted.repos()
		if got := repos[len(repos)-1].sources; len(got) != 1 || got[0].Database != db || got[0].Collection != "events" {
			t.Fatalf("%s: opened %+v", db, got)
		}
	}
	// Default deny: none named, another one, another letter case, a pattern, a list in one name.
	for _, db := range []string{"", "pay_fr", "PAY_UK", "pay_*", "*", "admin", "pay_uk,pay_de", "pay_uk "} {
		if err := opsReadDB(h, id, db); wireCode(err) != CodeRefused {
			t.Errorf("%q: want refused, got %v", db, err)
		}
	}
	if n := len(h.hosted.repos()); n != 2 {
		t.Fatalf("a refused read opened a repository (%d)", n)
	}
	var list OpsMarksReply
	if err := opsCall(h, opsAdmin, OpOpsMarks, nil, &list); err != nil || len(list.Marks) != 1 || list.Marks[0].Database != "" || strings.Join(list.Marks[0].Databases, ",") != "pay_de,pay_uk" {
		t.Fatalf("list: %+v %v", list, err)
	}
	if !strings.Contains(h.log.String(), "2 database(s)") || !strings.Contains(h.log.String(), "pay_de, pay_uk") {
		t.Error("the keeper log must list the marked databases")
	}
	// Marking again replaces the list: a database left out is refused at once.
	args.Databases = []string{"pay_de"}
	if err := opsCall(h, opsAdmin, OpOpsMark, args, nil); err != nil {
		t.Fatal(err)
	}
	if err := opsReadDB(h, id, "pay_uk"); wireCode(err) != CodeRefused {
		t.Fatalf("a removed database: %v", err)
	}
	if err := opsReadDB(h, id, ""); err != nil {
		t.Fatalf("one database needs no name: %v", err)
	}
	// A list of one is stored the old way.
	marks, _, err := h.backend.Policy.Marks()
	if err != nil || marks[0].Database != "pay_de" || marks[0].Databases != nil {
		t.Fatalf("canonical: %+v %v", marks, err)
	}
	h.noSecrets()
}

func TestOpsSeveralDatabasesRefusals(t *testing.T) {
	h, id := opsDBHarness(t)
	good := OpsMarkArgs{ID: id, Databases: []string{"a", "b"}, Collection: "events", Ops: []string{"analyze"}}
	if err := opsCall(h, opsAdmin, OpOpsMark, good, nil); err != nil {
		t.Fatal(err)
	}
	wider := good
	wider.Databases = []string{"a", "b", "payroll"}
	for name, c := range map[string]Caller{
		"an ordinary person":    {SID: testSID, PID: 1, Session: 1},
		"SYSTEM":                {SID: systemSID, PID: 3, Session: 0, Elevated: true},
		"SYSTEM interactive":    {SID: systemSID, PID: 4, Session: 1, Elevated: true},
		"an admin in session 0": {SID: opsAdmin.SID, PID: 5, Session: 0, Elevated: true},
	} {
		if wireCode(opsCall(h, c, OpOpsMark, wider, nil)) != CodeRefused {
			t.Errorf("%s may not widen the list", name)
		}
	}
	many := make([]string, MaxOpsDatabases+1)
	for i := range many {
		many[i] = fmt.Sprintf("db%03d", i)
	}
	bad := func(edit func(*OpsMarkArgs)) OpsMarkArgs {
		a := good
		edit(&a)
		return a
	}
	cases := map[string]OpsMarkArgs{
		"both forms":        bad(func(a *OpsMarkArgs) { a.Database = "a" }),
		"neither":           bad(func(a *OpsMarkArgs) { a.Databases = nil }),
		"too many":          bad(func(a *OpsMarkArgs) { a.Databases = many }),
		"duplicate":         bad(func(a *OpsMarkArgs) { a.Databases = []string{"a", "a"} }),
		"case duplicate":    bad(func(a *OpsMarkArgs) { a.Databases = []string{"a", "A"} }),
		"dot collection":    bad(func(a *OpsMarkArgs) { a.Collection = "system.users" }),
		"operator":          bad(func(a *OpsMarkArgs) { a.Collection = "$cmd" }),
		"bidi collection":   bad(func(a *OpsMarkArgs) { a.Collection = "ev\u202ents" }),
		"single bad string": bad(func(a *OpsMarkArgs) { a.Databases, a.Database = nil, "a b" }),
	}
	for _, name := range []string{"", "*", "a.b", "a/b", `a\b`, "a b", "$x", "mongodb://h", "a\u202eb", "a\nb", strings.Repeat("x", 121)} {
		cases["name "+name] = bad(func(a *OpsMarkArgs) { a.Databases = []string{"a", name} })
	}
	for name, a := range cases {
		if code := wireCode(opsCall(h, opsAdmin, OpOpsMark, a, nil)); code != CodeInvalid {
			t.Errorf("%q: want invalid, got %q", name, code)
		}
	}
	// An empty list (the client drops it, so send it by hand) and an unknown field are refused too.
	for name, raw := range map[string]string{"empty list": `{"id":"` + id + `","databases":[],"collection":"events","ops":["analyze"]}`,
		"all databases": `{"id":"` + id + `","allDatabases":true,"collection":"events","ops":["analyze"]}`} {
		if code := wireCode(opsCall(h, opsAdmin, OpOpsMark, json.RawMessage(raw), nil)); code != CodeInvalid {
			t.Errorf("%s: %q", name, code)
		}
	}
	// Nothing above changed the mark.
	marks, gen, err := h.backend.Policy.Marks()
	if err != nil || gen != 1 || strings.Join(marks[0].DatabaseNames(), ",") != "a,b" {
		t.Fatalf("the mark changed: %+v %d %v", marks, gen, err)
	}
}

// writeRawPolicy seals a policy document exactly as given.
func writeRawPolicy(t *testing.T, p *OpsPolicy, doc string) {
	t.Helper()
	sealed, err := p.protector.Protect([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p.path, sealed, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestOpsPolicyMigratesSingleDatabaseMarksWithoutWidening(t *testing.T) {
	h, id := opsDBHarness(t)
	rec, err := describeMongo(h.backend.Mongo, id)
	if err != nil {
		t.Fatal(err)
	}
	// The file a keeper before the list wrote, byte for byte in its fields.
	old := `{"linkId":"` + id + `","fingerprint":"` + LinkFingerprint(rec) + `","database":"audit","collection":"events","ops":["analyze"],"markedAt":"2026-12-07T00:00:00Z","markedBy":"S-1-5-21-1"}`
	writeRawPolicy(t, h.backend.Policy, `{"version":1,"generation":7,"marks":[`+old+`]}`)
	if err := opsReadDB(h, id, ""); err != nil {
		t.Fatalf("an old mark keeps working: %v", err)
	}
	if err := opsReadDB(h, id, "audit"); err != nil {
		t.Fatalf("naming its database: %v", err)
	}
	if err := opsReadDB(h, id, "other"); wireCode(err) != CodeRefused {
		t.Fatalf("an old mark is not widened: %v", err)
	}
	// Another link's change rewrites the file; the old mark is written exactly as it was (an older keeper can still read it).
	if _, err := h.backend.Policy.Mark(OpsMark{LinkID: "zz", Fingerprint: "f", Databases: []string{"one"}, Collection: "c", Ops: []string{"analyze"}}); err != nil {
		t.Fatal(err)
	}
	sealed, _ := os.ReadFile(h.backend.Policy.path)
	plain, err := h.backend.Policy.protector.Unprotect(sealed)
	if err != nil || !strings.Contains(string(plain), old) || strings.Contains(string(plain), `"databases"`) {
		t.Fatalf("rewritten: %s %v", plain, err)
	}
}

func TestOpsPolicyDamagedDatabaseListServesNothing(t *testing.T) {
	p, _ := newTestPolicy(t)
	for name, dbs := range map[string]string{
		"both":          `"database":"a","databases":["b","c"]`,
		"neither":       `"database":""`,
		"empty list":    `"databases":[]`,
		"list of one":   `"databases":["a"]`,
		"not sorted":    `"databases":["b","a"]`,
		"duplicate":     `"databases":["a","a"]`,
		"empty name":    `"databases":["","a"]`,
		"unknown field": `"database":"a","allDatabases":true`,
	} {
		writeRawPolicy(t, p, `{"version":1,"generation":1,"marks":[{"linkId":"a","fingerprint":"f",`+dbs+`,"collection":"c","ops":["analyze"],"markedAt":"2026-12-07T00:00:00Z","markedBy":"s"}]}`)
		if _, _, err := p.Marks(); err != ErrPolicyUnavailable {
			t.Errorf("%s: want unavailable, got %v", name, err)
		}
	}
}

func TestOpsPolicyNeverWritesAFileItCannotRead(t *testing.T) {
	p, _ := newTestPolicy(t)
	dbs := make([]string, MaxOpsDatabases)
	for i := range dbs {
		dbs[i] = fmt.Sprintf("d%03d%s", i, strings.Repeat("x", 100))
	}
	var err error
	stored := 0
	for ; stored < maxOpsMarks; stored++ {
		if _, err = p.Mark(OpsMark{LinkID: fmt.Sprint("l", stored), Fingerprint: "f", Databases: dbs, Collection: "c", Ops: []string{"analyze"}}); err != nil {
			break
		}
	}
	if err != ErrPolicyFull {
		t.Fatalf("want full, got %v after %d", err, stored)
	}
	if marks, _, err := p.Marks(); err != nil || len(marks) != stored || stored == 0 {
		t.Fatalf("the policy must stay readable: %d %v", len(marks), err)
	}
}

// The store trims a database name when it opens it, so a name with a Unicode space would open another database than the one marked.
func TestOpsMarkRefusesSpacesAndInvisibleCharacters(t *testing.T) {
	h, id := opsDBHarness(t)
	for _, r := range []rune{0x00a0, 0x2003, 0x3000, 0x3164, 0x115f, 0xffa0, 0xfe0f, 0x034f, 0x2800, 0x200b, 0xe0001} {
		for _, name := range []string{"pay" + string(r), string(r) + "pay", "pa" + string(r) + "y"} {
			a := OpsMarkArgs{ID: id, Databases: []string{"ok", name}, Collection: "events", Ops: []string{"analyze"}}
			if code := wireCode(opsCall(h, opsAdmin, OpOpsMark, a, nil)); code != CodeInvalid {
				t.Errorf("database %+q: want invalid, got %q", name, code)
			}
			a.Databases, a.Collection = []string{"ok"}, name
			if strings.TrimSpace(name) != name || r == 0x3164 || r == 0xfe0f {
				if code := wireCode(opsCall(h, opsAdmin, OpOpsMark, a, nil)); code != CodeInvalid {
					t.Errorf("collection %+q: want invalid, got %q", name, code)
				}
			}
		}
	}
	// A mark an older keeper stored is not served if opening it would trim its name.
	if _, ok := opsMarkedDatabase(OpsMark{Database: "pay\u00a0"}, ""); ok {
		t.Error("a name that trims on open was served")
	}
}

func TestOpsSystemDatabasesAreNotMarkable(t *testing.T) {
	h, id := opsDBHarness(t)
	for _, name := range []string{"admin", "Local", "CONFIG"} {
		for _, a := range []OpsMarkArgs{
			{ID: id, Database: name, Collection: "events", Ops: []string{"analyze"}},
			{ID: id, Databases: []string{"ok", name}, Collection: "events", Ops: []string{"analyze"}},
		} {
			if code := wireCode(opsCall(h, opsAdmin, OpOpsMark, a, nil)); code != CodeInvalid {
				t.Errorf("%s: want invalid, got %q", name, code)
			}
		}
		if _, ok := opsMarkedDatabase(OpsMark{Database: name}, ""); ok {
			t.Errorf("%s: a stored mark was served", name)
		}
		if _, ok := opsMarkedDatabase(OpsMark{Databases: []string{name, "ok"}}, name); ok {
			t.Errorf("%s: a stored list was served", name)
		}
	}
	// An existing policy that lists one stays available.
	if _, err := h.backend.Policy.Mark(OpsMark{LinkID: id, Fingerprint: "f", Database: "admin", Collection: "c", Ops: []string{"analyze"}}); err != nil {
		t.Fatal(err)
	}
}

func TestOpsSeveralDatabasesAreAllInTheLog(t *testing.T) {
	h, id := opsDBHarness(t)
	names := make([]string, MaxOpsDatabases)
	for i := range names {
		names[i] = fmt.Sprintf("tenant_database_%03d", i)
	}
	names[99] = "z" + strings.Repeat("é", 119) // longer than one line holds
	a := OpsMarkArgs{ID: id, Databases: names, Collection: "events", Ops: []string{"analyze"}}
	if err := opsCall(h, opsAdmin, OpOpsMark, a, nil); err != nil {
		t.Fatal(err)
	}
	var listed strings.Builder
	for _, line := range strings.Split(strings.TrimSpace(h.log.String()), "\n") {
		var e AuditEntry
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			t.Fatal(err)
		}
		if e.Op == OpOpsMark && e.Outcome == "start" {
			_, part, _ := strings.Cut(e.Reason, ": ")
			listed.WriteString(part)
		}
	}
	if got := listed.String(); got != strings.Join(names, "|")+"|" {
		t.Fatalf("the log does not hold every name: %d bytes: %s", len(got), got)
	}
}

type brokenLog struct{}

func (brokenLog) Write([]byte) (int, error) { return 0, os.ErrPermission }

func TestOpsSeveralDatabasesNotMarkedWithoutALog(t *testing.T) {
	h, id := opsDBHarness(t)
	h.server.log = NewAuditWriter(brokenLog{})
	a := OpsMarkArgs{ID: id, Databases: []string{"a", "b"}, Collection: "events", Ops: []string{"analyze"}}
	if code := wireCode(opsCall(h, opsAdmin, OpOpsMark, a, nil)); code != CodeUnavailable {
		t.Fatalf("want unavailable, got %q", code)
	}
	if marks, _, err := h.backend.Policy.Marks(); err != nil || len(marks) != 0 {
		t.Fatalf("marked without a log line: %+v %v", marks, err)
	}
}

func TestOpsOneDatabaseIsLoggedInFullBeforeItIsSaved(t *testing.T) {
	h, id := opsDBHarness(t)
	name := strings.Repeat("é", 120) // longer in bytes than one log line holds
	a := OpsMarkArgs{ID: id, Database: name, Collection: "events", Ops: []string{"analyze"}}
	if err := opsCall(h, opsAdmin, OpOpsMark, a, nil); err != nil {
		t.Fatal(err)
	}
	var listed strings.Builder
	for _, line := range strings.Split(strings.TrimSpace(h.log.String()), "\n") {
		var e AuditEntry
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			t.Fatal(err)
		}
		if e.Op == OpOpsMark && e.Outcome == "start" {
			_, part, _ := strings.Cut(e.Reason, ": ")
			listed.WriteString(part)
		}
	}
	if listed.String() != name+"|" {
		t.Fatalf("the durable record cut the name: %q", listed.String())
	}
}

func TestOpsOneDatabaseNotMarkedWithoutALog(t *testing.T) {
	h, id := opsDBHarness(t)
	h.server.log = NewAuditWriter(brokenLog{})
	a := OpsMarkArgs{ID: id, Database: "payroll", Collection: "events", Ops: []string{"analyze"}}
	if code := wireCode(opsCall(h, opsAdmin, OpOpsMark, a, nil)); code != CodeUnavailable {
		t.Fatalf("want unavailable, got %q", code)
	}
	if marks, _, err := h.backend.Policy.Marks(); err != nil || len(marks) != 0 {
		t.Fatalf("marked without a log line: %+v %v", marks, err)
	}
}

func TestOpsNamesWithBlankGlyphsAreRefused(t *testing.T) {
	for _, r := range []rune{0x1D159, 0x13441, 0x13442, 0x16FE4, 0xE000, 0x0378, 0x2800, 0x3164} {
		if OpsDatabaseNameOK("pay"+string(r)) || OpsCollectionNameOK("au"+string(r)) {
			t.Errorf("U+%04X accepted", r)
		}
	}
	if OpsCollectionNameOK("a  b") || !OpsCollectionNameOK("a b") || !OpsDatabaseNameOK("zahlungen_é") {
		t.Error("ordinary names")
	}
}
