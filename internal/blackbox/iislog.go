package blackbox

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"io/fs"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"api-audit-explorer/internal/iislog"
)

// BL-798 and BL-800: the IIS request-log group ("iisLog").
//
// Once per sample it reads what IIS appended to each site's daily W3C log since the last sample and keeps NUMBERS per
// site folder (W3SVC<id>): how many requests, how many of each status class, the exact 500, 502, 503 and 504 counts,
// how many took longer than 1, 5 and 30 seconds, the 50th, 95th and 99th percentile and the longest time-taken, how
// many lines it could not read and how many bytes it has not read yet. Nothing per request is ever kept: no URL, query,
// client address, user name, referer, user agent or cookie reaches a sample (internal/iislog parses the columns it needs
// by position and throws the rest away; docs/blackbox/IIS-REQUEST-LOG-FOOTPRINT.md says how). With the collector web.iisroutes on,
// which is off by default, the same pass also splits the counts by route: a method and a path template of known words, never a
// path (iislog_routes.go, internal/iislog/routes.go).
//
// Where the folders are comes from the same read of applicationHost.config the sources manifest uses
// (iisLogLayoutOf in sources_discover.go), at most every sourcesRefreshMin minutes, and sooner (not more often than every
// iisLogChangeRefreshMin) when the process set changed. A tick never re-reads the config.
//
// Load, not duration (docs/blackbox/LOAD-NOT-DURATION.md): one read in flight (the group's worker slot), a shared byte
// cap of iisLogRoundBytes across all folders in a round with a fair share (a busy site cannot starve the others), the
// backlog carried to the next round and reported as behindBytes with a throttled "read-cap" marker. The group backs off
// only through the recorder's own CPU, heap and private-byte budget (the optional cadence), never because the host is
// busy or a read took long.
//
// Limits, said plainly:
//   - Only daily W3C logs (IIS default, file names u_exYYMMDD.log). Sites set to hourly, weekly, monthly, size-based, NCSA,
//     IIS-format or custom logging (logFormat and period in applicationHost.config, inherited from siteDefaults) are left
//     out of the folder list without a row. The group counts those sites, sites with logging off and sites covered by a
//     central log in leftOut.
//   - Cursors live in memory. After a recorder restart each folder attaches at the end of its newest file: requests
//     written while the recorder was down are NOT counted, and the first row after the restart says "reset" and carries
//     no counts. A folder that appears later attaches the same way.
//   - A row counts requests since this group's previous read (coverSec seconds, normally the sample interval, longer
//     when the recorder has slowed its optional groups). A sample that the store fails to write loses that interval's
//     counts (the cursor has already moved).
//   - At most iisLogMaxSites sites are read (the lowest site ids that have logging on). The others are counted in
//     "omitted" and not read.
//   - A site with logging off, no log folder yet, or no readable daily file in it has no row (silence, never a row of zeros);
//     counts are written only while the cursor holds a file. A file or folder that disappears after attach gives one
//     "reset" row with no counts, then silence.
//   - A read of applicationHost.config that fails (sharing violation, read mid-write, bad document) keeps the folders and
//     cursors in use and asks again after iisLogChangeRefreshMin; only a successful read that lists no site drops them.
//   - A big log whose #Fields: line is out of reach of the one-time attach search (1 MiB back from the tail) counts requests
//     and status classes but no durations, with the "layoutUnverified" flag, until a #Fields: line is read.

func init() { RegisterGroup("iisLog", true, newIISLogGroup) }

// Limits.
const (
	iisLogMaxSites  = 32
	iisLogMaxName   = 64
	iisLogMinBuffer = 64 << 10
	// iisLogRoundBytes is the shared byte cap of all folders in one round (each folder is also held to
	// iislog.RoundByteCap, 4 MiB).
	iisLogRoundBytes = 16 << 20
	// iisLogChangeRefreshMin is the shortest time between two re-reads of applicationHost.config that a change in the
	// process set causes.
	iisLogChangeRefreshMin = 5 * time.Minute
	iisLogRefreshEvery     = sourcesRefreshMin * time.Minute
)

