package cmdtree

import (
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/clicore"
)

// 'unravis blackbox iis-routes' (BL-800): the per-route counts of the IIS request logs over a window, ranked. It runs the tool
// blackbox_get_iis_routes of the MCP bridge, so the limits and the fields are those of that tool and are checked there.
// bbIISRoutesOp is the op id; the verb a person types is iis-routes, the name docs/ui/entrypoints.json holds (as bbFixOp).
var bbIISRoutesOp = "blackbox.iisroutes"

var blackboxIISRoutesSpec = readSpec{op: bbIISRoutesOp, use: "iis-routes --start T --end T [--id ID | --host NAME] [--sort slow|errors|requests] [--site W3SVC1] [--limit N]",
	short: "Rank the API routes of a web server by slow time, errors or requests in a window (a live read)",
	long: "Adds up the per-route counts that one Blackbox recorded from the IIS request logs and ranks them. " + bbTarget + " " +
		"The recorder keeps these counts only while the collector web.iisroutes is on. It is off until you switch it on, on that server: unravis-blackbox config set web.iisroutes on (the collector web.iislog must be on too, and IIS must log the cs-uri-stem column). " +
		"A route is a method and a path pattern, never an address: a part is shown only when it is made of words from the program's own short list of technical words, the first part only when it is a known root such as api (else {app}), and after a collection such as employees only an action such as search; every other part is {id}, so no name, number, token, address or query is recorded, and many ordinary words are hidden too. Only a route template that the administrator named in blackbox.json (iisRouteTemplates) is shown as written. The query is never read. To see a product's own routes by name, list them on that server under \"iisRouteTemplates\" in blackbox.json, for example \"/api/payslips/{id}/lines\" (at most 64). " +
		"--sort slow (the default) ranks by the total time of the requests slower than one second, errors by the 5xx answers, requests by how many there were. " +
		"The window is at most 24 hours. Read only; at most 6 Blackbox calls a minute, one at a time. Site names come from the monitored host. " +
		"Give the same arguments as one JSON object with --request FILE (or - for the input).\n\n" +
		"Output: a header with the Blackbox name, the window (UTC) and the Blackbox state. Then one row per route: SITE, METHOD, ROUTE, REQUESTS, 4XX and 5XX answers, how many took longer than 1, 5 and 30 seconds (OVER 1S, OVER 5S, OVER 30S), SLOW SECONDS (the total time of the requests slower than one second), " +
		"and P50 MS, P95 MS, P99 MS and MAX MS (percentiles are upper bounds worked out from all requests of the window, never an average of averages; a dash means no duration was recorded). " +
		"The row (other) of a site counts the requests that have no route of their own, because a limit was reached or the log did not show the path safely; the routes and (other) add up to the site's requests, and a route may have some of its requests there. " +
		"Lines under the table say how many routes were left out, and for each site which readings carried no split or no counts. With -o json it prints the same data as the MCP tool blackbox_get_iis_routes." +
		bbExits + "\n\nExamples:\n  unravis blackbox iis-routes --host UK-WEB-01 --start 2026-12-01T09:00:00Z --end 2026-12-01T10:00:00Z\n  unravis blackbox iis-routes --host UK-WEB-01 --start 2026-12-01T09:00:00Z --end 2026-12-01T10:00:00Z --sort errors --site W3SVC2 --limit 10 -o json",
	flags: []fieldFlag{{"id", "id", bbIDUsage, kString, false}, {"host", "host", bbHostUsage, kString, false}, {"start", "start", bbStartUsage, kTime, true}, {"end", "end", bbEndUsage, kTime, true},
		{"sort", "sort", "slow (default): total time of the requests slower than one second; errors: 5xx answers; requests: how many", kString, false},
		{"site", "site", "one IIS site, by its log folder name such as W3SVC1 (default: every site)", kString, false},
		{"limit", "limit", "routes to list, 1 to 100 (20 unless set)", kInt, false}},
	table: blackboxIISRoutesTable}

