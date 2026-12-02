package server

import (
	"context"
	"sort"
	"strings"
	"time"

	"api-audit-explorer/internal/casestore"
)

// What the Timeline can say about each listed source (BL-815). The old answer was one
// flag, "not imported", for four different things. These are the states, each with
// what the page needs to explain it and offer the fix:
//
//	in-window    imported, and some of its time range is inside the window
//	outside      imported, but its whole time range is outside the window (From and To say where it is)
//	imported     imported, but the file recorded no time range, so nothing is claimed about the window
//	not-imported no file for this source is in the case, and the case holds no file it could be
//	unmatched    the source was added, and the case holds files nobody named, so it cannot be told which is which
//	connection   a live connection (SQL Server, Redis, MongoDB): the Timeline shows saved data only
//	failed       the file was tried and refused or lost; Reason says why
//	not-read     its file is in the case but it is past the cap, so it was not read this time
//	             (a source with no file past the cap is described by what it is: it reads nothing either way)
const (
	tracingStateInWindow    = "in-window"
	tracingStateOutside     = "outside"
	tracingStateImported    = "imported"
	tracingStateNotImported = "not-imported"
	tracingStateUnmatched   = "unmatched"
	tracingStateConnection  = "connection"
	tracingStateFailed      = "failed"
	tracingStateNotRead     = "not-read"
)

// tracingSourceState is the state of one listed source. Files and Rows count what the
// source stands for in the case (one file, or the files of a kind). From and To are the
// time range those files recorded. Reason is the reason id of a failure (the page puts it
// in words); FileName names the file that failed, when the case knows it.
type tracingSourceState struct {
	SourceID string     `json:"sourceId"`
	State    string     `json:"state"`
	Importer string     `json:"importer,omitempty"`
	Files    int        `json:"files,omitempty"`
	Rows     int64      `json:"rows,omitempty"`
	From     *time.Time `json:"from,omitempty"`
	To       *time.Time `json:"to,omitempty"`
	Reason   string     `json:"reason,omitempty"`
	FileName string     `json:"fileName,omitempty"`
}

var tracingConnectionKinds = map[string]bool{"sql-server": true, "redis": true, "mongo": true}

// tracingSourceStates works out the state of every listed source (read and capped). It
// only reads the case. A store that cannot give the retry list or the refusals simply
// leaves the "failed" state out; it never fails the trace.
func tracingSourceStates(ctx context.Context, c casestore.Case, sel tracingSelection, axis tracingAxis) []tracingSourceState {
	out := []tracingSourceState{}
	all := append(append([]tracingRef{}, sel.Refs...), sel.Capped...)
	if len(all) == 0 {
		return out
	}
	imports, err := c.Imports(ctx)
	if err != nil {
		return out
	}
	byID := make(map[int64]casestore.ImportRecord, len(imports))
	for _, im := range imports {
		byID[im.ID] = im
	}
	importOf := func(sid string) int64 {
		if id := sel.ImportOf[sid]; id != 0 {
			return id
		}
		return sel.CappedImport[sid]
	}
	groupOf := func(sid string) []int64 {
		if g := sel.Group[sid]; len(g) > 0 {
			return g
		}
		return sel.CappedGroup[sid]
	}

	// Files a tag stands for, so the rest are "files nobody named".
	named := map[int64]bool{}
	for _, ref := range all {
		if !strings.HasPrefix(ref.SourceID, "cs_") {
			continue
		}
		if id := importOf(ref.SourceID); id != 0 {
			named[id] = true
		}
		for _, id := range groupOf(ref.SourceID) {
			named[id] = true
		}
	}
	var loose []casestore.ImportRecord
	okImports := 0
	for _, im := range imports {
		if im.Status != casestore.StatusOK && im.Status != "" {
			continue
		}
		okImports++
		if !named[im.ID] {
			loose = append(loose, im)
		}
	}
	// couldBe: the case holds a file this tag might stand for, but cannot be told apart.
	// A scan finding or a "file" tag names no importer, so any file could be it.
	couldBe := func(kind string) bool {
		if kind == "discover" || kind == "file" {
			return okImports > 0
		}
		for _, im := range loose {
			if tagKindFits(kind, im.Importer) {
				return true
			}
		}
		return false
	}

	var retries []casestore.RetryItem
	if rs, ok := c.(casestore.RetryStore); ok {
		retries, _ = rs.Retries(ctx)
	}
	var refusals []casestore.QuarantineRecord
	if qs, ok := c.(casestore.Quarantiner); ok {
		refusals, _ = qs.Quarantines(ctx)
	}

	for _, ref := range all {
		sid := ref.SourceID
		var ids []int64
		if id := importOf(sid); id != 0 {
			ids = []int64{id}
		} else {
			ids = groupOf(sid)
		}
		st := tracingSourceState{SourceID: sid}
		var recs []casestore.ImportRecord
		for _, id := range ids {
			if im, ok := byID[id]; ok {
				recs = append(recs, im)
			}
		}
		switch {
		case len(recs) > 0:
			st = describeImports(st, recs, axis)
			if ref.Capped {
				st.State = tracingStateNotRead
			}
		case tracingConnectionKinds[sel.KindOf[sid]]:
			st.State = tracingStateConnection
		default:
			if reason, file, found := failureFor(ref.Label, retries, refusals); found {
				st.State, st.Reason, st.FileName = tracingStateFailed, reason, file
			} else if couldBe(sel.KindOf[sid]) {
				st.State = tracingStateUnmatched
			} else {
				st.State = tracingStateNotImported
			}
		}
		out = append(out, st)
	}
	return out
}