// Row flags (a fixed set of words).
const (
	IISLogFlagReset      = "reset"            // no counts: the cursor attached here (a restart, a new folder) or the file was replaced
	IISLogFlagRollover   = "rollover"         // the reader moved on to the next day's file
	IISLogFlagNoTime     = "noTimeTaken"      // the log has no time-taken column, so there are counts but no durations
	IISLogFlagUnverified = "layoutUnverified" // requests and status counted, no durations: the layout could not be proved
	IISLogFlagBehind     = "behind"           // a backlog: the byte cap stopped the read, the rest comes next round
	IISLogFlagUnreadable = "unreadable"
)

// IISLogGroup is one sample's reading of the IIS request logs.
type IISLogGroup struct {
	Sites []IISLogSite `json:"sites,omitempty"`
	// LeftOut counts sites excluded by their logging settings.
	LeftOut *IISLogLeftOut `json:"leftOut,omitempty"`
	// CoverSec is the seconds since this group's previous read (0 and omitted at the first read after a start).
	CoverSec uint32 `json:"coverSec,omitempty"`
	// Omitted is how many sites with logging on were not read because the group reads at most iisLogMaxSites.
	Omitted uint32 `json:"omitted,omitempty"`
	// ReadCapped says the shared byte cap stopped at least one folder with bytes still to read.
	ReadCapped bool `json:"readCapped,omitempty"`
}

// IISLogLeftOut counts sites excluded for each logging configuration reason.
type IISLogLeftOut struct {
	NotDaily int `json:"notDaily"`
	Off      int `json:"off"`
	Central  int `json:"central"`
}

// IISLogSite is one site folder. Counts is nil when the row counted nothing (the cursor attached, or the folder could not
// be read); a row that has Counts but no Times had no request with a duration. In Counts and Times a field that is not
// written is zero.
type IISLogSite struct {
	// Name is the folder name W3SVC<id>, never free text.
	Name string `json:"name"`
	// SiteName is the site's name in applicationHost.config (a name from the configuration, not from a request).
	SiteName string `json:"siteName,omitempty"`
	*IISLogCounts
	*IISLogTimes
	// Skipped counts log lines that could not be read (wrong width, bad number, too long).
	Skipped uint64 `json:"skipped,omitempty"`
	// BehindBytes is what the reader has not read yet: a backlog, or a line IIS is still writing.
	BehindBytes uint64   `json:"behindBytes,omitempty"`
	Flags       []string `json:"flags,omitempty"`
	// Routes is the per-route split of the same counts, only while the collector web.iisroutes is on (iislog_routes.go).
	Routes *IISLogRoutes `json:"routes,omitempty"`
}

// IISLogCounts are the request and status counts of one interval.
type IISLogCounts struct {
	Requests  uint64 `json:"requests"`
	Status2xx uint64 `json:"status2xx,omitempty"`
	Status3xx uint64 `json:"status3xx,omitempty"`
	Status4xx uint64 `json:"status4xx,omitempty"`
	Status5xx uint64 `json:"status5xx,omitempty"`
	Status500 uint64 `json:"status500,omitempty"`
	Status502 uint64 `json:"status502,omitempty"`
	Status503 uint64 `json:"status503,omitempty"`
	Status504 uint64 `json:"status504,omitempty"`
}

// IISLogTimes are the durations (milliseconds) of the requests that had one. P50Ms, P95Ms and P99Ms are the upper edge
// of the bucket that holds the percentile (never above MaxMs), so they are an upper bound, not an exact value.
type IISLogTimes struct {
	Timed  uint64 `json:"timed"`
	Over1s uint64 `json:"over1s,omitempty"`
	Over5s uint64 `json:"over5s,omitempty"`
	// Over30s counts requests slower than 30 seconds.
	Over30s uint64 `json:"over30s,omitempty"`
	P50Ms   uint32 `json:"p50Ms"`
	P95Ms   uint32 `json:"p95Ms"`
	P99Ms   uint32 `json:"p99Ms"`
	MaxMs   uint32 `json:"maxMs"`
}

// IISLogSiteDir is one site folder to read.
type IISLogSiteDir struct {
	ID   string // digits
	Name string // the site's name in the configuration
	Dir  string // the folder: <log directory>\W3SVC<id>
}

// IISLogDiscovery lists site folders and exclusions, with a plain reason when there are no folders.
type IISLogDiscovery struct {
	Sites   []IISLogSiteDir
	LeftOut IISLogLeftOut
	Why     string
	// Failed says the settings could not be read just now (not that IIS has no sites). The group then keeps the folders
	// it already reads, with their cursors, and asks again soon.
	Failed bool
}

