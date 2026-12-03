package cmdtree

import (
	"strings"
	"testing"
	"time"
)

// Review fixes of BL-963 in the tables of the command line (built on the fake dashboard of blackbox_reads_test.go, not live-verified).

// The host break rows of the events table carry the record id, like every other row an AI host may cite.
func TestBlackboxEventsTablePrintsTheHostBreakRecordID(t *testing.T) {
	d := newBBDash()
	d.serie["hostBreaks"] = []any{map[string]any{"from": "2026-12-01T10:20:00Z", "to": "2026-12-01T10:21:00Z", "seconds": 60, "cause": "x"}}
	o := newBBOwner(t, d)
	r := o.run("blackbox", "events", "--id", bbCLIID, "--start", bbStart, "--end", bbEnd)
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if !strings.Contains(r.out, "Host breaks:") || !strings.Contains(r.out, bbCLIID+":hostbreak:2026-12-01T10:20:00Z") {
		t.Errorf("the host break row has no record id:\n%s", r.out)
	}
	for _, line := range strings.Split(r.out, "\n") {
		if strings.Contains(line, "SECONDS") && strings.Contains(line, "FROM") && strings.Contains(line, "TO") && !strings.Contains(line, "RECORD ID") && !strings.Contains(line, "CAUSE") {
			t.Errorf("a host break header without RECORD ID: %q", line)
		}
	}
}

// The coverage table says what its GAPS column counts, says when the read was cut short, and shows a Blackbox whose name is not known by
// its id alone (no leading space, no empty brackets).
func TestBlackboxCoverageTablePrintsTheScopeTruncationAndAnUnknownName(t *testing.T) {
	bbClock.freeze(t)
	bbClock.mu.Lock()
	now := bbClock.t
	bbClock.mu.Unlock()
	d := newBBDash()
	d.serie = bbLiveSerie(now.Add(-30 * time.Second))
	d.serie["truncated"] = true
	o := newBBOwner(t, d)
	r := o.run("blackbox", "coverage", "--id", bbCLIID)
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	for _, want := range []string{bbCLIID, "GAPS counts stretches with no record over the last 24 hours", "truncated"} {
		if !strings.Contains(r.out, want) {
			t.Errorf("coverage table lacks %q:\n%s", want, r.out)
		}
	}
	if strings.Contains(r.out, "(") && strings.Contains(r.out, "("+bbCLIID) || strings.Contains(r.out, " "+bbCLIID+")") {
		t.Errorf("an unknown name was printed as a name with brackets:\n%s", r.out)
	}
	for _, line := range strings.Split(r.out, "\n") {
		if strings.Contains(line, "host_metrics") && strings.HasPrefix(line, " ") {
			t.Errorf("the row starts with a space: %q", line)
		}
	}
	j := data(t, o.run("blackbox", "coverage", "--id", bbCLIID, "-o", "json"))
	item := j["items"].([]any)[0].(map[string]any)
	if _, has := item["name"]; has || item["truncated"] != true {
		t.Errorf("json: name present or truncated missing: %v", item)
	}
}

// The overview counts the whole retained recording, and the table says so.
func TestBlackboxCoverageOverviewTableNamesItsScope(t *testing.T) {
	o := newBBOwner(t, newBBDash())
	r := o.run("blackbox", "coverage")
	if r.code != 0 || !strings.Contains(r.out, "GAPS counts stretches with no record over the whole retained recording") {
		t.Errorf("%+v", r)
	}
}
