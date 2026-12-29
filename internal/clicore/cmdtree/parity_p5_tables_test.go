package cmdtree

import (
	"bytes"
	"strings"
	"testing"
)

// GAP-13, GAP-23, GAP-24, GAP-25: the tables of the four read verbs print what the tool answered, say so when there is nothing, and fall back to
// the pretty JSON for an answer of another shape.

func tableOut(t *testing.T, fn func(w *bytes.Buffer, data string) error, data string) string {
	t.Helper()
	var buf bytes.Buffer
	if err := fn(&buf, data); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func TestHostsListTablePrintsAliasCountsAndAnEmptyMap(t *testing.T) {
	out := tableOut(t, func(w *bytes.Buffer, d string) error { return hostsListTable(w, []byte(d)) },
		`{"count":2,"hosts":[{"label":"WEB-01","aliasCount":2,"role":"iis","timeZone":"Europe/London","logicalCores":8,"runtime":"dotnet"},{"label":"SQL-01","aliasCount":0,"role":"sql","timeZone":"","logicalCores":null,"runtime":""}]}`)
	for _, want := range []string{"LABEL", "WEB-01", "Europe/London", "ALIASES", "SQL-01"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in %s", want, out)
		}
	}
	if empty := tableOut(t, func(w *bytes.Buffer, d string) error { return hostsListTable(w, []byte(d)) }, `{"count":0,"hosts":[]}`); !strings.Contains(empty, "empty") {
		t.Errorf("an empty map says nothing: %s", empty)
	}
}

func TestBlackboxDiagnosticsTablePrintsVerdictFindingsAndLines(t *testing.T) {
	out := tableOut(t, func(w *bytes.Buffer, d string) error { return blackboxDiagnosticsTable(w, []byte(d)) },
		`{"hostName":"UK-WEB-01","state":{"state":"late","label":"Running late"},"stateDetail":"The newest sample is old.","headline":"The host read was still running.","causeFound":true,
"findings":[{"code":"host-slow","cause":true,"title":"The host read was slow","detail":"In 4 rounds."},{"code":"x","cause":false,"title":"Only worth knowing","detail":"d"}],"logLines":42,"newestLines":["2026-12-01T10:00:00Z round n=1"]}`)
	for _, want := range []string{"UK-WEB-01", "Running late", "Verdict: The host read was still running.", "CAUSE", "yes", "no", "Newest log lines (1 of 42)", "round n=1"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in %s", want, out)
		}
	}
}

func TestCasesResourceTablePrintsRulesAndSaysWhenNothingFired(t *testing.T) {
	fn := func(w *bytes.Buffer, d string) error { return casesResourceTable(w, []byte(d)) }
	out := tableOut(t, fn, `{"window":{"from":"2026-12-01T06:00:00Z","to":"2026-12-01T07:00:00Z","defaulted":false},"partial":true,"truncated":false,
"hosts":[{"host":"web-a","summary":["CPU peaked at 96%"],"coverage":[{"metric":"cpu","fraction":0.5}],"processes":["w3wp"]}],
"rules":[{"ruleId":"cpu-high","host":"web-a","title":"CPU stayed high","wording":"This looks wrong.","label":"limit","thresholds":"over 90% for 5 minutes","evidence":["96% at 06:10"]}],
"markers":[],"gaps":[]}`)
	for _, want := range []string{"web-a", "cpu-high CPU stayed high", "This looks wrong.", "limits over 90% for 5 minutes", "96% at 06:10", "50%", "w3wp", "stopped at the app's own budget"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in %s", want, out)
		}
	}
	if none := tableOut(t, fn, `{"window":{"from":"2026-12-01T06:00:00Z","to":"2026-12-01T07:00:00Z"},"hosts":[],"rules":[],"markers":[],"gaps":[]}`); !strings.Contains(none, "No resource rule fired") {
		t.Errorf("nothing fired: %s", none)
	}
	if odd := tableOut(t, fn, `{"unexpected":true}`); !strings.Contains(odd, "unexpected") {
		t.Errorf("an answer of another shape is not printed as it is: %s", odd)
	}
}

func TestSourcesScanTablePrintsFindingsReasonsAndGaps(t *testing.T) {
	out := tableOut(t, func(w *bytes.Buffer, d string) error { return sourcesScanTable(w, []byte(d)) },
		`{"supported":true,"state":"done","elevated":false,"findings":[
{"kind":"log-set","display":"IIS site Shop","files":12,"sizeBytes":3145728,"newest":"2026-12-02T00:00:00Z","needsAdmin":false,"readable":true},
{"kind":"log-file","display":"Redis log","files":1,"sizeBytes":100,"needsAdmin":true,"readable":false,"unreadable":"Unravis could not open this file."}],
"gaps":[{"detector":"events","display":"Security","say":"Run Unravis as administrator to read this."}]}`)
	for _, want := range []string{"Scan done.", "not running as administrator", "IIS site Shop", "3.0 MB", "FOUND", "yes", "no", "Cannot read Redis log: Unravis could not open this file.", "Places that could not be used", "Run Unravis as administrator"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in %s", want, out)
		}
	}
	if un := tableOut(t, func(w *bytes.Buffer, d string) error { return sourcesScanTable(w, []byte(d)) }, `{"supported":false,"state":"unsupported","findings":[],"gaps":[]}`); !strings.Contains(un, "not available") {
		t.Errorf("unsupported: %s", un)
	}
	if none := tableOut(t, func(w *bytes.Buffer, d string) error { return sourcesScanTable(w, []byte(d)) }, `{"supported":true,"state":"done","findings":[],"gaps":[]}`); !strings.Contains(none, "No log files were found") {
		t.Errorf("nothing found: %s", none)
	}
}

func TestBlackboxHostReadingTablePrintsVerdictAndGaps(t *testing.T) {
	out := tableOut(t, func(w *bytes.Buffer, d string) error { return blackboxHostReadingTable(w, []byte(d)) },
		`{"hostName":"UK-WEB-01","step":{"name":"Host","readiness":"Ready","reasons":[],"findings":["Busy."]},"h1":"yes","onset":"2026-12-01T09:05:00Z","covered":58,"gaps":[{"window":"incident","start":"2026-12-01T09:10:00Z","end":"2026-12-01T09:12:00Z","minutes":2}]}`)
	for _, want := range []string{"Host: Ready", "Host was the cause: yes", "Finding: Busy.", "WINDOW", "2026-12-01T09:12:00Z"} {
		if !strings.Contains(out, want) {
			t.Errorf("table lacks %q:\n%s", want, out)
		}
	}
}
