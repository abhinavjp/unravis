package keeper

import "testing"

func status(privs ...map[string]any) map[string]any {
	list := make([]any, len(privs))
	for i, p := range privs {
		list[i] = p
	}
	return map[string]any{"authInfo": map[string]any{"authenticatedUserPrivileges": list}}
}

func priv(db, coll string, actions ...string) map[string]any {
	a := make([]any, len(actions))
	for i, x := range actions {
		a[i] = x
	}
	return map[string]any{"resource": map[string]any{"db": db, "collection": coll}, "actions": a}
}

func TestOpsLoginReadOnly(t *testing.T) {
	good := status(priv("audit", "", "find", "listCollections", "collStats"), priv("audit", "events", "find", "listIndexes"),
		map[string]any{"resource": map[string]any{"cluster": true}, "actions": []any{"listDatabases"}})
	if err := OpsLoginReadOnly(good); err != nil {
		t.Fatalf("a read role: %v", err)
	}
	for name, reply := range map[string]map[string]any{
		"insert":          status(priv("audit", "", "find", "insert")),
		"update":          status(priv("audit", "events", "update")),
		"remove":          status(priv("audit", "events", "remove")),
		"createIndex":     status(priv("audit", "events", "find", "createIndex")),
		"dropCollection":  status(priv("audit", "events", "dropCollection")),
		"user admin":      status(priv("admin", "", "createUser")),
		"a new action":    status(priv("audit", "events", "find", "somethingFromANewServer")),
		"cluster write":   status(map[string]any{"resource": map[string]any{"cluster": true}, "actions": []any{"shutdown"}}),
		"anyResource":     status(map[string]any{"resource": map[string]any{"anyResource": true}, "actions": []any{"find"}}),
		"no list":         {"authInfo": map[string]any{}},
		"no authInfo":     {},
		"actions garbled": status(map[string]any{"resource": map[string]any{"db": "a", "collection": "b"}, "actions": "find"}),
		"action not text": status(map[string]any{"resource": map[string]any{"db": "a", "collection": "b"}, "actions": []any{1}}),
	} {
		if err := OpsLoginReadOnly(reply); err == nil {
			t.Errorf("%s: a login that can write was accepted", name)
		}
	}
}
