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
	// LeftOut names up to 16 services that matched but were not recorded because of the 16-row cap.
	LeftOut []string `json:"leftOut,omitempty"`
	// Truncated says more services matched than one round records: it is set only when the 16-row cap dropped a name.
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

// SafeServiceName reports whether name passes the recorder's safe-name rule for Windows service names (REQ-003, D-5):
// 1 to 64 characters, each an ASCII letter or digit or one of _ . $ - #. Other packages (the server's settings and
// read doors) use it so the rule has one home.
func SafeServiceName(name string) bool { return safeServiceName(name) }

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
// service, then the installed default names sorted by name; one entry per name ignoring case, at most 16. leftOut holds
// the names the 16-row cap dropped, and is nil when the cap dropped none.
//
// Only names installed on the host, plus services seen earlier in this run (now gone, state 0), go through the cap.
// Owner-added names that are not installed are not passed here: the caller hands them to round as absent readings
// outside the cap, so they take no row slot and never make the block say truncated (they are listed in NotFound).
//
// A name that fails the safe-name rule (a per-process target may hold one: targets allow up to 128 characters with
// spaces) is not a candidate at all, because no row could carry it: it takes no slot and is not left out, so it can
// never make the block say truncated.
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
			if !safeServiceName(name) {
				continue
			}
			if len(kept) >= maxServiceRows {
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
	// upFromRun: seen up (running, or paused, pausing or resuming, which only follow running), then down (not installed,
	// stopped, starting or stopping); the next running reading is a restart. Pausing and resuming alone never set it:
	// a pause is not the service coming up again (REQ-007, REQ-021).
	upFromRun bool
}

// serviceTracker turns the readings of successive rounds into rows. It lives as long as one recorder run and keeps
// nothing across runs, so counts and change times start again at every start.
type serviceTracker struct {
	seen map[string]*serviceSeen // by lower-case name
	// keys caches each name's lower-case key, so a round makes no new string per service (BL-1008 P-02, REQ-008d).
	keys map[string]string
}

func newServiceTracker() *serviceTracker {
	return &serviceTracker{seen: map[string]*serviceSeen{}, keys: map[string]string{}}
}

// key is the lower-case form of a name, made once per name in a run. Only watched names reach it, so the cache stays
// small; it is cleared if it ever grows past a few rounds' worth of names.
func (t *serviceTracker) key(name string) string {
	if k, ok := t.keys[name]; ok {
		return k
	}
	if len(t.keys) >= 4*(maxServiceRows+maxServiceWatch) {
		clear(t.keys)
	}
	k := strings.ToLower(name)
	t.keys[name] = k
	return k
}

// rowValues holds the change times and exit codes of one round's rows, so a round makes one allocation for each kind
// instead of one per row. Its slices are made with room for every row and never grow, so the pointers stay valid.
type rowValues struct {
	times []time.Time
	codes []uint32
}

func (v *rowValues) time(at time.Time) *time.Time {
	v.times = append(v.times, at)
	return &v.times[len(v.times)-1]
}

func (v *rowValues) code(c uint32) *uint32 {
	v.codes = append(v.codes, c)
	return &v.codes[len(v.codes)-1]
}

// round takes this round's readings (one per watched service, in the order capWatched kept them, then one absent reading
// per owner-added name that is not installed, which were never part of the cap) and the names capWatched left out, and
// returns the block for the sample, or nil when there is nothing to say. Truncated is set only for a left-out name the
// cap dropped; a name that fails the safe-name rule is never a candidate, so it is ignored here too.
func (t *serviceTracker) round(now time.Time, readings []serviceReading, leftOut []string) *ServicesGroup {
	g := &ServicesGroup{}
	var vals rowValues
	for _, r := range readings {
		if !safeServiceName(r.Name) {
			continue
		}
		key := t.key(r.Name)
		prev := t.seen[key]
		row := r.Read == serviceReadOK && r.State >= ServiceStopped && r.State <= ServicePaused
		if !row && r.Read == serviceReadAbsent && prev != nil {
			r, row = serviceReading{Name: r.Name, State: ServiceNotInstalled}, true
		}
		if row && g.Items == nil {
			g.Items = make([]ServiceRow, 0, len(readings))
			vals = rowValues{times: make([]time.Time, 0, len(readings)), codes: make([]uint32, 0, len(readings))}
		}
		switch {
		case row:
			g.Items = append(g.Items, t.observe(key, prev, r, now, &vals))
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
		if !safeServiceName(name) {
			continue
		}
		g.Truncated = true
		if len(g.LeftOut) < maxServiceLeftOut {
			g.LeftOut = append(g.LeftOut, name)
		}
	}
	if len(g.Items) == 0 && len(g.Unreadable) == 0 && len(g.NotFound) == 0 && !g.Truncated {
		return nil
	}
	return g
}

// serviceUp says whether a state is running or one of the pause states (5 to 7), which Windows reaches only from running.
func serviceUp(state uint8) bool {
	return state == ServiceRunning || (state >= ServiceContinuePending && state <= ServicePaused)
}

// observe applies one good reading (or a not-installed one for a service seen before) to what the run remembers and
// returns the row (REQ-007).
func (t *serviceTracker) observe(key string, prev *serviceSeen, r serviceReading, now time.Time, vals *rowValues) ServiceRow {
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
		if serviceUp(p) && !serviceUp(s) {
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
		row.ChangedAt = vals.time(prev.changedAt)
	}
	if r.State == ServiceStopped {
		row.ExitCode = vals.code(r.ExitCode)
	}
	return row
}
