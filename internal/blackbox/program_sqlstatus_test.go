package blackbox

import (
	"context"
	"testing"
)

type recElev struct {
	args     []string
	elevated bool
}

func (r *recElev) Run(_ context.Context, _ string, args []string, elevated bool) ([]byte, error) {
	r.args, r.elevated = args, elevated
	return []byte(`{"ok":true}`), nil
}

func TestSQLStatusAskerRunsTheReadOnlyVerbWithoutElevation(t *testing.T) {
	var e Elevator
	re := &recElev{}
	e = re
	out, err := (&SQLStatusAsker{Elev: e, Program: "x.exe"}).SQLStatus(context.Background())
	if err != nil || string(out) != `{"ok":true}` {
		t.Fatalf("out=%q err=%v", out, err)
	}
	if re.elevated || len(re.args) != 2 || re.args[0] != "sql-status" || re.args[1] != "--json" {
		t.Fatalf("args=%v elevated=%v", re.args, re.elevated)
	}
}

type countElev struct{ n int }

func (c *countElev) Run(_ context.Context, _ string, _ []string, _ bool) ([]byte, error) {
	c.n++
	return []byte(`{"ok":true}`), nil
}

func TestSQLStatusAskerSharesARecentAnswerAndFreshSkipsIt(t *testing.T) {
	ce := &countElev{}
	a := &SQLStatusAsker{Elev: ce, Program: "x.exe"}
	for i := 0; i < 5; i++ {
		if _, err := a.SQLStatus(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if ce.n != 1 {
		t.Fatalf("five quick asks started the program %d times, want 1", ce.n)
	}
	if _, err := a.SQLStatus(FreshSQLStatus(context.Background())); err != nil || ce.n != 2 {
		t.Fatalf("a fresh ask must start the program: n=%d err=%v", ce.n, err)
	}
}

func TestSQLStatusAskerRefusesWhenTheGuardRefuses(t *testing.T) {
	ce := &countElev{}
	a := &SQLStatusAsker{Elev: ce, Program: "x.exe", Guard: func(string) (func(), error) { return nil, context.Canceled }}
	if _, err := a.SQLStatus(context.Background()); err == nil || ce.n != 0 {
		t.Fatalf("a refused guard must stop the run: n=%d err=%v", ce.n, err)
	}
}
