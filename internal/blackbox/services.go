package blackbox

import (
	"errors"
	"strings"
	"sync"
	"time"
)

// BL-1008 P-02: the services group. It reads the watched Windows services through the service manager and feeds the
// tracker of services_model.go. The rules (REQ-004, REQ-005, REQ-006, REQ-008):
//
//   - The service manager is opened with the right to connect and to list names, nothing else, once when the group
//     starts; the handle is kept between rounds and closed with the group. When the service manager is lost (the
//     handle is invalid or the call to it failed) the handle is given up and opened again on the next round.
//   - The installed names are listed (names only) when the group starts, again on the round after a status read of a
//     listed service answered "service does not exist" or a status read of a removed one answered again, and about
//     every 30 minutes. A normal round never lists all services.
//   - One status read per watched service per round, each with the right to read its status only; a service seen
//     earlier in this run and now gone is read too, so it shows the round it comes back. Nothing else about a service
//     (its settings, path, account or command line) is ever asked for.
//   - A read that is refused or fails names the service in "unreadable" for that round; it is never a stopped row.

func init() { RegisterGroup("services", true, newServicesGroup) }

// The access rights the group asks for, as Windows numbers them (winsvc.h). services_windows.go fails to build if they
// ever differ from golang.org/x/sys/windows.
const (
	scManagerConnect   uint32 = 0x0001 // SC_MANAGER_CONNECT
	scManagerEnumerate uint32 = 0x0004 // SC_MANAGER_ENUMERATE_SERVICE
	serviceQueryStatus uint32 = 0x0004 // SERVICE_QUERY_STATUS

	// serviceManagerRights is what the group asks of the service manager: connect, and list the installed names.
	serviceManagerRights = scManagerConnect | scManagerEnumerate
)

// serviceListEvery is how often the installed names are listed again when nothing asks for it sooner.
const serviceListEvery = 30 * time.Minute

// The plain reasons the group has nothing to record on this host (REQ-006b), written once when the recorder starts.
const (
	servicesNoneWhy    = "none of the watched services is installed on this host"
	servicesNotHereWhy = "this system has no Windows service manager"
)

// serviceStatus is the status of one service: the state number, its process id and the exit code of its last stop.
type serviceStatus struct {
	State    uint8 // SERVICE_STATUS.dwCurrentState, 1 to 7; anything else is not a state and is read as unreadable
	PID      uint32
	ExitCode uint32
}

var (
	// errServicesNotHere: this system has no service manager (any system that is not Windows).
	errServicesNotHere = errors.New("blackbox: no service manager on this system")
	// errServiceAbsent: the service does not exist.
	errServiceAbsent = errors.New("blackbox: the service does not exist")
	// errServiceDenied: reading the service's status was refused.
	errServiceDenied = errors.New("blackbox: access to the service was refused")
	// errServiceManagerLost: the service manager handle no longer answers (serviceManagerLostCode); the handle is given
	// up and opened again the next round.
	errServiceManagerLost = errors.New("blackbox: the service manager stopped answering")
)

// The Windows error numbers (winerror.h) that mean the handle on the service manager is lost, not that one service
// could not be read. services_windows.go fails to build if they ever differ from golang.org/x/sys/windows.
const (
	winErrorInvalidHandle      uintptr = 6    // ERROR_INVALID_HANDLE
	winRPCServerUnavailable    uintptr = 1722 // RPC_S_SERVER_UNAVAILABLE
	winRPCCallFailed           uintptr = 1726 // RPC_S_CALL_FAILED
	winRPCCallFailedNotStarted uintptr = 1727 // RPC_S_CALL_FAILED_DNE
)

// serviceManagerLostCode reports whether a Windows error number from a status read means the service manager is lost.
func serviceManagerLostCode(code uintptr) bool {
	switch code {
	case winErrorInvalidHandle, winRPCServerUnavailable, winRPCCallFailed, winRPCCallFailedNotStarted:
		return true
	}
	return false
}

// serviceManager is an open handle on the service manager. Status answers errServiceAbsent or errServiceDenied for
// those two cases and an error wrapping errServiceManagerLost when the handle is lost; any other error makes only that
// service unreadable for the round.
type serviceManager interface {
	// Names lists the installed service names, names only.
	Names() ([]string, error)
	// Status reads one service's status, opening it with the given rights.
	Status(name string, access uint32) (serviceStatus, error)
	Close() error
}