// iisLogSitesDefault is the production source of the folder list: applicationHost.config as the sources manifest reads it.
// A test replaces it so no test reads this machine.
var iisLogSitesDefault = func() IISLogDiscovery { return DiscoverIISLogSites(OSSourcesEnv()) }

// DiscoverIISLogSites lists the IIS sites whose logging is on and the folder of each, in site-id order. Central logging
// and a missing or empty configuration give no sites and a reason. It reads applicationHost.config once (at most 4 MiB).
func DiscoverIISLogSites(env SourcesEnv) IISLogDiscovery {
	// The manifest layout drops its site list in central mode. Retain the bytes from its one read to count those sites.
	var config []byte
	if read := env.ReadFile; read != nil {
		env.ReadFile = func(path string, limit int64) ([]byte, error) {
			data, err := read(path, limit)
			config = data
			return data, err
		}
	}
	getenv := sourcesGetenv(env)
	layout := iisLogLayoutOf(env, getenv, sourcesWindir(getenv))
	switch {
	case layout.Failed:
		return IISLogDiscovery{Failed: true, Why: "the IIS settings could not be read just now"}
	case layout.Central != nil:
		return IISLogDiscovery{
			LeftOut: iisLogCentralLeftOut(config),
			Why:     "IIS writes one central log for all sites; only per-site daily logs are read",
		}
	case len(layout.Sites) == 0:
		return IISLogDiscovery{Why: "no IIS sites here (IIS is not installed, or this account cannot read its settings)"}
	}
	// A site with logging off, or one that does not write daily W3C files (hourly, weekly, size-based, NCSA, IIS-format
	// or custom), contributes an exclusion count and no site row.
	var disc IISLogDiscovery
	for _, s := range layout.Sites {
		switch {
		case s.LoggingOff:
			disc.LeftOut.Off++
		case !s.DailyW3C:
			disc.LeftOut.NotDaily++
		default:
			disc.Sites = append(disc.Sites, IISLogSiteDir{ID: s.ID, Name: s.Name, Dir: s.Dir})
		}
	}
	if len(disc.Sites) == 0 {
		if disc.LeftOut.NotDaily > 0 {
			disc.Why = "no IIS site writes daily W3C logs (hourly, weekly, size-based, NCSA and IIS-format logs are not read)"
		} else {
			disc.Why = "IIS logging is switched off for every site"
		}
		return disc
	}
	sort.SliceStable(disc.Sites, func(i, j int) bool {
		a, b := strings.TrimLeft(disc.Sites[i].ID, "0"), strings.TrimLeft(disc.Sites[j].ID, "0")
		if len(a) != len(b) {
			return len(a) < len(b)
		}
		return a < b
	})
	return disc
}

func iisLogCentralLeftOut(config []byte) IISLogLeftOut {
	var cfg iisConfig
	dec := xml.NewDecoder(bytes.NewReader(config))
	// Match the manifest decoder's handling of the encoding declaration.
	dec.CharsetReader = func(_ string, in io.Reader) (io.Reader, error) { return in, nil }
	if err := dec.Decode(&cfg); err != nil {
		return IISLogLeftOut{}
	}
	sites := cfg.AppHost.Sites
	var leftOut IISLogLeftOut
	for _, site := range sites.Site {
		if !digitsOnly(strings.TrimSpace(site.ID)) {
			continue
		}
		if strings.EqualFold(iisInheritedAttr(site.LogFile.Enabled, sites.Defaults.LogFile.Enabled, "true"), "false") {
			leftOut.Off++
		} else {
			leftOut.Central++
		}
	}
	return leftOut
}

type iisLogFolder struct {
	key  string // W3SVC<id>
	name string // the configuration's site name, cleaned
	dir  string
	rd   *iislog.Reader
	// routes is nil unless the per-route split is on.
	routes *iislog.RouteTable
}

