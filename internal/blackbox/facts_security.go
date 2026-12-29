package blackbox

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"api-audit-explorer/internal/blackbox/state"
)

// SecurityFacts is batch E, BL-1674 of the server facts. A security product or filter driver name shows an attacker
// what defends the server, so no name is ever recorded: a driver is a class and a placeholder that stays the same on
// one installation, a service is its role. The names can be read only on the server itself
// ("unravis-blackbox security-names"), so no recording, export, bundle or pull holds them.
type SecurityFacts struct {
	BuiltInAV *BuiltInAV        `json:"builtInAv,omitempty"`
	Services  []SecurityService `json:"services,omitempty"`
	Filters   []SecurityFilter  `json:"filters,omitempty"`
	// Events is the last 24 hours of code integrity blocks.
	Events []EventTally `json:"events,omitempty"`
}

// BuiltInAV is the antivirus that comes with Windows, as its settings in the registry say.
type BuiltInAV struct {
	Realtime         string   `json:"realtime,omitempty"` // on, off
	Tamper           string   `json:"tamper,omitempty"`   // on, off
	SignatureVersion string   `json:"signatureVersion,omitempty"`
	SignatureDate    string   `json:"signatureDate,omitempty"`
	Exclusions       *SetFact `json:"exclusions,omitempty"` // count and fingerprint, no path
}

// SecurityService is one security service by role.
type SecurityService struct {
	Role  string `json:"role"` // antivirus, antivirus-network, detection-response, firewall, security-center
	State string `json:"state"`
	Start string `json:"start"`
}

// SecurityFilter is one file system filter driver by class and placeholder.
type SecurityFilter struct {
	ID     string `json:"id"` // "filter-1a2b3c4d"
	Class  string `json:"class"`
	Loaded bool   `json:"loaded"`
}

const (
	maxSecurityFilters  = 32
	maxSecurityServices = 8
)

// securityServices are the Windows security services by their fixed names and the role that is recorded instead.
var securityServices = []struct{ name, role string }{
	{"WinDefend", "antivirus"},
	{"WdNisSvc", "antivirus-network"},
	{"Sense", "detection-response"},
	{"MpsSvc", "firewall"},
	{"wscsvc", "security-center"},
}

// rawFilter is a filter driver as the machine names it. It never leaves the machine.
type rawFilter struct {
	Name, Group, Altitude string
	Loaded                bool
}

// filterClass is the class of a minifilter, from its altitude range (Microsoft's allocated ranges) or its load order group.
func filterClass(group, altitude string) string {
	whole, _, _ := strings.Cut(altitude, ".")
	a, _ := strconv.Atoi(whole)
	g := strings.ToLower(group)
	switch {
	case a >= 320000 && a < 330000 || strings.HasSuffix(g, "anti-virus"):
		return "anti-virus"
	case a >= 360000 && a < 390000 || strings.HasSuffix(g, "activity monitor"):
		return "activity-monitor"
	case a >= 260000 && a < 270000 || strings.HasSuffix(g, "content screener"):
		return "content-screener"
	case a >= 140000 && a < 150000 || strings.HasSuffix(g, "encryption"):
		return "encryption"
	case a >= 280000 && a < 290000 || strings.HasSuffix(g, "continuous backup"):
		return "backup"
	case a >= 300000 && a < 310000 || strings.HasSuffix(g, "replication"):
		return "replication"
	}
	return "other"
}

// filterID is the placeholder of a driver name: a keyed hash, so a known name cannot be guessed from it without the key.
func filterID(key []byte, name string) string {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(strings.ToLower(name)))
	return "filter-" + hex.EncodeToString(m.Sum(nil)[:4])
}

// maskFilters replaces every name with its placeholder, security classes first so a cut never loses them. Without a key
// the placeholders are numbers: a name is never hashed unkeyed.
func maskFilters(key []byte, raw []rawFilter) []SecurityFilter {
	rank := []string{"anti-virus", "activity-monitor", "content-screener", "encryption", "backup", "replication", "other"}
	sorted := slices.Clone(raw)
	sort.Slice(sorted, func(i, j int) bool {
		x, y := sorted[i], sorted[j]
		if a, b := slices.Index(rank, filterClass(x.Group, x.Altitude)), slices.Index(rank, filterClass(y.Group, y.Altitude)); a != b {
			return a < b
		}
		return strings.ToLower(x.Name) < strings.ToLower(y.Name)
	})
	var out []SecurityFilter
	for i, r := range sorted {
		if i == maxSecurityFilters {
			break
		}
		id := "filter-n" + strconv.Itoa(i+1)
		if len(key) > 0 {
			id = filterID(key, r.Name)
		}
		out = append(out, SecurityFilter{ID: id, Class: filterClass(r.Group, r.Altitude), Loaded: r.Loaded})
	}
	return out
}