var bbIISRouteHeader = []string{"SITE", "METHOD", "ROUTE", "REQUESTS", "4XX", "5XX", "OVER 1S", "OVER 5S", "OVER 30S", "SLOW SECONDS", "P50 MS", "P95 MS", "P99 MS", "MAX MS"}

func blackboxIISRoutesTable(w io.Writer, data json.RawMessage) error {
	var d struct {
		Start    bbStamp `json:"start"`
		End      bbStamp `json:"end"`
		HostName string  `json:"hostName"`
		Partial  bool    `json:"partial"`
		State    struct {
			Label string `json:"label"`
		} `json:"state"`
		blackbox.IISRouteRanking
	}
	if err := json.Unmarshal(data, &d); err != nil {
		return err
	}
	if err := writeLine(w, bbHeadName(d.HostName)+"Window "+d.Start.String()+" to "+d.End.String()+" (UTC), ranked by "+d.Sort+", Blackbox state: "+d.State.Label+"."); err != nil {
		return err
	}
	if !d.Recorded {
		return writeLine(w, "No request was counted per route in this window. The split by route is recorded only while the collector web.iisroutes is on (see --help), so this does not mean the server was quiet.")
	}
	var rows [][]string
	for _, r := range slices.Concat(d.Routes, d.Other) {
		rows = append(rows, iisRouteCells(r))
	}
	if err := clicore.WriteTable(w, bbIISRouteHeader, rows); err != nil {
		return err
	}
	var notes []string
	if n := d.TotalRoutes - len(d.Routes); n > 0 {
		notes = append(notes, fmt.Sprintf("%d more routes are not listed; raise --limit to see them.", n))
	}
	if d.Partial {
		notes = append(notes, "Part of the window could not be read, so the counts are lower than what was recorded.")
	}
	for _, s := range d.Sites {
		notes = append(notes, iisSiteNotes(s)...)
	}
	for _, n := range notes {
		if err := writeLine(w, n); err != nil {
			return err
		}
	}
	return nil
}

func iisRouteCells(r blackbox.IISRouteRow) []string {
	count := func(n uint64) string { return strconv.FormatUint(n, 10) }
	some := func(n *uint64) string {
		if n == nil {
			return "-"
		}
		return count(*n)
	}
	ms := func(n *uint32) string {
		if n == nil {
			return "-"
		}
		return count(uint64(*n))
	}
	slow, method, route := "-", r.Method, r.Route
	if r.SlowMs != nil {
		slow = strconv.FormatFloat(float64(*r.SlowMs)/1000, 'f', 1, 64)
	}
	if r.Other {
		method, route = "-", "(other)"
	}
	return []string{r.Site, method, route, count(r.Requests), count(r.Status4xx), count(r.Status5xx), some(r.Over1s), some(r.Over5s), some(r.Over30s), slow,
		ms(r.P50Ms), ms(r.P95Ms), ms(r.P99Ms), ms(r.MaxMs)}
}

// iisSiteNotes says what the figures of one site do not cover.
func iisSiteNotes(s blackbox.IISRouteSite) []string {
	name := s.Site
	if s.SiteName != "" {
		name += " (" + s.SiteName + ")"
	}
	var out []string
	say := func(n int, what string) {
		if n > 0 {
			out = append(out, fmt.Sprintf("%s: %d readings %s.", name, n, what))
		}
	}
	if s.NoPath {
		out = append(out, name+": its IIS log has no cs-uri-stem column in some readings, so those requests are all under (other).")
	}
	say(s.WithoutRoutes, "counted requests while the split by route was off; they are not in this table")
	say(s.NotCounted, "have no counts")
	var flags []string
	for f, n := range s.Flags {
		flags = append(flags, fmt.Sprintf("%s %d", f, n))
	}
	if len(flags) > 0 {
		slices.Sort(flags)
		out = append(out, name+": flags in the readings: "+strings.Join(flags, ", ")+".")
	}
	return out
}