// openServiceManager opens the service manager with the given rights: the platform reader (services_windows.go,
// services_other.go). A variable so tests run on any system.
var openServiceManager = osOpenServiceManager

// serviceWatch is the watched set one listing gives: the services each round reads, in the order capWatched keeps them.
type serviceWatch struct {
	kept     []string
	keys     []string // lower-case kept names
	listed   []bool   // the listing names it; false for a service seen earlier in this run and now gone (state 0)
	owner    []bool   // an owner-added name
	leftOut  []string // names the 16-row cap dropped
	notFound []string // owner-added names neither installed nor seen earlier in this run
}

// watchServices applies the watch rule (REQ-003, REQ-022, REQ-023) to one listing: the owner's names, the service
// targets and the installed default names, plus services seen earlier in this run (known, by lower-case name) that the
// listing no longer names, capped by capWatched.
func watchServices(owner, targets, installed []string, known map[string]string) serviceWatch {
	wanted := make(map[string]bool, len(owner)+len(targets))
	for _, list := range [][]string{owner, targets} {
		for _, n := range list {
			wanted[strings.ToLower(n)] = true
		}
	}
	byKey := map[string]string{} // only the installed names that can be watched: a host lists hundreds of services
	var defaults []string
	for _, n := range installed {
		key := strings.ToLower(n)
		isDefault := defaultServiceWatch(n)
		if isDefault || wanted[key] {
			byKey[key] = n
		}
		if isDefault {
			defaults = append(defaults, n)
		}
	}
	for key, name := range known {
		if _, ok := byKey[key]; !ok {
			defaults = append(defaults, name)
		}
	}
	here := func(names []string) (in []string) {
		for _, n := range names {
			key := strings.ToLower(n)
			if name, ok := byKey[key]; ok {
				in = append(in, name)
			} else if was, ok := known[key]; ok {
				in = append(in, was)
			}
		}
		return in
	}
	var w serviceWatch
	w.kept, w.leftOut = capWatched(here(owner), here(targets), defaults)
	ownerKeys := make(map[string]bool, len(owner))
	for _, n := range owner {
		ownerKeys[strings.ToLower(n)] = true
	}
	for _, name := range w.kept {
		key := strings.ToLower(name)
		_, listed := byKey[key]
		w.keys = append(w.keys, key)
		w.listed = append(w.listed, listed)
		w.owner = append(w.owner, ownerKeys[key])
	}
	for _, n := range owner {
		key := strings.ToLower(n)
		if _, ok := byKey[key]; ok {
			continue
		}
		if _, ok := known[key]; !ok {
			w.notFound = append(w.notFound, n)
		}
	}
	return w
}

// servicesWanted is the owner's names and the per-process targets of kind service from the settings.
func servicesWanted(cfg Config) (owner, targets []string) {
	if cfg.Services != nil {
		owner = cfg.Services.Watch
	}
	for _, t := range cfg.Targets {
		if t.Kind == "service" {
			targets = append(targets, t.Name)
		}
	}
	return owner, targets
}

// openAndList opens the service manager with the group's rights and lists the installed names. A system with no
// service manager is not applicable; any other failure is a missing reading the framework retries.
func openAndList() (serviceManager, []string, error) {
	m, err := openServiceManager(serviceManagerRights)
	if errors.Is(err, errServicesNotHere) {
		return nil, nil, notApplicableBecause(servicesNotHereWhy)
	}
	if err != nil {
		return nil, nil, errGroupUnavailable
	}
	names, err := m.Names()
	if err != nil {
		_ = m.Close()
		return nil, nil, errGroupUnavailable
	}
	return m, names, nil
}

type servicesGroup struct {
	owner, targets []string
	tracker        *serviceTracker

	// mu guards everything below: Close may run from another goroutine than the rounds.
	mu       sync.Mutex
	mgr      serviceManager // nil after a service manager error, until the next round opens it again
	closed   bool
	watch    serviceWatch
	listedAt time.Time // zero until the first round (the factory listed)
	relist   bool      // list the installed names in the next round
	known    map[string]string
	readings []serviceReading // reused every round
}

func newServicesGroup(d GroupDeps) (Group, error) {
	owner, targets := servicesWanted(d.Config)
	m, names, err := openAndList()
	if err != nil {
		return nil, err
	}
	w := watchServices(owner, targets, names, nil)
	// An owner-added name keeps the group on even when it is not installed: it is listed as not found (REQ-022).
	if len(w.kept) == 0 && len(owner) == 0 {
		_ = m.Close()
		return nil, notApplicableBecause(servicesNoneWhy)
	}
	return &servicesGroup{owner: owner, targets: targets, tracker: newServiceTracker(), mgr: m, watch: w, known: map[string]string{}}, nil
}

