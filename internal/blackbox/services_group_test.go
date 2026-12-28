package blackbox

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// BL-1008 P-02: the services group over a fake service manager. Nothing here talks to Windows; the fake counts every
// call and records the access rights each one asked for.

// fakeSCM is a fake service manager host: the installed services, and a record of what the group asked.
type fakeSCM struct {
	mu      sync.Mutex
	names   []string                 // what a listing answers (names only)
	status  map[string]serviceStatus // by exact name
	errs    map[string]error         // a status read of this name answers this error
	openErr error                    // the next opens fail with this
	opens   []uint32                 // rights asked on the manager, one per open
	asked   []uint32                 // rights asked on each service, one per status read
	lists   int
	queries int
	open    int // handles open now
	closed  int // handles closed
}

func newFakeSCM() *fakeSCM {
	return &fakeSCM{status: map[string]serviceStatus{}, errs: map[string]error{}}
}

// install adds a service with its status, or changes the status of one already there.
func (f *fakeSCM) install(name string, st serviceStatus) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !slices.Contains(f.names, name) {
		f.names = append(f.names, name)
	}
	f.status[name] = st
}

// remove deletes a service: a listing no longer names it and a status read answers "does not exist".
func (f *fakeSCM) remove(name string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.names = slices.DeleteFunc(f.names, func(n string) bool { return n == name })
	delete(f.status, name)
}

func (f *fakeSCM) setErr(name string, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err == nil {
		delete(f.errs, name)
		return
	}
	f.errs[name] = err
}

func (f *fakeSCM) setOpenErr(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.openErr = err
}

func (f *fakeSCM) counts() (lists, queries, open, closed int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.lists, f.queries, f.open, f.closed
}

func (f *fakeSCM) rights() (opens, asked []uint32) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.opens), slices.Clone(f.asked)
}

func (f *fakeSCM) openManager(access uint32) (serviceManager, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.opens = append(f.opens, access)
	if f.openErr != nil {
		return nil, f.openErr
	}
	f.open++
	return &fakeSCMHandle{f: f}, nil
}

type fakeSCMHandle struct {
	f      *fakeSCM
	closed bool
}

func (h *fakeSCMHandle) Names() ([]string, error) {
	h.f.mu.Lock()
	defer h.f.mu.Unlock()
	if h.closed {
		return nil, errors.New("fake: listing on a closed handle")
	}
	h.f.lists++
	return slices.Clone(h.f.names), nil
}

func (h *fakeSCMHandle) Status(name string, access uint32) (serviceStatus, error) {
	h.f.mu.Lock()
	defer h.f.mu.Unlock()
	if h.closed {
		return serviceStatus{}, errors.New("fake: status read on a closed handle")
	}
	h.f.queries++
	h.f.asked = append(h.f.asked, access)
	if err := h.f.errs[name]; err != nil {
		return serviceStatus{}, err
	}
	st, ok := h.f.status[name]
	if !ok {
		return serviceStatus{}, errServiceAbsent
	}
	return st, nil
}

func (h *fakeSCMHandle) Close() error {
	h.f.mu.Lock()
	defer h.f.mu.Unlock()
	if h.closed {
		return errors.New("fake: handle closed twice")
	}
	h.closed = true
	h.f.open--
	h.f.closed++
	return nil
}

// useFakeSCM points the group's reader at f for this test.
func useFakeSCM(t *testing.T, f *fakeSCM) {
	t.Helper()
	old := openServiceManager
	openServiceManager = f.openManager
	t.Cleanup(func() { openServiceManager = old })
}

func running(pid uint32) serviceStatus { return serviceStatus{State: ServiceRunning, PID: pid} }

func stoppedWith(code uint32) serviceStatus {
	return serviceStatus{State: ServiceStopped, ExitCode: code}
}

func newTestServicesGroup(t *testing.T, cfg Config) *servicesGroup {
	t.Helper()
	g, err := newServicesGroup(GroupDeps{Config: cfg})
	if err != nil {
		t.Fatalf("newServicesGroup: %v", err)
	}
	sg, ok := g.(*servicesGroup)
	if !ok {
		t.Fatalf("group is %T", g)
	}
	t.Cleanup(func() { _ = sg.Close() })
	return sg
}

