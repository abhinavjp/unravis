package blackbox

import (
	"slices"
	"sort"
	"sync"
	"time"

	"api-audit-explorer/internal/iislog"
)

// The collector catalogue (B1): every source the recorder reads has one id, a kind, a plain title, a load tag and a
// rights need. The catalogue is data, written in code. blackbox.json can switch a catalogue item on or off and change
// how often it runs ("collectors"), but it can never add an item: a new technology still needs a release (PLAN 4.1).
//
// Ids are "<area>.<name>" in lower case. They are the names the CLI, the settings file, the status page and, later,
// the timeline use for the same source, so they are not renamed once released.

// Collector kinds (PLAN 4.1).
const (
	KindCounter = "counter" // a Windows performance counter path
	KindDMV     = "dmv"     // a fixed compiled SQL statement
	KindCommand = "command" // a fixed read-only protocol call, such as Redis INFO
	KindFile    = "file"    // reads a file with caps
	KindPath    = "path"    // records path, size and time only, never content
)

// Load tags say how much a collector asks of the server.
const (
	LoadLight = "light"
	LoadHeavy = "heavy"
)

// CollectorInfo describes one source.
type CollectorInfo struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Title string `json:"title"`
	// Group is the name of the recorder group that reads it ("" when a separate service reads it).
	Group string `json:"group,omitempty"`
	Load  string `json:"load"`
	// Needs says what the source needs beyond the recorder's own rights ("" when nothing).
	Needs string `json:"needs,omitempty"`
	// DefaultOff means it runs only when "collectors" switches it on.
	DefaultOff bool `json:"defaultOff,omitempty"`
	// Always means it cannot be switched off: it is part of the recorder's own health picture.
	Always bool `json:"always,omitempty"`
	// Class is the collection class of docs/blackbox/collection-expectations.json the doctor reports the group under.
	Class string `json:"-"`
	// DefaultEverySec is how often it runs when settings say nothing (0 means every sample).
	DefaultEverySec int `json:"defaultEverySec,omitempty"`
	// Suspects are the ids of the suspects (internal/correlate) that have nothing to read when this collector and every other one
	// naming them is switched off.
	Suspects []string `json:"-"`
}

