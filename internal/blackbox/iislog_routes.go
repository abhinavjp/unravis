package blackbox

import (
	"math/bits"
	"slices"
	"sort"
	"time"

	"api-audit-explorer/internal/iislog"
)

// BL-800: the per-route split of the iisLog group. It is off until "collectors" switches web.iisroutes on, and needs web.iislog.
// There is no second reader: iislog.RouteTable counts each row at the moment the site's own numbers count it, so for every row of
// a sample the routes and Other add up to the site's counts exactly. What a route may say is decided in internal/iislog/routes.go.

// IISRoutesCollector is the catalogue id that switches the split on.
const IISRoutesCollector = "web.iisroutes"

const (
	// iisRoutesPerSite is the most routes one site writes in one sample, and iisRoutesPerSample shares a total between the sites
	// (each still gets iisRoutesMin). The rest is in Other.
	iisRoutesPerSite   = 40
	iisRoutesPerSample = 240
	iisRoutesMin       = 5
)

// IISLogRoutes is the split of one site row.
type IISLogRoutes struct {
	List []IISLogRoute `json:"list,omitempty"`
	// Other holds the requests that belong to no listed route: over a limit, or the path could not be trusted.
	Other *IISLogRouteFigures `json:"other,omitempty"`
	// NoPath says the log had no cs-uri-stem column, so nothing could be split.
	NoPath bool `json:"noPath,omitempty"`
}

// IISLogRoute is one route: a method and a path pattern such as /api/employees/{id}.
type IISLogRoute struct {
	Method string `json:"method"`
	Route  string `json:"route"`
	IISLogRouteFigures
}

// IISLogRouteFigures are the site row's own figures for one route.
type IISLogRouteFigures struct {
	*IISLogCounts
	*IISLogTimes
	// SlowMs is the total time-taken of the requests slower than one second.
	SlowMs uint64 `json:"slowMs,omitempty"`
	// Hist counts the timed requests by duration, bucket i up to 2^i-1 ms, without the empty buckets at the end. Percentiles of a
	// longer window are worked out from the added buckets, never from the percentiles of the samples.
	Hist []uint64 `json:"hist,omitempty"`
}

// IISRouteNames are the route templates of the configuration as they are stored and matched: checked, lower case, every placeholder
// written {id}. A list that does not pass the check gives none.
func (c Config) IISRouteNames() []string {
	out, err := iislog.CheckRouteTemplates(c.IISRouteTemplates)
	if err != nil {
		return nil
	}
	return out
}

func iisLogRoutesOf(t *iislog.RouteTable, sites int) *IISLogRoutes {
	routes, other, noPath := t.Take(min(iisRoutesPerSite, max(iisRoutesMin, iisRoutesPerSample/sites)))
	out := &IISLogRoutes{NoPath: noPath}
	if len(routes) > 0 {
		out.List = make([]IISLogRoute, len(routes))
	}
	for i := range routes {
		out.List[i] = IISLogRoute{Method: routes[i].Method, Route: routes[i].Route, IISLogRouteFigures: iisRouteFigures(&routes[i])}
	}
	if other.Requests > 0 {
		f := iisRouteFigures(&other)
		out.Other = &f
	}
	return out
}

func iisRouteFigures(s *iislog.RouteStats) IISLogRouteFigures {
	f := IISLogRouteFigures{SlowMs: s.SlowMs}
	f.IISLogCounts, f.IISLogTimes = iisLogFigures(s.Stats)
	if f.IISLogTimes != nil {
		f.Hist = append([]uint64(nil), s.Histogram[:bits.Len32(s.MaxMs)+1]...)
	}
	return f
}

// stats turns recorded figures back into the reader's aggregate, so a window is added up with the reader's own rules. A recording can
// be damaged or hand-made, so nothing here trusts its sizes.
func (f *IISLogRouteFigures) stats() iislog.RouteStats {
	var s iislog.RouteStats
	if c := f.IISLogCounts; c != nil {
		s.Requests, s.Status2xx, s.Status3xx, s.Status4xx, s.Status5xx = c.Requests, c.Status2xx, c.Status3xx, c.Status4xx, c.Status5xx
		s.Status500, s.Status502, s.Status503, s.Status504 = c.Status500, c.Status502, c.Status503, c.Status504
	}
	if t := f.IISLogTimes; t != nil {
		s.Over1s, s.Over5s, s.Over30s, s.MaxMs = t.Over1s, t.Over5s, t.Over30s, t.MaxMs
		copy(s.Histogram[:], f.Hist)
		for _, n := range s.Histogram {
			s.TimedRequests += n
		}
		s.SlowMs = f.SlowMs
	}
	return s
}

