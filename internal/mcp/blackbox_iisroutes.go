package mcp

import (
	"context"
	"encoding/json"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// blackbox_get_iis_routes (BL-800): the recorded per-route counts of the IIS request logs of one Blackbox over a window, ranked. The app
// route has added them up (blackbox.IISRouteRanker); this reader caps the lists and cleans the site names, which the host wrote.
const bbIISRouteSitesMax = 32

type bbIISRoutesBody struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
	Sort  string    `json:"sort"`
	Site  string    `json:"site,omitempty"`
	Limit int       `json:"limit"`
}

type bbIISRoutesIn struct {
	Start   time.Time     `json:"start"`
	End     time.Time     `json:"end"`
	State   BlackboxState `json:"state"`
	Partial bool          `json:"partial"`
	Read    struct {
		Files   int               `json:"files"`
		Samples int               `json:"samples"`
		Torn    int               `json:"torn"`
		Dropped []json.RawMessage `json:"dropped"`
		Missing []json.RawMessage `json:"missing"`
	} `json:"read"`
	blackbox.IISRouteRanking
}

func (b *Bridge) blackboxIISRoutes(ctx context.Context, raw json.RawMessage) (any, error) {
	var args struct {
		ID    *string `json:"id"`
		Host  *string `json:"host"`
		Start string  `json:"start"`
		End   string  `json:"end"`
		Sort  string  `json:"sort"`
		Site  string  `json:"site"`
		Limit *int    `json:"limit"`
	}
	if err := b.bbArgs(raw, &args); err != nil {
		return nil, err
	}
	start, end, err := bbParseWindow(args.Start, args.End)
	if err != nil {
		return nil, err
	}
	body := bbIISRoutesBody{Start: start.UTC(), End: end.UTC(), Sort: args.Sort, Site: args.Site, Limit: blackbox.IISRoutesDefaultLimit}
	if body.Sort == "" {
		body.Sort = blackbox.IISRouteSorts()[0]
	}
	if args.Limit != nil {
		body.Limit = *args.Limit
	}
	if words := blackbox.CheckIISRoutesAsk(body.Sort, body.Site, body.Limit); words != "" {
		return nil, coded(CodeInvalidArguments, words)
	}
	target, err := b.bbResolve(ctx, args.ID, args.Host, true)
	if err != nil {
		return nil, err
	}
	var in bbIISRoutesIn
	if err := b.bbRequest(ctx, opIISRoutes, target.ID, body, &in); err != nil {
		return nil, err
	}
	rows := func(list []blackbox.IISRouteRow, limit int) []blackbox.IISRouteRow {
		out := append([]blackbox.IISRouteRow{}, capSlice(list, limit)...)
		for i := range out {
			r := &out[i]
			r.Site, r.SiteName, r.Method, r.Route = cleanText(r.Site), cleanText(r.SiteName), cleanText(r.Method), cleanText(r.Route)
		}
		return out
	}
	sites := append([]blackbox.IISRouteSite{}, capSlice(in.Sites, bbIISRouteSitesMax)...)
	for i := range sites {
		sites[i].Site, sites[i].SiteName = cleanText(sites[i].Site), cleanText(sites[i].SiteName)
	}
	res := map[string]any{
		"id": target.ID, "start": in.Start.UTC(), "end": in.End.UTC(), "timeZone": "UTC", "sort": body.Sort, "recorded": in.Recorded, "partial": in.Partial,
		"routes": rows(in.Routes, body.Limit), "totalRoutes": in.TotalRoutes, "other": rows(in.Other, bbIISRouteSitesMax), "sites": sites, "state": bbCleanState(in.State),
		"read": BlackboxRead{Files: in.Read.Files, Samples: in.Read.Samples, Torn: in.Read.Torn, DroppedCount: len(in.Read.Dropped), MissingCount: len(in.Read.Missing)},
		"note": blackbox.IISRoutesNote,
	}
	if name := b.bbNameOf(target); name != "" {
		res["hostName"] = name
	}
	return res, nil
}