// collectBlock runs one round and returns its block (nil when the round had nothing to say).
func collectBlock(t *testing.T, g Group, now time.Time) *ServicesGroup {
	t.Helper()
	v, err := g.Collect(now, 15)
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	if v == nil {
		return nil
	}
	b, ok := v.(*ServicesGroup)
	if !ok {
		t.Fatalf("Collect answered %T", v)
	}
	return b
}

func rowNames(b *ServicesGroup) []string {
	if b == nil {
		return nil
	}
	var out []string
	for _, r := range b.Items {
		out = append(out, r.Name)
	}
	return out
}

func serviceRowOf(b *ServicesGroup, name string) *ServiceRow {
	if b == nil {
		return nil
	}
	for i := range b.Items {
		if b.Items[i].Name == name {
			return &b.Items[i]
		}
	}
	return nil
}

func TestServicesGroupRoundWritesRows(t *testing.T) {
	f := newFakeSCM()
	f.install("W3SVC", running(10))
	f.install("MSSQLSERVER", stoppedWith(1067))
	f.install("Spooler", running(40)) // not on the default list
	f.install("MyApi", running(50))
	useFakeSCM(t, f)
	g := newTestServicesGroup(t, Config{Services: &ServicesSettings{Watch: []string{"myapi", "Gone"}}})

	a := collectBlock(t, g, svcRound(1))
	if got := rowNames(a); !slices.Equal(got, []string{"MyApi", "MSSQLSERVER", "W3SVC"}) {
		t.Fatalf("rows %v, want the owner's name first, then the defaults by name, and no Spooler", got)
	}
	if !slices.Equal(a.NotFound, []string{"Gone"}) || a.Truncated || len(a.Unreadable) != 0 {
		t.Fatalf("block %+v", a)
	}
	if r := serviceRowOf(a, "MSSQLSERVER"); r.State != ServiceStopped || r.ExitCode == nil || *r.ExitCode != 1067 || r.ChangedAt != nil {
		t.Fatalf("stopped row %+v", r)
	}
	if r := serviceRowOf(a, "W3SVC"); r.State != ServiceRunning || r.ExitCode != nil || r.Restarts != 0 {
		t.Fatalf("running row %+v", r)
	}

	f.install("W3SVC", stoppedWith(0))
	b := collectBlock(t, g, svcRound(2))
	r := serviceRowOf(b, "W3SVC")
	if r == nil || r.State != ServiceStopped || r.ChangedAt == nil || !r.ChangedAt.Equal(svcRound(2)) {
		t.Fatalf("changed row %+v", r)
	}

	// The block lands in the sample's "services" key.
	var s Sample
	applyGroup(&s, "services", b)
	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"services":{"items":[{"name":"MyApi"`) {
		t.Fatalf("sample JSON has no services block: %s", raw)
	}
}

// BL-1008: the group records installed watched services, keeps one that was removed (state 0), and names a missing
// owner one. The backlog line names this test.
func TestBL1008ServicesGroupReadsWatchedServices(t *testing.T) {
	f := newFakeSCM()
	f.install("W3SVC", running(10))
	f.install("Spooler", running(40))
	f.install("MyApi", stoppedWith(1067))
	useFakeSCM(t, f)
	g := newTestServicesGroup(t, Config{Services: &ServicesSettings{Watch: []string{"myapi", "gone"}}})
	a := collectBlock(t, g, svcRound(1))
	if len(a.Items) != 2 || a.Items[0].Name != "MyApi" || a.Items[0].ExitCode == nil || *a.Items[0].ExitCode != 1067 || a.Items[1].Name != "W3SVC" || len(a.NotFound) != 1 {
		t.Fatalf("%+v", a)
	}
	f.remove("W3SVC")
	// Round 2: the status read answers "does not exist"; round 3 lists again; round 4 is a normal round.
	for i := 2; i <= 4; i++ {
		if b := collectBlock(t, g, svcRound(i)); len(b.Items) != 2 || b.Items[1].Name != "W3SVC" || b.Items[1].State != ServiceNotInstalled {
			t.Fatalf("round %d: %+v", i, b)
		}
	}
}

func TestServicesGroupNoneInstalledIsNotApplicable(t *testing.T) {
	f := newFakeSCM()
	f.install("Spooler", running(40))
	useFakeSCM(t, f)
	_, err := newServicesGroup(GroupDeps{})
	if !errors.Is(err, errNotApplicable) {
		t.Fatalf("no watched service installed: %v, want not applicable", err)
	}
	if why := notApplicableReason(err); why != "none of the watched services is installed on this host" {
		t.Fatalf("reason %q", why)
	}
	if _, _, open, _ := f.counts(); open != 0 {
		t.Fatalf("%d manager handles left open after a not-applicable answer", open)
	}

	// A service installed later is picked up by the next check.
	f.install("W3SVC", running(10))
	g := newTestServicesGroup(t, Config{})
	if b := collectBlock(t, g, svcRound(1)); !slices.Equal(rowNames(b), []string{"W3SVC"}) {
		t.Fatalf("after install: %+v", b)
	}

	// A system with no service manager answers not applicable too.
	openServiceManager = func(uint32) (serviceManager, error) { return nil, errServicesNotHere }
	if _, err := newServicesGroup(GroupDeps{}); !errors.Is(err, errNotApplicable) {
		t.Fatalf("no service manager: %v", err)
	}
}

func TestServicesGroupOneQueryPerService(t *testing.T) {
	f := newFakeSCM()
	f.install("W3SVC", running(10))
	f.install("WAS", running(10))
	f.install("MSSQLSERVER", running(20))
	for i := 0; i < 50; i++ {
		f.install("Other"+string(rune('A'+i%26))+string(rune('a'+i/26)), running(uint32(100+i)))
	}
	useFakeSCM(t, f)
	g := newTestServicesGroup(t, Config{})
	if lists, _, _, _ := f.counts(); lists != 1 {
		t.Fatalf("the group start listed %d times, want 1", lists)
	}
	const rounds = 20 // five minutes of 15-second rounds
	for i := 1; i <= rounds; i++ {
		collectBlock(t, g, svcRound(i))
	}
	lists, queries, _, _ := f.counts()
	if lists != 1 || queries != 3*rounds {
		t.Fatalf("%d rounds: %d listings and %d status reads, want 1 and %d (one per watched service per round)", rounds, lists, queries, 3*rounds)
	}

	// About every 30 minutes the names are listed again, once.
	later := 31 * time.Minute
	collectBlock(t, g, svcRound(1).Add(later))
	collectBlock(t, g, svcRound(2).Add(later))
	if lists, _, _, _ := f.counts(); lists != 2 {
		t.Fatalf("after 30 minutes: %d listings, want 2", lists)
	}

	// A status read that answers "does not exist" makes the next round list again, once.
	f.remove("WAS")
	for i := 3; i <= 5; i++ {
		collectBlock(t, g, svcRound(i).Add(later))
	}
	lists, queries, _, _ = f.counts()
	if lists != 3 {
		t.Fatalf("after a service was removed: %d listings, want 3", lists)
	}
	// Rounds 3 to 5 read all three: WAS, removed, is still read each round (a state-0 row), and lists nothing more.
	if want := 3*rounds + 3 + 3 + 3 + 3 + 3; queries != want {
		t.Fatalf("%d status reads, want %d", queries, want)
	}
	if r := serviceRowOf(collectBlock(t, g, svcRound(6).Add(later)), "WAS"); r == nil || r.State != ServiceNotInstalled {
		t.Fatalf("removed service row: %+v", r)
	}
}

func TestServicesGroupReopensAfterSCMError(t *testing.T) {
	f := newFakeSCM()
	f.install("W3SVC", running(10))
	f.install("MSSQLSERVER", running(20))
	useFakeSCM(t, f)
	g := newTestServicesGroup(t, Config{})
	collectBlock(t, g, svcRound(1))

	// A service manager error on one read: that service is unreadable this round, and the handle is given up.
	f.setErr("W3SVC", fmt.Errorf("fake: the handle is invalid: %w", errServiceManagerLost))
	b := collectBlock(t, g, svcRound(2))
	if !slices.Equal(b.Unreadable, []string{"W3SVC"}) || serviceRowOf(b, "W3SVC") != nil {
		t.Fatalf("after a manager error: %+v", b)
	}
	if _, _, open, closed := f.counts(); open != 0 || closed != 1 {
		t.Fatalf("handle after a manager error: %d open, %d closed; want it closed", open, closed)
	}
	f.setErr("W3SVC", nil)
	if b := collectBlock(t, g, svcRound(3)); len(b.Items) != 2 || len(b.Unreadable) != 0 {
		t.Fatalf("after reopening: %+v", b)
	}
	if opens, _ := f.rights(); len(opens) != 2 {
		t.Fatalf("%d opens, want 2 (the start and one reopen)", len(opens))
	}

	// The manager cannot be opened at all: the whole group is a missing reading, and the next round tries again.
	f.setErr("W3SVC", fmt.Errorf("fake: the handle is invalid: %w", errServiceManagerLost))
	collectBlock(t, g, svcRound(4)) // gives the handle up
	f.setErr("W3SVC", nil)
	f.setOpenErr(errors.New("fake: the service manager is not answering"))
	if v, err := g.Collect(svcRound(5), 15); !errors.Is(err, errGroupUnavailable) || v != nil {
		t.Fatalf("manager not opened: %v, %v; want a missing reading", v, err)
	}
	f.setOpenErr(nil)
	if b := collectBlock(t, g, svcRound(6)); len(b.Items) != 2 {
		t.Fatalf("after the manager came back: %+v", b)
	}
	if _, _, open, _ := f.counts(); open != 1 {
		t.Fatalf("%d handles open, want the one the group keeps", open)
	}
}

func TestServicesGroupUnreadableIsNeverStopped(t *testing.T) {
	f := newFakeSCM()
	f.install("W3SVC", running(10))
	f.install("MSSQLSERVER", running(20))
	useFakeSCM(t, f)
	g := newTestServicesGroup(t, Config{})
	collectBlock(t, g, svcRound(1))

	f.setErr("MSSQLSERVER", errServiceDenied)
	b := collectBlock(t, g, svcRound(2))
	if !slices.Equal(b.Unreadable, []string{"MSSQLSERVER"}) || serviceRowOf(b, "MSSQLSERVER") != nil {
		t.Fatalf("denied read: %+v; want it named unreadable with no row", b)
	}
	raw, err := json.Marshal(b)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), `"name":"MSSQLSERVER"`) {
		t.Fatalf("an unreadable service has a row: %s", raw)
	}
	// An access-denied read is not a manager error: the handle is kept.
	if _, _, open, closed := f.counts(); open != 1 || closed != 0 {
		t.Fatalf("handle after an access-denied read: %d open, %d closed", open, closed)
	}

	f.setErr("MSSQLSERVER", nil)
	r := serviceRowOf(collectBlock(t, g, svcRound(3)), "MSSQLSERVER")
	if r == nil || r.State != ServiceRunning || r.Restarts != 0 || r.ChangedAt != nil {
		t.Fatalf("after the gap: %+v; a gap is no change and no restart", r)
	}
}

func TestServicesGroupAskedRightsAreLeast(t *testing.T) {
	// Windows' own numbers (winsvc.h): SC_MANAGER_CONNECT 0x0001, SC_MANAGER_ENUMERATE_SERVICE 0x0004,
	// SERVICE_QUERY_STATUS 0x0004. services_windows.go checks the same numbers against golang.org/x/sys/windows.
	if scManagerConnect != 0x0001 || scManagerEnumerate != 0x0004 || serviceQueryStatus != 0x0004 {
		t.Fatalf("rights constants %#x %#x %#x", scManagerConnect, scManagerEnumerate, serviceQueryStatus)
	}
	f := newFakeSCM()
	f.install("W3SVC", running(10))
	f.install("MSSQLSERVER", stoppedWith(0))
	useFakeSCM(t, f)
	g := newTestServicesGroup(t, Config{Services: &ServicesSettings{Watch: []string{"Gone"}}})
	for i := 1; i <= 3; i++ {
		collectBlock(t, g, svcRound(i))
	}
	if _, _, _, ok := ServicesWatchReport(Config{}); !ok {
		t.Fatal("report not ok")
	}
	opens, asked := f.rights()
	if len(opens) != 2 {
		t.Fatalf("%d opens, want 2 (the group and the report)", len(opens))
	}
	for _, a := range opens {
		if a != scManagerConnect|scManagerEnumerate {
			t.Fatalf("service manager opened with %#x, want connect and enumerate only (%#x)", a, scManagerConnect|scManagerEnumerate)
		}
	}
	if len(asked) != 6 {
		t.Fatalf("%d status reads, want 6 (two installed services, three rounds; the report reads none)", len(asked))
	}
	for _, a := range asked {
		if a != serviceQueryStatus {
			t.Fatalf("a service was opened with %#x, want the status right only (%#x)", a, serviceQueryStatus)
		}
	}
}

func TestServicesGroupCloseReleasesHandle(t *testing.T) {
	f := newFakeSCM()
	f.install("W3SVC", running(10))
	useFakeSCM(t, f)
	g, err := newServicesGroup(GroupDeps{})
	if err != nil {
		t.Fatal(err)
	}
	sg, ok := g.(*servicesGroup)
	if !ok {
		t.Fatalf("group is %T", g)
	}
	if _, _, open, _ := f.counts(); open != 1 {
		t.Fatalf("the group keeps %d handles, want 1 between rounds", open)
	}

	// Rounds and Close from two goroutines: Close waits for a round in progress, and nothing is left open.
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 1; i <= 50; i++ {
			_, _ = g.Collect(svcRound(i), 15)
		}
	}()
	go func() {
		defer wg.Done()
		if err := sg.Close(); err != nil {
			t.Error(err)
		}
	}()
	wg.Wait()
	if _, _, open, closed := f.counts(); open != 0 || closed != 1 {
		t.Fatalf("after Close: %d open, %d closed; want 0 and 1", open, closed)
	}
	// A round after Close does not open the manager again, and a second Close is harmless.
	before, _ := f.rights()
	if v, err := g.Collect(svcRound(60), 15); v != nil || !errors.Is(err, errGroupUnavailable) {
		t.Fatalf("round after Close: %v, %v", v, err)
	}
	if after, _ := f.rights(); len(after) != len(before) {
		t.Fatal("a round after Close opened the service manager again")
	}
	if err := sg.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestServicesBudgetRowIsWithinCeiling(t *testing.T) {
	row, ok := pgBudgets["services"]
	if !ok {
		t.Fatal(`pgBudgets has no "services" row`)
	}
	if row.maxBytesPerRound == 0 || row.maxBytesPerRound > 4000 {
		t.Fatalf("services row allows %d bytes a round; the ceiling is 4,000 (REQ-008d)", row.maxBytesPerRound)
	}
	if row.maxAllocsPerRound == 0 || row.maxAllocsPerRound > 40 {
		t.Fatalf("services row allows %d allocations a round; the ceiling is 40 (REQ-008d)", row.maxAllocsPerRound)
	}
	if row.core || !strings.Contains(row.fake, "12 services") {
		t.Fatalf("services row %+v: optional, and measured over the fake of 12 services", row)
	}
}

func TestServicesEveryBounds(t *testing.T) {
	for _, every := range []int{1, 7, -5} {
		c := testConfig(t)
		c.Collectors = map[string]CollectorSetting{"host.services": {EverySec: every}}
		err := c.Validate()
		if err == nil || !strings.Contains(err.Error(), "5, 15, 30, 60, 300, 900 or 3600") {
			t.Fatalf("everySec %d: %v, want the sentence that lists the allowed values", every, err)
		}
	}
	c := testConfig(t)
	c.Collectors = map[string]CollectorSetting{"host.services": {EverySec: 60}}
	if err := c.Validate(); err != nil {
		t.Fatalf("everySec 60: %v", err)
	}
}

func TestServicesWatchReportMatchesCollect(t *testing.T) {
	f := newFakeSCM()
	// 18 installed default names and one owner name: three are left out by the 16-row cap.
	for i := 0; i < 16; i++ {
		f.install("MSSQL$I"+string(rune('A'+i)), running(uint32(100+i)))
	}
	f.install("W3SVC", running(10))
	f.install("WAS", running(10))
	f.install("MyApi", running(50))
	useFakeSCM(t, f)
	cfg := Config{Services: &ServicesSettings{Watch: []string{"MyApi", "Gone"}}}

	watched, notFound, leftOut, ok := ServicesWatchReport(cfg)
	if !ok {
		t.Fatal("report not ok")
	}
	if _, _, open, _ := f.counts(); open != 0 {
		t.Fatalf("the report left %d handles open", open)
	}
	g := newTestServicesGroup(t, cfg)
	b := collectBlock(t, g, svcRound(1))
	if !slices.Equal(watched, rowNames(b)) || !slices.Equal(notFound, b.NotFound) || !slices.Equal(leftOut, b.LeftOut) {
		t.Fatalf("report %v / %v / %v; round %v / %v / %v", watched, notFound, leftOut, rowNames(b), b.NotFound, b.LeftOut)
	}
	if len(watched) != 16 || watched[0] != "MyApi" || !slices.Equal(leftOut, []string{"MSSQL$IP", "W3SVC", "WAS"}) || !b.Truncated {
		t.Fatalf("watched %v, left out %v", watched, leftOut)
	}

	openServiceManager = func(uint32) (serviceManager, error) { return nil, errServicesNotHere }
	if _, _, _, ok := ServicesWatchReport(cfg); ok {
		t.Fatal("report ok on a system with no service manager")
	}
}

// BL-1008 review: a watched service that was removed and comes back is read again the next round, not left at
// "not installed" until the 30-minute listing. A removed service that stays gone is read each round and lists nothing
// more.
func TestBL1008ServicesGroupReinstalledShowsNextRound(t *testing.T) {
	f := newFakeSCM()
	f.install("W3SVC", running(10))
	f.install("MSSQLSERVER", running(20))
	useFakeSCM(t, f)
	g := newTestServicesGroup(t, Config{})
	collectBlock(t, g, svcRound(1))

	f.remove("W3SVC")
	for i := 2; i <= 5; i++ { // round 2 answers "does not exist", round 3 lists again, rounds 4 and 5 are normal
		if r := serviceRowOf(collectBlock(t, g, svcRound(i)), "W3SVC"); r == nil || r.State != ServiceNotInstalled {
			t.Fatalf("round %d, removed: %+v", i, r)
		}
	}
	lists, queries, _, _ := f.counts()
	if lists != 2 {
		t.Fatalf("%d listings while the service stays removed, want 2 (the start and one after \"does not exist\")", lists)
	}
	if want := 2 * 5; queries != want {
		t.Fatalf("%d status reads, want %d (each watched service once a round, the removed one too)", queries, want)
	}

	f.install("W3SVC", running(77))
	r := serviceRowOf(collectBlock(t, g, svcRound(6)), "W3SVC")
	if r == nil || r.State != ServiceRunning || r.ChangedAt == nil || !r.ChangedAt.Equal(svcRound(6)) {
		t.Fatalf("the round after it came back: %+v; want running, changed this round", r)
	}
	// The read that found it again makes the next round list once, and then it is a listed service as before.
	collectBlock(t, g, svcRound(7))
	collectBlock(t, g, svcRound(8))
	if lists, _, _, _ := f.counts(); lists != 3 {
		t.Fatalf("%d listings after it came back, want 3", lists)
	}
	if r := serviceRowOf(collectBlock(t, g, svcRound(9)), "W3SVC"); r == nil || r.State != ServiceRunning {
		t.Fatalf("later round: %+v", r)
	}
}

// BL-1008 review: a status read that fails for any reason other than a lost service manager makes only that service
// unreadable; the handle is kept and the other services are read.
func TestBL1008ServicesGroupOtherReadErrorKeepsHandle(t *testing.T) {
	f := newFakeSCM()
	f.install("W3SVC", running(10))
	f.install("WAS", running(10))
	f.install("MSSQLSERVER", running(20))
	useFakeSCM(t, f)
	g := newTestServicesGroup(t, Config{})
	collectBlock(t, g, svcRound(1))

	f.setErr("MSSQLSERVER", errors.New("fake: the service did not answer in time"))
	b := collectBlock(t, g, svcRound(2))
	if !slices.Equal(b.Unreadable, []string{"MSSQLSERVER"}) || !slices.Equal(rowNames(b), []string{"W3SVC", "WAS"}) {
		t.Fatalf("one failed read: %+v; want only that service unreadable", b)
	}
	if _, _, open, closed := f.counts(); open != 1 || closed != 0 {
		t.Fatalf("handle after a failed read: %d open, %d closed; want it kept", open, closed)
	}
	f.setErr("MSSQLSERVER", nil)
	collectBlock(t, g, svcRound(3))
	if opens, _ := f.rights(); len(opens) != 1 {
		t.Fatalf("%d opens, want 1: a failed read of one service does not reopen the manager", len(opens))
	}

	// A lost service manager (Windows' invalid-handle or RPC failure) gives the handle up.
	f.setErr("MSSQLSERVER", fmt.Errorf("fake: %w", errServiceManagerLost))
	b = collectBlock(t, g, svcRound(4))
	if !slices.Equal(b.Unreadable, []string{"MSSQLSERVER", "W3SVC", "WAS"}) {
		t.Fatalf("after a lost manager: %+v; want every service still to read unreadable", b)
	}
	if _, _, open, closed := f.counts(); open != 0 || closed != 1 {
		t.Fatalf("handle after a lost manager: %d open, %d closed; want it given up", open, closed)
	}
}

// BL-1008 review: only the invalid-handle and RPC failure numbers mean the service manager is lost.
func TestBL1008ServiceManagerLostCodes(t *testing.T) {
	for _, c := range []struct {
		code uintptr
		lost bool
	}{
		{6, true},     // ERROR_INVALID_HANDLE
		{1722, true},  // RPC_S_SERVER_UNAVAILABLE
		{1726, true},  // RPC_S_CALL_FAILED
		{1727, true},  // RPC_S_CALL_FAILED_DNE
		{5, false},    // ERROR_ACCESS_DENIED
		{1060, false}, // ERROR_SERVICE_DOES_NOT_EXIST
		{1053, false}, // ERROR_SERVICE_REQUEST_TIMEOUT
		{0, false},
	} {
		if got := serviceManagerLostCode(c.code); got != c.lost {
			t.Errorf("serviceManagerLostCode(%d) = %v, want %v", c.code, got, c.lost)
		}
	}
}

// BL-1008 review: the exported safe-name rule is the one the recorder applies.
func TestBL1008SafeServiceNameExported(t *testing.T) {
	for _, name := range []string{"W3SVC", "MSSQL$PROD", "my-api_1.svc#2", "", strings.Repeat("a", 65), "bad name", "a/b"} {
		if SafeServiceName(name) != safeServiceName(name) {
			t.Errorf("SafeServiceName(%q) differs from the recorder's rule", name)
		}
	}
	if !SafeServiceName("MSSQL$PROD") || SafeServiceName("bad name") {
		t.Fatal("SafeServiceName answers the wrong way round")
	}
}

// BL-1008 review: the safe-name rule alone refuses every wildcard character, so changeServiceWatch needs no check of its own.
func TestBL1008SafeServiceNameRefusesWildcards(t *testing.T) {
	for _, c := range "*?[]" {
		for _, name := range []string{string(c), "MSSQL" + string(c), string(c) + "W3SVC", "SQL" + string(c) + "Agent"} {
			if safeServiceName(name) {
				t.Errorf("safeServiceName(%q) = true; a wildcard character must be refused", name)
			}
		}
	}
}