// Orders of RankIISRoutes.
const (
	IISRoutesBySlow     = "slow"     // total time-taken of the requests slower than one second
	IISRoutesByErrors   = "errors"   // 5xx answers
	IISRoutesByRequests = "requests" // requests
)

// IISRouteSorts are the orders, the default first.
func IISRouteSorts() []string {
	return []string{IISRoutesBySlow, IISRoutesByErrors, IISRoutesByRequests}
}

// IISRouteRow is one route of one site over a window. Every number is a sum over the samples, except P50Ms, P95Ms and P99Ms, which are
// worked out from the added duration buckets (an upper bound, as in a sample), and MaxMs.
type IISRouteRow struct {
	Site     string `json:"site"`
	SiteName string `json:"siteName,omitempty"`
	// Method and Route are empty for the requests that belong to no listed route (Other).
	Method string `json:"method,omitempty"`
	Route  string `json:"route,omitempty"`
	Other  bool   `json:"other,omitempty"`

	Requests  uint64 `json:"requests"`
	Status2xx uint64 `json:"status2xx"`
	Status3xx uint64 `json:"status3xx"`
	Status4xx uint64 `json:"status4xx"`
	Status5xx uint64 `json:"status5xx"`
	// Timed is how many requests had a duration. When it is 0 the times below are absent: they are unknown, not zero.
	Timed   uint64  `json:"timed"`
	Over1s  *uint64 `json:"over1s,omitempty"`
	Over5s  *uint64 `json:"over5s,omitempty"`
	Over30s *uint64 `json:"over30s,omitempty"`
	SlowMs  *uint64 `json:"slowMs,omitempty"`
	P50Ms   *uint32 `json:"p50Ms,omitempty"`
	P95Ms   *uint32 `json:"p95Ms,omitempty"`
	P99Ms   *uint32 `json:"p99Ms,omitempty"`
	MaxMs   *uint32 `json:"maxMs,omitempty"`
}

// IISRouteSite says how much of one site's window the routes cover.
type IISRouteSite struct {
	Site     string `json:"site"`
	SiteName string `json:"siteName,omitempty"`
	// Requests is the site's own count in the samples that carry routes. The site's rows and its Other row add up to it.
	Requests uint64 `json:"requests"`
	// Samples counts the readings with routes, QuietSamples those with no request, WithoutRoutes those that counted requests while the
	// split was off, and NotCounted those with no counts at all (see Flags).
	Samples       int `json:"samples"`
	QuietSamples  int `json:"quietSamples"`
	WithoutRoutes int `json:"withoutRoutes"`
	NotCounted    int `json:"notCounted"`
	// NoPath says the log had no cs-uri-stem column in at least one reading.
	NoPath bool `json:"noPath,omitempty"`
	// Flags counts the readings that carried each flag of the iisLog group (reset, rollover, noTimeTaken, ...).
	Flags map[string]int `json:"flags,omitempty"`
}

// IISRouteRanking is the answer over a window.
type IISRouteRanking struct {
	Sort string `json:"sort"`
	// Recorded says at least one sample of the window carries routes. When it is false an empty list means "not recorded".
	Recorded bool           `json:"recorded"`
	Routes   []IISRouteRow  `json:"routes"`
	Other    []IISRouteRow  `json:"other"`
	Sites    []IISRouteSite `json:"sites"`
	// TotalRoutes is how many routes there were before the limit.
	TotalRoutes int `json:"totalRoutes"`
}

// IISRouteRanker adds up the routes of samples that arrive one by one.
type IISRouteRanker struct {
	sites map[string]*IISRouteSite
	rows  map[iisRouteID]*iislog.RouteStats
	named []string
}

type iisRouteID struct{ site, method, route string }

// iisRankMaxRows bounds the memory of one ranking. A recorder cannot write so many different routes for 32 sites; a damaged file can.
const iisRankMaxRows = 20000

// NewIISRouteRanker returns an empty ranker. named are the route templates of the reader's own configuration (Config.IISRouteNames):
// a recorded route that is one of them is repeated as it is. Every other recorded route is held to the recorder's rules again
// (iislog.ShownRoute), because a recording can come from another machine or be changed by hand: what the rules would not have
// written is shown as {id} or {app}.
func NewIISRouteRanker(named ...string) *IISRouteRanker {
	return &IISRouteRanker{sites: map[string]*IISRouteSite{}, rows: map[iisRouteID]*iislog.RouteStats{}, named: named}
}