var (
	filterIDShape        = regexp.MustCompile(`^filter-([0-9a-f]{8}|n[0-9]{1,2})$`)
	signatureShape       = regexp.MustCompile(`^[0-9]{1,6}(\.[0-9]{1,6}){1,3}$`)
	securityClassWords   = []string{"anti-virus", "activity-monitor", "content-screener", "encryption", "backup", "replication", "other"}
	securityStateWords   = []string{"running", "stopped", "start-pending", "stop-pending", "other"}
	securityStartWords   = []string{"auto", "manual", string(state.StateDisabled), "other"}
	securityRoleWords    = []string{"antivirus", "antivirus-network", "detection-response", "firewall", "security-center"}
	securityOnOffAllowed = []string{"on", "off"}
)

// boundSecurityFacts caps what the platform returned and keeps only closed words and fixed shapes, so no name can pass
// even from a recording another machine wrote. It serves both the recorder and the reader.
func boundSecurityFacts(in *SecurityFacts) *SecurityFacts {
	if in == nil {
		return nil
	}
	out := &SecurityFacts{Events: boundTallies(in.Events)}
	if a := in.BuiltInAV; a != nil {
		c := &BuiltInAV{Realtime: oneOf(a.Realtime, securityOnOffAllowed), Tamper: oneOf(a.Tamper, securityOnOffAllowed), Exclusions: normSet(a.Exclusions)}
		if signatureShape.MatchString(a.SignatureVersion) {
			c.SignatureVersion = a.SignatureVersion
		}
		if _, err := time.Parse(time.RFC3339, a.SignatureDate); err == nil {
			c.SignatureDate = a.SignatureDate
		}
		out.BuiltInAV = c
	}
	for _, s := range in.Services {
		if len(out.Services) < maxSecurityServices && oneOf(s.Role, securityRoleWords) != "" {
			out.Services = append(out.Services, SecurityService{Role: s.Role, State: oneOf(s.State, securityStateWords), Start: oneOf(s.Start, securityStartWords)})
		}
	}
	for _, f := range in.Filters {
		if len(out.Filters) < maxSecurityFilters && filterIDShape.MatchString(f.ID) && oneOf(f.Class, securityClassWords) != "" {
			out.Filters = append(out.Filters, f)
		}
	}
	return out
}

// diffSecurity adds the security differences between two readings. A value that was not read is not a change.
func diffSecurity(add func(what, name, from, to string), a, b *SecurityFacts) {
	if a == nil || b == nil {
		return
	}
	differ := func(what, name, x, y string) {
		if x != y && x != "" && y != "" {
			add(what, name, x, y)
		}
	}
	if x, y := a.BuiltInAV, b.BuiltInAV; x != nil && y != nil {
		differ("av-realtime", "", x.Realtime, y.Realtime)
		differ("av-tamper", "", x.Tamper, y.Tamper)
		differ("av-signatures", "", x.SignatureVersion, y.SignatureVersion)
		if x.Exclusions != nil && y.Exclusions != nil && *x.Exclusions != *y.Exclusions {
			add("av-exclusions", "", factsSetText(x.Exclusions), factsSetText(y.Exclusions))
		}
	}
	roles := map[string]SecurityService{}
	for _, s := range a.Services {
		roles[s.Role] = s
	}
	for _, s := range b.Services {
		differ("security-service-state", s.Role, roles[s.Role].State, s.State)
		differ("security-service-start", s.Role, roles[s.Role].Start, s.Start)
	}
	// Numbered placeholders (no key) move when a driver is added, and an empty list may be a failed read: neither is compared.
	if len(a.Filters) > 0 && len(b.Filters) > 0 && len(a.Filters[0].ID) == len("filter-00000000") && len(b.Filters[0].ID) == len("filter-00000000") {
		old := map[string]SecurityFilter{}
		for _, f := range a.Filters {
			old[f.ID] = f
		}
		for _, f := range b.Filters {
			x, had := old[f.ID]
			switch {
			case !had:
				add("filter-added", f.ID, "", f.Class)
			case x.Loaded != f.Loaded:
				add("filter-loaded", f.ID, factsYesNo(x.Loaded), factsYesNo(f.Loaded))
			}
			delete(old, f.ID)
		}
		for _, f := range a.Filters {
			if _, gone := old[f.ID]; gone {
				add("filter-removed", f.ID, f.Class, "")
			}
		}
	}
	diffTallies(add, "code-integrity-block", a.Events, b.Events)
}

// SecurityName is one placeholder with the name it stands for. It is read on the server itself and never recorded.
type SecurityName struct {
	ID     string
	Class  string
	Name   string
	Loaded bool
}

// keyedSetFact is setFact over keyed hashes: a short list, such as antivirus exclusion paths, cannot be guessed from it.
func keyedSetFact(key []byte, entries []string) *SetFact {
	keyed := make([]string, len(entries))
	for i, e := range entries {
		m := hmac.New(sha256.New, key)
		m.Write([]byte(e))
		keyed[i] = hex.EncodeToString(m.Sum(nil))
	}
	return setFact(keyed)
}