// mongo.status is the core group mongo (status, cache, replica set). mongo.ops is the optional group mongoOps,
// which also reads mongo.slow (one group, one catalogue entry, so mongo.slow names no Group).
// host.tcpports is the same: its figures are part of the tcp group (dynports.go).
// web.iisroutes is a split of what web.iislog reads, in the same group iisLog, so it names no Group either.
var catalogue = []CollectorInfo{
	{ID: "redis.info", Class: ClassRedis, Kind: KindCommand, Title: "Redis on this machine: figures, slow commands, latency, clients", Group: "redis", Load: LoadLight, Needs: "read-only access to Redis on this machine (a password, if it has one)", Suspects: []string{"redis"}},
	{ID: "mongo.status", Class: ClassMongo, Kind: KindCommand, Title: "MongoDB on this machine: connections, operations, memory, queues", Group: "mongo", Load: LoadLight, Needs: "read-only access to MongoDB on this machine (a user and password, if it has them)", Suspects: []string{"mongo"}},
	{ID: "mongo.ops", Class: ClassMongo, Kind: KindCommand, Title: "MongoDB on this machine: operations running now", Group: "mongoOps", Load: LoadLight, Needs: "read-only access to MongoDB on this machine", Suspects: []string{"mongo"}},
	{ID: "mongo.slow", Kind: KindCommand, Title: "MongoDB on this machine: how many slow operations its own profiler saw", Load: LoadLight, Needs: "read-only access to MongoDB on this machine, with profiling already on"},
	{ID: "host.facts", Class: ClassHostFiles, Kind: KindCommand, Title: "Server facts: versions, services, certificate dates, hotfixes, tasks, firewall, DNS, IIS settings", Group: "facts", Load: LoadLight, DefaultEverySec: 3600, Suspects: []string{"serverChange"}},
	{ID: "paths.files", Class: ClassHostFiles, Kind: KindPath, Title: "Where the logs and settings files are", Group: "paths", Load: LoadLight, DefaultEverySec: 3600},
	{ID: "counters.extra", Class: ClassHostCounters, Kind: KindCounter, Title: "Extra Windows counters you add", Group: "extraCounters", Load: LoadLight},
	{ID: "host.diskcpu", Class: ClassHostCounters, Kind: KindCounter, Title: "Processor, disk and network", Group: "diskCpu", Load: LoadLight, Always: true},
	{ID: "host.mempressure", Class: ClassHostCounters, Kind: KindCounter, Title: "Memory pressure", Group: "memPressure", Load: LoadLight, Always: true},
	{ID: "host.tcp", Class: ClassHostCounters, Kind: KindCounter, Title: "TCP connections and resets", Group: "tcp", Load: LoadLight, Suspects: []string{"network"}},
	{ID: "host.vm", Class: ClassHostCounters, Kind: KindCounter, Title: "Virtual machine counters", Group: "vm", Load: LoadLight},
	{ID: "host.services", Class: ClassHostCounters, Kind: KindCommand, Title: "Windows services: running or stopped, and when it changed", Group: "services", Load: LoadLight},
	{ID: "host.events", Class: ClassWindowsEvents, Kind: KindCommand, Title: "Selected Windows events", Group: "events", Load: LoadLight},
	{ID: "host.dumps", Class: ClassHostFiles, Kind: KindPath, Title: "Crash dump list", Group: "dumps", Load: LoadLight, Suspects: []string{"crashDump"}},
	{ID: "proc.top10", Class: ClassProcess, Kind: KindCounter, Title: "Processor and memory of watched programs", Group: "proc10", Load: LoadLight},
	{ID: "proc.io", Class: ClassProcess, Kind: KindCounter, Title: "Disk and memory use of watched programs", Group: "procIO", Load: LoadLight},
	{ID: "proc.netcore", Class: ClassProcess, Kind: KindCommand, Title: ".NET Core and ASP.NET Core counters of watched programs (off until switched on)", Group: netCoreGroupName, Load: LoadLight, DefaultOff: true, Needs: "a watched .NET Core or .NET 5+ program whose diagnostic port the recorder may open"},
	{ID: "web.http", Class: ClassIISWeb, Kind: KindCounter, Title: "HTTP request queues", Group: "http", Load: LoadLight, Suspects: []string{"appPool", "webRequests"}},
	{ID: "web.iis", Class: ClassIISWeb, Kind: KindCounter, Title: "IIS sites and app pools", Group: "iis", Load: LoadLight},
	{ID: "web.httperr", Class: ClassIISWeb, Kind: KindFile, Title: "HTTP.sys error log: requests refused or dropped, by reason and app pool (numbers only)", Group: "httpErr", Load: LoadLight, Needs: "read access to the HTTPERR log folder"},
	{ID: "web.iissites", Class: ClassIISWeb, Kind: KindCounter, Title: "IIS sites: connections, requests and data for each site", Group: "iisSites", Load: LoadLight},
	{ID: "web.iislog", Class: ClassIISWeb, Kind: KindFile, Title: "IIS request logs: requests, errors and slow requests per site (numbers only)", Group: "iisLog", Load: LoadLight, Needs: "read access to the IIS log folders (daily W3C logs with logging on)", Suspects: []string{"webRequests"}},
	{ID: IISRoutesCollector, Kind: KindFile, Title: "IIS request logs: the same counts for each route, a method and a path pattern, never an address (off until switched on)", Load: LoadLight, DefaultOff: true, Needs: "the collector web.iislog on, and the cs-uri-stem column in the IIS logs"},
	{ID: "web.aspnet", Class: ClassIISWeb, Kind: KindCounter, Title: "ASP.NET requests and restarts", Group: "aspnet", Load: LoadLight},
	{ID: "web.clr", Class: ClassIISWeb, Kind: KindCounter, Title: ".NET memory and threads", Group: "clr", Load: LoadLight},
	{ID: "sql.host", Class: ClassSQLHost, Kind: KindCounter, Title: "SQL Server counters in Windows", Group: "sqlHost", Load: LoadLight},
	{ID: "sql.errlog", Class: ClassSQLHost, Kind: KindFile, Title: "SQL Server ERRORLOG", Group: "sqlLog", Load: LoadLight, Suspects: []string{"sqlLogin", "sqlErrors"}},
	{ID: "redis.log", Class: ClassRedis, Kind: KindFile, Title: "Redis log: lines counted by kind (numbers only)", Group: RedisLogName, Load: LoadLight, Needs: "read access to the Redis log file"},
	{ID: "mongo.log", Class: ClassMongo, Kind: KindFile, Title: "MongoDB log: lines counted by severity and kind (numbers only)", Group: MongoLogName, Load: LoadLight, Needs: "read access to the MongoDB log file"},
	{ID: "salt.log", Class: ClassHostCounters, Kind: KindFile, Title: "Salt minion log: lines counted by severity and kind (numbers only)", Group: SaltLogName, Load: LoadLight, Needs: "read access to the Salt minion log file"},
	{ID: dynamicPortsID, Kind: KindCommand, Title: "Dynamic port range and TIME_WAIT connections on it (off until switched on)", Load: LoadLight, DefaultOff: true, Needs: "TCP connections and resets switched on, and read access to Windows network settings through WMI"},
}

