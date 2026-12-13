package blackbox

import (
	"errors"
	"slices"
	"sort"
	"strings"
	"time"
)

// httpAppQueueV4Field is the internal engine key of the version-named
// counterpart of the application queue counter. It is never an output field:
// Collect folds it into applicationQueueRequests only when the generic
// "ASP.NET Applications" counter gave no valid reading, so the two are never
// summed. The leading NUL cannot start a pool key or a json field.
const httpAppQueueV4Field = "\x00applicationQueueRequestsV4"

// The application and Web Service counters are machine totals. Keep these paths
// fixed so they never expand to site or application names. "ASP.NET Apps
// v4.0.30319" is the versioned per-application object (Microsoft: versioned
// categories are "ASP.NET Apps vx.xxxxx"); on a host where an older ASP.NET
// owns the generic "ASP.NET Applications" object it is the one that reports the
// 4.x applications. Both are optional and read from the same query.
var httpTotalCounters = []CounterSpec{
	{Path: `\ASP.NET Applications(__Total__)\Requests In Application Queue`, Field: "applicationQueueRequests", Kind: KindGauge},
	{Path: `\ASP.NET Apps v4.0.30319(__Total__)\Requests In Application Queue`, Field: httpAppQueueV4Field, Kind: KindGauge},
	{Path: `\Web Service(_Total)\Current Blocked Async I/O Requests`, Field: "blockedAsyncIORequests", Kind: KindGauge},
	{Path: `\Web Service(_Total)\Total Blocked Async I/O Requests`, Field: "blockedAsyncIORequestsPerSec", Kind: KindRate},
}