// describeImports fills the file count, the rows and the time range, and says whether
// the range reaches into the window.
func describeImports(st tracingSourceState, recs []casestore.ImportRecord, axis tracingAxis) tracingSourceState {
	st.Files = len(recs)
	st.Importer = recs[0].Importer
	known, overlap, unknown := false, false, false
	var from, to time.Time
	for _, im := range recs {
		st.Rows += im.Rows
		first, last := im.Quality.CoverageFirst, im.Quality.CoverageLast
		if first == nil || last == nil || first.IsZero() || last.IsZero() || last.Before(*first) {
			unknown = true
			continue
		}
		f, l := first.UTC(), last.UTC()
		if !known || f.Before(from) {
			from = f
		}
		if !known || l.After(to) {
			to = l
		}
		known = true
		if l.Before(axis.Start) || !f.Before(axis.End) {
			continue
		}
		overlap = true
	}
	if known {
		st.From, st.To = &from, &to
	}
	switch {
	case overlap:
		st.State = tracingStateInWindow
	case known && !unknown:
		st.State = tracingStateOutside
	default:
		st.State = tracingStateImported
	}
	return st
}

// failureFor finds why a source's file did not come in. The wizard's retry list names the
// source by its label and keeps the reason; a refused file keeps its own file name and
// reason. A label that names a refused file in brackets or by name matches it.
func failureFor(label string, retries []casestore.RetryItem, refusals []casestore.QuarantineRecord) (reason, file string, found bool) {
	want := strings.ToLower(strings.TrimSpace(label))
	if want == "" {
		return "", "", false
	}
	for _, r := range retries {
		if r.Kind == "import" && strings.ToLower(strings.TrimSpace(r.Label)) == want {
			return r.Reason, fileInLabel(r.Label), true
		}
	}
	sort.SliceStable(refusals, func(i, j int) bool { return refusals[i].At.After(refusals[j].At) })
	for _, q := range refusals {
		if sameFileName(label, q.FileName) {
			return string(q.Reason), q.FileName, true
		}
	}
	return "", "", false
}

// fileInLabel is the file name of a label such as "Redis (server_log.txt)", or "".
func fileInLabel(label string) string {
	l := strings.TrimSpace(label)
	if open := strings.LastIndex(l, "("); open >= 0 && strings.HasSuffix(l, ")") {
		return strings.TrimSpace(l[open+1 : len(l)-1])
	}
	return ""
}
