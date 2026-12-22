package blackbox

import (
	"slices"
	"strings"
	"time"
)

// This file is the pure part of the Windows services recorder (BL-1008): the "services" block of a sample, the rules
// that turn successive readings into a state, a change time and a restart count, the default watch list, the
// safe-name rule and the 16-row cap. Nothing here talks to Windows; the group that reads the service manager feeds
// the tracker with serviceReading values, which can hold a short name and numbers only. A service's binary path,
// command line, account, SID, display name, description, start type and dependencies have no field to land in.

// Service states: Microsoft's own numbers (SERVICE_STATUS.dwCurrentState), plus 0 for a service that was seen earlier in
// this run and is no longer installed.
const (
	ServiceNotInstalled    uint8 = 0
	ServiceStopped         uint8 = 1
	ServiceStartPending    uint8 = 2
	ServiceStopPending     uint8 = 3
	ServiceRunning         uint8 = 4
	ServiceContinuePending uint8 = 5
	ServicePausePending    uint8 = 6
	ServicePaused          uint8 = 7
)

// Limits of the services block and of the owner's list.
const (
	// maxServiceRows is how many services one round records (REQ-003).
	maxServiceRows = 16
	// maxServiceLeftOut is how many left-out names the block lists (REQ-023).
	maxServiceLeftOut = 16
	// maxServiceWatch is how many names the owner may add, and how many not-found names the block lists (REQ-022).
	maxServiceWatch = 8
	// maxServiceNameLen is the longest service name that is ever written.
	maxServiceNameLen = 64
)

// ServicesGroup is the "services" block of a sample: one row per watched service that exists on the host, and the short
// name lists that say what is not in the rows. A round with nothing to say writes no block, never an empty one.
type ServicesGroup struct {
	Items []ServiceRow `json:"items,omitempty"`
	// Unreadable names the services that could not be read this round (access denied, service manager error). They have
	// no row: a service that was not read is never written as stopped or not installed.
	Unreadable []string `json:"unreadable,omitempty"`
	// NotFound names the owner-added services not found on this host in this run (at most 8). Default names that are not
	// installed are not listed.
	NotFound []string `json:"notFound,omitempty"`
	// LeftOut names up to 16 services that matched but were not recorded because of the 16-row cap; a name that fails the
	// safe-name rule is never named here, it only sets Truncated.
	LeftOut []string `json:"leftOut,omitempty"`
	// Truncated says more services matched than one round records.
	Truncated bool `json:"truncated,omitempty"`
}

// ServiceRow is one watched service in one round.
type ServiceRow struct {
	// Name is the short Windows service name as the service manager gives it (case kept).
	Name string `json:"name"`
	// State is one of the Service* numbers; 0 means seen earlier in this run and no longer installed.
	State uint8 `json:"state"`
	// Restarts counts the times the service came up again since the recorder started (REQ-007). It starts again at every
	// recorder start: readers must not add counts across runs.
	Restarts uint32 `json:"restarts"`
	// ChangedAt is the time of the round that first saw the current state, left out until a change has been seen in
	// this run. The true change is within one sample interval before it.
	ChangedAt *time.Time `json:"changedAt,omitempty"`
	// ExitCode is the number Windows keeps for the last stop (0 is a normal stop), present only while the state is
	// stopped.
	ExitCode *uint32 `json:"exitCode,omitempty"`
}

// ServiceStateWord is the plain word for a state number, as a person reads it; "" for a number that is not a state.
func ServiceStateWord(state uint8) string {
	switch state {
	case ServiceNotInstalled:
		return "not installed"
	case ServiceStopped:
		return "stopped"
	case ServiceStartPending:
		return "starting"
	case ServiceStopPending:
		return "stopping"
	case ServiceRunning:
		return "running"
	case ServiceContinuePending:
		return "resuming"
	case ServicePausePending:
		return "pausing"
	case ServicePaused:
		return "paused"
	}
	return ""
}

// safeServiceName is the safe-name rule (REQ-003, D-5): 1 to 64 characters, each an ASCII letter or digit or one of
// _ . $ - #. Only names that pass it are ever written into a sample.
func safeServiceName(name string) bool {
	if name == "" || len(name) > maxServiceNameLen {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		case c == '_', c == '.', c == '$', c == '-', c == '#':
		default:
			return false
		}
	}
	return true
}

// defaultServiceExact and defaultServicePrefixes are the default watch list (BL-1008 D-1 A, answered 2026-12-08): IIS,
// SQL Server and its named instances, SQL Server Agent, Redis or Memurai, MongoDB and the three Unravis services. The
// list is fixed in code; no settings file can change it.
var (
	defaultServiceExact = []string{
		"W3SVC", "WAS", "MSSQLSERVER", "SQLSERVERAGENT", "Redis", "MongoDB", "UnravisBlackbox", "UnravisBlackboxSql", "UnravisKeeper",
	}
	defaultServicePrefixes = []string{"MSSQL$", "SQLAgent$", "Redis", "Memurai"}
)

// defaultServiceWatch says whether an installed service is on the default watch list, ignoring case. A name that fails
// the safe-name rule is never on it. A prefix needs at least one character after it, except Redis and Memurai, which
// are names of their own.
func defaultServiceWatch(name string) bool {
	if !safeServiceName(name) {
		return false
	}
	for _, n := range defaultServiceExact {
		if strings.EqualFold(name, n) {
			return true
		}
	}
	for _, p := range defaultServicePrefixes {
		if len(name) < len(p) || !strings.EqualFold(name[:len(p)], p) {
			continue
		}
		if len(name) > len(p) || !strings.HasSuffix(p, "$") {
			return true
		}
	}
	return false
}

