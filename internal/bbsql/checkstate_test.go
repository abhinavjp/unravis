package bbsql

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// BL-1330: the state of the optional checks, in a file of its own.

type stateLine struct {
	V    int          `json:"v"`
	T    time.Time    `json:"t"`
	Kind string       `json:"kind"`
	Rows []CheckState `json:"rows"`
}

func readStateLines(t *testing.T, dir string) []stateLine {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, StateSamplePrefix+"*"+SampleSuffix))
	if err != nil {
		t.Fatal(err)
	}
	var out []stateLine
	for _, f := range files {
		data, err := os.ReadFile(f) //nolint:gosec // G304: files of this test's own folder
		if err != nil {
			t.Fatal(err)
		}
		for _, raw := range strings.Split(strings.TrimSpace(string(data)), "\n") {
			var l stateLine
			if err := json.Unmarshal([]byte(raw), &l); err != nil {
				t.Fatalf("line %q: %v", raw, err)
			}
			if l.V != 1 || l.Kind != CheckStateKind || l.T.IsZero() || !ValidCheckStates(l.Rows) {
				t.Errorf("not a valid state line: %s", raw)
			}
			out = append(out, l)
		}
	}
	return out
}

func tickAt(t *testing.T, r *Runner, at time.Time) {
	t.Helper()
	r.Now = func() time.Time { return at }
	if err := r.Tick(at); err != nil {
		t.Fatalf("tick at %s: %v", at, err)
	}
}

func TestCheckStateSaysWhyACheckHasNoReading(t *testing.T) {
	const secret = "The SELECT permission was denied on the object 'backupset', database 'SecretDb'"
	now := time.Date(2026, 5, 1, 9, 1, 0, 0, time.UTC)
	q := &recQuery{replies: map[string][]Row{Statements["bb:waits"]: fakeWaitRows(1), Statements["bb:tempdb"]: {{}}}}
	q.errFor = func(text string) error {
		if text == Statements["bb:semaphores"] {
			return errors.New(secret)
		}
		return nil
	}
	r := extraTestRunner(t, q, now, extraSampler("bb:semaphores", "backups"), extraSampler("bb:tempdb", "cpusplit"))
	tickAt(t, r, now)
	want := []CheckState{{"backups", CheckNoPermission}, {"cpusplit", CheckOn}}
	got := readStateLines(t, r.Dir)
	if len(got) != 1 || !reflect.DeepEqual(got[0].Rows, want) {
		t.Fatalf("state lines = %+v, want one with %+v", got, want)
	}
	// Not in the file older readers open, and not a word of the server's error text.
	if n := sampleCount(t, r.Dir, CheckStateKind); n != 0 {
		t.Errorf("%d state lines in the samples file", n)
	}
	data, _ := os.ReadFile(StateSamplePath(r.Dir, now))
	if strings.Contains(string(data), "denied") || strings.Contains(string(data), "SecretDb") {
		t.Errorf("the state file holds error text: %s", data)
	}
}

func TestCheckStateIsWrittenOnChangeEachHourAndEveryQuarter(t *testing.T) {
	now := time.Date(2026, 5, 1, 9, 1, 0, 0, time.UTC)
	fail := false
	q := &recQuery{replies: map[string][]Row{Statements["bb:waits"]: fakeWaitRows(1), Statements["bb:tempdb"]: {{}}}}
	q.errFor = func(text string) error {
		if fail && text == Statements["bb:tempdb"] {
			return errors.New("something went wrong")
		}
		return nil
	}
	r := extraTestRunner(t, q, now, extraSampler("bb:tempdb", "cpusplit"))
	step := func(d time.Duration, lines int, why string) {
		t.Helper()
		now = now.Add(d)
		tickAt(t, r, now)
		if got := len(readStateLines(t, r.Dir)); got != lines {
			t.Fatalf("%s: %d state lines, want %d", why, got, lines)
		}
	}
	step(0, 1, "the first tick writes")
	step(time.Minute, 1, "an unchanged state is not written again")
	step(15*time.Minute, 2, "a quarter of an hour later it is")
	fail = true
	step(time.Minute, 3, "a change is written at once")
	if got := readStateLines(t, r.Dir)[2].Rows[0].State; got != CheckFailing {
		t.Errorf("state after one failure = %s", got)
	}
	fail = false
	step(30*time.Minute, 4, "and so is the way back")
	step(12*time.Minute, 5, "a new hour has its own first line")
	if _, err := os.Stat(StateSamplePath(r.Dir, now)); err != nil {
		t.Errorf("no file for the new hour: %v", err)
	}
}

func TestCheckStateWithNothingTickedIsAnEmptyLine(t *testing.T) {
	now := time.Date(2026, 5, 1, 9, 1, 0, 0, time.UTC)
	r := extraTestRunner(t, &recQuery{replies: map[string][]Row{Statements["bb:waits"]: fakeWaitRows(1)}}, now)
	tickAt(t, r, now)
	data, err := os.ReadFile(StateSamplePath(r.Dir, now))
	if err != nil || !strings.Contains(string(data), `"rows":[]`) {
		t.Fatalf("state file = %q, %v; an empty list is the reading \"nothing is ticked\"", data, err)
	}
}

func TestCheckStateOfAServiceThatSQLServerRefuses(t *testing.T) {
	for _, tc := range []struct {
		name, text, want string
	}{
		{"login", "Login failed for user 'secret'", CheckRefused},
		{"permission", "VIEW SERVER STATE permission was denied", CheckNoPermission},
	} {
		t.Run(tc.name, func(t *testing.T) {
			now := time.Date(2026, 5, 1, 9, 1, 0, 0, time.UTC)
			q := &recQuery{replies: map[string][]Row{}}
			q.errFor = func(text string) error {
				if text == Statements["bb:waits"] {
					return errors.New(tc.text)
				}
				return nil
			}
			r := extraTestRunner(t, q, now, extraSampler("bb:tempdb", "cpusplit"))
			r.QueryStore = true
			if err := r.Tick(now); err == nil {
				t.Fatal("the tick did not fail")
			}
			want := []CheckState{{"cpusplit", tc.want}, {"querystore", tc.want}}
			if got := readStateLines(t, r.Dir); len(got) != 1 || !reflect.DeepEqual(got[0].Rows, want) {
				t.Errorf("state lines = %+v, want %+v", got, want)
			}
		})
	}
}

func TestValidCheckStates(t *testing.T) {
	good := []CheckState{{"backups", CheckOn}, {"querystore", CheckNoDatabases}}
	if !ValidCheckStates(good) || !ValidCheckStates(nil) {
		t.Error("a line the writer makes was refused")
	}
	for name, rows := range map[string][]CheckState{
		"an unknown check":       {{"SecretDb", CheckOn}},
		"an unknown word":        {{"backups", "login failed for sa"}},
		"a check twice":          {{"backups", CheckOn}, {"backups", CheckOff}},
		"Query Store's own word": {{"backups", CheckNoDatabases}},
		"too many":               make([]CheckState, CapCheckState+1),
	} {
		if ValidCheckStates(rows) {
			t.Errorf("%s was accepted", name)
		}
	}
}
