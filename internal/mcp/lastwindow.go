package mcp

import (
	"errors"
	"regexp"
	"strconv"
	"time"

	"api-audit-explorer/internal/audit"
	"api-audit-explorer/internal/timewin"
)

// BL-1065: a recent window by length ("last"), the reference period chosen for the caller, a chart slot width chosen from the window, and a
// zone that only changes how the answer's times are shown. Every instant is UTC and the window is half open ([start, end)); the zone
// never moves a bound. The CLI, the MCP tool and Code Mode all reach this one function, so the three give the same window.

var lastShape = regexp.MustCompile(`^([1-9][0-9]{0,4})([mhd])$`)

// autoBuckets are the slot widths the automatic choice picks from, narrowest first.
var autoBuckets = []int{10, 30, 60, 120, 300, 600, 900, 1800, 3600, 7200, 21600, 43200, 86400}

// ParseLast reads a length such as 30m, 4h or 2d. The longest is the 7 days one period may span.
func ParseLast(s string) (time.Duration, error) {
	m := lastShape.FindStringSubmatch(s)
	if m == nil {
		return 0, errors.New("last must be a length such as 30m, 4h or 2d")
	}
	n, _ := strconv.Atoi(m[1])
	unit := map[string]time.Duration{"m": time.Minute, "h": time.Hour, "d": 24 * time.Hour}[m[2]]
	d := time.Duration(n) * unit
	if d < time.Minute || d > audit.MaxInterval {
		return 0, errors.New("last must be between 1 minute and 7 days")
	}
	return d, nil
}

// AutoBucketSeconds is the narrowest slot width whose epoch-aligned slot count, for a window of this length wherever it starts, is at
// most 60: half of the 120 slot limit, so both periods always fit and a chart is readable. The window can start inside a slot, so one
// extra slot is counted.
func AutoBucketSeconds(d time.Duration) int {
	for _, b := range autoBuckets {
		if int64(d/time.Second)/int64(b)+2 <= 60 {
			return b
		}
	}
	return autoBuckets[len(autoBuckets)-1]
}

// ResolveWindow fills the query's times and slot width from last and now, and returns the window block the answer carries. With last,
// all four times are replaced: the current period is [now-last, now) and the reference is the period of the same length that ends where the
// current one starts. A zero bucketSeconds is chosen from the window. zone must be a real IANA name; it only adds local times.
func ResolveWindow(q *audit.Query, last, zone string, now time.Time) (map[string]any, error) {
	var loc *time.Location
	if zone != "" {
		l, err := audit.LoadZone(zone)
		if err != nil {
			return nil, errors.New("zone must be an IANA time zone name such as Europe/Paris")
		}
		loc = l
	}
	auto := false
	if last != "" {
		d, err := ParseLast(last)
		if err != nil {
			return nil, err
		}
		q.End = now.UTC().Truncate(time.Second)
		q.Start = q.End.Add(-d)
		q.BaselineEnd, q.BaselineStart = q.Start, q.Start.Add(-d)
		auto = true
	}
	if q.BucketSeconds == 0 && !q.Start.IsZero() && !q.End.IsZero() {
		longest := q.End.Sub(q.Start)
		if d := q.BaselineEnd.Sub(q.BaselineStart); d > longest {
			longest = d
		}
		q.BucketSeconds = AutoBucketSeconds(longest)
		if last == "" {
			auto = true
		}
	}
	if last == "" && zone == "" && !auto {
		return nil, nil
	}
	w := map[string]any{"rule": timewin.Rule, "start": q.Start.UTC().Format(time.RFC3339), "end": q.End.UTC().Format(time.RFC3339),
		"baselineStart": q.BaselineStart.UTC().Format(time.RFC3339), "baselineEnd": q.BaselineEnd.UTC().Format(time.RFC3339), "bucketSeconds": q.BucketSeconds}
	if last != "" {
		w["last"] = last
		w["referenceChosen"] = auto
	}
	if loc != nil {
		w["zone"] = zone
		for k, t := range map[string]time.Time{"startLocal": q.Start, "endLocal": q.End, "baselineStartLocal": q.BaselineStart, "baselineEndLocal": q.BaselineEnd} {
			w[k] = t.In(loc).Format(time.RFC3339)
		}
	}
	return w, nil
}
