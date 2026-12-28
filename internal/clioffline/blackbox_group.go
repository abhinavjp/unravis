package clioffline

import (
	"encoding/json"
	"math"
	"sort"
	"strings"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/clicore"
)

// maxFigures bounds how many different figures one summary lists, so a group with free-form keys cannot make the answer grow.
const maxFigures = 500

// Figure is the summary of one numeric figure over the window: how many samples carried it, and its lowest, highest and mean value.
type Figure struct {
	Name  string  `json:"name"` // the name as recorded, for example memAvail or http.requestsPerSec
	Count int     `json:"count"`
	Min   float64 `json:"min"`
	Max   float64 `json:"max"`
	Avg   float64 `json:"avg"`
	// NoAvg: the figure is a percentile read from the per-minute summaries, which have no average for it (Avg is 0 and means nothing).
	NoAvg bool `json:"-"`
}

// groupCopiers says, per group name, how to copy that group's figures from one sample to another.
var groupCopiers = map[string]func(src, dst *blackbox.Sample){
	"cpu": func(s, d *blackbox.Sample) { d.CPU = s.CPU },
	"memory": func(s, d *blackbox.Sample) {
		d.MemAvail, d.MemCommit, d.MemCommitLimit, d.MemCommitPct = s.MemAvail, s.MemCommit, s.MemCommitLimit, s.MemCommitPct
		d.SysHandles, d.SysProcesses, d.SysThreads = s.SysHandles, s.SysProcesses, s.SysThreads
	},
	"disk": func(s, d *blackbox.Sample) {
		d.DiskQueue, d.DiskMs, d.DiskFreePct = s.DiskQueue, s.DiskMs, s.DiskFreePct
	},
	"network": func(s, d *blackbox.Sample) { d.NetIn, d.NetOut = s.NetIn, s.NetOut },
	"volumes": func(s, d *blackbox.Sample) { d.Volumes = s.Volumes },
	"procs": func(s, d *blackbox.Sample) {
		d.Procs, d.ProcsMore = s.Procs, s.ProcsMore
		d.ProcStarts, d.ProcExits, d.ProcStartNames, d.ProcStartNamesMore, d.ProcBaseline = s.ProcStarts, s.ProcExits, s.ProcStartNames, s.ProcStartNamesMore, s.ProcBaseline
	},
	"logs":                func(s, d *blackbox.Sample) { d.Logs = s.Logs },
	"http":                func(s, d *blackbox.Sample) { d.HTTP = s.HTTP },
	"iis":                 func(s, d *blackbox.Sample) { d.IIS = s.IIS },
	"iisLog":              func(s, d *blackbox.Sample) { d.IISLog = s.IISLog.WithShownRoutes() },
	"diskCpu":             func(s, d *blackbox.Sample) { d.DiskCPU = s.DiskCPU },
	"sqlHost":             func(s, d *blackbox.Sample) { d.SQLHost = s.SQLHost },
	"clr":                 func(s, d *blackbox.Sample) { d.CLR = s.CLR },
	"proc10":              func(s, d *blackbox.Sample) { d.Proc10 = s.Proc10 },
	"procIO":              func(s, d *blackbox.Sample) { d.ProcIO = s.ProcIO },
	"events":              func(s, d *blackbox.Sample) { d.Events = s.Events },
	"tcp":                 func(s, d *blackbox.Sample) { d.TCP = s.TCP },
	"aspnet":              func(s, d *blackbox.Sample) { d.ASPNET = s.ASPNET },
	"memPressure":         func(s, d *blackbox.Sample) { d.MemPressure = s.MemPressure },
	"vm":                  func(s, d *blackbox.Sample) { d.VM = s.VM },
	"httpErr":             func(s, d *blackbox.Sample) { d.HTTPErr = s.HTTPErr },
	"netCore":             func(s, d *blackbox.Sample) { d.NetCore = s.NetCore },
	"iisSites":            func(s, d *blackbox.Sample) { d.IISSites = s.IISSites },
	"services":            func(s, d *blackbox.Sample) { d.Services = s.Services },
	"dumps":               func(s, d *blackbox.Sample) { d.Dumps = s.Dumps },
	"sqlLog":              func(s, d *blackbox.Sample) { d.SQLLog = s.SQLLog },
	"extraCounters":       func(s, d *blackbox.Sample) { d.ExtraCounters = s.ExtraCounters },
	"paths":               func(s, d *blackbox.Sample) { d.Paths = s.Paths },
	"facts":               func(s, d *blackbox.Sample) { d.Facts = s.Facts },
	"redis":               func(s, d *blackbox.Sample) { d.Redis = s.Redis },
	"mongo":               func(s, d *blackbox.Sample) { d.Mongo = s.Mongo },
	"mongoOps":            func(s, d *blackbox.Sample) { d.MongoOps = s.MongoOps },
	blackbox.RedisLogName: func(s, d *blackbox.Sample) { d.RedisLog = s.RedisLog },
	blackbox.MongoLogName: func(s, d *blackbox.Sample) { d.MongoLog = s.MongoLog },
	blackbox.SaltLogName:  func(s, d *blackbox.Sample) { d.SaltLog = s.SaltLog },
}

