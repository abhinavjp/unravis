package cmdtree

import (
	"context"
	"strings"
	"testing"
)

// GAP-32: `unravis cases show` reads the source tags, imported files, environments and sampler of the case, narrowed with --section, from the
// real dashboard handler and case store of the test owner. The table names each block; a case with nothing imported says so by showing the
// sampler and no empty block.

func TestGAP32CasesShowSectionFlag(t *testing.T) {
	o := newOwner(t, nil)
	a, err := o.store.Create(context.Background(), "Payroll slowdown")
	if err != nil {
		t.Fatal(err)
	}
	id := string(a.ID)

	s := data(t, o.run("cases", "show", id, "--section", "imports", "--section", "environments", "-o", "json"))
	args := lastArgs(o)
	secs, _ := args["sections"].([]any)
	if len(secs) != 2 || secs[0] != "imports" || secs[1] != "environments" || len(args) != 2 {
		t.Errorf("args: %v", args)
	}
	if s["importList"] == nil || s["environmentNames"] == nil || s["sourceTags"] != nil || s["sampler"] != nil {
		t.Errorf("show: %v", s)
	}

	data(t, o.run("cases", "show", id, "--section", "none", "-o", "json"))
	if secs, ok := lastArgs(o)["sections"].([]any); !ok || len(secs) != 0 {
		t.Errorf("--section none sends an empty list: %v", lastArgs(o))
	}

	tb := o.run("cases", "show", id)
	if tb.code != 0 || !strings.Contains(tb.out, "SAMPLER") || !strings.Contains(tb.out, "idle") {
		t.Errorf("table: %+v", tb)
	}
	if r := o.run("cases", "show", id, "--section", "paths", "-o", "json"); r.code != 2 || errCode(t, r) != "INVALID_ARGUMENT" {
		t.Errorf("an unknown section: %+v", r)
	}
}
