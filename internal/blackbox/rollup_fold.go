package blackbox

import (
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
)

// BL-1009 P-11 replaces the server's copy of the series tree walk. Until then,
// keep these figure keys and inclusion rules in sync with blackbox_series.go.
var rollupNameFields = []string{"pool", "instance", "target", "name"}

var rollupTCPStateNames = map[int]string{
	1: "closed", 2: "listen", 3: "syn-sent", 4: "syn-received", 5: "established",
	6: "fin-wait-1", 7: "fin-wait-2", 8: "close-wait", 9: "closing",
	10: "last-ack", 11: "time-wait", 12: "delete-tcb",
}

var rollupSkip = map[string]bool{
	"v": true, "run": true, "seq": true, "t": true, "procs": true, "logs": true,
	"missing": true, "events": true, "dumps": true, "pid": true, "startTicks": true,
	"start": true, "channel": true, "eventId": true, "level": true,
	"outboundQueueInterfaces": true, "discardedInterfaces": true, "outErrorsInterfaces": true,
}

// FoldRollup summarizes samples in UTC minutes. Equal timestamps retain input
// order. A rate uses the immediately preceding sample of the same recorder run.
func FoldRollup(samples []Sample) Rollup {
	compareTime := func(a, b Sample) int { return a.T.Compare(b.T) }
	if !slices.IsSortedFunc(samples, compareTime) {
		samples = slices.Clone(samples)
		slices.SortStableFunc(samples, compareTime)
	}
	folder := newRollupFolder(nil)
	for i := range samples {
		folder.add(&samples[i])
	}
	return folder.rollup
}

// rollupSeed is what the fold keeps of the sample before: enough to work out the network rates of the next one. A stored
// per-minute summary carries the seed of its hour's last sample, so the next hour starts where this one ended (summary.go).
type rollupSeed struct {
	T      time.Time `json:"t"`
	Run    string    `json:"run"`
	NetIn  *uint64   `json:"netIn,omitempty"`
	NetOut *uint64   `json:"netOut,omitempty"`
}

// rollupFolder folds samples one at a time, in time order, so an hour is never held in memory at once. FoldRollup and the
// stored summaries share it: one implementation of the fold.
type rollupFolder struct {
	rollup   Rollup
	previous *rollupSeed
}

// newRollupFolder starts a fold. seed is the sample before the first one (nil when there is none).
func newRollupFolder(seed *rollupSeed) *rollupFolder {
	return &rollupFolder{rollup: make(Rollup), previous: seed}
}

func (f *rollupFolder) add(sample *Sample) {
	seed := &rollupSeed{T: sample.T, Run: sample.Run, NetIn: sample.NetIn, NetOut: sample.NetOut}
	raw, err := json.Marshal(sample)
	if err != nil {
		return
	}
	var tree map[string]any
	if json.Unmarshal(raw, &tree) != nil {
		return
	}
	rollup := f.rollup
	minute := sample.T.UTC().Truncate(time.Minute)
	if previous := f.previous; previous != nil && previous.Run == sample.Run {
		seconds := sample.T.Sub(previous.T).Seconds()
		if seconds > 0 {
			rollup.addRate("netInBps", minute, sample.NetIn, previous.NetIn, seconds)
			rollup.addRate("netOutBps", minute, sample.NetOut, previous.NetOut, seconds)
		}
	}
	f.previous = seed
	delete(tree, "netIn")
	delete(tree, "netOut")
	delete(tree, "iisLog")
	rollup.addIISLog(minute, sample.IISLog)
	rollup.walk("", minute, tree)
}

func (r Rollup) addRate(key string, minute time.Time, cur, was *uint64, seconds float64) {
	if cur != nil && was != nil && *cur >= *was {
		r.add(key, minute, float64(*cur-*was)/seconds)
	}
}

