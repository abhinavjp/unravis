// checkstate.go: which optional checks this service runs and which of them it had to stop (BL-1330).
//
// A sample says what a check read. When there is no sample, a reader could not tell "nobody ticked it" from "the login may not read
// it": that was only in the service log. The service now writes the state of every optional check it was asked to run, with a word of a
// closed set. No error text, no name, no login.
//
// The lines go into a file of their own, bb-sqlstate-<hour>.ndjson. A reader older than this file refuses a sample line of a kind it does
// not know and counts it as damage, or as "newer", and then says it cannot tell what SQL recorded at all. It never asks for this file, so
// nothing changes for it. The file is served on the same read key as the numbers (/sql/files/) and is swept with them.
package bbsql

import (
	"os"
	"path/filepath"
	"slices"
	"sort"
	"time"
)

// StateSamplePrefix frames the hourly file of check states.
const StateSamplePrefix = "bb-sqlstate-"

// CheckStateKind is the kind word of a line in that file. It is never in a bb-sql-<hour> file, so it is not in SampleKinds.
const CheckStateKind = "checkstate"

// The sample kinds the SQL Server cards read, for a package that has to name one: the names stay with their samplers.
const (
	KindCPUSplit    = cpuSplitKind
	KindBackups     = backupsKind
	KindCheckDB     = checkdbKind
	KindSuspect     = suspectKind
	KindJobsRunning = jobsRunningKind
	KindJobFails    = jobFailsKind
	KindQueryStore  = queryStoreKind
)

// CapCheckState is the most checks one line names.
const CapCheckState = 64

// checkStateEvery is how often an unchanged state is written again. A change and a new hourly file are written at once.
const checkStateEvery = 15 * time.Minute

// The states of a check that was asked for. A check that is not on the line was not asked for.
const (
	CheckOn           = "on"
	CheckFailing      = "failing"       // the last tries failed; the service tries again by itself
	CheckOff          = "off"           // stopped after too many failures; asked again when the service restarts
	CheckNoPermission = "no-permission" // the login may not read it; asked again when the service restarts
	CheckRefused      = "refused"       // SQL Server refused the sign-in, or the login holds more rights than the recorder accepts
	CheckNotSupported = "not-supported" // this SQL Server does not have what the check reads
	CheckNoDatabases  = "no-databases"  // Query Store only: no database the login can open has Query Store on
)

// CheckState is one check and its state.
type CheckState struct {
	Check string `json:"check"`
	State string `json:"state"`
}

// ValidCheckStates says whether rows are a line the writer could have stored: known checks, each once, words of the closed set.
func ValidCheckStates(rows []CheckState) bool {
	if len(rows) > CapCheckState {
		return false
	}
	kinds := ExtraKinds()
	seen := map[string]bool{}
	for _, r := range rows {
		_, flag := FlagKinds[r.Check]
		if seen[r.Check] || (!flag && !slices.Contains(kinds, r.Check)) {
			return false
		}
		seen[r.Check] = true
		switch r.State {
		case CheckOn, CheckFailing, CheckOff, CheckNoPermission, CheckRefused, CheckNotSupported:
		case CheckNoDatabases:
			if r.Check != queryStoreKind {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// StateSamplePath is the hourly file of check states for t.
func StateSamplePath(dir string, t time.Time) string {
	return filepath.Join(dir, StateSamplePrefix+t.UTC().Format(hourLayout)+SampleSuffix)
}

// checkStateRun remembers what was last written, so an unchanged state is not written every tick.
type checkStateRun struct {
	last []CheckState
	at   time.Time
	path string
}

// checkStates is the state of every optional check that was asked for, sorted by check. Query text is not one: it has its own rules.
func (r *Runner) checkStates() []CheckState {
	r.buildExtras()
	out := make([]CheckState, 0, len(r.extras)+1)
	for _, s := range r.extras {
		if s.Kind() == qtextKind {
			continue
		}
		run := r.extraState(s.Kind())
		state := CheckOn
		switch {
		case run.off && run.denied:
			state = CheckNoPermission
		case run.off:
			state = CheckOff
		case run.unsupported:
			state = CheckNotSupported
		case run.fails > 0:
			state = CheckFailing
		}
		out = append(out, CheckState{Check: s.Kind(), State: state})
	}
	if r.QueryStore {
		q := &r.queryStore
		state := CheckOn
		switch {
		case q.off:
			state = CheckNotSupported // discovery latches off only when the server has no Query Store
		case q.fails > 0:
			state = CheckFailing
		case q.shut:
			state = CheckNoPermission
		case q.none:
			state = CheckNoDatabases
		}
		out = append(out, CheckState{Check: queryStoreKind, State: state})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Check < out[j].Check })
	return out
}

// writeCheckStates writes the state when it changed, when the hour's file has none yet, and every checkStateEvery. A failed write is a
// filesystem fault: counted and tried again on the next tick, never a SQL failure.
func (r *Runner) writeCheckStates(now time.Time, rows []CheckState) {
	path := StateSamplePath(r.Dir, now)
	w := &r.checkState
	if path == w.path && slices.Equal(rows, w.last) && waiting(w.at.Add(checkStateEvery), now) {
		return
	}
	if err := r.appendSample(path, SampleDoc{V: 1, T: now.UTC(), Kind: CheckStateKind, Rows: rows}); err != nil {
		r.fsWriteFailures++
		r.logf("tick: %s", CodeWriteFailed)
		return
	}
	w.last, w.at, w.path = rows, now, path
}

// writeDenied writes, for a failure that switches the whole service off, the same word for every check that was asked for: from here on no
// tick runs, so nothing later could say why the readings stopped.
func (r *Runner) writeDenied(state string) {
	if _, err := os.Stat(r.Dir); err != nil {
		return // no folder to write in (it is made by the owner's install, with its own access list)
	}
	rows := r.checkStates()
	for i := range rows {
		rows[i].State = state
	}
	r.writeCheckStates(r.now(), rows)
}
