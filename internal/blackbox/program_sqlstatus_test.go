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
