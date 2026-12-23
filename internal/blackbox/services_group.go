package blackbox

import (
	"errors"
	"slices"
	"strings"
	"time"
)

// BL-1008 P-02: the reader that feeds the services tracker (services_model.go) from the service manager. One enumeration
// call returns every Win32 service with its state, process id and last exit code, so no service is opened on its own
// and nothing else about a service (path, account, command line) is ever read.

func init() { RegisterGroup("services", true, newServicesGroup) }

// serviceRow is one service as the service manager lists it.
type serviceRow struct {
	Name     string
	State    int // SERVICE_STATUS.dwCurrentState
	PID      uint32
	ExitCode uint32
}

// errServicesUnread is "this platform or account cannot list services".
var errServicesUnread = errors.New("blackbox: services cannot be listed")

// listServiceRows is the platform reader (resolve_map_windows.go). A variable so tests run anywhere.
var listServiceRows = osServiceRows

type servicesGroup struct {
	owner, targets []string
	tracker        *serviceTracker
	known          map[string]string // lower-case name to name, of every service a round has watched
}

func newServicesGroup(d GroupDeps) (Group, error) {
	g := &servicesGroup{tracker: newServiceTracker(), known: map[string]string{}}
	if d.Config.Services != nil {
		g.owner = d.Config.Services.Watch
	}
	for _, t := range d.Config.Targets {
		if t.Kind == "service" {
			g.targets = append(g.targets, t.Name)
		}
	}
	rows, err := listServiceRows()
	if errors.Is(err, errServicesUnread) {
		return nil, errNotApplicable
	}
	if err != nil {
		return nil, err
	}
	if len(g.owner) == 0 && len(g.targets) == 0 && !slices.ContainsFunc(rows, func(r serviceRow) bool { return defaultServiceWatch(r.Name) }) {
		return nil, errNotApplicable
	}
	return g, nil
}

func (g *servicesGroup) Name() string   { return "services" }
func (g *servicesGroup) Optional() bool { return true }
func (g *servicesGroup) Close() error   { return nil }

func (g *servicesGroup) Collect(now time.Time, _ float64) (any, error) {
	rows, err := listServiceRows()
	if err != nil {
		return nil, errGroupUnavailable
	}
	if block := g.round(now, rows); block != nil {
		return block, nil
	}
	return nil, nil
}

// round turns one listing into the block: owner names first, then service targets, then the installed default names and
// any service an earlier round saw (now gone), capped by capWatched.
func (g *servicesGroup) round(now time.Time, rows []serviceRow) *ServicesGroup {
	// Only the rows that can be watched are indexed: a server lists hundreds of services every sample.
	byName := map[string]serviceRow{}
	var defaults []string
	for _, r := range rows {
		isDefault := defaultServiceWatch(r.Name)
		if isDefault || g.wanted(r.Name) {
			byName[strings.ToLower(r.Name)] = r
		}
		if isDefault {
			defaults = append(defaults, r.Name)
		}
	}
	here := func(names []string) (in []string) {
		for _, n := range names {
			key := strings.ToLower(n)
			if r, ok := byName[key]; ok {
				in = append(in, r.Name)
			} else if was, seen := g.known[key]; seen {
				in = append(in, was)
			}
		}
		return in
	}
	for key, name := range g.known {
		if _, ok := byName[key]; !ok {
			defaults = append(defaults, name)
		}
	}
	kept, leftOut := capWatched(here(g.owner), here(g.targets), defaults)
	var readings []serviceReading
	for _, name := range kept {
		key := strings.ToLower(name)
		r, ok := byName[key]
		if !ok {
			readings = append(readings, serviceReading{Name: name, Read: serviceReadAbsent})
			continue
		}
		g.known[key] = r.Name
		readings = append(readings, serviceReading{Name: r.Name, State: uint8(r.State), PID: r.PID, ExitCode: r.ExitCode, Read: serviceReadOK}) //nolint:gosec // a state number is 1 to 7
	}
	for _, n := range g.owner {
		if key := strings.ToLower(n); byName[key].Name == "" && g.known[key] == "" {
			readings = append(readings, serviceReading{Name: n, OwnerAdded: true, Read: serviceReadAbsent})
		}
	}
	return g.tracker.round(now, readings, leftOut)
}

// wanted says whether the owner, a target or an earlier round names this service, ignoring case.
func (g *servicesGroup) wanted(name string) bool {
	same := func(n string) bool { return strings.EqualFold(n, name) }
	if slices.ContainsFunc(g.owner, same) || slices.ContainsFunc(g.targets, same) {
		return true
	}
	for _, n := range g.known {
		if same(n) {
			return true
		}
	}
	return false
}
