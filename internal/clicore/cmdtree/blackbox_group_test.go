package cmdtree

import (
	"bytes"
	"strings"
	"testing"

	"api-audit-explorer/internal/clicore"
	"api-audit-explorer/internal/clioffline"
)

func TestBlackboxInspectGroupAndSummaryHoldTheSchema(t *testing.T) {
	dir := record(t)
	schema, ok := clicore.NativeSchema("blackbox.inspect")
	if !ok {
		t.Fatal("no schema")
	}
	out, _ := schema["output"].(map[string]any)
	for _, args := range [][]string{
		{"--group", "cpu", "--samples", "2"},
		{"--group", "cpu", "--summary"},
		{"--summary"},
	} {
		r := run(t, nil, append([]string{"blackbox", "inspect", "--offline", "--input", dir, "-o", "json"}, args...)...)
		if r.code != 0 || r.err != "" {
			t.Fatalf("%v: %+v", args, r)
		}
		d := decode(t, r.out)["data"].(map[string]any)
		if bad := schemaProblems(out, any(d), "data"); len(bad) != 0 {
			t.Errorf("%v: %v", args, bad)
		}
		s := d["samples"].(map[string]any)
		if args[len(args)-1] == "--summary" {
			sum, _ := s["summary"].([]any)
			if len(sum) == 0 || s["first"] != nil {
				t.Errorf("%v: %v", args, s)
			}
		} else if len(s["first"].([]any)) != 2 {
			t.Errorf("%v: %v", args, s)
		}
	}
	// the numbers of the recording: cpu 0..5 over six samples
	r := run(t, nil, "blackbox", "inspect", "--offline", "--input", dir, "--group", "cpu", "--summary", "-o", "json")
	sum := decode(t, r.out)["data"].(map[string]any)["samples"].(map[string]any)["summary"].([]any)[0].(map[string]any)
	if sum["name"] != "cpu" || sum["count"] != float64(6) || sum["min"] != float64(0) || sum["max"] != float64(5) || sum["avg"] != 2.5 {
		t.Errorf("%v", sum)
	}
}

func TestBlackboxInspectUnknownGroupIsAPlainError(t *testing.T) {
	r := run(t, nil, "blackbox", "inspect", "--offline", "--input", record(t), "--group", "nope", "-o", "json")
	if r.code == 0 {
		t.Fatalf("%+v", r)
	}
	text := r.out + r.err
	if !strings.Contains(text, "Valid groups:") || !strings.Contains(text, "memory") {
		t.Errorf("%s", text)
	}
}

func TestBlackboxInspectHelpShowsTheNewFlags(t *testing.T) {
	r := run(t, nil, "blackbox", "inspect", "--help")
	for _, want := range []string{"--group", "--summary", "--group memory --samples 5", "--summary --group cpu"} {
		if !strings.Contains(r.out+r.err, want) {
			t.Errorf("help lacks %q", want)
		}
	}
}

func TestSummaryTableShowsPlainNumbers(t *testing.T) {
	var b bytes.Buffer
	figs := []clioffline.Figure{{Name: "memAvail", Count: 2, Min: 8589934592, Max: 8589934592, Avg: 8589934592}, {Name: "cpu", Count: 3, Min: 0, Max: 33.3333333, Avg: 0.5}}
	if err := summaryTable(&b, figs); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	for _, want := range []string{"8589934592", "33.333", "0.5"} {
		if !strings.Contains(out, want) {
			t.Errorf("table lacks %q: %s", want, out)
		}
	}
	if strings.Contains(out, "e+") {
		t.Errorf("exponent in the table: %s", out)
	}
}
