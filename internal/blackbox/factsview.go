package blackbox

import (
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// The server facts of a window as a reader sees them (GAP-17, BL-1055): the latest facts reading in the window and what changed between
// the readings. Everything is re-checked on the way out, because the samples may come from a recorder on another machine: text must have the
// plain shape of the value it names, a service must be one of the fixed stack services, a certificate is shown by a short fingerprint and
// its end date only (never the subject), and anything else is dropped. Nothing is collected here.

const (
	// FactsMaxChanges bounds the list of changes in one answer.
	FactsMaxChanges = 200
	// factsBootJitter: the boot time is worked out from the uptime, so two readings of one boot differ by seconds.
	factsBootJitter = time.Minute
	// FactsCertSoonDays: a certificate that ends within this many days is "ends-soon".
	FactsCertSoonDays = 30
)

var (
	factsTextShape     = regexp.MustCompile(`^[A-Za-z0-9 .,:()_+/\-]{1,128}$`)
	factsInstanceShape = regexp.MustCompile(`^[A-Za-z0-9_$]{1,64}$`)
	factsServiceShape  = regexp.MustCompile(`^[A-Za-z0-9_$.\-]{1,64}$`)
	factsThumbShape    = regexp.MustCompile(`^[0-9A-Fa-f]{40}$`)
	factsUnreadShape   = regexp.MustCompile(`^[a-z0-9 :_.\-]{1,64}$`)
	factsKBShape       = regexp.MustCompile(`^KB[0-9]{6,8}$`)
	factsWin10Shape    = regexp.MustCompile(`^Windows 10( .*)? (\d+)\.\d+$`)
	factsHashShape     = regexp.MustCompile(`^[0-9a-f]{16}$`)
)

// FactsService is one service of the stack, in closed words.
type FactsService struct {
	Name  string `json:"name"`
	State string `json:"state"` // running, stopped, start-pending, stop-pending, other
	Start string `json:"start"` // auto, manual, disabled, other
}

// FactsSQLInstance is one SQL Server instance and its build text.
type FactsSQLInstance struct {
	Instance string `json:"instance"`
	Version  string `json:"version"`
}

// FactsCert is one certificate by the first 8 characters of its fingerprint and its end date. No subject, no full fingerprint.
type FactsCert struct {
	ID       string `json:"id"`
	NotAfter string `json:"notAfter"`
	DaysLeft int    `json:"daysLeft"` // from the time of the reading; negative when it ended
	State    string `json:"state"`    // ok, ends-soon, expired
}

// FactsLatest is the newest facts reading of the window.
type FactsLatest struct {
	T             time.Time          `json:"t"`
	OS            string             `json:"os,omitempty"`
	IIS           string             `json:"iis,omitempty"`
	Zone          string             `json:"zone,omitempty"`
	DotNetRelease int                `json:"dotNetRelease,omitempty"`
	PendingReboot bool               `json:"pendingReboot"`
	BootTime      string             `json:"bootTime,omitempty"`
	SQL           []FactsSQLInstance `json:"sql"`
	Services      []FactsService     `json:"services"`
	Certificates  []FactsCert        `json:"certificates"`
	// Apps, Software, Drivers and ServiceStarts are the "what changed" readings (BL-1671).
	Apps          []AppFile          `json:"apps,omitempty"`
	Software      *SetFact           `json:"software,omitempty"`
	Drivers       *SetFact           `json:"drivers,omitempty"`
	ServiceStarts []ServiceStartFact `json:"serviceStarts,omitempty"`
	// Hotfixes, ScheduledTasks, Firewall and DNS are absent when the recorder did not read them.
	Hotfixes       []string `json:"hotfixes,omitempty"`
	ScheduledTasks *SetFact `json:"scheduledTasks,omitempty"`
	Firewall       *SetFact `json:"firewall,omitempty"`
	DNS            *SetFact `json:"dns,omitempty"`
	IISBindings    *SetFact `json:"iisBindings,omitempty"`
	IISPools       *SetFact `json:"iisPools,omitempty"`
	// Platform and Security are the newest reading of batches D and E.
	Platform *PlatformFacts `json:"platform,omitempty"`
	Security *SecurityFacts `json:"security,omitempty"`
	// Host and Expiry are batches A and C (BL-1670, BL-1672).
	Host   *HostFacts   `json:"host,omitempty"`
	Expiry *FactsExpiry `json:"expiry,omitempty"`
	Unread []string     `json:"unread"`
}

// FactsChange is one difference between two readings, in fixed words. What is one of: boot-time, pending-reboot, os, iis, time-zone,
// dotnet, sql-version, service-state, service-start, service-added, service-removed, certificate-added, certificate-removed,
// hotfix-added, hotfix-removed, scheduled-tasks, firewall-rules, dns-settings,
// iis-bindings, iis-pools, deploy, web-config, installed-software, drivers, service-delayed-start, service-recovery, and from the events:
// restart-requested, restart-unexpected, clock-step, software-installed, software-removed, software-updated, service-installed.
// Batches A and C add: cpu-model, cpu-count, memory, bios, licence, time-source, power-plan, date-format, decimal-separator,
// system-proxy, hosts-file, hosts-match-added, hosts-match-removed, listener-added, listener-removed, listener-program, chain-end,
// tls-binding-added, tls-binding-removed, tls-binding-certificate.
// Batches D and E add: platform, hypervisor-vendor, container, process-limits, platform-event, av-realtime, av-tamper, av-signatures,
// av-exclusions, security-service-state, security-service-start, filter-added, filter-removed, filter-loaded, code-integrity-block.
// Kind is one of deploy, patch, install, config, service, task, restart, clock-step.
type FactsChange struct {
	T    time.Time `json:"t"`
	Kind string    `json:"kind"`
	What string    `json:"what"`
	App  string    `json:"app,omitempty"`  // deploy and web-config: the application folder, scrubbed
	Name string    `json:"name,omitempty"` // the service, SQL instance or certificate id
	From string    `json:"from,omitempty"`
	To   string    `json:"to,omitempty"`
}

// FactsView is the answer of the facts read.
type FactsView struct {
	Readings    int           `json:"readings"` // facts readings inside the window
	Latest      *FactsLatest  `json:"latest"`
	Changes     []FactsChange `json:"changes"`
	ChangesMore int           `json:"changesMore"` // changes left out because of the cap
}

func factsText(s string) string {
	if factsTextShape.MatchString(s) {
		return s
	}
	return ""
}

func factsWord(s string, allowed ...string) string {
	for _, a := range allowed {
		if s == a {
			return s
		}
	}
	return "other"
}

type factsNorm struct {
	t             time.Time
	os, iis, zone string
	dotnet        int
	pending       bool
	boot          time.Time
	hasBoot       bool
	sql           map[string]string
	services      map[string]FactsService
	certs         map[string]FactsCert
	unread        []string
	hotfixes      map[string]bool // nil when not read
	tasks, fw     *SetFact
	dns           *SetFact
	binds, pools  *SetFact
	changed       ChangeFacts
	host          *HostFacts
	expiry        *FactsExpiry
	platform      *PlatformFacts
	security      *SecurityFacts
}

// factsOSName corrects a Windows quirk: a Windows 11 client still says "Windows 10" as its product name. Builds from 22000 are Windows 11.
// Applied when reading, so recordings already written read right too.
func factsOSName(os string) string {
	m := factsWin10Shape.FindStringSubmatch(os)
	if m == nil {
		return os
	}
	if build, err := strconv.Atoi(m[2]); err != nil || build < 22000 {
		return os
	}
	return "Windows 11" + strings.TrimPrefix(os, "Windows 10")
}

func normFacts(t time.Time, f *FactsGroup) factsNorm {
	n := factsNorm{t: t.UTC(), os: factsOSName(factsText(f.OS)), iis: factsText(f.IIS), zone: factsText(f.TimeZone), pending: f.PendingReboot,
		sql: map[string]string{}, services: map[string]FactsService{}, certs: map[string]FactsCert{}}
	if f.DotNetRelease > 0 && f.DotNetRelease < 10_000_000 {
		n.dotnet = f.DotNetRelease
	}
	if bt, err := time.Parse(time.RFC3339, f.BootTime); err == nil {
		n.boot, n.hasBoot = bt.UTC(), true
	}
	for k, v := range f.SQL {
		if factsInstanceShape.MatchString(k) {
			n.sql[k] = factsText(v)
		}
	}
	for _, s := range f.Services {
		if !factServiceWanted(s.Name) || !factsServiceShape.MatchString(s.Name) {
			continue
		}
		n.services[strings.ToLower(s.Name)] = FactsService{Name: s.Name,
			State: factsWord(s.State, "running", "stopped", "start-pending", "stop-pending"),
			Start: factsWord(s.Start, "auto", "manual", "disabled")}
	}
	for _, c := range f.Certs {
		if !factsThumbShape.MatchString(c.Thumbprint) {
			continue
		}
		na, err := time.Parse(time.RFC3339, c.NotAfter)
		if err != nil {
			continue
		}
		days := int(na.UTC().Sub(n.t) / (24 * time.Hour))
		if na.UTC().Before(n.t) {
			days = -int((n.t.Sub(na.UTC()) + 24*time.Hour - 1) / (24 * time.Hour))
		}
		state := "ok"
		switch {
		case na.UTC().Before(n.t):
			state = "expired"
		case days <= FactsCertSoonDays:
			state = "ends-soon"
		}
		id := strings.ToLower(c.Thumbprint[:8])
		n.certs[id] = FactsCert{ID: id, NotAfter: na.UTC().Format(time.RFC3339), DaysLeft: days, State: state}
	}
	if f.Hotfixes != nil {
		n.hotfixes = map[string]bool{}
		for _, kb := range f.Hotfixes {
			if factsKBShape.MatchString(kb) && len(n.hotfixes) < maxFactHotfixes {
				n.hotfixes[kb] = true
			}
		}
	}
	n.tasks, n.fw, n.dns = normSet(f.ScheduledTasks), normSet(f.Firewall), normSet(f.DNS)
	n.binds, n.pools = normSet(f.IISBindings), normSet(f.IISPools)
	n.changed = normChanges(f.Changes)
	n.platform, n.security = boundPlatformFacts(f.Platform), boundSecurityFacts(f.Security)
	n.host, n.expiry = normHost(f.Host), normExpiry(n.t, f.Expiry)
	for _, u := range f.Unread {
		if factsUnreadShape.MatchString(u) && len(n.unread) < 16 {
			n.unread = append(n.unread, u)
		}
	}
	return n
}

func normSet(s *SetFact) *SetFact {
	if s == nil || s.Count < 0 || !factsHashShape.MatchString(s.Hash) {
		return nil
	}
	return &SetFact{Count: s.Count, Hash: s.Hash}
}

// BuildFactsView reads the facts out of samples (in time order) of one window.
func BuildFactsView(samples []Sample) FactsView {
	out := FactsView{Changes: []FactsChange{}}
	var prev *factsNorm
	// Only FactsMaxChanges changes are kept and the rest are counted, so a flapping service or certificate list cannot grow the answer
	// with the window (SWP-1213-3).
	var all, events []FactsChange
	more := 0
	for i := range samples {
		for _, ch := range eventChanges(samples[i].Events) {
			if len(events) < FactsMaxChanges {
				events = append(events, ch)
			} else {
				more++
			}
		}
		if samples[i].Facts == nil {
			continue
		}
		cur := normFacts(samples[i].T, samples[i].Facts)
		out.Readings++
		if prev != nil {
			carryChanges(&prev.changed, &cur.changed)
			for _, ch := range diffFacts(prev, &cur) {
				if len(all) < FactsMaxChanges {
					all = append(all, ch)
				} else {
					more++
				}
			}
		}
		c := cur
		prev = &c
	}
	all, cut := orderChanges(all, events)
	out.ChangesMore = more + cut
	if all != nil {
		out.Changes = all
	}
	if prev == nil {
		return out
	}
	l := &FactsLatest{T: prev.t, OS: prev.os, IIS: prev.iis, Zone: prev.zone, DotNetRelease: prev.dotnet, PendingReboot: prev.pending,
		SQL: []FactsSQLInstance{}, Services: []FactsService{}, Certificates: []FactsCert{}, Unread: []string{}}
	if prev.hasBoot {
		l.BootTime = prev.boot.Format(time.RFC3339)
	}
	for k, v := range prev.sql {
		l.SQL = append(l.SQL, FactsSQLInstance{Instance: k, Version: v})
	}
	sort.Slice(l.SQL, func(i, j int) bool { return l.SQL[i].Instance < l.SQL[j].Instance })
	for _, s := range prev.services {
		l.Services = append(l.Services, s)
	}
	sort.Slice(l.Services, func(i, j int) bool { return strings.ToLower(l.Services[i].Name) < strings.ToLower(l.Services[j].Name) })
	for _, c := range prev.certs {
		l.Certificates = append(l.Certificates, c)
	}
	sort.Slice(l.Certificates, func(i, j int) bool {
		if l.Certificates[i].NotAfter != l.Certificates[j].NotAfter {
			return l.Certificates[i].NotAfter < l.Certificates[j].NotAfter
		}
		return l.Certificates[i].ID < l.Certificates[j].ID
	})
	if prev.hotfixes != nil {
		l.Hotfixes = boundHotfixes(factsSortedKeys(prev.hotfixes))
	}
	l.ScheduledTasks, l.Firewall, l.DNS = prev.tasks, prev.fw, prev.dns
	l.IISBindings, l.IISPools = prev.binds, prev.pools
	l.Platform, l.Security = prev.platform, prev.security
	l.Unread = append(l.Unread, prev.unread...)
	l.Host, l.Expiry = prev.host, prev.expiry
	l.Apps, l.Software, l.Drivers, l.ServiceStarts = prev.changed.Apps, prev.changed.Software, prev.changed.Drivers, prev.changed.Services
	out.Latest = l
	return out
}

func diffFacts(a, b *factsNorm) []FactsChange {
	var out []FactsChange
	add := func(what, name, from, to string) {
		out = append(out, FactsChange{T: b.t, What: what, Name: name, From: from, To: to})
	}
	if a.hasBoot && b.hasBoot {
		if d := b.boot.Sub(a.boot); d > factsBootJitter || d < -factsBootJitter {
			add("boot-time", "", a.boot.Format(time.RFC3339), b.boot.Format(time.RFC3339))
		}
	}
	if a.pending != b.pending {
		add("pending-reboot", "", factsYesNo(a.pending), factsYesNo(b.pending))
	}
	if a.os != b.os {
		add("os", "", a.os, b.os)
	}
	if a.iis != b.iis {
		add("iis", "", a.iis, b.iis)
	}
	if a.zone != b.zone {
		add("time-zone", "", a.zone, b.zone)
	}
	if a.dotnet != b.dotnet {
		add("dotnet", "", itoaFacts(a.dotnet), itoaFacts(b.dotnet))
	}
	for _, k := range factsSortedKeys(factsUnionKeys(a.sql, b.sql)) {
		if a.sql[k] != b.sql[k] {
			add("sql-version", k, a.sql[k], b.sql[k])
		}
	}
	svcKeys := map[string]bool{}
	for k := range a.services {
		svcKeys[k] = true
	}
	for k := range b.services {
		svcKeys[k] = true
	}
	for _, k := range factsSortedKeys(svcKeys) {
		x, hadA := a.services[k]
		y, hasB := b.services[k]
		switch {
		case !hadA:
			add("service-added", y.Name, "", y.State)
		case !hasB:
			add("service-removed", x.Name, x.State, "")
		default:
			if x.State != y.State {
				add("service-state", y.Name, x.State, y.State)
			}
			if x.Start != y.Start {
				add("service-start", y.Name, x.Start, y.Start)
			}
		}
	}
	certKeys := map[string]bool{}
	for k := range a.certs {
		certKeys[k] = true
	}
	for k := range b.certs {
		certKeys[k] = true
	}
	for _, k := range factsSortedKeys(certKeys) {
		_, hadA := a.certs[k]
		y, hasB := b.certs[k]
		switch {
		case !hadA:
			add("certificate-added", k, "", y.NotAfter)
		case !hasB:
			add("certificate-removed", k, a.certs[k].NotAfter, "")
		}
	}
	// A reading that did not read a value (or an older recorder that never did) is not a change.
	if a.hotfixes != nil && b.hotfixes != nil {
		for _, kb := range factsSortedKeys(b.hotfixes) {
			if !a.hotfixes[kb] {
				add("hotfix-added", kb, "", "installed")
			}
		}
		// A list cut at the cap drops its lowest numbers, so a missing one is not a removal.
		for _, kb := range factsSortedKeys(a.hotfixes) {
			if !b.hotfixes[kb] && !slices.Contains(b.unread, "hotfixes: truncated") {
				add("hotfix-removed", kb, "installed", "")
			}
		}
	}
	set := func(what string, x, y *SetFact) {
		if x != nil && y != nil && *x != *y {
			add(what, "", factsSetText(x), factsSetText(y))
		}
	}
	set("scheduled-tasks", a.tasks, b.tasks)
	set("firewall-rules", a.fw, b.fw)
	set("dns-settings", a.dns, b.dns)
	set("iis-bindings", a.binds, b.binds)
	set("iis-pools", a.pools, b.pools)
	diffHost(add, a.host, b.host, a.unread, b.unread)
	diffExpiry(add, a.expiry, b.expiry, a.unread, b.unread)
	diffPlatform(add, a.platform, b.platform)
	diffSecurity(add, a.security, b.security)
	return append(out, diffChanges(b.t, &a.changed, &b.changed)...)
}

func factsSetText(s *SetFact) string { return strconv.Itoa(s.Count) + " (" + s.Hash + ")" }

func factsUnionKeys(a, b map[string]string) map[string]bool {
	out := map[string]bool{}
	for k := range a {
		out[k] = true
	}
	for k := range b {
		out[k] = true
	}
	return out
}

func factsSortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func factsYesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

func itoaFacts(n int) string {
	if n == 0 {
		return ""
	}
	return strconv.Itoa(n)
}

// PathView is one watched path as the facts read says it (BL-1178). Name is the fixed path of the recorder's own list; a path added in
// the settings is a number only, because it is text of the monitored host.
type PathView struct {
	Name    string     `json:"name"`
	Exists  bool       `json:"exists"`
	Folder  bool       `json:"folder"`
	Bytes   int64      `json:"bytes"`
	ModTime *time.Time `json:"modified,omitempty"`
	// Problem is "unreadable" or "link" when the path could not be looked at, so it is never read as missing.
	Problem string `json:"problem,omitempty"`
	// Title is the everyday name of a fixed path ("Web server error log"), and LogFolder says it is a folder of log files, where
	// the newest file is the one to open. Added says the path was added in the settings: its text is never served.
	Title     string `json:"title,omitempty"`
	LogFolder bool   `json:"logFolder,omitempty"`
	Added     bool   `json:"added,omitempty"`
}

// maxPathViews bounds the list.
const maxPathViews = 64

// BuildPathsView is the newest watched-paths reading of the samples and its time; nil when the window holds none.
func BuildPathsView(samples []Sample) ([]PathView, *time.Time) {
	for i := len(samples) - 1; i >= 0; i-- {
		if samples[i].Paths == nil {
			continue
		}
		fixed := map[string]bool{}
		for _, p := range FixedPaths() {
			fixed[strings.ToLower(p)] = true
		}
		out, added := []PathView{}, 0
		for _, p := range samples[i].Paths.Paths {
			if len(out) == maxPathViews {
				break
			}
			v := PathView{Name: p.Path, Exists: p.Exists, Folder: p.Dir, Bytes: p.Size}
			if !fixed[strings.ToLower(p.Path)] {
				added++
				v.Name = "added path " + strconv.Itoa(added)
				v.Added = true
			} else {
				v.Title, v.LogFolder = FixedPathTitle(p.Path)
			}
			if p.ModT > 0 {
				t := time.Unix(p.ModT, 0).UTC()
				v.ModTime = &t
			}
			switch p.Err {
			case "":
			case "link":
				v.Problem = "link"
			default:
				v.Problem = "unreadable"
			}
			out = append(out, v)
		}
		t := samples[i].T.UTC()
		return out, &t
	}
	return nil, nil
}

// FactsReadGroups names the sample groups the server facts read serves (BuildFactsView and BuildPathsView).
func FactsReadGroups() []string { return []string{"facts", "paths", restartsGroup} }

// restartsGroup holds the restart and install events the what-changed list merges in.
const restartsGroup = "events"