// capWatched picks the services one round records: the owner-added names first, then the per-process targets of kind
// service, then the installed default names sorted by name; one entry per name ignoring case, at most 16. A name that
// fails the safe-name rule is never kept, because no row could carry it: it goes to leftOut with the names beyond the
// cap (the block names only the safe ones). leftOut is nil when nothing was left out.
func capWatched(owner, targets, defaults []string) (kept, leftOut []string) {
	sorted := slices.Clone(defaults)
	slices.SortFunc(sorted, func(a, b string) int {
		if c := strings.Compare(strings.ToLower(a), strings.ToLower(b)); c != 0 {
			return c
		}
		return strings.Compare(a, b)
	})
	seen := make(map[string]bool, len(owner)+len(targets)+len(sorted))
	for _, list := range [][]string{owner, targets, sorted} {
		for _, name := range list {
			key := strings.ToLower(name)
			if seen[key] {
				continue
			}
			seen[key] = true
			if !safeServiceName(name) || len(kept) >= maxServiceRows {
				leftOut = append(leftOut, name)
				continue
			}
			kept = append(kept, name)
		}
	}
	return kept, leftOut
}

// serviceReadKind says how the read of one service in one round went.
type serviceReadKind uint8

const (
	// serviceReadOK: the status was read; State, PID and ExitCode hold it.
	serviceReadOK serviceReadKind = iota + 1
	// serviceReadUnreadable: the service could not be read this round (access denied, service manager error).
	serviceReadUnreadable
	// serviceReadAbsent: the service is not installed on the host.
	serviceReadAbsent
)

// serviceReading is one service in one round, as the reader hands it to the tracker. It holds the short name and
// numbers only, so nothing else a Windows service carries can reach the services block (REQ-004).
type serviceReading struct {
	Name       string
	OwnerAdded bool
	State      uint8
	PID        uint32
	ExitCode   uint32
	Read       serviceReadKind
}

// serviceSeen is what the tracker remembers of one service in this run.
type serviceSeen struct {
	state     uint8
	pid       uint32
	restarts  uint32
	changedAt time.Time // zero until a change has been seen
	// upFromStop: seen stopped or stopping; the next starting or running reading is a restart.
	upFromStop bool
	// upFromRun: seen running, then not running; the next running reading is a restart.
	upFromRun bool
}

// serviceTracker turns the readings of successive rounds into rows. It lives as long as one recorder run and keeps
// nothing across runs, so counts and change times start again at every start.
type serviceTracker struct {
	seen map[string]*serviceSeen // by lower-case name
}

func newServiceTracker() *serviceTracker {
	return &serviceTracker{seen: map[string]*serviceSeen{}}
}

// round takes this round's readings (one per watched service, in the order capWatched kept them) and the names capWatched
// left out, and returns the block for the sample, or nil when there is nothing to say.
func (t *serviceTracker) round(now time.Time, readings []serviceReading, leftOut []string) *ServicesGroup {
	g := &ServicesGroup{}
	for _, r := range readings {
		if !safeServiceName(r.Name) {
			continue
		}
		key := strings.ToLower(r.Name)
		prev := t.seen[key]
		switch {
		case r.Read == serviceReadOK && r.State >= ServiceStopped && r.State <= ServicePaused:
			g.Items = append(g.Items, t.observe(key, prev, r, now))
		case r.Read == serviceReadAbsent && prev != nil:
			g.Items = append(g.Items, t.observe(key, prev, serviceReading{Name: r.Name, State: ServiceNotInstalled}, now))
		case r.Read == serviceReadAbsent:
			if r.OwnerAdded && len(g.NotFound) < maxServiceWatch {
				g.NotFound = append(g.NotFound, r.Name)
			}
		default:
			// Unreadable, or a state number that is not one: a gap for this service, never a guess.
			g.Unreadable = append(g.Unreadable, r.Name)
		}
	}
	for _, name := range leftOut {
		g.Truncated = true
		if safeServiceName(name) && len(g.LeftOut) < maxServiceLeftOut {
			g.LeftOut = append(g.LeftOut, name)
		}
	}
	if len(g.Items) == 0 && len(g.Unreadable) == 0 && len(g.NotFound) == 0 && !g.Truncated {
		return nil
	}
	return g
}

// observe applies one good reading (or a not-installed one for a service seen before) to what the run remembers and
// returns the row (REQ-007).
func (t *serviceTracker) observe(key string, prev *serviceSeen, r serviceReading, now time.Time) ServiceRow {
	if prev == nil {
		// The first reading of a service in a run never counts and is no change; it only sets what later readings
		// compare against.
		prev = &serviceSeen{state: r.State, pid: r.PID}
		t.seen[key] = prev
	} else {
		s, p := r.State, prev.state
		up := (prev.upFromStop && (s == ServiceStartPending || s == ServiceRunning)) || (prev.upFromRun && s == ServiceRunning)
		switch {
		case up:
			prev.restarts++
			prev.upFromStop, prev.upFromRun = false, false
		case p == ServiceRunning && s == ServiceRunning && prev.pid != 0 && r.PID != 0 && prev.pid != r.PID:
			prev.restarts++
		}
		if p == ServiceRunning && s != ServiceRunning {
			prev.upFromRun = true
		}
		if s != p {
			prev.changedAt = now.UTC()
		}
		prev.state, prev.pid = s, r.PID
	}
	if r.State == ServiceStopped || r.State == ServiceStopPending {
		prev.upFromStop = true
	}
	row := ServiceRow{Name: r.Name, State: r.State, Restarts: prev.restarts}
	if !prev.changedAt.IsZero() {
		at := prev.changedAt
		row.ChangedAt = &at
	}
	if r.State == ServiceStopped {
		code := r.ExitCode
		row.ExitCode = &code
	}
	return row
}
