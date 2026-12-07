package keeper

import (
	"context"
	"strings"
	"testing"
	"time"
)

// OPS-R4a: SYSTEM and services (Windows session 0) may call ping and status and nothing else. Every other operation the keeper knows is
// refused before its handler runs, however the caller is dressed: SYSTEM in an interactive session, a service account in session 0.

func systemTestCallers() map[string]Caller {
	return map[string]Caller{
		"SYSTEM in session 0":          {SID: "S-1-5-18", Name: `NT AUTHORITY\SYSTEM`, PID: 700, Session: 0, Elevated: true},
		"SYSTEM in an interactive one": {SID: "S-1-5-18", Name: `NT AUTHORITY\SYSTEM`, PID: 701, Session: 1, Elevated: true},
		"a person in session 0":        {SID: testSID, Name: `PC\analyst`, PID: 702, Session: 0},
		"system sid, other case":       {SID: strings.ToLower("S-1-5-18"), Name: "x", PID: 703, Session: 2},
	}
}

func TestSystemAndSessionZeroCannotCallSavedSecretOperations(t *testing.T) {
	h := newHarness(t, map[string]int{classRead: 10000, classWrite: 10000, classReach: 10000, classBlob: 10000, classAudit: 10000, classBad: 10000})
	h.saveSQL("sql") // something is saved, so a leak would show
	var ran []string
	// An operation that records that its handler ran. It stands for every handler: the refusal must come first.
	h.server.Handle("test.system", classRead, time.Second, func(context.Context, *Call) (any, error) {
		ran = append(ran, "test.system")
		return map[string]string{"ran": "yes"}, nil
	})
	ops := []string{OpSQLList, OpSQLSave, OpSQLDelete, OpSQLDescribe, OpSQLTest, OpSQLAccess, OpSQLHealth, OpSQLImport, "mongo.list", "mongo.describe", "mongo.remember", "bb.setKey", "audit.add", "audit.payload", "audit.record", "test.system"}
	for name, caller := range systemTestCallers() {
		c := NewClient(h.l.Dialer(caller))
		for _, op := range ops {
			err := c.Call(context.Background(), op, map[string]string{}, nil)
			if wireCode(err) != CodeRefused {
				t.Errorf("%s: %s answered %v, want a refusal", name, op, err)
			}
		}
		// ping and status stay open: the service manager and a health check use them.
		if err := c.Ping(context.Background()); err != nil {
			t.Errorf("%s: ping refused: %v", name, err)
		}
		var st map[string]any
		if err := c.Call(context.Background(), OpStatus, nil, &st); err != nil {
			t.Errorf("%s: status refused: %v", name, err)
		}
	}
	if len(ran) != 0 {
		t.Fatalf("a handler ran for a SYSTEM or session 0 caller: %v", ran)
	}
	if strings.Contains(h.log.String(), sqlSecret) {
		t.Fatal("the audit log holds a secret")
	}
	// The person's own Unravis is unchanged.
	if _, err := NewSQLStore(h.client).List(); err != nil {
		t.Fatalf("an ordinary caller was refused: %v", err)
	}
	var out map[string]string
	if err := h.client.Call(context.Background(), "test.system", nil, &out); err != nil || out["ran"] != "yes" {
		t.Fatalf("an ordinary caller: %v %v", out, err)
	}
}

// A loop of refused SYSTEM requests cannot flood the log: they count in the "bad" class and are cut by its limit.
func TestSystemRefusalsAreRateLimited(t *testing.T) {
	h := newHarness(t, map[string]int{classRead: 10000, classWrite: 10000, classReach: 10000, classBlob: 10000, classAudit: 10000, classBad: 3})
	c := NewClient(h.l.Dialer(Caller{SID: "S-1-5-18", PID: 9, Session: 0}))
	limited := 0
	for i := 0; i < 8; i++ {
		if wireCode(c.Call(context.Background(), OpSQLList, nil, nil)) == CodeRateLimited {
			limited++
		}
	}
	if limited == 0 {
		t.Fatal("refusals are not limited")
	}
}