func (r Rollup) add(key string, minute time.Time, value float64) {
	figure := r[key]
	if figure == nil {
		figure = &RollupFigure{Percentile: rollupPercentile(key)}
		r[key] = figure
	}
	bin := MinuteBin{T: minute, Count: 1, Min: value, Max: value, Last: value}
	if !figure.Percentile {
		bin.Sum, bin.First = value, value
	}
	figure.addBin(bin)
}

func rollupPercentile(key string) bool {
	switch key[strings.LastIndexByte(key, '.')+1:] {
	case "p50", "p95", "p99":
		return true
	case "p50Ms", "p95Ms", "p99Ms":
		return strings.HasPrefix(key, "iisLog.")
	default:
		return false
	}
}

func rollupJoin(prefix, name string) string {
	if prefix == "" {
		return name
	}
	return prefix + "." + name
}

func (r Rollup) walk(prefix string, minute time.Time, value any) {
	switch value := value.(type) {
	case float64:
		r.add(prefix, minute, value)
	case map[string]any:
		// Sorted, so two paths that land on one figure key always add in the same order: a fold of the same samples gives the
		// same sums, first and last every time (a stored summary must equal a fold of the raw samples exactly).
		for _, key := range slices.Sorted(maps.Keys(value)) {
			child := value[key]
			if rollupSkip[key] {
				continue
			}
			if _, isList := child.([]any); isList && key != "states" {
				r.walk(prefix, minute, child)
				continue
			}
			r.walk(rollupJoin(prefix, key), minute, child)
		}
	case []any:
		for _, item := range value {
			object, ok := item.(map[string]any)
			if !ok {
				continue
			}
			name := ""
			for _, field := range rollupNameFields {
				if s, ok := object[field].(string); ok && s != "" {
					name = s
					break
				}
			}
			if name == "" {
				state, hasState := object["state"].(float64)
				count, hasCount := object["count"].(float64)
				if hasState && hasCount {
					n := rollupTCPStateNames[int(state)]
					if n == "" {
						n = "state-" + strconv.Itoa(int(state))
					}
					r.add(rollupJoin(prefix, n), minute, count)
				}
				continue
			}
			for _, key := range slices.Sorted(maps.Keys(object)) {
				child := object[key]
				if slices.Contains(rollupNameFields, key) || rollupSkip[key] {
					continue
				}
				r.walk(rollupJoin(rollupJoin(prefix, name), key), minute, child)
			}
		}
	}
}

// IIS request logs use the typed field selection in blackbox_series_iislog.go.
func (r Rollup) addIISLog(minute time.Time, group *IISLogGroup) {
	if group == nil {
		return
	}
	if group.CoverSec > 0 {
		r.add("iisLog.coverSec", minute, float64(group.CoverSec))
	}
	if group.Omitted > 0 {
		r.add("iisLog.omitted", minute, float64(group.Omitted))
	}
	for _, site := range group.Sites {
		if _, ok := IISLogSiteNumber(site.Name); !ok {
			continue
		}
		prefix := "iisLog." + site.Name + "."
		if site.IISLogCounts != nil {
			r.add(prefix+"requests", minute, float64(site.Requests))
			r.add(prefix+"status4xx", minute, float64(site.Status4xx))
			r.add(prefix+"status5xx", minute, float64(site.Status5xx))
			r.add(prefix+"skipped", minute, float64(site.Skipped))
			r.add(prefix+"behindBytes", minute, float64(site.BehindBytes))
		}
		if site.IISLogTimes != nil {
			r.add(prefix+"p95Ms", minute, float64(site.P95Ms))
			r.add(prefix+"p99Ms", minute, float64(site.P99Ms))
			r.add(prefix+"maxMs", minute, float64(site.MaxMs))
			r.add(prefix+"over1s", minute, float64(site.Over1s))
			r.add(prefix+"over5s", minute, float64(site.Over5s))
			r.add(prefix+"over30s", minute, float64(site.Over30s))
		}
	}
}