type iisLogGroup struct {
	list    func() IISLogDiscovery
	changed func() bool
	buf     []byte
	// roundBytes is the shared byte cap of one round (iisLogRoundBytes; a test lowers it).
	roundBytes uint64
	// byRoute says the per-route split is on (collector web.iisroutes).
	byRoute bool
	// templates are the route templates the administrator named (Config.IISRouteNames).
	templates []string

	folders  []*iisLogFolder
	leftOut  *IISLogLeftOut
	omitted  uint32
	listedAt time.Time
	// retryAt is when to ask again after a failed read of the settings (zero when the last read worked). Until then
	// neither the refresh period nor a process-set change causes another read.
	retryAt  time.Time
	lastRead time.Time
	start    int
	stats    []iislog.Stats
	started  []bool
	opened   []bool
	// beforeRead is a test seam: it sees every folder read and its byte limit.
	beforeRead func(i int, limit uint64)
	errs       []error
}

func newIISLogGroup(d GroupDeps) (Group, error) {
	list := d.IISLogSites
	if list == nil {
		list = iisLogSitesDefault
	}
	g := &iisLogGroup{list: list, changed: d.ProcessSetChanged, buf: make([]byte, iisLogMinBuffer), roundBytes: iisLogRoundBytes,
		byRoute: d.Config.CollectorOn(IISRoutesCollector), templates: d.Config.IISRouteNames()}
	disc := list()
	if disc.Failed || (len(disc.Sites) == 0 && disc.LeftOut == (IISLogLeftOut{})) {
		why := disc.Why
		if why == "" {
			why = "no IIS site log folders here"
		}
		return nil, notApplicableBecause(why)
	}
	g.apply(disc)
	return g, nil
}

func (g *iisLogGroup) Name() string   { return "iisLog" }
func (g *iisLogGroup) Optional() bool { return true }

// apply keeps the readers of folders that are still listed (their cursors stay), starts a reader for a new folder
// and closes the readers of folders that are gone.
func (g *iisLogGroup) apply(disc IISLogDiscovery) {
	if disc.Failed {
		return // the settings could not be read: keep what is being read, with its cursors
	}
	g.leftOut = nil
	if leftOut := disc.LeftOut; leftOut != (IISLogLeftOut{}) {
		g.leftOut = &leftOut
	}
	old := make(map[string]*iisLogFolder, len(g.folders))
	for _, f := range g.folders {
		old[strings.ToLower(f.dir)] = f
	}
	sites := disc.Sites
	g.omitted = 0
	if len(sites) > iisLogMaxSites {
		g.omitted = uint32(len(sites) - iisLogMaxSites) //nolint:gosec // a count of IIS sites on one machine, far below MaxUint32
		sites = sites[:iisLogMaxSites]
	}
	folders := make([]*iisLogFolder, 0, len(sites))
	for _, s := range sites {
		if !digitsOnly(s.ID) || s.Dir == "" {
			continue
		}
		dirKey := strings.ToLower(s.Dir)
		f := old[dirKey]
		if f != nil {
			delete(old, dirKey)
		} else {
			f = &iisLogFolder{dir: s.Dir, rd: iislog.NewWithBuffer(s.Dir, g.buf)}
			if g.byRoute {
				f.routes = iislog.NewRouteTable(g.templates...)
				f.rd.CountRoutes(f.routes)
			}
		}
		f.key, f.name = "W3SVC"+strings.TrimLeft(s.ID, "0"), iisShownSiteName(s.ID, cleanIISSiteName(s.Name))
		if f.key == "W3SVC" {
			f.key = "W3SVC0"
		}
		folders = append(folders, f)
	}
	for _, f := range old {
		_ = f.rd.Close()
	}
	g.folders = folders
	g.stats = make([]iislog.Stats, len(folders))
	g.started = make([]bool, len(folders))
	g.opened = make([]bool, len(folders))
	g.errs = make([]error, len(folders))
	g.start = 0
}

