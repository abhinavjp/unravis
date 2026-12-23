package bbrows

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/bbmongo"
	"api-audit-explorer/internal/bbredis"
	"api-audit-explorer/internal/blackbox"
)

type window struct{ Start, End time.Time }

func rowsWin() (window, time.Time) {
	start := time.Date(2026, 12, 6, 6, 0, 0, 0, time.UTC)
	return window{Start: start, End: start.Add(10 * time.Minute)}, start
}

// The reader answers the command name, the time and the duration, drops the argument whatever the recorder kept, joins the samples that saw
// the same slow command, and leaves out rows from outside the window.
func TestBBRowsRedisNeverServesArguments(t *testing.T) {
	win, start := rowsWin()
	slow := []bbredis.SlowEntry{
		{ID: 7, Unix: start.Add(time.Minute).Unix(), Usec: 250000, Cmd: "GET", Arg: "user:secret-key-name"},
		{ID: 8, Unix: start.Add(2 * time.Minute).Unix(), Usec: 1500000, Cmd: "KEYS", Arg: "*"},
		{ID: 9, Unix: start.Add(3 * time.Minute).Unix(), Usec: 90000, Cmd: "evil command with spaces and a password=hunter2"},
		{ID: 1, Unix: start.Add(-time.Hour).Unix(), Usec: 9999999, Cmd: "OLD"}, // outside the window
	}
	lat := []bbredis.LatencyEntry{{Event: "command", Unix: start.Add(time.Minute).Unix(), Last: 12, Max: 40}, {Event: "bad event/with:text", Unix: start.Add(time.Minute).Unix(), Last: 1, Max: 2}}
	samples := []blackbox.Sample{
		{T: start.Add(2 * time.Minute), Redis: &blackbox.RedisGroup{State: "ok", Slow: slow, Latency: lat}},
		{T: start.Add(3 * time.Minute), Redis: &blackbox.RedisGroup{State: "ok", Slow: slow, Latency: []bbredis.LatencyEntry{{Event: "command", Unix: start.Add(time.Minute).Unix(), Last: 15, Max: 40}}}},
	}
	r := Build(samples, win.Start, win.End)
	if r.Counts.SlowCommands != 3 || len(r.SlowCommands) != 3 {
		t.Fatalf("slow commands: %+v", r.SlowCommands)
	}
	if r.SlowCommands[0].Command != "keys" || r.SlowCommands[0].DurationMs != 1500 {
		t.Errorf("longest first: %+v", r.SlowCommands[0])
	}
	if r.SlowCommands[2].Command != "other" {
		t.Errorf("a command with text in its name must read as other: %+v", r.SlowCommands[2])
	}
	if r.Counts.LatencySpikes != 2 {
		t.Errorf("latency spikes: %+v", r.LatencySpikes)
	}
	for _, l := range r.LatencySpikes {
		if l.Event == "command" && l.LastMs != 15 {
			t.Errorf("repeat of one spike keeps the highest last: %+v", l)
		}
		if strings.ContainsAny(l.Event, " /:") {
			t.Errorf("event word not closed: %q", l.Event)
		}
	}
	b, _ := json.Marshal(r)
	for _, bad := range []string{"secret-key-name", "hunter2", "evil", `"arg"`} {
		if strings.Contains(string(b), bad) {
			t.Errorf("answer holds %q: %s", bad, b)
		}
	}
}

// The MongoDB reader keeps kind, plan, seconds, waiting and yields; never the namespace or the opid.
func TestBBRowsMongoNeverServesNamespace(t *testing.T) {
	win, start := rowsWin()
	op := func(secs int64) bbmongo.Op {
		return bbmongo.Op{OpID: 4242, Op: "query", NS: "payroll.secretCollection", Secs: secs, Plan: "COLLSCAN", Yields: secs * 2}
	}
	samples := []blackbox.Sample{
		{T: start.Add(time.Minute), MongoOps: &blackbox.MongoOpsGroup{State: "ok", List: []bbmongo.Op{op(3), {OpID: 5, Op: "weird<script>", Secs: 0}}}},
		{T: start.Add(2 * time.Minute), MongoOps: &blackbox.MongoOpsGroup{State: "ok", List: []bbmongo.Op{op(9)}}},
	}
	r := Build(samples, win.Start, win.End)
	if len(r.MongoOperations) != 1 {
		t.Fatalf("one operation seen twice must join, a sub-second one must be left out: %+v", r.MongoOperations)
	}
	o := r.MongoOperations[0]
	if o.Secs != 9 || o.Samples != 2 || o.Plan != "COLLSCAN" || o.Op != "query" || o.Yields != 18 {
		t.Errorf("joined operation: %+v", o)
	}
	b, _ := json.Marshal(r)
	for _, bad := range []string{"secretCollection", "payroll", "4242", `"ns"`, "opid"} {
		if strings.Contains(string(b), bad) {
			t.Errorf("answer holds %q: %s", bad, b)
		}
	}
}

