package blackbox

import (
	"errors"
	"slices"
	"strings"
	"time"
)

// Row 71: the Web Service counters of each IIS site. Instances are site names; "_Total" is the machine total and is not
// kept (the http group records the machine totals). Names are numbers-only metadata: the same site names the queue lines
// already carry (BL-1045). No URL, header or client address exists in these counters.
const iisSitePrefix = `\Web Service(`

var iisSiteCounters = []struct {
	counter string
	field   string
	kind    CounterKind
}{
	{"Current Connections", "currentConnections", KindGauge},
	{"Total Method Requests/sec", "requestsPerSec", KindPDHRate},
	{"Bytes Received/sec", "receivedBytesPerSec", KindPDHRate},
	{"Bytes Sent/sec", "sentBytesPerSec", KindPDHRate},
	{"Not Found Errors/sec", "notFoundPerSec", KindPDHRate},
	{"Service Uptime", "siteUptimeSec", KindGauge},
}

var iisSitePaths = func() []string {
	out := make([]string, 0, len(iisSiteCounters))
	for _, c := range iisSiteCounters {
		out = append(out, iisSitePrefix+`*)\`+c.counter)
	}
	return out
}()

// iisSiteCap bounds the sites recorded in one reading; the rest are only counted.
const iisSiteCap = 64

// IISSitesGroup is the per-site web service counters of one reading.
type IISSitesGroup struct {
	Rows []IISSiteRow `json:"rows"`
	// RowsMore counts the sites left out because of the cap (absent when every site is in Rows).
	RowsMore int `json:"rowsMore,omitempty"`
}

// IISSiteRow is one site. A counter that was not read is absent, never 0.
type IISSiteRow struct {
	Name                string   `json:"name"`
	CurrentConnections  *float64 `json:"currentConnections,omitempty"`
	RequestsPerSec      *float64 `json:"requestsPerSec,omitempty"`
	ReceivedBytesPerSec *float64 `json:"receivedBytesPerSec,omitempty"`
	SentBytesPerSec     *float64 `json:"sentBytesPerSec,omitempty"`
	NotFoundPerSec      *float64 `json:"notFoundPerSec,omitempty"`
	UptimeSec           *float64 `json:"siteUptimeSec,omitempty"`
}

func init() { RegisterGroup("iisSites", true, newIISSitesGroup) }

type iisSiteSpec struct {
	key, site, field string
}

type iisSitesGroup struct {
	src     CounterSource
	engine  *Engine
	specs   []iisSiteSpec
	more    int
	changed func() bool
	cores   int
	owned   bool
}

func newIISSitesGroup(d GroupDeps) (Group, error) {
	src, owned := d.Source, false
	if src == nil {
		p, err := openTolerantWildPDH(iisSitePaths)
		if errors.Is(err, errPDHMissing) {
			return nil, notApplicableBecause("no IIS Web Service counters here (IIS is not installed, or this account cannot read them)")
		}
		if err != nil {
			return nil, err
		}
		src, owned = p, true
	}
	g := &iisSitesGroup{src: src, changed: d.ProcessSetChanged, cores: d.Cores, owned: owned}
	g.rebuild(iisPathsOf(src))
	return g, nil
}

func (g *iisSitesGroup) Name() string   { return "iisSites" }
func (g *iisSitesGroup) Optional() bool { return true }

// parseIISSitePath extracts the site and the field of one expanded path. A site name may contain parentheses, so the
// instance ends at ")\".
func parseIISSitePath(path string) (site, field string, kind CounterKind, ok bool) {
	rest, is := strings.CutPrefix(path, iisSitePrefix)
	if !is {
		return "", "", 0, false
	}
	end := strings.LastIndex(rest, `)\`)
	if end <= 0 || rest[:end] == "_Total" || rest[:end] == "*" {
		return "", "", 0, false
	}
	for _, c := range iisSiteCounters {
		if rest[end+2:] == c.counter {
			return rest[:end], c.field, c.kind, true
		}
	}
	return "", "", 0, false
}

// rebuild makes the specs of the first iisSiteCap sites in name order.
func (g *iisSitesGroup) rebuild(paths []string) {
	var sites []string
	for _, p := range paths {
		if site, _, _, ok := parseIISSitePath(p); ok {
			sites = append(sites, site)
		}
	}
	slices.Sort(sites)
	sites = slices.Compact(sites)
	g.more = 0
	if len(sites) > iisSiteCap {
		g.more = len(sites) - iisSiteCap
		sites = sites[:iisSiteCap]
	}
	g.specs = g.specs[:0]
	specs := make([]CounterSpec, 0, len(paths))
	for _, p := range paths {
		site, field, kind, ok := parseIISSitePath(p)
		if !ok {
			continue
		}
		if _, kept := slices.BinarySearch(sites, site); !kept {
			continue
		}
		key := site + "\x00" + field
		specs = append(specs, CounterSpec{Path: p, Field: key, Kind: kind})
		g.specs = append(g.specs, iisSiteSpec{key: key, site: site, field: field})
	}
	g.engine = reconcileEngine(g.engine, specs, g.cores)
}

func (g *iisSitesGroup) Collect(now time.Time, _ float64) (any, error) {
	if g.changed != nil && g.changed() {
		if r, ok := g.src.(interface{ RefreshInstances() error }); ok {
			if err := r.RefreshInstances(); err != nil {
				return nil, err
			}
		}
		g.rebuild(iisPathsOf(g.src))
	}
	readings, err := g.src.Collect()
	if err != nil {
		return nil, err
	}
	out := g.engine.Process(now, readings)
	rows := map[string]*IISSiteRow{}
	var names []string
	for _, s := range g.specs {
		v, ok := out[s.key]
		if !ok {
			continue
		}
		row := rows[s.site]
		if row == nil {
			row = &IISSiteRow{Name: s.site}
			rows[s.site] = row
			names = append(names, s.site)
		}
		val := v
		switch s.field {
		case "currentConnections":
			row.CurrentConnections = &val
		case "requestsPerSec":
			row.RequestsPerSec = &val
		case "receivedBytesPerSec":
			row.ReceivedBytesPerSec = &val
		case "sentBytesPerSec":
			row.SentBytesPerSec = &val
		case "notFoundPerSec":
			row.NotFoundPerSec = &val
		case "siteUptimeSec":
			row.UptimeSec = &val
		}
	}
	if len(names) == 0 {
		return nil, nil // no site read: group omitted, never an empty row
	}
	slices.Sort(names)
	grp := &IISSitesGroup{Rows: make([]IISSiteRow, 0, len(names)), RowsMore: g.more}
	for _, n := range names {
		grp.Rows = append(grp.Rows, *rows[n])
	}
	return grp, nil
}

func (g *iisSitesGroup) Close() error {
	if g.owned {
		return g.src.Close()
	}
	return nil
}
