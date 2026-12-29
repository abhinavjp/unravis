package blackbox

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"
)

// B7: server facts, once an hour. Versions, the services of the stack and their state, certificate end dates, the time
// zone and whether Windows waits for a restart. These are the "what is this server" figures a timeline case needs next
// to the counters, and they answer the first questions of a call ("which SQL build? did the certificate run out?").
//
// Only fixed, read-only questions are asked: a registry value, the service list, the computer's certificate store.
// Never a password, a private key, an account name, a file's content or a connection string.

func init() { RegisterGroup("facts", true, newFactsGroup) }

// Bounds: a server with an odd number of services or certificates must not make a sample large.
const (
	maxFactServices = 64
	maxFactCerts    = 200
	maxFactText     = 128
	maxFactLinks    = 8
	maxFactHotfixes = 200
)

// ServiceFact is one service of the stack.
type ServiceFact struct {
	Name  string `json:"name"`
	State string `json:"state"` // running, stopped, start-pending, stop-pending, other
	Start string `json:"start"` // auto, manual, disabled, other
}

// CertFact is one certificate of the computer store: who it is for, which one it is, and when it ends.
type CertFact struct {
	Subject    string `json:"subject"`
	Thumbprint string `json:"thumbprint"`
	NotAfter   string `json:"notAfter"` // RFC 3339, UTC
}

// LinkFact is the speed of one connected network adapter, in megabits per second.
type LinkFact struct {
	Name string `json:"name"`
	Mbps int64  `json:"mbps"`
}

// FactsGroup is the sample block of the server facts.
type FactsGroup struct {
	OS            string            `json:"os,omitempty"`            // "Windows Server 2019 Standard 17763.5936"
	DotNetRelease int               `json:"dotNetRelease,omitempty"` // .NET Framework 4.x release number
	IIS           string            `json:"iis,omitempty"`           // "10.0"
	SQL           map[string]string `json:"sql,omitempty"`           // instance name -> "16.0.1000.6 Enterprise Edition"
	TimeZone      string            `json:"timeZone,omitempty"`      // Windows zone key, such as "GMT Standard Time"
	PendingReboot bool              `json:"pendingReboot,omitempty"`
	BootTime      string            `json:"bootTime,omitempty"` // last boot, RFC 3339, UTC
	LinkMbps      []LinkFact        `json:"links,omitempty"`    // connected physical adapters, by name
	Services      []ServiceFact     `json:"services,omitempty"`
	Certs         []CertFact        `json:"certs,omitempty"`
	// Hotfixes are the installed update packages that are named by a KB number, highest number first. A monthly
	// cumulative update has no KB in its package name; it shows as a change of the build in OS. Not omitempty: an
	// empty list is "none", a missing one is "not read".
	Hotfixes []string `json:"hotfixes"`
	// ScheduledTasks, Firewall and DNS are a count and a fingerprint, so a change shows and no name, rule or address
	// is kept (BL-801). The DNS count is of configured name servers; answers are not looked up.
	ScheduledTasks *SetFact `json:"scheduledTasks,omitempty"`
	Firewall       *SetFact `json:"firewall,omitempty"`
	DNS            *SetFact `json:"dns,omitempty"`
	// IISBindings and IISPools are the site bindings and application pool settings as a count and a fingerprint
	// (BL-798). Absent when IIS is not installed.
	IISBindings *SetFact `json:"iisBindings,omitempty"`
	IISPools    *SetFact `json:"iisPools,omitempty"`
	// The five diagnostic batches (BL-1670 to BL-1674). Each block is filled by its own file, facts_<name>.go, and is
	// absent when nothing in it was read.
	Host     *HostFacts     `json:"host,omitempty"`     // batch A: processor, memory, licence, time source, listeners, hosts and proxy flags
	Changes  *ChangeFacts   `json:"changes,omitempty"`  // batch B: what changed (deploys, installs, restarts)
	Expiry   *ExpiryFacts   `json:"expiry,omitempty"`   // batch C: certificates, secrets and headroom
	Platform *PlatformFacts `json:"platform,omitempty"` // batch D: virtual machine, cloud and container limits
	Security *SecurityFacts `json:"security,omitempty"` // batch E: security software and filter drivers
	// Unread names the questions that could not be answered (access denied, not present), so a gap is visible.
	Unread []string `json:"unread,omitempty"`
}

// SetFact is how many entries a set of settings has and a fingerprint of all of them.
type SetFact struct {
	Count int    `json:"count"`
	Hash  string `json:"hash"` // 16 hex characters
}

// setFact fingerprints a set of entries. The order the machine lists them in does not matter.
// rollupLocation is the folder name a monthly update was installed from; its packages have no KB number in their own names.
var rollupLocation = regexp.MustCompile(`Windows[0-9.]+-(KB\d{6,8})-`)

// rollupKB is the KB of a Package_for_RollupFix or Package_for_DotNetRollup entry, read from its InstallLocation; "" for
// any other package (hundreds of component packages carry the same folder).
func rollupKB(key, location string) string {
	if !strings.HasPrefix(key, "Package_for_RollupFix~") && !strings.HasPrefix(key, "Package_for_DotNetRollup") {
		return ""
	}
	m := rollupLocation.FindStringSubmatch(location)
	if m == nil {
		return ""
	}
	return m[1]
}

func setFact(entries []string) *SetFact {
	sorted := append([]string(nil), entries...)
	sort.Strings(sorted)
	h := sha256.New()
	for _, e := range sorted {
		h.Write([]byte(e))
		h.Write([]byte{0})
	}
	return &SetFact{Count: len(sorted), Hash: hex.EncodeToString(h.Sum(nil)[:8])}
}

