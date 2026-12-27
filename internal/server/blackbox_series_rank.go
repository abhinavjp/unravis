package server

import (
	"context"
	"time"

	"api-audit-explorer/internal/bbrank"
	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/clioffline"
	"api-audit-explorer/internal/stall"
)

// The ranked part of the series answer (BL-1012): which figures changed first and which changed most. It is worked out by
// clioffline.RankWindow, the one implementation of every door, from per-minute figures, so the number of points, the width, the shape and
// the resolution of the answer never change it. Only a call with "rank": true gets it.

// bbRankRefusal says why the rank fields of a call cannot be used, or "".
func bbRankRefusal(body bbSeriesBody) string {
	if !body.Rank {
		if !body.CompareFrom.IsZero() || !body.CompareTo.IsZero() {
			return "compareFrom and compareTo are for rank only."
		}
		return ""
	}
	return bbrank.CheckComparison(body.Start, body.End, body.CompareFrom, body.CompareTo)
}

// bbRank ranks the figures of the window for the recording id. The candidates are the lines the answer can carry, and of the SQL Server
// service the figures of the groups the call names in sqlGroups (decision D-3).
func (b *blackboxHub) bbRank(ctx context.Context, src blackbox.Source, m blackbox.Manifest, id string, body bbSeriesBody, win bbWindow) *bbrank.Ranked {
	ctx, cancel := stall.With(ctx, bbReadTimeout)
	defer cancel()
	r, _ := clioffline.RankWindow(ctx, src, m, clioffline.RankOptions{
		WindowOptions: clioffline.WindowOptions{From: win.Start, To: win.End},
		SQLGroups:     body.SQLGroups,
		CompareFrom:   body.CompareFrom, CompareTo: body.CompareTo, Now: b.now().UTC().Truncate(time.Second),
		Keep: func(window blackbox.Rollup) (map[string]bool, int) {
			keys := make([]string, 0, len(window))
			for k := range window {
				keys = append(keys, k)
			}
			leftOut, kept := 0, map[string]bool{}
			for _, k := range bbMinuteKeep(keys, window, func(string) { leftOut++ }) {
				kept[k] = true
			}
			return kept, leftOut
		},
		RecordID: func(key string, _ time.Time) string { return id + ":line:" + key },
	})
	return &r
}