// Add takes one sample. site is empty for every site, or one name such as W3SVC2.
func (k *IISRouteRanker) Add(g *IISLogGroup, site string) {
	if g == nil {
		return
	}
	for i := range g.Sites {
		row := &g.Sites[i]
		if _, ok := IISLogSiteNumber(row.Name); !ok || (site != "" && site != row.Name) {
			continue
		}
		s := k.sites[row.Name]
		if s == nil {
			s = &IISRouteSite{Site: row.Name}
			k.sites[row.Name] = s
		}
		if row.SiteName != "" {
			s.SiteName = row.SiteName
		}
		for _, f := range row.Flags {
			if iisRouteFlags[f] {
				if s.Flags == nil {
					s.Flags = map[string]int{}
				}
				s.Flags[f]++
			}
		}
		switch {
		case row.IISLogCounts == nil:
			s.NotCounted++
			continue
		case row.Requests == 0:
			s.QuietSamples++
			continue
		case row.Routes == nil:
			s.WithoutRoutes++
			continue
		}
		s.Samples++
		s.Requests += row.Requests
		s.NoPath = s.NoPath || row.Routes.NoPath
		for j := range row.Routes.List {
			r := &row.Routes.List[j]
			id := iisRouteID{row.Name, r.Method, r.Route}
			if r.Route == "" {
				id.method = ""
			}
			k.add(id, &r.IISLogRouteFigures)
		}
		if o := row.Routes.Other; o != nil {
			k.add(iisRouteID{site: row.Name}, o)
		}
	}
}

var iisRouteFlags = map[string]bool{IISLogFlagReset: true, IISLogFlagRollover: true, IISLogFlagNoTime: true, IISLogFlagUnverified: true,
	IISLogFlagBehind: true, IISLogFlagUnreadable: true}

var iisRouteMethods = map[string]bool{"GET": true, "POST": true, "PUT": true, "PATCH": true, "DELETE": true, "HEAD": true, "OPTIONS": true, "OTHER": true, "ANY": true}

// WithShownRoutes returns the group as a reader that repeats raw samples may show it: every recorded route is held to the recorder's
// rules (iislog.ShownRoute, with no named templates), and an unknown method is OTHER. The group given is not changed.
func (g *IISLogGroup) WithShownRoutes() *IISLogGroup {
	if g == nil {
		return nil
	}
	out := *g
	out.Sites = append([]IISLogSite(nil), g.Sites...)
	for i := range out.Sites {
		r := out.Sites[i].Routes
		if r == nil {
			continue
		}
		cp := *r
		cp.List = append([]IISLogRoute(nil), r.List...)
		for j := range cp.List {
			row := &cp.List[j]
			row.Route = iislog.ShownRoute(row.Route, nil)
			if !iisRouteMethods[row.Method] {
				row.Method = "OTHER"
			}
		}
		out.Sites[i].Routes = &cp
	}
	return &out
}

func (k *IISRouteRanker) add(id iisRouteID, f *IISLogRouteFigures) {
	switch {
	case id.route == "":
	case !iisRouteMethods[id.method] || id.route[0] != '/' || len(id.route) > 480:
		id = iisRouteID{site: id.site} // not a route at all: counted under Other
	default:
		id.route = iislog.ShownRoute(id.route, k.named)
	}
	s := k.rows[id]
	if s == nil {
		if len(k.rows) >= iisRankMaxRows {
			id = iisRouteID{site: id.site}
			s = k.rows[id]
		}
		if s == nil {
			s = &iislog.RouteStats{}
			k.rows[id] = s
		}
	}
	o := f.stats()
	s.Add(o.Stats)
	s.SlowMs += o.SlowMs
}