// Catalogue returns every known collector, sorted by id. The caller gets a copy.
func Catalogue() []CollectorInfo {
	out := append([]CollectorInfo(nil), catalogue...)
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// LookupCollector finds a collector by id.
func LookupCollector(id string) (CollectorInfo, bool) {
	for _, c := range catalogue {
		if c.ID == id {
			return c, true
		}
	}
	return CollectorInfo{}, false
}

// CollectorOfGroup finds the collector a recorder group reads.
func CollectorOfGroup(group string) (CollectorInfo, bool) {
	for _, c := range catalogue {
		if c.Group == group {
			return c, true
		}
	}
	return CollectorInfo{}, false
}

// SuspectGroups are the recorder groups a suspect reads, as the catalogue rows name it. Empty for a suspect no switch covers.
func SuspectGroups(suspect string) []string {
	var out []string
	for _, c := range catalogue {
		if slices.Contains(c.Suspects, suspect) {
			out = append(out, c.Group)
		}
	}
	return out
}

// CollectorSetting is one entry of the "collectors" map in blackbox.json. A missing On means the default (on).
type CollectorSetting struct {
	On *bool `json:"on,omitempty"`
	// EverySec runs the collector once per this many seconds. 0 means every sample.
	EverySec int `json:"everySec,omitempty"`
}

const maxCollectorSettings = 128

// allowedEvery are the choices for "everySec": whole minutes or the short intervals the sample interval allows.
var allowedEvery = map[int]bool{5: true, 15: true, 30: true, 60: true, 300: true, 900: true, 3600: true}

func (c Config) validateCollectors() error {
	if len(c.Collectors) > maxCollectorSettings {
		return invalidf(`"collectors" holds at most %d entries`, maxCollectorSettings)
	}
	if _, err := iislog.CheckRouteTemplates(c.IISRouteTemplates); err != nil {
		return invalidf(`"iisRouteTemplates": %v`, err)
	}
	for id, s := range c.Collectors {
		info, ok := LookupCollector(id)
		if !ok {
			return invalidf(`"collectors" names %q, which is not a known collector`, id)
		}
		if s.On != nil && !*s.On && info.Always {
			return invalidf(`"collectors.%s" cannot be switched off: the recorder needs it`, id)
		}
		if s.EverySec != 0 && info.Always {
			return invalidf(`"collectors.%s" cannot be slowed down: the recorder needs it every sample`, id)
		}
		if s.EverySec != 0 {
			if !allowedEvery[s.EverySec] {
				return invalidf(`"collectors.%s.everySec" must be 5, 15, 30, 60, 300, 900 or 3600`, id)
			}
			if s.EverySec < c.IntervalSeconds || s.EverySec%c.IntervalSeconds != 0 {
				return invalidf(`"collectors.%s.everySec" must be a whole multiple of "intervalSeconds" (%d)`, id, c.IntervalSeconds)
			}
		}
	}
	return nil
}

// CollectorOn says whether the collector with this id runs under this configuration.
func (c Config) CollectorOn(id string) bool {
	if s, ok := c.Collectors[id]; ok && s.On != nil {
		return *s.On
	}
	info, _ := LookupCollector(id)
	return !info.DefaultOff
}

// CollectorEvery is how often the collector runs: what "collectors" says, else the collector's own default, else the
// sample interval. It is never shorter than the sample interval.
func (c Config) CollectorEvery(id string) time.Duration {
	base := time.Duration(c.IntervalSeconds) * time.Second
	every := time.Duration(0)
	if s, ok := c.Collectors[id]; ok && s.EverySec != 0 {
		every = time.Duration(s.EverySec) * time.Second
	} else if info, ok := LookupCollector(id); ok {
		every = time.Duration(info.DefaultEverySec) * time.Second
	}
	if every < base {
		return base
	}
	return every
}

// CollectorState is one line of "config show": the catalogue entry plus what this configuration says.
type CollectorState struct {
	CollectorInfo
	On       bool `json:"on"`
	EverySec int  `json:"everySec"`
}

// CollectorStates lists every collector with its state under c, sorted by id.
func (c Config) CollectorStates() []CollectorState {
	cat := Catalogue()
	out := make([]CollectorState, 0, len(cat))
	for _, info := range cat {
		out = append(out, CollectorState{CollectorInfo: info, On: c.CollectorOn(info.ID), EverySec: int(c.CollectorEvery(info.ID) / time.Second)})
	}
	return out
}

// everyGroup runs its inner group once per interval. In between it says "not applicable", which the tick treats as
// "leave no trace": no Missing entry, no timing, no budget strike. The first sample always runs.
//
// A failed read does not use up the period: the next sample tries again, so the group's own retry rules still apply.
// The time a group sees is the tick time plus whatever earlier groups took, so it jitters; slack (half a sample) keeps a
// late tick followed by an early one from skipping a whole period.
type everyGroup struct {
	inner Group
	every time.Duration
	slack time.Duration
	mu    sync.Mutex
	last  time.Time // last successful run
}

func (g *everyGroup) Name() string   { return g.inner.Name() }
func (g *everyGroup) Optional() bool { return g.inner.Optional() }
func (g *everyGroup) Dormant() bool  { return dormantNow(g.inner) }

func (g *everyGroup) Collect(now time.Time, dt float64) (any, error) {
	g.mu.Lock()
	// A clock that stepped back counts as due, so the group cannot stay silent until the clock catches up.
	due := g.last.IsZero() || now.Before(g.last) || now.Sub(g.last) >= g.every-g.slack
	g.mu.Unlock()
	if !due {
		return nil, errNotDue
	}
	v, err := g.inner.Collect(now, dt)
	if err == nil {
		g.mu.Lock()
		g.last = now
		g.mu.Unlock()
	}
	return v, err
}

func (g *everyGroup) Close() error {
	if cl, ok := g.inner.(interface{ Close() error }); ok {
		return cl.Close()
	}
	return nil
}

func (g *everyGroup) EmptyReason() string { return emptyReasonOf(g.inner) }