// Each list is cut at the cap, the full counts stay beside it and the answer says it was cut.
func TestBBRowsCapsAndTruncated(t *testing.T) {
	win, start := rowsWin()
	var slow []bbredis.SlowEntry
	for i := 0; i < Max+25; i++ {
		slow = append(slow, bbredis.SlowEntry{ID: int64(i), Unix: start.Add(time.Minute).Unix(), Usec: int64(1000 + i), Cmd: fmt.Sprintf("c%d", i)})
	}
	r := Build([]blackbox.Sample{{T: start.Add(2 * time.Minute), Redis: &blackbox.RedisGroup{State: "ok", Slow: slow}}}, win.Start, win.End)
	if len(r.SlowCommands) != Max || r.Counts.SlowCommands != Max+25 || !r.Truncated {
		t.Errorf("cap: %d rows, counts %+v, truncated %v", len(r.SlowCommands), r.Counts, r.Truncated)
	}
	if r.SlowCommands[0].DurationMs != float64(1000+Max+24)/1000 {
		t.Errorf("longest first: %+v", r.SlowCommands[0])
	}
	empty := Build(nil, win.Start, win.End)
	if empty.SlowCommands == nil || empty.LatencySpikes == nil || empty.MongoOperations == nil || empty.Truncated {
		t.Errorf("empty lists must be empty arrays: %+v", empty)
	}
}

// A Redis command or event word that merely passes the charset (a typed key, a module command, a made-up event) reads other.
func TestBBRowsRedisWordsAreFixedLists(t *testing.T) {
	for in, want := range map[string]string{"GET": "get", "config|get": "config|get", "payroll-secret-key": "other", "acme.dosomething": "other", "get|salarykey": "other"} {
		if got := Command(in); got != want {
			t.Errorf("Command(%q) = %q, want %q", in, got, want)
		}
	}
	for in, want := range map[string]string{"command": "command", "aof-write": "aof-write", "payroll-spike": "other", "bad/event": "other"} {
		if got := Event(in); got != want {
			t.Errorf("Event(%q) = %q, want %q", in, got, want)
		}
	}
}

// BL-1059: the SQL ERRORLOG rows carry kind, time, severity and numbers only; a message number outside the allowlist, a bad instance label and a
// row outside the window never appear, and no text of any kind is in the answer.
func TestBBRowsErrorLogFixedWordsOnly(t *testing.T) {
	win, start := rowsWin()
	at := func(m int) time.Time { return start.Add(time.Duration(m) * time.Minute) }
	g := &blackbox.SQLLogGroup{Errors: []blackbox.SQLLogEvent{
		{Instance: "MSSQLSERVER", Kind: blackbox.SQLLogKindError, Number: 823, Severity: 24, State: 2, Count: 2, T: at(2)},
		{Instance: "MSSQLSERVER", Kind: blackbox.SQLLogKindError, Number: 18456, Severity: 14, State: 8, Count: 9, T: at(3)},
		{Instance: "MSSQLSERVER", Kind: blackbox.SQLLogKindMessage, Number: 17890, Count: 1, T: at(4)},
		{Instance: "MSSQLSERVER", Kind: blackbox.SQLLogKindMessage, Number: 99999, Count: 1, T: at(4)}, // not on the allowlist
		{Instance: "MSSQLSERVER", Kind: blackbox.SQLLogKindSlowIO, Database: 5, Seconds: 15, Count: 3, T: at(5)},
		{Instance: "MSSQLSERVER", Kind: blackbox.SQLLogKindStartup, Count: 1, T: at(1), RepeatedHour: true},
		{Instance: "bad name; drop", Kind: blackbox.SQLLogKindError, Number: 1, Severity: 20, Count: 1, T: at(2)},
		{Instance: "MSSQLSERVER", Kind: "evil kind text", Count: 1, T: at(2)},
		{Instance: "MSSQLSERVER", Kind: blackbox.SQLLogKindError, Number: 50000, Severity: 16, Count: 1, T: start.Add(-time.Hour)}, // outside the window
	}}
	// the same poll seen in two samples must not double a row
	samples := []blackbox.Sample{{T: at(6), SQLLog: g}, {T: at(7), SQLLog: g}}
	r := Build(samples, win.Start, win.End)
	if r.Counts.ErrorLog != 7 || len(r.ErrorLog) != 7 {
		t.Fatalf("rows: %+v", r.ErrorLog)
	}
	if first := r.ErrorLog[0]; first.Number != 823 || first.Severity != 24 || first.State != 2 || first.Kind != "error" || !first.T.Equal(at(2)) {
		t.Errorf("highest severity first, with its time: %+v", first)
	}
	var msg, other, startup bool
	for _, e := range r.ErrorLog {
		switch {
		case e.Kind == "message" && e.Number == 17890 && e.Meaning != "":
			msg = true
		case e.Kind == "other":
			other = true
			if e.Number != 0 || e.Meaning != "" {
				t.Errorf("an unlisted row carries no number or meaning: %+v", e)
			}
		case e.Kind == "startup" && e.RepeatedHour:
			startup = true
		}
		if e.Instance != "MSSQLSERVER" {
			t.Errorf("instance %q", e.Instance)
		}
	}
	if !msg || !other || !startup {
		t.Errorf("msg %v other %v startup %v: %+v", msg, other, startup, r.ErrorLog)
	}
	b, _ := json.Marshal(r)
	for _, bad := range []string{"drop", "evil", "99999", "50000", "bad name"} {
		if strings.Contains(string(b), bad) {
			t.Errorf("answer holds %q: %s", bad, b)
		}
	}
}
