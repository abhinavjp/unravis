package blackbox

import (
	"errors"
	"time"
)

// BBX-4-03 Classic ASP.NET request queues and restarts, machine-wide: fixed
// English PDH paths for .NET Framework hosts. No wildcards, nothing to
// re-expand; one query handle reused for the source lifetime. No text.

func init() { RegisterGroup("aspnet", true, newASPNETGroup) }

// aspnetObjects are the PDH objects that carry the machine-wide ASP.NET
// counters, in the order they are tried. "ASP.NET" is the version-neutral
// object; "ASP.NET v4.0.30319" is the object of the shared .NET Framework 4.x
// runtime (Windows Server 2012 and later, the Web API case). A host may have
// either or both. The first object that has any of the counters is used and
// only that one is opened, so the per-round read cost never doubles. The names
// are NOT live-verified (no live host was available); check them with
// typeperf -qx "ASP.NET" and typeperf -qx "ASP.NET v4.0.30319".
//
// The per-application queue depth is not here: the http group reads it from the
// per-application objects ("ASP.NET Applications" and "ASP.NET Apps v4.0.30319").
var aspnetObjects = []string{"ASP.NET", "ASP.NET v4.0.30319"}

// aspnetCounters binds each counter name to its ASPNETGroup json field and
// kind. Requests Rejected is the only rate (two baselines before emission);
// the rest are gauges. All five are machine-wide counters of one object, so
// there is no instance and no wildcard. Requests Current belongs to that
// machine-wide object, not to the per-application "ASP.NET Applications"
// object, which has Requests Executing and Requests In Application Queue.
var aspnetCounters = []struct {
	counter string
	field   string
	kind    CounterKind
}{
	{"Requests Queued", "requestsQueued", KindGauge},
	{"Requests Rejected", "requestsRejected", KindRate},
	{"Request Wait Time", "requestWaitTimeMs", KindGauge},
	{"Application Restarts", "applicationRestarts", KindGauge},
	{"Requests Current", "requestsCurrent", KindGauge},
}

// aspnetPathOf is the fixed English PDH path of one counter of one object.
func aspnetPathOf(object, counter string) string { return `\` + object + `\` + counter }

// aspnetPathsFor lists the fixed English PDH paths of one object.
func aspnetPathsFor(object string) []string {
	out := make([]string, len(aspnetCounters))
	for i, c := range aspnetCounters {
		out[i] = aspnetPathOf(object, c.counter)
	}
	return out
}

// aspnetSpecsFor binds the paths of one object to their fields and kinds. The
// engine keys on the path, so the specs must come from the object that opened.
func aspnetSpecsFor(object string) []CounterSpec {
	specs := make([]CounterSpec, len(aspnetCounters))
	for i, c := range aspnetCounters {
		specs[i] = CounterSpec{Path: aspnetPathOf(object, c.counter), Field: c.field, Kind: c.kind}
	}
	return specs
}

// aspnetPaths are the version-neutral paths (the set a test source is built on).
var aspnetPaths = aspnetPathsFor(aspnetObjects[0])

// aspnetAbsentWhy is the plain reason when no ASP.NET counter can be read here. PDH
// answers "no such object" (0xC0000BB8) also when the account cannot read the
// provider, so it must not claim the counters are not installed. Under 140 chars,
// so the diagnostics line never truncates it.
const aspnetAbsentWhy = "no ASP.NET counters here (not installed, not registered, or this account cannot read them), so queue figures are not recorded"

type aspnetGroup struct {
	src   CounterSource
	eng   *Engine
	owned bool // factory created the source: Close owns it
	// iisAbsent says whether this PC has no IIS at all; set only for a real recorder's own source, nil reads as unknown (BL-1230).
	iisAbsent func() bool
}

// openASPNETSource opens the first object that has any ASP.NET counter. The
// open runs when the group is built or rechecked, never per round. Counters
// are independent (queue, wait time, restarts), so a missing one is left out
// and the others still record. Only "every counter of every object is missing"
// (no such object or counter; a bad counter name is not that) means nothing to record; any other failure stays a real, visible error.
func openASPNETSource() (CounterSource, []CounterSpec, error) {
	for _, object := range aspnetObjects {
		p, err := openTolerantPDH(aspnetPathsFor(object))
		if err == nil {
			return p, aspnetSpecsFor(object), nil
		}
		if !errors.Is(err, errPDHMissing) {
			return nil, nil, err
		}
	}
	return nil, nil, notApplicableBecause(aspnetAbsentWhy)
}

func newASPNETGroup(d GroupDeps) (Group, error) {
	src, owned := d.Source, false
	specs := aspnetSpecsFor(aspnetObjects[0])
	if src == nil {
		p, sp, err := openASPNETSource()
		if err != nil {
			return nil, err // no PDH (non-Windows), not installed (not applicable) or a real failure
		}
		src, specs, owned = p, sp, true
	}
	g := &aspnetGroup{src: src, eng: NewEngine(specs, d.Cores), owned: owned}
	if owned {
		g.iisAbsent = iisAbsentFn
	}
	return g, nil
}

func (g *aspnetGroup) Name() string   { return "aspnet" }
func (g *aspnetGroup) Optional() bool { return true }

func (g *aspnetGroup) Collect(now time.Time, _ float64) (any, error) {
	readings, err := g.src.Collect()
	if err != nil {
		return nil, err
	}
	out := g.eng.Process(now, readings)
	if len(out) == 0 {
		if g.iisAbsent != nil && g.iisAbsent() {
			return nil, errNotApplicable // no IIS on this PC: nothing to read, not a failure (BL-1230)
		}
		return nil, nil // nothing valid: group omitted, Missing via collector
	}
	var grp ASPNETGroup
	if v, ok := out["requestsQueued"]; ok {
		grp.RequestsQueued = &v
	}
	if v, ok := out["requestsCurrent"]; ok {
		grp.RequestsCurrent = &v
	}
	if v, ok := out["requestsRejected"]; ok {
		grp.RequestsRejected = &v
	}
	if v, ok := out["requestWaitTimeMs"]; ok {
		grp.RequestWaitTimeMs = &v
	}
	if v, ok := out["applicationRestarts"]; ok {
		grp.ApplicationRestarts = &v
	}
	return &grp, nil
}

// Close releases the query handle only when the factory created the source.
func (g *aspnetGroup) Close() error {
	if g.owned {
		return g.src.Close()
	}
	return nil
}
