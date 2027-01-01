package correlate

import (
	"fmt"
	"math"
	"strconv"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// Marks of the web route suspect (BL-1172): a route is named when this many of its requests were slower than one second, or
// answered with a server error, in the incident window, and at least twice what the comparison window had for the same route.
const (
	routeSlowRequests  = 20
	routeErrorRequests = 10
	routeRise          = 2
	routeAll           = -1
)

// routeRank adds up the routes of the samples inside one window.
func (c *ctx) routeRank(in func(time.Time) bool, by string) blackbox.IISRouteRanking {
	k := blackbox.NewIISRouteRanker()
	for _, x := range c.in.Samples {
		if in(x.T.UTC()) {
			k.Add(x.IISLog, "")
		}
	}
	return k.Rank(by, routeAll)
}

func routeKey(r blackbox.IISRouteRow) string { return r.Site + " " + r.Method + " " + r.Route }

func routeCount(r blackbox.IISRouteRow, by string) uint64 {
	if by == blackbox.IISRoutesByErrors {
		return r.Status5xx
	}
	if r.Over1s == nil {
		return 0
	}
	return *r.Over1s
}

// worstRoute is the route with the most slow (or failed) requests of the incident that reached its mark.
func (c *ctx) worstRoute(by string, floor uint64) (key string, count uint64) {
	ref := map[string]uint64{}
	scale := 0.0
	if c.in.Reference.Valid() {
		scale = c.in.Incident.End.Sub(c.in.Incident.Start).Minutes() / c.in.Reference.End.Sub(c.in.Reference.Start).Minutes()
		for _, r := range c.routeRank(c.in.Reference.Contains, by).Routes {
			ref[routeKey(r)] = routeCount(r, by)
		}
	}
	for _, r := range c.routeRank(c.inIncident, by).Routes {
		n, k := routeCount(r, by), routeKey(r)
		if n >= floor && float64(n) >= math.Max(float64(floor), routeRise*scale*float64(ref[k])) && (n > count || (n == count && k < key)) {
			key, count = k, n
		}
	}
	return key, count
}

// routeEvidence is one line per reading in which the named route had slow or failed requests.
func (c *ctx) routeEvidence(key, by, say string) []Evidence {
	var out []Evidence
	for _, x := range c.in.Samples {
		if x.IISLog == nil || !c.inIncident(x.T) {
			continue
		}
		k := blackbox.NewIISRouteRanker()
		k.Add(x.IISLog, "")
		for _, r := range k.Rank(by, routeAll).Routes {
			if n := routeCount(r, by); routeKey(r) == key && n > 0 {
				out = append(out, Evidence{T: x.T.UTC(), Collection: "iisLog", Key: key, HostKey: true, HostSay: true,
					Say: fmt.Sprintf(say, strconv.FormatUint(n, 10), r.Method+" "+r.Route), Weight: float64(n)})
			}
		}
	}
	return out
}

// webRoutes names the web route that was slow or failing, from the split by route that the recorder keeps while the collector
// web.iisroutes is on. It is ruled out only when every counted request of the window was split by route and read in full.
func (c *ctx) webRoutes() Suspect {
	s := Suspect{ID: "webRoutes", Title: "One web route was slow or failing", Collections: []string{"iisLog"}}
	slow, _ := c.worstRoute(blackbox.IISRoutesBySlow, routeSlowRequests)
	failed, _ := c.worstRoute(blackbox.IISRoutesByErrors, routeErrorRequests)
	if slow != "" {
		s.Evidence = append(s.Evidence, c.routeEvidence(slow, blackbox.IISRoutesBySlow, "%s requests to %s took longer than one second since the reading before.")...)
		s.Key, s.HostKey = slow, true
	}
	if failed != "" {
		s.Evidence = append(s.Evidence, c.routeEvidence(failed, blackbox.IISRoutesByErrors, "%s requests to %s were answered with a server error since the reading before.")...)
		if s.Key == "" {
			s.Key, s.HostKey = failed, true
		}
	}
	var times []time.Time
	split, whole := 0, true
	for _, x := range c.in.Samples {
		t := x.T.UTC()
		if x.IISLog == nil {
			continue
		}
		times = append(times, t)
		if !c.inIncident(t) {
			continue
		}
		whole = whole && webLog(x).whole
		for _, site := range x.IISLog.Sites {
			switch {
			case site.Routes != nil:
				split++
				// Requests outside the listed routes that were slow or failed could belong to one route that was not listed.
				if o := site.Routes.Other; o != nil && ((o.IISLogCounts != nil && o.Status5xx >= routeErrorRequests) || (o.IISLogTimes != nil && o.Over1s >= routeSlowRequests)) {
					whole = false
				}
			case site.IISLogCounts != nil && site.Requests > 0:
				whole = false
			}
		}
	}
	read := covered(times, c.in.Incident, holeGroup)
	unread, reason := "The requests were counted but not read by route through the whole window, so a slow or failing route cannot be ruled out.", ReasonPartial
	switch {
	case split == 0 && c.in.Config != nil && !c.in.Config.CollectorOn(blackbox.IISRoutesCollector):
		unread, reason = "The split by route is switched off. It is recorded only while the collector web.iisroutes is on.", ReasonDisabled
	case split == 0:
		unread, reason = "No request was counted by route in the incident window. The split is recorded only while the collector web.iisroutes is on.", ReasonNotRecorded
	}
	return decide(s, split > 0 && read && whole,
		"The split by route counted many slow or failed requests for one method and path pattern, at least twice the comparison window. The key is the site, method and path pattern.",
		"The split by route was read through the whole incident window and no route had many slow or failed requests.",
		unread, reason)
}