// factsPlatform reads the facts from the machine. Windows reads the registry, the service list and the certificate
// store; elsewhere it answers nothing. It is a variable so tests run without Windows.
var factsPlatform = readFactsPlatform

// factsSettings is the recorder's settings, for the readers that need the watched targets.
var factsSettings atomic.Pointer[Config]

type factsGroup struct {
	read    func() *FactsGroup
	targets func() []ResolvedTarget // the watched programs; nil when none are selected
}

func newFactsGroup(d GroupDeps) (Group, error) {
	if !factsSupported {
		return nil, errNotApplicable
	}
	cfg := d.Config
	factsSettings.Store(&cfg)
	return &factsGroup{read: factsPlatform, targets: d.Targets}, nil
}

func (g *factsGroup) Name() string   { return "facts" }
func (g *factsGroup) Optional() bool { return true }

func (g *factsGroup) Collect(time.Time, float64) (any, error) {
	f := g.read()
	if f == nil {
		return nil, errGroupUnavailable
	}
	if f.Platform != nil && g.targets != nil {
		factsWatchedLimits(f.Platform, g.targets())
	}
	return boundFacts(f), nil
}

// boundFacts sorts, deduplicates and caps what the platform returned.
func boundFacts(f *FactsGroup) *FactsGroup {
	out := *f
	boundBatchFacts(&out)
	out.OS = clip(out.OS)
	out.IIS = clip(out.IIS)
	out.TimeZone = clip(out.TimeZone)
	if len(f.SQL) > 0 {
		out.SQL = map[string]string{}
		keys := make([]string, 0, len(f.SQL))
		for k := range f.SQL {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for i, k := range keys {
			if i >= 16 {
				break
			}
			out.SQL[clip(k)] = clip(f.SQL[k])
		}
	}
	out.BootTime = clip(out.BootTime)
	out.LinkMbps = boundLinks(f.LinkMbps)
	out.Services = nil
	seen := map[string]bool{}
	for _, s := range f.Services {
		k := strings.ToLower(s.Name)
		if seen[k] || len(out.Services) >= maxFactServices {
			continue
		}
		seen[k] = true
		out.Services = append(out.Services, ServiceFact{Name: clip(s.Name), State: clip(s.State), Start: clip(s.Start)})
	}
	sort.Slice(out.Services, func(i, j int) bool { return out.Services[i].Name < out.Services[j].Name })
	out.Certs = nil
	seenC := map[string]bool{}
	for _, c := range f.Certs {
		if seenC[c.Thumbprint] {
			continue
		}
		seenC[c.Thumbprint] = true
		out.Certs = append(out.Certs, CertFact{Subject: clip(c.Subject), Thumbprint: clip(c.Thumbprint), NotAfter: c.NotAfter})
	}
	// The soonest end date first: that is the one worth looking at. The cut comes AFTER the sort, so a store with
	// more than the cap never loses the certificates that are about to end.
	sort.Slice(out.Certs, func(i, j int) bool { return out.Certs[i].NotAfter < out.Certs[j].NotAfter })
	unread := append([]string(nil), f.Unread...)
	out.Hotfixes = boundHotfixes(f.Hotfixes)
	if len(f.Hotfixes) > maxFactHotfixes {
		unread = append(unread, "hotfixes: truncated")
	}
	if len(out.Certs) > maxFactCerts {
		out.Certs = out.Certs[:maxFactCerts]
		unread = append(unread, "certs: truncated")
	}
	if len(f.Services) > maxFactServices {
		unread = append(unread, "services: truncated")
	}
	out.Unread = nil
	for _, u := range unread {
		if len(out.Unread) < 16 {
			out.Unread = append(out.Unread, clip(u))
		}
	}
	return &out
}

// boundHotfixes drops repeats and keeps the highest KB numbers, newest first. nil stays nil: not read is not "none".
func boundHotfixes(in []string) []string {
	if in == nil {
		return nil
	}
	out := append([]string{}, in...)
	sort.Slice(out, func(i, j int) bool {
		if len(out[i]) != len(out[j]) {
			return len(out[i]) > len(out[j])
		}
		return out[i] > out[j]
	})
	out = slices.Compact(out)
	if len(out) > maxFactHotfixes {
		out = out[:maxFactHotfixes]
	}
	return out
}

// boundLinks sorts by name first and cuts after, so the cut is the same on every read.
func boundLinks(in []LinkFact) []LinkFact {
	var out []LinkFact
	for _, l := range in {
		if l.Mbps > 0 {
			out = append(out, LinkFact{Name: clip(l.Name), Mbps: l.Mbps})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	if len(out) > maxFactLinks {
		out = out[:maxFactLinks]
	}
	return out
}

func clip(s string) string {
	if len(s) > maxFactText {
		// Cut on a character boundary: half a character would be written as a replacement character.
		cut := maxFactText
		for cut > 0 && !utf8.RuneStart(s[cut]) {
			cut--
		}
		s = s[:cut]
	}
	return strings.Map(func(r rune) rune {
		if r < 0x20 {
			return -1
		}
		return r
	}, s)
}

// factServiceWanted says whether a service belongs to the stack the Blackbox reports on. The list is fixed in code.
func factServiceWanted(name string) bool {
	n := strings.ToLower(name)
	switch n {
	case "w3svc", "was", "mssqlserver", "sqlserveragent", "sqlbrowser", "redis", "mongodb", "salt-minion", "unravisblackbox", "unravisblackboxsql", "msdtc":
		return true
	}
	return strings.HasPrefix(n, "mssql$") || strings.HasPrefix(n, "sqlagent$") || strings.HasPrefix(n, "redis")
}