// Rank orders the routes by one of IISRouteSorts and returns at most limit of them. A tie goes to the other orders, then to the name.
func (k *IISRouteRanker) Rank(by string, limit int) IISRouteRanking {
	out := IISRouteRanking{Sort: by, Routes: []IISRouteRow{}, Other: []IISRouteRow{}, Sites: []IISRouteSite{}}
	for _, s := range k.sites {
		out.Sites = append(out.Sites, *s)
		out.Recorded = out.Recorded || s.Samples > 0
	}
	sort.Slice(out.Sites, func(i, j int) bool { return iisSiteLess(out.Sites[i].Site, out.Sites[j].Site) })
	for id, s := range k.rows {
		row := iisRouteRow(id, s)
		row.SiteName = k.sites[id.site].SiteName
		if row.Other {
			out.Other = append(out.Other, row)
		} else {
			out.Routes = append(out.Routes, row)
		}
	}
	sort.Slice(out.Other, func(i, j int) bool { return iisSiteLess(out.Other[i].Site, out.Other[j].Site) })
	sort.Slice(out.Routes, func(i, j int) bool {
		a, b := &out.Routes[i], &out.Routes[j]
		for _, order := range append([]string{by}, IISRoutesBySlow, IISRoutesByErrors, IISRoutesByRequests) {
			if x, y := a.measure(order), b.measure(order); x != y {
				return x > y
			}
		}
		if a.Site != b.Site {
			return iisSiteLess(a.Site, b.Site)
		}
		if a.Route != b.Route {
			return a.Route < b.Route
		}
		return a.Method < b.Method
	})
	out.TotalRoutes = len(out.Routes)
	if limit >= 0 && len(out.Routes) > limit {
		out.Routes = out.Routes[:limit]
	}
	return out
}

func iisSiteLess(a, b string) bool {
	x, _ := IISLogSiteNumber(a)
	y, _ := IISLogSiteNumber(b)
	if x != y {
		return x < y
	}
	return a < b
}

func (r *IISRouteRow) measure(by string) uint64 {
	switch by {
	case IISRoutesByErrors:
		return r.Status5xx
	case IISRoutesByRequests:
		return r.Requests
	}
	if r.SlowMs == nil {
		return 0
	}
	return *r.SlowMs
}

func iisRouteRow(id iisRouteID, s *iislog.RouteStats) IISRouteRow {
	row := IISRouteRow{Site: id.site, Method: id.method, Route: id.route, Other: id.route == "", Requests: s.Requests,
		Status2xx: s.Status2xx, Status3xx: s.Status3xx, Status4xx: s.Status4xx, Status5xx: s.Status5xx, Timed: s.TimedRequests}
	if s.TimedRequests > 0 {
		row.Over1s, row.Over5s, row.Over30s, row.SlowMs = &s.Over1s, &s.Over5s, &s.Over30s, &s.SlowMs
		row.P50Ms, row.P95Ms, row.P99Ms, row.MaxMs = &s.P50Ms, &s.P95Ms, &s.P99Ms, &s.MaxMs
	}
	return row
}

// IISRoutesWindow is the longest window one ranking reads.
const IISRoutesWindow = 24 * time.Hour

const (
	// IISRoutesDefaultLimit is how many routes a door lists unless it is asked for another number, and IISRoutesMaxLimit the most.
	IISRoutesDefaultLimit = 20
	IISRoutesMaxLimit     = 100
)

// The words every door of the ranking says, so that one recording reads the same everywhere.
const (
	IISRoutesNote = "Times are RFC3339 UTC. A route is a method and a path pattern: {id} stands for any part that is not a listed program word seen often, so it can hide an ordinary word; no address, query or name is ever recorded. " +
		"routes plus other add up to each site's requests. A route may also have requests in other, so its figures are at least what is shown. p50Ms, p95Ms and p99Ms are upper bounds worked out from the added duration counts of the window, never an average; an absent time means no duration was recorded, not zero. " +
		"recorded false means the split was off or nothing was counted, not that the server was quiet: it is switched on with the collector web.iisroutes."
	IISRoutesNotRecorded = "No request was counted per route in this window. The split by route is recorded only while the collector web.iisroutes is on, so this does not mean the server was quiet."
	// IISRoutesUnknown is for a read that was cut and saw no split: whether one was recorded is not known.
	IISRoutesUnknown = "Part of the window could not be read, and no split by route was seen in the part that was. That does not say whether one was recorded: ask for a shorter window."
	IISRoutesPartial = "Part of the window could not be read, so the counts are lower than what was recorded."
)

// CheckIISRoutesAsk says in plain words what is wrong with a question for the ranking, or nothing: by is one of IISRouteSorts, site is
// empty or a folder name such as W3SVC1. The words never repeat what was given.
func CheckIISRoutesAsk(by, site string, limit int) string {
	if !slices.Contains(IISRouteSorts(), by) {
		return "sort must be slow, errors or requests"
	}
	if _, ok := IISLogSiteNumber(site); site != "" && !ok {
		return "site must be an IIS site folder such as W3SVC1"
	}
	if limit < 1 || limit > IISRoutesMaxLimit {
		return "limit must be 1 to 100"
	}
	return ""
}
