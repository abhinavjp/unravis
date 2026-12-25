package server

import (
	"time"

	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/blackbox"
)

// bbSQLStatusIsNow is how close to now a window has to end for the recorder's status of this moment to speak for it.
const bbSQLStatusIsNow = 10 * time.Minute

// bbSQLCheckCards makes the five SQL Server cards of one read. nil means SQL Server is not recorded here at all (no file in the window and
// the SQL service is not set up): a Blackbox on a server without SQL Server shows no card.
func bbSQLCheckCards(in *bbSQLRead, sqlNow blackbox.SQLStatus) []blackbox.SQLCheckCard {
	if in == nil || (in.Report.Files == 0 && in.States == nil && !in.Report.Locked && !sqlNow.Enabled) {
		return nil
	}
	return blackbox.SQLCheckCards(blackbox.SQLCardInput{Samples: in.Cards, States: in.States, Denied: sqlNow.State == bbsql.StateDenied})
}
