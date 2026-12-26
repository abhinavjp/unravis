package cmdtree

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// BL-1178: what a person sees from the two suspects commands when the input is clumsy, nothing is recorded or the recorder stopped.

func TestBL1178BlackboxSuspectsClumsyInputSaysWhatToType(t *testing.T) {
	const a, b = "2026-12-01T09:00:00Z", "2026-12-01T09:30:00Z"
	for name, c := range map[string]struct {
		args []string
		say  []string
	}{
		"no window":     {[]string{"--id", bbCLIID}, []string{"start"}},
		"bad time":      {[]string{"--id", bbCLIID, "--start", "yesterday", "--end", b}, []string{"--start must be a time like"}},
		"from after to": {[]string{"--id", bbCLIID, "--start", b, "--end", a}, []string{"end after start"}},
		"too long":      {[]string{"--id", bbCLIID, "--start", "2026-11-29T09:00:00Z", "--end", b}, []string{"24 hours"}},
		"unknown host":  {[]string{"--host", "Nope", "--start", a, "--end", b}, []string{"Choices: Recorder A"}},
	} {
		r := newBBOwner(t, newBBDash()).run(append([]string{"blackbox", "suspects"}, c.args...)...)
		if r.code != 2 {
			t.Errorf("%s: exit %d, want 2: %+v", name, r.code, r)
		}
		for _, w := range c.say {
			if !strings.Contains(r.out+r.err, w) {
				t.Errorf("%s: %q is not said: %+v", name, w, r)
			}
		}
	}
	r := newBBOwner(t, newBBDash()).run("blackbox", "suspects", "--id", "bb-ffffffffffffffffffffffff", "--start", a, "--end", b)
	if r.code == 0 || !strings.Contains(r.out+r.err, "unravis blackbox status") {
		t.Errorf("unknown id: no next step: %+v", r)
	}
}

func TestBL1178SuspectsHelpShowsAFirstTimeUserAnExample(t *testing.T) {
	for _, door := range []string{"blackbox", "ops"} {
		r := newBBOwner(t, newBBDash()).run(door, "suspects", "--help")
		for _, w := range []string{"unravis " + door + " suspects --", "cannot", "ruled"} {
			if r.code != 0 || !strings.Contains(r.out, w) {
				t.Errorf("%s suspects --help lacks %q (exit %d):\n%s", door, w, r.code, r.out)
			}
		}
	}
}

func TestBL1178OpsSuspectsFailureStates(t *testing.T) {
	e := newOpsEnv(t)
	e.useRecording(incidentHost(t, false).dir)
	for name, c := range map[string][3]string{
		"bad time":      {"yesterday", "2026-12-01T10:30:00Z", "Use a UTC time like"},
		"from after to": {"2026-12-01T10:30:00Z", "2026-12-01T10:00:00Z", "before"},
		"too long":      {"2026-12-01T00:00:00Z", "2026-12-01T07:00:00Z", "6 hours"},
	} {
		if r := e.bbRun("suspects", c[0], c[1]); r.code != 2 || !strings.Contains(r.out+r.err, c[2]) {
			t.Errorf("%s: want exit 2 naming %q: %+v", name, c[2], r)
		}
	}
	// The recorder stopped long before the window (stale): nothing is ruled out and nothing is named.
	from := opsFixT0.Add(72 * time.Hour)
	got, _ := opsSuspects(t, e, from, from.Add(10*time.Minute))
	for id, s := range got {
		if why, _ := s["why"].(string); s["verdict"] != "cannot_tell" || why == "" {
			t.Errorf("%s with no recording in the window: %v", id, s)
		}
	}
	none := newOpsEnv(t)
	none.useRecording(t.TempDir())
	if r := none.bbRun("suspects", "2026-12-01T10:00:00Z", "2026-12-01T10:30:00Z"); r.code != 5 {
		t.Errorf("never recorded: want NOT_FOUND exit 5: %+v", r)
	}
}

// BL-1177: the coverage table gives a state and a reason for what was not recorded, also when the SQL and Redis services are down.
func TestBL1177BlackboxCoverageTableSaysWhyACollectionIsMissing(t *testing.T) {
	bbClock.freeze(t)
	bbClock.mu.Lock()
	now := bbClock.t
	bbClock.mu.Unlock()
	d := newBBDash()
	d.serie = bbLiveSerie(now.Add(-30 * time.Second))
	d.pcExtra = map[string]any{"sqlInstalled": false, "sqlState": "not-installed", "redisState": "down"}
	r := newBBOwner(t, d).run("blackbox", "coverage", "--id", bbCLIID)
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	for _, w := range []string{"ROWS", "STATE", "Not recorded, or not whole", "sql", "redis", "service_unavailable"} {
		if !strings.Contains(r.out, w) {
			t.Errorf("the coverage table lacks %q:\n%s", w, r.out)
		}
	}
}

func TestBL1178OpsSuspectsLockedSQLFilesSayPermission(t *testing.T) {
	e := newOpsEnv(t)
	e.useRecording(opsRecordWithSQL(t).dir)
	inner := opsOpenFile
	opsOpenFile = func(path string) (*os.File, error) {
		if strings.Contains(filepath.Base(path), "bb-sql-") {
			return nil, &fs.PathError{Op: "open", Path: path, Err: fs.ErrPermission}
		}
		return inner(path)
	}
	at := opsFixT0.Add(30 * time.Minute)
	got, _ := opsSuspects(t, e, at, at.Add(10*time.Minute))
	for _, id := range []string{"sqlBlocking", "sqlPlanChange", "sqlQueryCost", "sqlDeadlock"} {
		if why, _ := got[id]["why"].(string); got[id]["verdict"] != "cannot_tell" || !strings.Contains(why, "may not read") {
			t.Errorf("%s: %v", id, got[id])
		}
	}
}