// GroupNames lists the valid values of --group, sorted.
func GroupNames() []string {
	names := make([]string, 0, len(groupCopiers))
	for n := range groupCopiers {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// checkGroup is nil for an empty name or a known group; otherwise a plain error that lists the valid names.
func checkGroup(name string) *clicore.Error {
	if name == "" {
		return nil
	}
	if _, ok := groupCopiers[name]; ok {
		return nil
	}
	return clicore.NewError(clicore.CodeInvalidArgument, "--group "+clicore.Printable(name)+" is not a group of a sample.", "Valid groups: "+strings.Join(GroupNames(), ", ")+".")
}

// onlyGroup keeps the header of each sample (version, run, sequence, time), the groups that could not be read, and the figures of one group.
func onlyGroup(in []blackbox.Sample, group string) []blackbox.Sample {
	cp := groupCopiers[group]
	out := make([]blackbox.Sample, len(in))
	for i := range in {
		out[i] = blackbox.Sample{V: in[i].V, Run: in[i].Run, Seq: in[i].Seq, T: in[i].T, Missing: in[i].Missing}
		cp(&in[i], &out[i])
	}
	return out
}

type acc struct {
	count         int
	min, max, sum float64
	noAvg         bool // the parts have no sum (a percentile of the per-minute summaries)
}

// summarizer adds up the numeric figures of samples that arrive in several batches (one hourly file at a time).
type summarizer struct {
	figs   map[string]*acc
	capped bool
	prev   blackbox.Sample // run, time and network counters of the sample before, for the network rates
}

func newSummarizer() *summarizer { return &summarizer{figs: map[string]*acc{}} }

// add takes the figures of a batch of samples. A figure that is absent from a sample, or is not a number (text, true/false, a list),
// adds nothing for that sample: nothing is guessed or counted as 0.
func (z *summarizer) add(samples []blackbox.Sample) {
	for i := range samples {
		raw, err := json.Marshal(samples[i])
		if err != nil {
			continue
		}
		var doc map[string]any
		if json.Unmarshal(raw, &doc) != nil {
			continue
		}
		for _, k := range []string{"v", "seq"} { // the header is bookkeeping, not a measurement
			delete(doc, k)
		}
		netRates(doc, &z.prev, &samples[i])
		z.prev = blackbox.Sample{Run: samples[i].Run, T: samples[i].T, NetIn: samples[i].NetIn, NetOut: samples[i].NetOut}
		walkNumbers("", doc, func(name string, v float64) {
			a := z.figs[name]
			if a == nil {
				if len(z.figs) >= maxFigures {
					z.capped = true
					return
				}
				a = &acc{min: math.Inf(1), max: math.Inf(-1)}
				z.figs[name] = a
			}
			a.count++
			a.sum += v
			a.min, a.max = math.Min(a.min, v), math.Max(a.max, v)
		})
	}
}

// netRates puts netInBps and netOutBps (bytes a second) in place of the cumulative netIn and netOut counters, whose lowest, highest
// and mean say nothing. As in the chart series, a rate needs the sample before it in the same run and a counter that did not go back.
func netRates(doc map[string]any, prev, cur *blackbox.Sample) {
	delete(doc, "netIn")
	delete(doc, "netOut")
	dt := cur.T.Sub(prev.T).Seconds()
	if prev.Run != cur.Run || prev.T.IsZero() || dt <= 0 {
		return
	}
	for key, v := range map[string][2]*uint64{"netInBps": {cur.NetIn, prev.NetIn}, "netOutBps": {cur.NetOut, prev.NetOut}} {
		if v[0] != nil && v[1] != nil && *v[0] >= *v[1] {
			doc[key] = float64(*v[0]-*v[1]) / dt
		}
	}
}

// figures gives count, min, max and mean per numeric figure, sorted by name.
func (z *summarizer) figures() []Figure {
	out := make([]Figure, 0, len(z.figs))
	for n, a := range z.figs {
		out = append(out, Figure{Name: n, Count: a.count, Min: a.min, Max: a.max, Avg: a.sum / float64(a.count), NoAvg: a.noAvg})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// summarize gives count, min, max and mean per numeric figure of samples.
func summarize(samples []blackbox.Sample) ([]Figure, bool) {
	z := newSummarizer()
	z.add(samples)
	return z.figures(), z.capped
}

// walkNumbers visits every number in nested objects. Lists are skipped: their rows have no stable name.
func walkNumbers(prefix string, v any, fn func(string, float64)) {
	switch x := v.(type) {
	case float64:
		if !math.IsNaN(x) && !math.IsInf(x, 0) {
			fn(prefix, x)
		}
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys) // the same figures are kept every run when the cap is reached
		for _, k := range keys {
			c := x[k]
			name := k
			if prefix != "" {
				name = prefix + "." + k
			}
			walkNumbers(name, c, fn)
		}
	}
}
