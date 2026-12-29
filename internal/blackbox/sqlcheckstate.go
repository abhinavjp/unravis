package blackbox

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"time"

	"api-audit-explorer/internal/bbsql"
)

// Reading the state file of the SQL service (bbsql/checkstate.go): which optional checks it runs and which it had to stop.

// SQLStateFileNameFor is the hourly file of check states for t.
func SQLStateFileNameFor(t time.Time) string {
	return bbsql.StateSamplePrefix + t.UTC().Format(bbsql.SampleHourLayout) + bbsql.SampleSuffix
}

// maxSQLStateBytes bounds one state file. An hour of changes on every tick is far below it.
const maxSQLStateBytes = 4 << 20

// SQLCheckStates is the last state line at or before a moment: the checks that were asked for, by check, and when it was written.
type SQLCheckStates struct {
	T      time.Time
	Checks map[string]string
}

// ReadSQLCheckStates gives the newest state line taken from `from` up to (not including) `to`. It looks in the hour that holds the end of
// the window and the one before it: a running service writes a line into every hour. nil means there is none: an older recorder, a
// service that was not running then, or files that could not be read. It never fails a read of the numbers.
func ReadSQLCheckStates(ctx context.Context, src Source, from, to time.Time) *SQLCheckStates {
	ss, ok := src.(SQLSource)
	if !ok || !to.After(from) {
		return nil
	}
	last := to.Add(-time.Nanosecond).UTC().Truncate(time.Hour)
	for h := last; !h.Before(last.Add(-time.Hour)) && h.Add(time.Hour).After(from); h = h.Add(-time.Hour) {
		if ctx.Err() != nil {
			return nil
		}
		rc, err := ss.OpenSQLFile(ctx, SQLStateFileNameFor(h))
		if err != nil {
			continue
		}
		got := lastSQLCheckStates(rc, from, to)
		_ = rc.Close()
		if got != nil {
			return got
		}
	}
	return nil
}

// decodeSQLStateLine checks one line of a state file against everything the writer guarantees.
func decodeSQLStateLine(line []byte) (sqlLine, []bbsql.CheckState, bool) {
	var l sqlLine
	var rows []bbsql.CheckState
	ok := strictJSON(line, &l) && l.V == 1 && l.Kind == bbsql.CheckStateKind && !l.T.IsZero() && strictJSON(l.Rows, &rows) &&
		bbsql.ValidCheckStates(rows)
	return l, rows, ok
}

// lastSQLCheckStates reads one state file and keeps its last good line inside the window. A damaged line is left out.
func lastSQLCheckStates(r io.Reader, from, to time.Time) *SQLCheckStates {
	var out *SQLCheckStates
	left := int64(maxSQLStateBytes)
	br := bufio.NewReader(r)
	for {
		line, tooLong, _, err := readBoundedLine(br, maxSQLLineBytes, &left)
		if !tooLong && len(bytes.TrimSpace(line)) > 0 {
			if l, rows, ok := decodeSQLStateLine(line); ok && !l.T.Before(from) && l.T.Before(to) && (out == nil || !l.T.Before(out.T)) {
				out = &SQLCheckStates{T: l.T.UTC(), Checks: make(map[string]string, len(rows))}
				for _, row := range rows {
					out.Checks[row.Check] = row.State
				}
			}
		}
		if err != nil || left < 0 {
			return out
		}
	}
}
