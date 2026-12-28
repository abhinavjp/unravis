package cmdtree

import (
	"strconv"
	"strings"
	"testing"

	"api-audit-explorer/internal/keeper"
)

func aiReadableMarkArgv(databases ...string) []string {
	argv := []string{"sources", "ai-readable", "mark", "--source", "0a1b2c3d", "--collection", "audit", "--ops", "stats", "-o", "json"}
	for _, d := range databases {
		argv = append(argv, "--database", d)
	}
	return argv
}

func TestAIReadableMarkSeveralDatabasesSendsTheSortedList(t *testing.T) {
	f := &fakeMarkKeeper{elevated: true}
	useFakeMarkKeeper(t, f)
	r := run(t, nil, aiReadableMarkArgv("payroll", "billing,old")...)
	if r.code != 0 || len(f.marked) != 1 {
		t.Fatalf("%+v marked=%+v", r, f.marked)
	}
	// A comma is part of a name, not a separator.
	if m := f.marked[0]; m.Database != "" || strings.Join(m.Databases, "|") != "billing,old|payroll" {
		t.Errorf("sent = %+v", m)
	}
	if d := decode(t, r.out)["data"].(map[string]any); d["database"] != nil || len(d["databases"].([]any)) != 2 {
		t.Errorf("data = %v", d)
	}
}

func TestAIReadableListShowsEveryDatabase(t *testing.T) {
	f := &fakeMarkKeeper{marks: keeper.OpsMarksReply{Marks: []keeper.OpsMarkInfo{{ID: "0a1b2c3d", Databases: []string{"billing", "payroll"}, Collection: "audit", Ops: []string{"stats"}}}}}
	useFakeMarkKeeper(t, f)
	if r := run(t, nil, "sources", "ai-readable", "list"); r.code != 0 || !strings.Contains(r.out, "billing, payroll") {
		t.Errorf("table: %+v", r)
	}
	if r := run(t, nil, "sources", "ai-readable", "list", "-o", "json"); r.code != 0 || !strings.Contains(r.out, `"databases"`) {
		t.Errorf("json: %+v", r)
	}
}

func TestAIReadableMarkRefusesTheNamesTheKeeperRefuses(t *testing.T) {
	f := &fakeMarkKeeper{elevated: true}
	useFakeMarkKeeper(t, f)
	many := make([]string, keeper.MaxOpsDatabases+1)
	for i := range many {
		many[i] = "d" + strconv.Itoa(i)
	}
	for name, list := range map[string][]string{
		"admin": {"payroll", "Admin"}, "local": {"local"}, "config": {"CONFIG"}, "twice": {"payroll", "payroll"}, "twice in another case": {"payroll", "Payroll"},
		"filler": {"pay\u3164"}, "one bad of two": {"payroll", "a.b"}, "empty": {"payroll", ""}, "too many": many,
	} {
		if r := run(t, nil, aiReadableMarkArgv(list...)...); r.code != 2 {
			t.Errorf("%s: %+v", name, r)
		}
	}
	if f.callCount() != 0 {
		t.Errorf("the keeper was asked %d times", f.callCount())
	}
}

func TestOpsLiveDatabaseIsSentOnlyWhenGivenAndBadNamesNeverReachTheKeeper(t *testing.T) {
	newOpsEnv(t).seed() // its own data and audit folders: without them the test depends on what the machine has
	f := &fakeLiveKeeper{}
	useFakeLiveKeeper(t, f)
	for _, bad := range []string{"", "admin", "Local", "config", "a.b", "my db", "$x", "a/b", "pay\u3164", strings.Repeat("d", 121)} {
		if r := run(t, nil, opsLiveArgv("--op", "stats", "--database", bad)...); r.code != 2 {
			t.Errorf("%q: code %d", bad, r.code)
		}
	}
	if n := len(f.seen()); n != 0 {
		t.Fatalf("the keeper was asked %d times", n)
	}
	run(t, nil, opsLiveArgv("--op", "stats", "--database", "billing")...)
	run(t, nil, opsLiveArgv("--op", "stats")...)
	got := f.seen()
	if len(got) != 2 || got[0].Database != "billing" || got[1].Database != "" {
		t.Errorf("sent = %+v", got)
	}
}