func (g *servicesGroup) Name() string   { return "services" }
func (g *servicesGroup) Optional() bool { return true }

// Close releases the service manager handle. A round after Close opens nothing again.
func (g *servicesGroup) Close() error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.closed = true
	if g.mgr == nil {
		return nil
	}
	err := g.mgr.Close()
	g.mgr = nil
	return err
}

// drop gives the handle up after a service manager error; the next round opens it again and lists the names.
func (g *servicesGroup) drop() {
	if g.mgr != nil {
		_ = g.mgr.Close()
		g.mgr = nil
	}
}

func (g *servicesGroup) Collect(now time.Time, _ float64) (any, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.closed {
		return nil, errGroupUnavailable
	}
	if g.mgr == nil {
		m, err := openServiceManager(serviceManagerRights)
		if err != nil {
			return nil, errGroupUnavailable
		}
		g.mgr, g.relist = m, true
	}
	if g.listedAt.IsZero() && !g.relist {
		g.listedAt = now // the factory listed the names a moment ago
	}
	if g.relist || now.Sub(g.listedAt) >= serviceListEvery {
		names, err := g.mgr.Names()
		if err != nil {
			g.drop()
			return nil, errGroupUnavailable
		}
		g.watch = watchServices(g.owner, g.targets, names, g.known)
		g.listedAt, g.relist = now, false
	}
	readings := g.readings[:0]
	for i, name := range g.watch.kept {
		r := serviceReading{Name: name, OwnerAdded: g.watch.owner[i]}
		r.Read = g.read(&r, g.watch.keys[i], g.watch.listed[i])
		readings = append(readings, r)
	}
	for _, n := range g.watch.notFound {
		readings = append(readings, serviceReading{Name: n, OwnerAdded: true, Read: serviceReadAbsent})
	}
	g.readings = readings
	if block := g.tracker.round(now, readings, g.watch.leftOut); block != nil {
		return block, nil
	}
	return nil, nil
}

// read asks for one service's status and fills r. listed is false for a service seen earlier in this run that the
// last listing no longer named: "does not exist" is then the answer already known and lists nothing, and a status
// means it is back, so the next round lists again. After the service manager is lost the handle is given up, and
// every service still to read this round is unreadable; any other failed read makes only this service unreadable.
func (g *servicesGroup) read(r *serviceReading, key string, listed bool) serviceReadKind {
	if g.mgr == nil {
		return serviceReadUnreadable
	}
	st, err := g.mgr.Status(r.Name, serviceQueryStatus)
	switch {
	case err == nil:
		r.State, r.PID, r.ExitCode = st.State, st.PID, st.ExitCode
		if _, ok := g.known[key]; !ok {
			g.known[key] = r.Name
		}
		if !listed {
			g.relist = true
		}
		return serviceReadOK
	case errors.Is(err, errServiceAbsent):
		if listed {
			g.relist = true
		}
		return serviceReadAbsent
	case errors.Is(err, errServiceManagerLost):
		g.drop()
		return serviceReadUnreadable
	default: // refused, or failed for this service only
		return serviceReadUnreadable
	}
}

// ServicesWatchReport gives config show (P-08) the lists a round would write now: the watched services (installed, in
// row order), the owner-added names not found on this host and the names the 16-row cap leaves out. It applies the
// same listing, rule and cap as the group, with nothing remembered from a run. ok is false when the service manager
// cannot be read (any system that is not Windows).
func ServicesWatchReport(cfg Config) (watched, notFound, leftOut []string, ok bool) {
	m, names, err := openAndList()
	if err != nil {
		return nil, nil, nil, false
	}
	defer func() { _ = m.Close() }()
	owner, targets := servicesWanted(cfg)
	w := watchServices(owner, targets, names, nil)
	for _, n := range w.notFound {
		if safeServiceName(n) && len(notFound) < maxServiceWatch {
			notFound = append(notFound, n)
		}
	}
	if len(w.leftOut) > maxServiceLeftOut {
		w.leftOut = w.leftOut[:maxServiceLeftOut]
	}
	return w.kept, notFound, w.leftOut, true
}
