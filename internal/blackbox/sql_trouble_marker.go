// sql_trouble_marker.go puts the SQL reader's long connection trouble, and its
// end, on the recording's timeline (BL-1104), so it shows in What happened, the
// CLI, MCP and Code mode. Only fixed words go into a marker.
package blackbox

import (
	"context"
	"time"

	"api-audit-explorer/internal/bbsql"
)

const (
	sqlRecoveredDetail = "sql-ok"
	sqlWatchEvery      = time.Minute
)

type sqlTroubleWatch struct {
	folder  string
	event   func(kind, detail string)
	read    func(string, time.Time) SQLStatus
	waiting bool // a waiting marker is open
}

// newSQLTroubleWatch takes the open marker, if any, from the events already
// recorded, so a recorder restart neither repeats it nor loses its end.
func newSQLTroubleWatch(folder string, past []Event, event func(kind, detail string)) *sqlTroubleWatch {
	w := &sqlTroubleWatch{folder: folder, event: event, read: ReadSQLStatus}
	for _, e := range past {
		switch e.Kind {
		case EventSQLWaiting:
			w.waiting = true
		case EventSQLRecovered:
			w.waiting = false
		}
	}
	return w
}

func (w *sqlTroubleWatch) check(now time.Time) {
	st := w.read(w.folder, now)
	switch {
	case st.State == bbsql.StateBackingOff && st.Failures >= bbsql.AutoOffFailures &&
		(st.Reason == bbsql.ReasonConnect || st.Reason == bbsql.ReasonTimeout):
		if !w.waiting {
			w.waiting = true
			w.event(EventSQLWaiting, st.Reason)
		}
	case st.State == bbsql.StateOn && st.Failures == 0 && st.LastOK != nil:
		if w.waiting {
			w.waiting = false
			w.event(EventSQLRecovered, sqlRecoveredDetail)
		}
	case st.State == bbsql.StateDenied || st.State == bbsql.StateAutoOff:
		// Another cause now holds the reader: the next connection trouble is a new one.
		w.waiting = false
	}
}

// run looks once a minute, off the recording path, until ctx ends.
func (w *sqlTroubleWatch) run(ctx context.Context) {
	t := time.NewTicker(sqlWatchEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			w.check(time.Now().UTC())
		}
	}
}
