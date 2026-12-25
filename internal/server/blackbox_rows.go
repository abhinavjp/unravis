package server

import (
	"api-audit-explorer/internal/bbrows"
	"api-audit-explorer/internal/blackbox"
)

// The row reader of the series route lives in internal/bbrows, which the one-shot server reader uses too.
type (
	bbRowsAnswer     = bbrows.Answer
	bbRowCounts      = bbrows.Counts
	bbSlowCommand    = bbrows.SlowCommand
	bbLatencySpike   = bbrows.LatencySpike
	bbMongoOperation = bbrows.MongoOperation
	bbErrorLogRow    = bbrows.ErrorLogRow
)

const bbRowsMax = bbrows.Max

var (
	bbRowCommand         = bbrows.Command
	bbRowEvent           = bbrows.Event
	bbSQLLogKinds        = bbrows.SQLLogKinds
	bbSQLLogMessageWords = bbrows.SQLLogMessageWords
)

func buildBBRows(samples []blackbox.Sample, win bbWindow) *bbRowsAnswer {
	return bbrows.Build(samples, win.Start, win.End)
}
