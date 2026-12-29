package blackbox

import (
	"encoding/binary"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ChangeFacts is batch B, BL-1671 of the server facts: what an incident reader compares to answer "what changed".
// Files of watched applications are told by role, base name, version, commit id and content hash; the folder goes
// through the Scrubber; installed software and drivers are a count and a fingerprint. Restarts, clock steps and
// installs come from the events group; BuildFactsView puts all of it on one time line.
type ChangeFacts struct {
	// Apps is absent until the first pass over the files has finished.
	Apps []AppFile `json:"apps,omitempty"`
	// AppsCut: a cap left files out, so a missing one is not a removal.
	AppsCut  bool               `json:"appsCut,omitempty"`
	Software *SetFact           `json:"software,omitempty"`
	Drivers  *SetFact           `json:"drivers,omitempty"`
	Services []ServiceStartFact `json:"services,omitempty"`
}

// AppFile is one watched file of an application.
type AppFile struct {
	App     string `json:"app"`               // the folder, scrubbed
	Role    string `json:"role"`              // web-config, main-binary or service-binary
	Name    string `json:"name"`              // base name only
	Version string `json:"version,omitempty"` // file version of the version resource
	Commit  string `json:"commit,omitempty"`  // source commit id from the product version text
	Hash    string `json:"hash,omitempty"`    // 16 hex characters; keyed for web.config; empty when over the size cap
	Bytes   int64  `json:"bytes"`
}

// ServiceStartFact is how one stack service starts again after a restart or a crash.
type ServiceStartFact struct {
	Name     string `json:"name"`
	Delayed  bool   `json:"delayed"`
	Recovery string `json:"recovery"` // the first three failure actions, such as "restart,restart,none"; "none" when unset
}

const (
	maxFactApps = 64

	roleWebConfig     = "web-config"
	roleMainBinary    = "main-binary"
	roleServiceBinary = "service-binary"
)

var (
	factsFileShape     = regexp.MustCompile(`^[A-Za-z0-9 ._()+\-]{1,80}$`)
	factsVersionShape  = regexp.MustCompile(`^[0-9]{1,5}(\.[0-9]{1,5}){1,3}$`)
	factsCommitShape   = regexp.MustCompile(`^[0-9a-f]{7,12}$`)
	factsAppShape      = regexp.MustCompile(`^[^\x00-\x1f]{1,128}$`)
	factsRecoveryShape = regexp.MustCompile(`^(none|restart|reboot|command)(,(none|restart|reboot|command)){0,2}$`)
)

// boundChangeFacts caps what the platform returned, so a sample cannot grow large.
func boundChangeFacts(in *ChangeFacts) *ChangeFacts {
	out := *in
	if len(out.Apps) > maxFactApps {
		out.Apps, out.AppsCut = out.Apps[:maxFactApps], true
	}
	if len(out.Services) > maxFactServices {
		out.Services = out.Services[:maxFactServices]
	}
	return &out
}

// normChanges re-checks the block on the way out: the samples may come from another machine.
func normChanges(in *ChangeFacts) ChangeFacts {
	out := ChangeFacts{}
	if in == nil {
		return out
	}
	for _, a := range in.Apps {
		if len(out.Apps) == maxFactApps || !factsAppShape.MatchString(a.App) || !factsFileShape.MatchString(a.Name) ||
			(a.Role != roleWebConfig && a.Role != roleMainBinary && a.Role != roleServiceBinary) {
			continue
		}
		if !factsVersionShape.MatchString(a.Version) {
			a.Version = ""
		}
		if !factsCommitShape.MatchString(a.Commit) {
			a.Commit = ""
		}
		if !factsHashShape.MatchString(a.Hash) {
			a.Hash = ""
		}
		a.Bytes = max(a.Bytes, 0)
		out.Apps = append(out.Apps, a)
	}
	out.AppsCut = in.AppsCut
	out.Software, out.Drivers = normSet(in.Software), normSet(in.Drivers)
	for _, s := range in.Services {
		if len(out.Services) < maxFactServices && factsServiceShape.MatchString(s.Name) && factsRecoveryShape.MatchString(s.Recovery) {
			out.Services = append(out.Services, s)
		}
	}
	return out
}

// carryChanges keeps what the last reading knew where this one did not read it (the file pass may not have finished
// yet after a restart of the recorder), so a change across such a reading is still seen.
func carryChanges(prev, cur *ChangeFacts) {
	if cur.Apps == nil {
		cur.Apps, cur.AppsCut = prev.Apps, prev.AppsCut
	}
	if cur.Software == nil {
		cur.Software = prev.Software
	}
	if cur.Drivers == nil {
		cur.Drivers = prev.Drivers
	}
	if cur.Services == nil {
		cur.Services = prev.Services
	}
}

// appFileText is how a changed file is said: version and commit when it has them, then the start of the hash.
func appFileText(a AppFile) string {
	parts := []string{}
	if a.Version != "" {
		parts = append(parts, a.Version)
	}
	if a.Commit != "" {
		parts = append(parts, "commit "+a.Commit)
	}
	if a.Hash != "" {
		parts = append(parts, "("+a.Hash[:8]+")")
	} else {
		parts = append(parts, "("+strconv.FormatInt(a.Bytes, 10)+" bytes)")
	}
	return strings.Join(parts, " ")
}

func diffChanges(at time.Time, a, b *ChangeFacts) []FactsChange {
	var out []FactsChange
	if a.Apps != nil && b.Apps != nil {
		key := func(f AppFile) string { return f.App + "\x00" + f.Role + "\x00" + strings.ToLower(f.Name) }
		old, apps := map[string]AppFile{}, map[string]bool{}
		for _, f := range a.Apps {
			old[key(f)], apps[f.App] = f, true
		}
		seen := map[string]bool{}
		add := func(f AppFile, from, to string) {
			what := "deploy"
			if f.Role == roleWebConfig {
				what = "web-config"
			}
			out = append(out, FactsChange{T: at, What: what, App: f.App, Name: f.Name, From: from, To: to})
		}
		for _, f := range b.Apps {
			seen[key(f)] = true
			x, had := old[key(f)]
			switch {
			case had && appFileText(x) != appFileText(f):
				add(f, appFileText(x), appFileText(f))
			case !had && (apps[f.App] && !a.AppsCut || !apps[f.App] && !a.AppsCut && !b.AppsCut):
				add(f, "", appFileText(f))
			}
		}
		if !b.AppsCut {
			for _, f := range a.Apps {
				if !seen[key(f)] {
					add(f, appFileText(f), "")
				}
			}
		}
	}
	set := func(what string, x, y *SetFact) {
		if x != nil && y != nil && *x != *y {
			out = append(out, FactsChange{T: at, What: what, From: factsSetText(x), To: factsSetText(y)})
		}
	}
	set("installed-software", a.Software, b.Software)
	set("drivers", a.Drivers, b.Drivers)
	old := map[string]ServiceStartFact{}
	for _, s := range a.Services {
		old[strings.ToLower(s.Name)] = s
	}
	for _, s := range b.Services {
		x, had := old[strings.ToLower(s.Name)]
		if !had {
			continue
		}
		if x.Delayed != s.Delayed {
			out = append(out, FactsChange{T: at, What: "service-delayed-start", Name: s.Name, From: factsYesNo(x.Delayed), To: factsYesNo(s.Delayed)})
		}
		if x.Recovery != s.Recovery {
			out = append(out, FactsChange{T: at, What: "service-recovery", Name: s.Name, From: x.Recovery, To: s.Recovery})
		}
	}
	return out
}

// eventChanges are the changes the events group saw: each with the time of the last event of its row.
func eventChanges(e *EventsGroup) []FactsChange {
	if e == nil {
		return nil
	}
	var out []FactsChange
	for _, x := range e.Events {
		what, to := "", ""
		switch {
		case x.Provider == provUser32 && x.EventID == 1074:
			what, to = "restart-requested", shutdownReasonText(x.Reason)
		case x.Provider == provKernelPower && x.EventID == 41, x.Provider == provEventLog && x.EventID == 6008:
			what = "restart-unexpected"
		case x.Provider == provKernelGeneral && x.EventID == 1:
			what = "clock-step"
		case x.Provider == provMsi && (x.EventID == 1033 || x.EventID == 11707):
			what = "software-installed"
		case x.Provider == provMsi && (x.EventID == 1034 || x.EventID == 11724):
			what = "software-removed"
		case x.Provider == provMsi && x.EventID == 1036:
			what = "software-updated"
		case x.Provider == provSCM && x.EventID == 7045:
			what = "service-installed"
		default:
			continue
		}
		if x.Count > 1 {
			to = strings.TrimSpace(to + " x" + strconv.FormatUint(uint64(x.Count), 10))
		}
		out = append(out, FactsChange{T: x.T.UTC(), What: what, To: to})
	}
	return out
}

// shutdownReasonText says a User32 1074 reason code: whether it was planned, and the code itself. 0 is not read.
func shutdownReasonText(code uint32) string {
	if code == 0 {
		return ""
	}
	word := "unplanned"
	if code&0x80000000 != 0 {
		word = "planned"
	}
	return fmt.Sprintf("%s 0x%08x", word, code)
}

// changeKind is the group of a change: deploy, patch, install, config, service, task, restart or clock-step.
func changeKind(what string) string {
	switch {
	case what == "deploy":
		return "deploy"
	case strings.HasPrefix(what, "restart-") || what == "boot-time":
		return "restart"
	case what == "clock-step":
		return "clock-step"
	case strings.HasPrefix(what, "hotfix-") || slices.Contains([]string{"pending-reboot", "os", "sql-version"}, what):
		return "patch"
	case strings.HasPrefix(what, "software-") || slices.Contains([]string{"installed-software", "drivers", "iis", "dotnet"}, what):
		return "install"
	case strings.HasPrefix(what, "service-"):
		return "service"
	case what == "scheduled-tasks":
		return "task"
	}
	return "config"
}

// orderChanges puts the two sources on one time line and keeps the first FactsMaxChanges; it returns how many it left out.
func orderChanges(facts, events []FactsChange) ([]FactsChange, int) {
	all := append(facts, events...)
	sort.SliceStable(all, func(i, j int) bool { return all[i].T.Before(all[j].T) })
	more := 0
	if len(all) > FactsMaxChanges {
		more, all = len(all)-FactsMaxChanges, all[:FactsMaxChanges]
	}
	for i := range all {
		all[i].Kind = changeKind(all[i].What)
	}
	return all, more
}

// recoveryWords reads the registry's FailureActions value: reset period, two pointers, the count, a pointer, then one
// (type, delay) pair for each action.
func recoveryWords(b []byte) string {
	if len(b) < 20 {
		return "none"
	}
	n := int(min(binary.LittleEndian.Uint32(b[12:]), 3))
	words := []string{}
	for i := 0; i < n && 20+8*i+8 <= len(b); i++ {
		w := "none"
		switch binary.LittleEndian.Uint32(b[20+8*i:]) {
		case 1:
			w = "restart"
		case 2:
			w = "reboot"
		case 3:
			w = "command"
		}
		words = append(words, w)
	}
	if len(words) == 0 {
		return "none"
	}
	return strings.Join(words, ",")
}
