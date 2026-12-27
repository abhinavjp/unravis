package clioffline

import (
	"context"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/clicore"
)

// IISRoutesAsk is one question for the ranking of the recorded IIS routes; check it with blackbox.CheckIISRoutesAsk first.
type IISRoutesAsk struct {
	Sort, Site string
	Limit      int
	// Named are the route templates of the settings of the recorder that wrote the recording (Config.IISRouteNames), and only of it.
	Named []string
}

// RankIISRoutes adds up the per-route counts of the window [opt.From, opt.To) and ranks them (BL-800). The adding up and the order are
// blackbox.IISRouteRanker, as for the app's own route; this only feeds it the samples of a folder, an hour at a time. opt.Each, when set,
// sees the samples too, so a caller finds gaps without a second read. A read that was cut gives the ranking of what was read: the caller
// must say so when WindowRead.Complete is false.
func RankIISRoutes(ctx context.Context, src blackbox.Source, m blackbox.Manifest, opt WindowOptions, ask IISRoutesAsk) (blackbox.IISRouteRanking, WindowRead, *clicore.Error) {
	ranker, seen := blackbox.NewIISRouteRanker(ask.Named...), opt.Each
	opt.Each = func(samples []blackbox.Sample) bool {
		for i := range samples {
			ranker.Add(samples[i].IISLog, ask.Site)
		}
		return seen == nil || seen(samples)
	}
	wr, e := ReadWindow(ctx, src, m, opt)
	return ranker.Rank(ask.Sort, ask.Limit), wr, e
}