func digitsOnly(s string) bool {
	if s == "" || len(s) > 10 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// iisShownSiteName is the name to show beside a site number: empty when the site has no name of its own (the configuration then
// gives the number as the name), so a label never reads "IIS site 12, W3SVC12".
func iisShownSiteName(id, name string) string {
	if name == "" || strings.EqualFold(name, strings.TrimSpace(id)) || strings.EqualFold(name, strings.TrimLeft(strings.TrimSpace(id), "0")) || strings.EqualFold(name, "W3SVC"+strings.TrimLeft(strings.TrimSpace(id), "0")) {
		return ""
	}
	return name
}

// IISShownName is the name to show beside a site key such as "W3SVC12": empty when the stored name is only the site number (older
// readings stored the number as the name).
func IISShownName(siteKey, name string) string {
	return iisShownSiteName(strings.TrimPrefix(siteKey, "W3SVC"), name)
}

// cleanIISSiteName keeps a site name readable and short: printable characters only, at most iisLogMaxName bytes.
func cleanIISSiteName(name string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(name) {
		if !unicode.IsPrint(r) || r == utf8.RuneError {
			r = '?'
		}
		if b.Len()+utf8.RuneLen(r) > iisLogMaxName {
			break
		}
		b.WriteRune(r)
	}
	return b.String()
}

// refreshDue says the folder list should be read again: every sourcesRefreshMin minutes, when the clock stepped back,
// or when the process set changed (at most every iisLogChangeRefreshMin).
func (g *iisLogGroup) refreshDue(now time.Time) bool {
	if g.listedAt.IsZero() {
		g.listedAt = now // the factory has just listed them
		return false
	}
	if !g.retryAt.IsZero() {
		// The last read of the settings failed: ask again at retryAt, never sooner (and, if the clock stepped back, at once).
		return !now.Before(g.retryAt) || now.Before(g.retryAt.Add(-iisLogChangeRefreshMin))
	}
	since := now.Sub(g.listedAt)
	switch {
	case since < 0 || since >= iisLogRefreshEvery:
		return true
	case since >= iisLogChangeRefreshMin && g.changed != nil && g.changed():
		return true
	}
	return false
}

func (g *iisLogGroup) Collect(now time.Time, dt float64) (any, error) {
	if g.refreshDue(now) {
		disc := g.list()
		g.apply(disc)
		g.listedAt, g.retryAt = now, time.Time{}
		if disc.Failed {
			// A read that failed is asked again at the shorter change cadence, not left for the whole refresh period.
			g.retryAt = now.Add(iisLogChangeRefreshMin)
		}
	}
	n := len(g.folders)
	if n == 0 {
		if g.leftOut == nil {
			return nil, errNotApplicable
		}
		return &IISLogGroup{LeftOut: g.leftOut}, nil
	}

	// Pass 1: every folder gets an equal share of the round cap. Pass 2 hands what is left over to the folders that
	// stopped at their share and still have bytes to read, again equally. The first folder rotates each round.
	started, errs := g.started, g.errs
	share := min(uint64(iislog.RoundByteCap), g.roundBytes/uint64(n))
	var used uint64
	for k := 0; k < n; k++ {
		i := (g.start + k) % n
		started[i] = g.folders[i].rd.Started()
		if g.beforeRead != nil {
			g.beforeRead(i, share)
		}
		g.stats[i], errs[i] = g.folders[i].rd.ReadRoundCap(share)
		g.opened[i] = g.folders[i].rd.Opened()
		used += g.stats[i].BytesRead
	}
	g.start = (g.start + 1) % n
	if left := g.roundBytes - min(used, g.roundBytes); left > 0 {
		var capped []int
		for k := 0; k < n; k++ {
			i := (g.start + k) % n
			if errs[i] == nil && g.folders[i].rd.Capped() {
				capped = append(capped, i)
			}
		}
		for j, i := range capped {
			extra := min(left/uint64(len(capped)-j), uint64(iislog.RoundByteCap)-min(g.stats[i].BytesRead, iislog.RoundByteCap)) //nolint:gosec // len(capped)-j is at least 1
			if extra == 0 {
				continue // nothing to give this folder: no second look at it
			}
			if g.beforeRead != nil {
				g.beforeRead(i, extra)
			}
			more, err := g.folders[i].rd.ReadRoundCap(extra)
			g.opened[i] = g.opened[i] || g.folders[i].rd.Opened()
			g.stats[i].Add(more)
			errs[i] = err
			left -= min(left, more.BytesRead)
		}
	}

	out := &IISLogGroup{LeftOut: g.leftOut, Omitted: g.omitted}
	if !g.lastRead.IsZero() && now.After(g.lastRead) {
		out.CoverSec = uint32(min(math.Round(now.Sub(g.lastRead).Seconds()), math.MaxUint32))
	}
	g.lastRead = now
	rows := make([]IISLogSite, 0, n)
	for k := 0; k < n; k++ {
		f := g.folders[k]
		capped := f.rd.Capped()
		if capped {
			out.ReadCapped = true
		}
		row, ok := iisLogRow(f, g.stats[k], started[k], f.rd.Started(), f.rd.Attached() && g.opened[k], capped, errs[k])
		if f.routes != nil {
			// Taken even when the row has no counts, so nothing read before a reset is added to a later sample.
			if routes := iisLogRoutesOf(f.routes, n); row.IISLogCounts != nil && row.Requests > 0 {
				row.Routes = routes
			}
		}
		if ok {
			rows = append(rows, row)
		}
	}
	if len(rows) == 0 {
		if out.LeftOut == nil {
			return nil, errNotApplicable // no daily files yet and no exclusions to report
		}
		return out, nil
	}
	out.Sites = rows
	return out, nil
}

// iisLogRow turns one folder's round into a row. ok is false when there is nothing to say about the folder (it does not
// exist yet, it has no daily log file to read, or the cursor is still finding its file). Counts are written only while the
// cursor holds a file and opened it this round (attached): a folder with no readable file, or one that vanished after attach, is silence or a flag,
// never a row of zeros.
func iisLogRow(f *iisLogFolder, st iislog.Stats, wasStarted, isStarted, attached, capped bool, err error) (IISLogSite, bool) {
	row := IISLogSite{Name: f.key, SiteName: f.name, BehindBytes: st.BehindBytes}
	var flags []string
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) && !isStarted {
			return IISLogSite{}, false
		}
		if !errors.Is(err, fs.ErrNotExist) {
			flags = append(flags, IISLogFlagUnreadable)
		}
	}
	switch {
	case !attached:
		// Nothing to read from: no counts. A file that disappeared says so once through the reader's own reset marker below.
	case !wasStarted:
		// The round that attaches counts nothing: it is a reset, not a zero.
		if isStarted {
			flags = append(flags, IISLogFlagReset)
		}
	default:
		row.IISLogCounts, row.IISLogTimes = iisLogFigures(st)
		row.Skipped = st.LinesSkipped
	}
	if st.Markers&iislog.Reset != 0 {
		flags = append(flags, IISLogFlagReset)
	}
	if st.Markers&iislog.Rollover != 0 {
		flags = append(flags, IISLogFlagRollover)
	}
	if st.Markers&iislog.NoTimeTaken != 0 {
		flags = append(flags, IISLogFlagNoTime)
	}
	if st.Markers&iislog.LayoutUnverified != 0 {
		flags = append(flags, IISLogFlagUnverified)
	}
	if capped {
		flags = append(flags, IISLogFlagBehind)
	}
	if row.IISLogCounts == nil && len(flags) == 0 {
		return IISLogSite{}, false
	}
	row.Flags = flags
	return row, true
}

