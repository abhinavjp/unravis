package bbsource

import (
	"encoding/json"
	"regexp"
	"sort"
	"time"

	"api-audit-explorer/internal/clock"
	"api-audit-explorer/internal/evidence"
	"api-audit-explorer/internal/importer"
	"api-audit-explorer/internal/importer/wincsv"
)

// The IIS request log group (blackbox.IISLogGroup): numbers per website folder, for the Investigation timeline lanes
// (BL-AUD-076). Only the folder name W3SVC<id> and four numbers are read. The website name in the configuration, the
// routes and every flag word stay out of the timeline.

const (
	// KindIISSite marks that a file holds request log numbers of one website folder, so a reader can offer the sites
	// without scanning every figure. One per site per file.
	KindIISSite = "iis-log-site"
	// IISLogObject is the counter object of the request log figures (the recorder's own, never a Windows counter).
	IISLogObject = "Blackbox IIS Log"
	// maxLogSites is how many sites one sample may carry (the recorder reads at most 32).
	maxLogSites = 32
	// idxIISSite keeps the marker's place in a line apart from the figures of that line.
	idxIISSite = 1 << 25 // above every other base on a line
)

var iisFolder = regexp.MustCompile(`^W3SVC[0-9]{1,9}$`)

// iisLogSite is what is read of one site row. A nil Requests means the row counted nothing (the cursor attached or the
// folder could not be read); a nil P95Ms means no request had a duration. A count that is not written beside them is 0.
type iisLogSite struct {
	Name      string   `json:"name"`
	Requests  *float64 `json:"requests"`
	Status5xx float64  `json:"status5xx"`
	P95Ms     *float64 `json:"p95Ms"`
	Over5s    float64  `json:"over5s"`
}

func iisLogEvents(raw json.RawMessage, t time.Time, no int64, opts importer.Options, host string, nt *notes, add func(reading)) (marks []evidence.Event, bad bool) {
	var g struct {
		Sites []iisLogSite `json:"sites"`
	}
	if json.Unmarshal(raw, &g) != nil {
		nt.damaged = true
		return nil, false
	}
	sites := g.Sites
	sort.SliceStable(sites, func(a, b int) bool { return sites[a].Name < sites[b].Name })
	if len(sites) > maxLogSites {
		sites, nt.cut = sites[:maxLogSites], true
	}
	for i, s := range sites {
		if !iisFolder.MatchString(s.Name) {
			nt.damaged = true
			continue
		}
		if s.Requests == nil {
			continue // nothing counted: no event, never 0
		}
		figs := []reading{
			{counter: "IIS Log Requests", unit: "count", v: *s.Requests},
			{counter: "IIS Log 5xx", unit: "count", v: s.Status5xx},
		}
		if s.P95Ms != nil {
			figs = append(figs,
				reading{counter: "IIS Log p95 (ms)", unit: "ms", v: *s.P95Ms},
				reading{counter: "IIS Log Over 5 s", unit: "count", v: s.Over5s})
		}
		counted := false
		for _, r := range figs {
			if !validNumber(r.v) {
				bad = true
				continue
			}
			r.object, r.instance = IISLogObject, s.Name
			add(r)
			counted = true
		}
		if !counted {
			continue
		}
		if nt.iisSites == nil {
			nt.iisSites = map[string]bool{}
		}
		if !nt.iisSites[s.Name] {
			nt.iisSites[s.Name] = true
			e := wincsv.NewEvent(opts, Name, no, idxIISSite+i)
			e.Kind, e.Host, e.Start, e.End = KindIISSite, host, t, t
			e.Severity, e.TZRule, e.Attrs = "info", clock.RuleUTCField, map[string]string{"instance": s.Name}
			marks = append(marks, e)
		}
	}
	return marks, bad
}
