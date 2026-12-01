package bbmongo

import (
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func privDoc(t *testing.T, res bson.D, actions ...string) bson.Raw {
	t.Helper()
	acts := bson.A{}
	for _, a := range actions {
		acts = append(acts, a)
	}
	return mustRaw(t, bson.D{{Key: "resource", Value: res}, {Key: "actions", Value: acts}})
}

func clusterRes() bson.D { return bson.D{{Key: "cluster", Value: true}} }

func collRes(db, coll string) bson.D {
	return bson.D{{Key: "db", Value: db}, {Key: "collection", Value: coll}}
}

func with(base []bson.Raw, extra bson.Raw) []bson.Raw {
	return append(append([]bson.Raw{}, base...), extra)
}

func TestTooWideTable(t *testing.T) {
	minimal := []bson.Raw{
		privDoc(t, clusterRes(), "serverStatus", "replSetGetStatus", "inprog"),
		privDoc(t, collRes("", "system.profile"), "find"),
	}
	clusterMonitor := []bson.Raw{
		privDoc(t, clusterRes(), "connPoolStats", "getLog", "hostInfo", "listDatabases", "serverStatus", "top", "replSetGetStatus", "inprog"),
		privDoc(t, collRes("", ""), "collStats", "dbStats", "indexStats"),
		privDoc(t, collRes("config", ""), "find", "killCursors", "listCollections", "listIndexes", "planCacheRead", "dbHash", "collStats"),
		privDoc(t, collRes("local", "system.replset"), "find", "killCursors", "listIndexes"),
		privDoc(t, collRes("", "system.profile"), "find"),
	}
	cases := []struct {
		name  string
		privs []bson.Raw
		wide  bool
	}{
		{"readWrite", []bson.Raw{privDoc(t, collRes("shop", ""), "find", "insert", "update", "remove", "createIndex")}, true},
		{"read", []bson.Raw{privDoc(t, collRes("shop", ""), "find", "listIndexes")}, true},
		{"dbAdmin", []bson.Raw{privDoc(t, collRes("shop", ""), "dbStats", "dropCollection", "compact")}, true},
		{"root", []bson.Raw{privDoc(t, bson.D{{Key: "anyResource", Value: true}}, "anyAction")}, true},
		{"userAdminAnyDatabase", []bson.Raw{privDoc(t, collRes("", ""), "createUser", "grantRole", "dropUser")}, true},
		{"custom killop", with(minimal, privDoc(t, clusterRes(), "killop")), true},
		{"custom shutdown", with(minimal, privDoc(t, clusterRes(), "shutdown")), true},
		{"custom dropDatabase", with(minimal, privDoc(t, collRes("shop", ""), "dropDatabase")), true},
		{"custom insert", with(minimal, privDoc(t, collRes("shop", "orders"), "insert")), true},
		{"find on user collection", []bson.Raw{privDoc(t, collRes("shop", "orders"), "find")}, true},
		{"insert on system.profile", []bson.Raw{privDoc(t, collRes("", "system.profile"), "find", "insert")}, true},
		{"find on other local collection", []bson.Raw{privDoc(t, collRes("local", "oplog.rs"), "find")}, true},
		{"unknown cluster action", []bson.Raw{privDoc(t, clusterRes(), "serverStatus", "futureAction")}, true},
		{"setFreeMonitoring", []bson.Raw{privDoc(t, clusterRes(), "setFreeMonitoring")}, true},
		{"unknown resource shape", []bson.Raw{privDoc(t, bson.D{{Key: "partition", Value: "x"}}, "find")}, true},
		{"no resource", []bson.Raw{mustRaw(t, bson.D{{Key: "actions", Value: bson.A{"find"}}})}, true},
		{"no actions", []bson.Raw{mustRaw(t, bson.D{{Key: "resource", Value: clusterRes()}})}, true},
		{"minimal custom role", minimal, false},
		{"clusterMonitor", clusterMonitor, false},
		{"no privileges", nil, false},
	}
	for _, c := range cases {
		if got := TooWide(c.privs); got != c.wide {
			t.Errorf("%s: TooWide = %v, want %v", c.name, got, c.wide)
		}
	}
}

func TestPrivilegesReadsConnectionStatus(t *testing.T) {
	p := privDoc(t, clusterRes(), "serverStatus")
	reply := mustRaw(t, bson.D{{Key: "authInfo", Value: bson.D{{Key: "authenticatedUserPrivileges", Value: bson.A{p}}}}, {Key: "ok", Value: 1}})
	got, ok := Privileges(reply)
	if !ok || len(got) != 1 {
		t.Fatalf("ok=%v n=%d", ok, len(got))
	}
	for _, bad := range []bson.D{
		{{Key: "ok", Value: 1}},
		{{Key: "authInfo", Value: bson.D{{Key: "authenticatedUserPrivileges", Value: "x"}}}},
		{{Key: "authInfo", Value: bson.D{{Key: "authenticatedUserPrivileges", Value: bson.A{1}}}}},
	} {
		if _, ok := Privileges(mustRaw(t, bad)); ok {
			t.Errorf("accepted %v", bad)
		}
	}
}

func TestCountDatabases(t *testing.T) {
	names := bson.A{bson.D{{Key: "name", Value: "a"}}, bson.D{{Key: "name", Value: "b"}}}
	if n, ok := CountDatabases(mustRaw(t, bson.D{{Key: "databases", Value: names}})); !ok || n != 2 {
		t.Errorf("n=%d ok=%v", n, ok)
	}
	if _, ok := CountDatabases(mustRaw(t, bson.D{{Key: "ok", Value: 1}})); ok {
		t.Error("accepted a reply with no list")
	}
}
