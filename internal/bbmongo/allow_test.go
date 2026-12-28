package bbmongo

import (
	"context"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

var allCmds = []Cmd{CmdPing, CmdHello, CmdBuildInfo, CmdConnectionStatus, CmdServerStatus, CmdReplSetGetStatus, CmdCurrentOp, CmdProfileCount, CmdListDatabases}

// every document the package can build: the enum plus the profile count
func allDocs(t *testing.T) map[string]bson.D {
	t.Helper()
	docs := map[string]bson.D{"profile": profileCount(time.Unix(1700000000, 0))}
	for _, c := range allCmds {
		if _, d, ok := c.build(); ok {
			docs[d[0].Key+"#"+string(rune('a'+c))] = d //nolint:gosec // a small test loop index
		}
	}
	return docs
}

func TestEveryCmdBuildsOnlyAllowedFirstKey(t *testing.T) {
	allowed := map[string]bool{"ping": true, "hello": true, "buildInfo": true, "connectionStatus": true, "serverStatus": true,
		"replSetGetStatus": true, "aggregate": true, "listDatabases": true}
	for name, d := range allDocs(t) {
		if !allowed[d[0].Key] {
			t.Errorf("%s: first key %q is not allowed", name, d[0].Key)
		}
	}
	for _, bad := range []Cmd{0, -1, 10, 99} {
		if _, _, ok := bad.build(); ok {
			t.Errorf("Cmd(%d) built a document", bad)
		}
	}
}

func walkKeys(v any, visit func(string)) {
	switch x := v.(type) {
	case bson.D:
		for _, e := range x {
			visit(e.Key)
			walkKeys(e.Value, visit)
		}
	case bson.A:
		for _, e := range x {
			walkKeys(e, visit)
		}
	}
}

func TestNoCmdDocumentCarriesAWriteOrCallerField(t *testing.T) {
	forbidden := []string{"command", "originatingCommand", "msg", "appName", "$out", "$merge", "$where", "$function", "$accumulator",
		"insert", "update", "delete", "drop", "dropDatabase", "create", "createIndexes", "killOp", "shutdown", "setParameter",
		"replSetStepDown", "replSetReconfig", "replSetInitiate", "profile", "dbStats", "top", "collStats", "getLog", "find", "currentOp"}
	for name, d := range allDocs(t) {
		walkKeys(d, func(k string) {
			for _, f := range forbidden {
				if strings.EqualFold(k, f) {
					t.Errorf("%s: document carries forbidden key %q", name, k)
				}
			}
		})
	}
}

func TestForbiddenCommandsAreNotExpressible(t *testing.T) {
	// each is named here; none may be the first key of any document, and no Cmd outside the enum builds
	for _, name := range []string{"currentOp", "dbStats", "top", "collStats", "getLog", "find", "profile", "insert", "update", "delete",
		"drop", "create", "createIndexes", "killOp", "shutdown", "setParameter", "replSetStepDown", "replSetReconfig"} {
		for dn, d := range allDocs(t) {
			if d[0].Key == name {
				t.Errorf("%s: %q is expressible", dn, name)
			}
		}
	}
	// aggregate only on admin ($currentOp) or system.profile
	for dn, d := range allDocs(t) {
		if d[0].Key != "aggregate" {
			continue
		}
		if d[0].Value != 1 && d[0].Value != "system.profile" {
			t.Errorf("%s: aggregate on %v", dn, d[0].Value)
		}
	}
}

func TestCurrentOpProjectsAllowListOnly(t *testing.T) {
	db, d, ok := CmdCurrentOp.build()
	if !ok || db != "admin" {
		t.Fatalf("db=%q ok=%v", db, ok)
	}
	pipe := d[1].Value.(bson.A)
	if len(pipe) != 4 {
		t.Fatalf("pipeline has %d stages", len(pipe))
	}
	proj := pipe[2].(bson.D)[0]
	if proj.Key != "$project" {
		t.Fatalf("stage 3 is %q", proj.Key)
	}
	got := map[string]bool{}
	for _, e := range proj.Value.(bson.D) {
		if e.Value != 1 {
			t.Errorf("projection %q is not an inclusion", e.Key)
		}
		got[e.Key] = true
	}
	if len(got) != len(currentOpFields) {
		t.Errorf("projection has %d fields, want %d", len(got), len(currentOpFields))
	}
	for _, bad := range []string{"command", "originatingCommand", "msg", "appName", "client"} {
		if got[bad] {
			t.Errorf("projection keeps %q", bad)
		}
	}
	if lim := pipe[3].(bson.D)[0]; lim.Key != "$limit" || lim.Value != currentOpLimit {
		t.Errorf("limit stage = %v", lim)
	}
}

// BL-1386: counts only, and no maxTimeMS of its own.
func TestBL1386ProfileCountIsCountsOnlyWithoutItsOwnMaxTime(t *testing.T) {
	d := profileCount(time.Unix(1700000000, 0))
	if d[0].Value != "system.profile" {
		t.Fatalf("target %v", d[0].Value)
	}
	// BL-797: the driver adds maxTimeMS from the deadline; one in the command makes the server refuse the whole count.
	for _, e := range d {
		if e.Key == "maxTimeMS" {
			t.Errorf("the command carries its own %s", e.Key)
		}
	}
	if len(d[1].Value.(bson.A)) != 2 {
		t.Errorf("pipeline must be match and group only")
	}
}

func TestServerStatusSections(t *testing.T) {
	_, d, _ := CmdServerStatus.build()
	want := map[string]int{"opLatencies": 1, "repl": 0, "metrics": 0, "locks": 0, "tcmalloc": 0, "wiredTiger": 1, "connections": 1, "opcounters": 1,
		"network": 1, "mem": 1, "globalLock": 1, "asserts": 1, "extra_info": 1}
	if len(d) != len(want)+1 {
		t.Fatalf("%d keys", len(d))
	}
	for _, e := range d[1:] {
		if want[e.Key] != e.Value {
			t.Errorf("%s = %v", e.Key, e.Value)
		}
	}
}

func TestBL797ProfileCountIsBoundedByItsDeadline(t *testing.T) {
	c := &Client{ceiling: 1 << 20}
	var left time.Duration
	c.exec = func(ctx context.Context, _ string, _ bson.D) (bson.Raw, error) {
		end, ok := ctx.Deadline()
		if ok {
			left = time.Until(end)
		}
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if _, err := c.ProfileCount(ctx, "verify", time.Unix(1700000000, 0)); err != nil {
		t.Fatal(err)
	}
	if left <= 0 || left > profileMaxTimeMS*time.Millisecond {
		t.Errorf("deadline %v, want at most %d ms", left, profileMaxTimeMS)
	}
}