// One wildcard per HTTP.sys counter covers every app-pool queue. The fixed
// totals share the same English PDH query.
var httpPaths = func() []string {
	paths := []string{
		`\HTTP Service Request Queues(*)\CurrentQueueSize`,
		`\HTTP Service Request Queues(*)\MaxQueueItemAge`,
		`\HTTP Service Request Queues(*)\RejectedRequests`,
		`\HTTP Service Request Queues(*)\ArrivalRate`,
	}
	for _, c := range appPoolWASCounters {
		paths = append(paths, appPoolWASPrefix+`*)\`+c.counter)
	}
	for _, c := range httpTotalCounters {
		paths = append(paths, c.Path)
	}
	return paths
}()

// httpCounters binds each counter name to its HTTPQueue json field and kind.
var httpCounters = []struct {
	counter string
	field   string
	kind    CounterKind
}{
	{"CurrentQueueSize", "currentQueueSize", KindGauge},
	{"MaxQueueItemAge", "maxQueueItemAge", KindGauge},
	{"RejectedRequests", "rejectedRequests", KindPDHRate},
	{"ArrivalRate", "arrivalRate", KindPDHRate},
}

const httpQueuePrefix = `\HTTP Service Request Queues(`

// PK-COUNTERS C18: the Windows Process Activation Service counters of every app pool, read in the same query as the
// HTTP.sys queues (one more wildcard per counter, so 6 x (pools + 1) handles; the _Total instance is read but not kept).
// They live here and not in the iis group because the iis group only runs for selected pools and only while a verified
// worker is running, and the most useful reading is a pool that is stopped (rapid-fail protection) and has no worker.
// Instances are app pool names, the same names the queue rows carry, so both land in rows keyed by "pool".
// All six are kept as Windows reports them: the state as its number, the rest as totals since WAS started (a step up is
// one more recycle or failure). Counter names: "Current Application Pool State" is in Microsoft's IIS perfmon guide
// (https://learn.microsoft.com/archive/blogs/friis/perfmon-iis-asp-net-2); the other five are from vendor monitoring
// guides (SolarWinds SAM "Worker Process Activation Service", Paessler PRTG "IIS Application Pool"), not Microsoft Learn.
// UNVERIFIED on a live server: check with typeperf -qx "APP_POOL_WAS". The state numbers (commonly 1 uninitialized,
// 2 initialized, 3 running, 4 disabling, 5 disabled, 6 shutdown pending, 7 delete pending) are not documented by Microsoft
// and are recorded as read, never translated.
const appPoolWASPrefix = `\APP_POOL_WAS(`

var appPoolWASCounters = []struct {
	counter string
	field   string
}{
	{"Current Application Pool State", "poolState"},
	{"Current Worker Processes", "workerProcesses"},
	{"Total Worker Process Failures", "workerFailures"},
	{"Total Worker Process Startup Failures", "workerStartupFailures"},
	{"Total Application Pool Recycles", "poolRecycles"},
	{"Total Worker Process Ping Failures", "workerPingFailures"},
}

func init() { RegisterGroup("http", true, newHTTPGroup) }

// httpCounter binds one expanded path to its pool and output field. The key
// is the engine output key; NUL cannot occur in a PDH instance name.
type httpCounter struct {
	key   string
	pool  string
	field string
}

type httpGroup struct {
	src      CounterSource
	engine   *Engine
	counters []httpCounter
	changed  func() bool
	cores    int
	owned    bool // factory created the source: Close owns it

	loadPoolSites   func() map[string]iisPoolSites
	poolSites       map[string]iisPoolSites
	poolSitesReadAt time.Time
}

// httpPoolSitesDefault reads IIS configuration independently of request-log collection.
var httpPoolSitesDefault = func() map[string]iisPoolSites {
	env := OSSourcesEnv()
	cfg, err := readIISConfig(env, sourcesWindir(sourcesGetenv(env)))
	if err != nil {
		return nil
	}
	return cfg.queueSites()
}

func newHTTPGroup(d GroupDeps) (Group, error) {
	src, owned := d.Source, false
	if src == nil {
		p, err := openTolerantWildPDH(httpPaths)
		if errors.Is(err, errPDHMissing) {
			return nil, notApplicableBecause("no HTTP request queue counters here (not installed, not registered, or this account cannot read them)")
		}
		if err != nil {
			return nil, err
		}
		src, owned = p, true
	}
	g := &httpGroup{src: src, changed: d.ProcessSetChanged, cores: d.Cores, owned: owned, loadPoolSites: httpPoolSitesDefault}
	g.rebuild(httpPathsOf(src))
	return g, nil
}

func (g *httpGroup) Name() string   { return "http" }
func (g *httpGroup) Optional() bool { return true }

// httpPathsOf reads the expanded paths when the source exposes them.
func httpPathsOf(src CounterSource) []string {
	if p, ok := src.(interface{ Paths() []string }); ok {
		return p.Paths()
	}
	return nil
}

// rebuild derives per-(pool,counter) specs from the expanded paths and a
// fresh engine: new instances start their two-baseline gate again.
func (g *httpGroup) rebuild(paths []string) {
	counters := make([]httpCounter, 0, len(paths))
	specs := make([]CounterSpec, 0, len(paths)+len(httpTotalCounters))
	specs = append(specs, httpTotalCounters...)
	for _, path := range paths {
		pool, field, kind, ok := parseHTTPPath(path)
		if !ok {
			continue
		}
		key := pool + "\x00" + field
		specs = append(specs, CounterSpec{Path: path, Field: key, Kind: kind})
		counters = append(counters, httpCounter{key: key, pool: pool, field: field})
	}
	g.counters = counters
	// A queue belongs to an app pool, not to a process: the pool name is a stable
	// identity, so an unchanged queue keeps its rate baseline across a refresh.
	g.engine = reconcileEngine(g.engine, specs, g.cores)
}

// parseHTTPPath extracts the pool (the instance between the parentheses)
// and matches the counter suffix; anything else is ignored.
func parseHTTPPath(path string) (pool, field string, kind CounterKind, ok bool) {
	if strings.HasPrefix(path, appPoolWASPrefix) {
		return parseAppPoolWASPath(path)
	}
	if !strings.HasPrefix(path, httpQueuePrefix) {
		return "", "", 0, false
	}
	rest := path[len(httpQueuePrefix):]
	// The instance ends at ")\", not at the first ')': a pool name may itself
	// contain parentheses (W4-05), and config validation allows them. Splitting
	// at the first ')' silently dropped every such queue.
	end := strings.Index(rest, `)\`)
	if end < 0 {
		return "", "", 0, false
	}
	pool, counter := rest[:end], rest[end+2:]
	for _, c := range httpCounters {
		if counter == c.counter {
			return pool, c.field, c.kind, true
		}
	}
	return "", "", 0, false
}

// parseAppPoolWASPath reads one expanded APP_POOL_WAS path. The _Total instance is not a pool and is skipped.
func parseAppPoolWASPath(path string) (pool, field string, kind CounterKind, ok bool) {
	rest := path[len(appPoolWASPrefix):]
	end := strings.Index(rest, `)\`) // a pool name may contain parentheses (W4-05)
	if end < 0 || rest[:end] == "_Total" || rest[:end] == "" {
		return "", "", 0, false
	}
	for _, c := range appPoolWASCounters {
		if rest[end+2:] == c.counter {
			return rest[:end], c.field, KindGauge, true
		}
	}
	return "", "", 0, false
}

// refresh re-expands the wildcards on the same query handle — only when the
// process set changed, never per tick.
func (g *httpGroup) refresh() error {
	if r, ok := g.src.(interface{ RefreshInstances() error }); ok {
		if err := r.RefreshInstances(); err != nil {
			return err
		}
	}
	g.rebuild(httpPathsOf(g.src))
	return nil
}

func (g *httpGroup) Collect(now time.Time, dt float64) (any, error) {
	if g.changed != nil && g.changed() {
		if err := g.refresh(); err != nil {
			return nil, err
		}
	}
	readings, err := g.src.Collect()
	if err != nil {
		return nil, err
	}
	out := g.engine.Process(now, readings)
	if len(out) == 0 {
		return nil, nil // nothing valid: group omitted, Missing via collector
	}
	var grp HTTPGroup
	if v, ok := out["applicationQueueRequests"]; ok {
		grp.ApplicationQueueRequests = &v
	} else if v, ok := out[httpAppQueueV4Field]; ok {
		grp.ApplicationQueueRequests = &v // generic object gave nothing: the versioned one, never both
	}
	if v, ok := out["blockedAsyncIORequests"]; ok {
		grp.BlockedAsyncIORequests = &v
	}
	if v, ok := out["blockedAsyncIORequestsPerSec"]; ok {
		grp.BlockedAsyncIORequestsPerSec = &v
	}
	byPool := make(map[string]*HTTPQueue)
	var byWAS map[string]*appPoolWASRow
	for _, c := range g.counters {
		val, ok := out[c.key]
		if !ok {
			continue // missing stays nil, never 0
		}
		if setAppPoolWAS(&byWAS, c.pool, c.field, val) {
			continue // by value: only a queue reading below needs its own heap copy
		}
		v := val
		q := byPool[c.pool]
		if q == nil {
			if g.poolSitesReadAt.IsZero() || now.Before(g.poolSitesReadAt) || now.Sub(g.poolSitesReadAt) >= sourcesRefreshMin*time.Minute {
				g.poolSites = g.loadPoolSites()
				g.poolSitesReadAt = now
			}
			sites := g.poolSites[strings.ToLower(c.pool)]
			q = &HTTPQueue{Pool: c.pool, Sites: slices.Clone(sites.names), SitesMore: sites.more}
			byPool[c.pool] = q
		}
		switch c.field {
		case "currentQueueSize":
			q.CurrentQueueSize = &v
		case "maxQueueItemAge":
			q.MaxQueueItemAge = &v
		case "rejectedRequests":
			q.RejectedRequests = &v
		case "arrivalRate":
			q.ArrivalRate = &v
		}
	}
	pools := make([]string, 0, len(byPool))
	for pool := range byPool {
		pools = append(pools, pool)
	}
	sort.Strings(pools) // deterministic queue order
	if len(pools) > 0 {
		grp.Queues = make([]HTTPQueue, 0, len(pools))
		for _, pool := range pools {
			grp.Queues = append(grp.Queues, *byPool[pool])
		}
	}
	if len(byWAS) > 0 {
		grp.Pools = make([]AppPoolWAS, 0, len(byWAS))
		for _, w := range byWAS {
			grp.Pools = append(grp.Pools, w.row)
		}
		sort.Slice(grp.Pools, func(i, j int) bool { return grp.Pools[i].Pool < grp.Pools[j].Pool })
	}
	return &grp, nil
}

// appPoolWASRow is one pool's row with its six values in one allocation: the row's pointers point into vals.
type appPoolWASRow struct {
	row  AppPoolWAS
	vals [6]float64
}

// setAppPoolWAS puts one APP_POOL_WAS reading into its pool's row; false when the field is not an APP_POOL_WAS one. The map and
// the row are made only when an APP_POOL_WAS reading arrives, so a host without the counters pays nothing per tick.
func setAppPoolWAS(rows *map[string]*appPoolWASRow, pool, field string, v float64) bool {
	var i int
	switch field {
	case "poolState":
		i = 0
	case "workerProcesses":
		i = 1
	case "workerFailures":
		i = 2
	case "workerStartupFailures":
		i = 3
	case "poolRecycles":
		i = 4
	case "workerPingFailures":
		i = 5
	default:
		return false
	}
	if *rows == nil {
		*rows = make(map[string]*appPoolWASRow)
	}
	w := (*rows)[pool]
	if w == nil {
		w = &appPoolWASRow{row: AppPoolWAS{Pool: pool}}
		(*rows)[pool] = w
	}
	w.vals[i] = v
	p := &w.vals[i]
	switch i {
	case 0:
		w.row.State = p
	case 1:
		w.row.WorkerProcesses = p
	case 2:
		w.row.WorkerFailures = p
	case 3:
		w.row.WorkerStartupFailures = p
	case 4:
		w.row.Recycles = p
	case 5:
		w.row.WorkerPingFailures = p
	}
	return true
}

// Close releases the query handle only when the factory created the source.
func (g *httpGroup) Close() error {
	if g.owned {
		return g.src.Close()
	}
	return nil
}
