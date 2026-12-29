package bbsource

import (
	"encoding/json"
	"sort"
	"strings"
	"time"

	"api-audit-explorer/internal/clock"
	"api-audit-explorer/internal/evidence"
	"api-audit-explorer/internal/importer"
	"api-audit-explorer/internal/importer/wincsv"
)

// The counters the owner added by path (group "extraCounters") and the hourly server facts (group "facts") of a sample
// (BL-700). Both are numbers only: no name a server gave reaches an event.
//
// An extra counter is filed under "Blackbox Extra <object>", so it can never mix into the lane of a built-in figure. Only
// an object and counter on the case export's fixed list is taken (a custom category can carry a client name), and an
// instance other than the total is the case's keyed label of it, as a watched program is (programs.go).
//
// Of the facts, only counts, flags and a number of days are taken: no OS or SQL version text, service name, certificate
// subject, adapter name or zone.

const (
	// ObjectFacts holds the numbers of the server facts.
	ObjectFacts = "Blackbox Server Facts"

	pseudoKindInstance = "instance"

	idxExtra         = 1 << 26 // their own bases, above idxIISSite (iislog.go)
	idxFacts         = 1 << 27
	maxExtraReadings = 50 // the recorder's own cap on configured paths
)

// GapExtraUnlisted says why some extra counters are left out.
const GapExtraUnlisted = "An extra counter the Blackbox was set to record is shown only when its object and counter are on Unravis's fixed list of Windows counters; " +
	"the others are left out, so no name from the server reaches the case."

// extraPath splits \Object\Counter or \Object(Instance)\Counter.
func extraPath(p string) (object, instance, counter string, ok bool) {
	p, ok = strings.CutPrefix(p, `\`)
	i := strings.LastIndex(p, `\`)
	if !ok || i <= 0 || i == len(p)-1 {
		return "", "", "", false
	}
	object, counter = p[:i], p[i+1:]
	if o, rest, has := strings.Cut(object, "("); has {
		inst, closed := strings.CutSuffix(rest, ")")
		if !closed || o == "" || inst == "" {
			return "", "", "", false
		}
		object, instance = o, inst
	}
	return object, instance, counter, !strings.Contains(object, `\`)
}

// instanceLabel is the name-free form of an extra counter's instance, or "" when it cannot be made.
func instanceLabel(name string, pseudonymize func(kind, value string) string) string {
	switch {
	case name == "" || name == "_Total" || name == "__Total__":
		return name
	case pseudonymize == nil:
		return ""
	}
	hex, ok := strings.CutPrefix(pseudonymize(pseudoKindInstance, name), pseudoKindInstance+"-")
	if !ok || !programHex.MatchString(hex) {
		return ""
	}
	return pseudoKindInstance + "-" + hex
}

// extraEvents makes the counter events of the owner's extra counters of one sample.
func extraEvents(raw json.RawMessage, t time.Time, no int64, opts importer.Options, host string, nt *notes) (evs []evidence.Event, bad bool) {
	var g struct {
		Values map[string]json.RawMessage `json:"values"`
	}
	if json.Unmarshal(raw, &g) != nil {
		nt.damaged = true
		return nil, false
	}
	paths := make([]string, 0, len(g.Values))
	for p := range g.Values {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	if len(paths) > maxExtraReadings {
		paths, nt.cut = paths[:maxExtraReadings], true
	}
	for i, p := range paths {
		object, instance, counter, ok := extraPath(p)
		if ok {
			object, counter, ok = evidence.ListedCounter(object, counter)
		}
		label := ""
		if ok && instance != "" {
			label = instanceLabel(instance, opts.Pseudonymize)
			ok = label != ""
		}
		if !ok {
			nt.extraUnlisted = true
			continue
		}
		var v *float64
		if json.Unmarshal(g.Values[p], &v) != nil || v == nil || !validNumber(*v) {
			bad = true
			continue
		}
		attrs := map[string]string{"object": evidence.ExtraObjectPrefix + object, "counter": counter}
		if label != "" {
			attrs["instance"] = label
		}
		evs = append(evs, figureEvent(opts, no, idxExtra+i, host, t, *v, "", attrs))
	}
	return evs, bad
}

func figureEvent(opts importer.Options, no int64, ordinal int, host string, t time.Time, v float64, unit string, attrs map[string]string) evidence.Event {
	e := wincsv.NewEvent(opts, Name, no, ordinal)
	e.Kind, e.Host, e.Start, e.End = KindCounter, host, t, t
	e.Value, e.Unit, e.TZRule, e.Attrs = &v, unit, clock.RuleUTCField, attrs
	return e
}

// factEvents makes the counter events of the server facts of one sample. A question the recorder could not answer has no
// event, never a 0.
func factEvents(raw json.RawMessage, t time.Time, no int64, opts importer.Options, host string, nt *notes) []evidence.Event {
	type set struct {
		Count *int `json:"count"`
	}
	var f struct {
		PendingReboot bool `json:"pendingReboot"`
		Services      []struct {
			State string `json:"state"`
		} `json:"services"`
		Certs []struct {
			NotAfter string `json:"notAfter"`
		} `json:"certs"`
		Hotfixes       []string `json:"hotfixes"`
		ScheduledTasks *set     `json:"scheduledTasks"`
		Firewall       *set     `json:"firewall"`
		DNS            *set     `json:"dns"`
		IISBindings    *set     `json:"iisBindings"`
		IISPools       *set     `json:"iisPools"`
		Unread         []string `json:"unread"`
	}
	if json.Unmarshal(raw, &f) != nil {
		nt.damaged = true
		return nil
	}
	unread := map[string]bool{}
	for _, u := range f.Unread {
		unread[u] = true
	}
	var evs []evidence.Event
	// Each figure has its own slot, so an absent one never renames the next.
	put := func(slot int, counter, unit string, v int) {
		if v >= 0 {
			evs = append(evs, figureEvent(opts, no, idxFacts+slot, host, t, float64(v), unit,
				map[string]string{"object": ObjectFacts, "counter": counter}))
		}
	}
	reboot := 0
	if f.PendingReboot {
		reboot = 1
	}
	put(0, "Pending Restart", "count", reboot)
	if len(f.Services) > 0 && !unread["services"] {
		running, stopped := 0, 0
		for _, s := range f.Services {
			switch s.State {
			case "running":
				running++
			case "stopped":
				stopped++
			}
		}
		put(1, "Services Running", "count", running)
		put(2, "Services Stopped", "count", stopped)
	}
	if len(f.Certs) > 0 && !unread["certs"] {
		expired, soonest := 0, -1
		for _, c := range f.Certs {
			end, err := time.Parse(time.RFC3339, c.NotAfter)
			switch {
			case err != nil:
			case !end.After(t):
				expired++
			default:
				if days := int(end.Sub(t) / (24 * time.Hour)); soonest < 0 || days < soonest {
					soonest = days
				}
			}
		}
		put(3, "Certificates Expired", "count", expired)
		put(4, "Days To Next Certificate End", "days", soonest)
	}
	if f.Hotfixes != nil && !unread["hotfixes"] {
		put(5, "Installed Updates", "count", len(f.Hotfixes))
	}
	for i, s := range []struct {
		counter string
		s       *set
	}{{"Scheduled Tasks", f.ScheduledTasks}, {"Firewall Rules", f.Firewall}, {"DNS Servers", f.DNS},
		{"IIS Site Bindings", f.IISBindings}, {"IIS Application Pools", f.IISPools}} {
		if s.s != nil && s.s.Count != nil {
			put(6+i, s.counter, "count", *s.s.Count)
		}
	}
	return evs
}
