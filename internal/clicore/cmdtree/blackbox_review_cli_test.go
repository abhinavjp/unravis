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
	d.items = []map[string]any{} // the saved list does not hold the id, so there is no name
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

// GAP-06: the events table prints the Redis slow commands, latency spikes and MongoDB operations as names, times and durations, says when a
// list was cut, and never prints a planted argument or namespace.
func TestBlackboxEventsTablePrintsTheRowLists(t *testing.T) {
	d := newBBDash()
	d.serie["rows"] = map[string]any{
		"slowCommands":    []any{map[string]any{"t": "2026-12-01T10:05:00Z", "command": "keys", "durationMs": 1500, "arg": "PLANTED-ARG"}},
		"latencySpikes":   []any{map[string]any{"event": "command", "t": "2026-12-01T10:06:00Z", "lastMs": 5, "maxMs": 9}},
		"mongoOperations": []any{map[string]any{"op": "query", "plan": "COLLSCAN", "secs": 12, "waiting": true, "yields": 3, "firstSeen": "2026-12-01T10:01:00Z", "lastSeen": "2026-12-01T10:02:00Z", "samples": 2, "ns": "PLANTED-NS"}},
		"counts":          map[string]any{"slowCommands": 80, "latencySpikes": 1, "mongoOperations": 1},
		"truncated":       true,
	}
	o := newBBOwner(t, d)
	r := o.run("blackbox", "events", "--id", bbCLIID, "--start", bbStart, "--end", bbEnd)
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	for _, want := range []string{"Redis slow commands", "keys", "1500", "Redis latency spikes", "MongoDB operations", "COLLSCAN", "yes", "cut at 50", "80 slow commands"} {
		if !strings.Contains(r.out, want) {
			t.Errorf("missing %q:\n%s", want, r.out)
		}
	}
	for _, bad := range []string{"PLANTED-ARG", "PLANTED-NS"} {
		if strings.Contains(r.out, bad) {
			t.Errorf("table holds %q:\n%s", bad, r.out)
		}
	}
}

// BL-1059: the events table prints the SQL error log rows (time, instance, kind, number, severity, count, repeated hour) and never a planted message.
func TestBlackboxEventsTablePrintsTheErrorLog(t *testing.T) {
	d := newBBDash()
	d.serie["rows"] = map[string]any{
		"errorLog": []any{
			map[string]any{"t": "2026-12-01T10:05:00Z", "instance": "MSSQLSERVER", "kind": "error", "number": 823, "severity": 24, "state": 2, "count": 3, "message": "PLANTED-MSG"},
			map[string]any{"t": "2026-12-01T10:06:00Z", "instance": "MSSQLSERVER", "kind": "message", "number": 17890, "count": 1, "meaning": "SQL Server memory paged out", "repeatedHour": true},
		},
		"counts": map[string]any{"errorLog": 2},
	}
	o := newBBOwner(t, d)
	r := o.run("blackbox", "events", "--id", bbCLIID, "--start", bbStart, "--end", bbEnd)
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	for _, want := range []string{"SQL Server error log events", "MSSQLSERVER", "823", "24", "memory paged out", "repeated hour"} {
		if !strings.Contains(r.out, want) {
			t.Errorf("missing %q:\n%s", want, r.out)
		}
	}
	if strings.Contains(r.out, "PLANTED-MSG") {
		t.Errorf("table holds the planted message:\n%s", r.out)
	}
}
