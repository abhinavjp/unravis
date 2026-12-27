package cmdtree

import (
	"context"
	"slices"
	"strconv"
	"time"

	"github.com/spf13/pflag"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/clicore"
	"api-audit-explorer/internal/clioffline"
	"api-audit-explorer/internal/ops"
)

// opsRouteFlags are --iis-routes and what it takes (BL-800): the ranking of `unravis blackbox iis-routes`, from this server's own files.
type opsRouteFlags struct {
	on         bool
	sort, site string
	limit      int
}

// opsRouteOptions are the flags that go with --iis-routes only.
var opsRouteOptions = []string{"route-sort", "route-site", "route-limit"}

func (r *opsRouteFlags) add(flg *pflag.FlagSet) {
	flg.BoolVar(&r.on, "iis-routes", false, "also add up the recorded per-route counts of the IIS request logs over the window and rank the routes; without --group and --summary it prints no rows")
	flg.StringVar(&r.sort, "route-sort", blackbox.IISRouteSorts()[0], "with --iis-routes: slow (total time of the requests slower than one second), errors (5xx answers) or requests (how many)")
	flg.StringVar(&r.site, "route-site", "", "with --iis-routes: one IIS site, by its log folder name such as W3SVC1 (default: every site)")
	flg.IntVar(&r.limit, "route-limit", blackbox.IISRoutesDefaultLimit, "with --iis-routes: routes to list, 1 to 100")
	for _, name := range opsRouteOptions[:2] {
		_ = flg.SetAnnotation(name, opsFreeTextFlag, []string{"1"})
	}
}

// args checks the flags and gives them as the reader's own words, or says in plain words why they cannot be used.
func (r *opsRouteFlags) args(flg *pflag.FlagSet, f *opsFlags) (map[string]string, string) {
	if !r.on {
		if slices.ContainsFunc(opsRouteOptions, flg.Changed) {
			return nil, "--route-sort, --route-site and --route-limit are for --iis-routes only."
		}
		return nil, ""
	}
	if words := blackbox.CheckIISRoutesAsk(r.sort, r.site, r.limit); words != "" {
		return nil, "--iis-routes cannot be used like this: " + words + "."
	}
	if w, e := ops.ParseWindow(f.from, f.to, true); e != nil {
		return nil, e.Message
	} else if w.To.Sub(w.From) > blackbox.IISRoutesWindow {
		return nil, "--iis-routes reads at most 24 hours, also with --summary."
	}
	return map[string]string{"iisRoutes": "true", "routeSort": r.sort, "routeSite": r.site, "routeLimit": strconv.Itoa(r.limit)}, ""
}

// opsIISRoutes is the ranking as this door prints it: the fields and the words of the app's own answer. A site is named by its log folder
// only (W3SVC2): its display name is free text of the host, which this reader does not print unless asked for text.
type opsIISRoutes struct {
	// From and To are the window the counts are of: the asked one, also when the figures of the call are over whole minutes.
	From string `json:"from"`
	To   string `json:"to"`
	// Partial says part of the window could not be read, so the counts are lower than what was recorded.
	Partial bool `json:"partial"`
	blackbox.IISRouteRanking
	Note string `json:"note"`
}

// opsReadIISRoutes ranks the recorded routes of the asked window within what the call's budget has left. seen gets the samples too.
func opsReadIISRoutes(ctx context.Context, rec *opsRecording, req opsReq, seen func([]blackbox.Sample) bool) (*opsIISRoutes, clioffline.WindowRead, *clicore.Error) {
	limit, _ := strconv.Atoi(req.Args["routeLimit"])
	ask := clioffline.IISRoutesAsk{Sort: req.Args["routeSort"], Site: req.Args["routeSite"], Limit: limit}
	if cfg := opsReadConfig(); cfg != nil {
		ask.Named = cfg.IISRouteNames() // the recording is this server's own, so these are the templates it was written with
	}
	opt := clioffline.WindowOptions{From: req.Window.From, To: req.Window.To, AddRead: req.Budget.AddRead, Each: seen}
	ranking, wr, e := clioffline.RankIISRoutes(ctx, rec.src, rec.m, opt, ask)
	if e != nil {
		return nil, wr, e
	}
	for _, rows := range [][]blackbox.IISRouteRow{ranking.Routes, ranking.Other} {
		for i := range rows {
			rows[i].SiteName = ""
		}
	}
	for i := range ranking.Sites {
		ranking.Sites[i].SiteName = ""
	}
	out := &opsIISRoutes{From: req.Window.From.UTC().Format(time.RFC3339), To: req.Window.To.UTC().Format(time.RFC3339), Partial: !wr.Complete(), IISRouteRanking: ranking, Note: blackbox.IISRoutesNote}
	switch {
	case !out.Recorded && out.Partial:
		out.Note = blackbox.IISRoutesUnknown + " " + out.Note
	case !out.Recorded:
		out.Note = blackbox.IISRoutesNotRecorded + " " + out.Note
	case out.Partial:
		out.Note = blackbox.IISRoutesPartial + " " + out.Note
	}
	return out, wr, nil
}