// iisLogFigures are the counts and, when a request had a duration, the times of one aggregate.
func iisLogFigures(st iislog.Stats) (*IISLogCounts, *IISLogTimes) {
	counts := &IISLogCounts{
		Requests: st.Requests, Status2xx: st.Status2xx, Status3xx: st.Status3xx, Status4xx: st.Status4xx, Status5xx: st.Status5xx,
		Status500: st.Status500, Status502: st.Status502, Status503: st.Status503, Status504: st.Status504,
	}
	if st.TimedRequests == 0 {
		return counts, nil
	}
	return counts, &IISLogTimes{
		Timed: st.TimedRequests, Over1s: st.Over1s, Over5s: st.Over5s, Over30s: st.Over30s,
		P50Ms: st.P50Ms, P95Ms: st.P95Ms, P99Ms: st.P99Ms, MaxMs: st.MaxMs,
	}
}

// Close releases every reader.
func (g *iisLogGroup) Close() error {
	var err error
	for _, f := range g.folders {
		if cerr := f.rd.Close(); cerr != nil && err == nil {
			err = cerr
		}
	}
	g.folders = nil
	return err
}

// IISLogSiteNumber is the numeric site id of a row name (W3SVC12 gives 12), or false for any other name.
func IISLogSiteNumber(name string) (uint64, bool) {
	rest, ok := strings.CutPrefix(name, "W3SVC")
	if !ok || !digitsOnly(rest) {
		return 0, false
	}
	n, err := strconv.ParseUint(rest, 10, 64)
	return n, err == nil
}
