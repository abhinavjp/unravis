//go:build windows

package blackbox

import (
	"errors"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// The wildcard-tolerant open (BL-691): a wildcard whose object this host lacks is
// left out, anything else about a wildcard still fails the source. Rigged on the
// fake PDH; no real counter is touched.

const (
	wildMemID  = `\.NET CLR Memory(*)\Process ID`
	wildMemGen = `\.NET CLR Memory(*)\Gen 0 heap size`
	wildExc    = `\.NET CLR Exceptions(*)\# of Exceps Thrown/sec`
)

// expandOne answers a wildcard with one concrete instance named w3wp.
func expandOne(pattern string, buf *uint16, size *uint32) uintptr {
	return fillExpandBuf([]string{strings.Replace(pattern, "(*)", "(w3wp)", 1)}, buf, size)
}

func TestTolerantWildKeepsTheObjectsThatExist(t *testing.T) {
	installAddStatus(t, map[string]uint32{wildExc: 0xC0000BB8})
	pdhExpandCall = func(pattern *uint16, buf *uint16, size *uint32) uintptr {
		return expandOne(windows.UTF16PtrToString(pattern), buf, size)
	}
	src, err := NewPDHSourceTolerantWild([]string{wildMemID, wildMemGen, wildExc})
	if err != nil {
		t.Fatalf("one object absent: err = %v, want success with the other two", err)
	}
	defer func() { _ = src.Close() }()
	got := strings.Join(src.Paths(), "|")
	if !strings.Contains(got, `\.NET CLR Memory(w3wp)\Process ID`) || !strings.Contains(got, `\.NET CLR Memory(w3wp)\Gen 0 heap size`) {
		t.Errorf("Paths = %q, want both Memory counters", got)
	}
	if strings.Contains(got, "Exceptions") {
		t.Errorf("Paths = %q, the absent Exceptions object must be left out", got)
	}
	for _, w := range src.wildcards {
		if w == wildExc {
			t.Error("an absent wildcard must not be remembered for refresh")
		}
	}
}

func TestTolerantWildAllAbsentIsErrPDHAbsent(t *testing.T) {
	installAddStatus(t, map[string]uint32{wildMemID: 0xC0000BB8, wildExc: 0xC0000BB9})
	src, err := NewPDHSourceTolerantWild([]string{wildMemID, wildExc})
	if err == nil {
		_ = src.Close()
		t.Fatal("all absent: want an error")
	}
	if !errors.Is(err, errPDHNoCounters) || !errors.Is(err, errPDHAbsent) {
		t.Fatalf("err = %v, want errPDHNoCounters and errPDHAbsent", err)
	}
}

func TestTolerantWildRealFailureIsNotAbsent(t *testing.T) {
	// An expansion that fails for another reason must fail the source, not be hidden.
	installAddStatus(t, nil)
	pdhExpandCall = func(pattern *uint16, buf *uint16, size *uint32) uintptr { return 0x80000001 }
	src, err := NewPDHSourceTolerantWild([]string{wildMemID})
	if err == nil {
		_ = src.Close()
		t.Fatal("real expand failure: want an error")
	}
	if errors.Is(err, errPDHAbsent) {
		t.Fatalf("err = %v, a real failure must not look absent", err)
	}

	// A different status on the add (not an absent one) is a real failure too.
	installAddStatus(t, map[string]uint32{wildMemID: 0xC0000BBC})
	if src, err = NewPDHSourceTolerantWild([]string{wildMemID}); err == nil {
		_ = src.Close()
		t.Fatal("other add status: want an error")
	} else if errors.Is(err, errPDHAbsent) {
		t.Fatalf("err = %v, other status must not look absent", err)
	}
}

func TestStrictAndPlainOpensStillFailOnAnAbsentWildcard(t *testing.T) {
	installAddStatus(t, map[string]uint32{wildExc: 0xC0000BB8})
	pdhExpandCall = func(pattern *uint16, buf *uint16, size *uint32) uintptr {
		return expandOne(windows.UTF16PtrToString(pattern), buf, size)
	}
	if src, err := NewPDHSource([]string{wildMemID, wildExc}); err == nil {
		_ = src.Close()
		t.Error("strict open: an absent wildcard must still fail the whole source")
	}
	if src, err := NewPDHSourceTolerant([]string{wildMemID, wildExc}); err == nil {
		_ = src.Close()
		t.Error("plain-tolerant open: an absent wildcard must still fail the whole source")
	}
}

// A mixed result is "no counter added, and not every failure was a missing one":
// some real failure is in it. The ASP.NET group must surface it as an error and
// must NOT go on to try the v4.0.30319 object, because that could hide a real
// defect behind a second open that happens to work. Decision pinned here.
func TestOpenASPNETSourceMixedResultIsAnErrorAndStopsThere(t *testing.T) {
	pc, _ := swapTolerantOpen(t, func([]string) (pathCounterSource, error) { return nil, errPDHNoCounters }, neverCalled(t))
	_, _, err := openASPNETSource()
	if err == nil || errors.Is(err, errNotApplicable) || errors.Is(err, errPDHMissing) {
		t.Fatalf("err = %v, want a plain error (not not-applicable, not missing)", err)
	}
	if !errors.Is(err, errPDHNoCounters) {
		t.Errorf("err = %v, want the real errPDHNoCounters kept", err)
	}
	if len(*pc) != 1 {
		t.Fatalf("opens = %d, want 1: no second object after a mixed result", len(*pc))
	}
}

// End to end on the fake PDH: a bad counter name (BC0) on every counter is an
// error, never "not applicable", while the same host with no-such-object (BB8) is.
func TestASPNETBadCounterNameIsAnErrorNotSilence(t *testing.T) {
	bad := map[string]uint32{}
	for _, p := range aspnetPathsFor("ASP.NET") {
		bad[p] = 0xC0000BC0
	}
	installAddStatus(t, bad)
	_, _, err := openASPNETSource()
	if err == nil || errors.Is(err, errNotApplicable) {
		t.Fatalf("BC0 on every counter: err = %v, want a real error, not not-applicable", err)
	}

	gone := map[string]uint32{}
	for _, object := range aspnetObjects {
		for _, p := range aspnetPathsFor(object) {
			gone[p] = 0xC0000BB8
		}
	}
	installAddStatus(t, gone)
	_, _, err = openASPNETSource()
	if !errors.Is(err, errNotApplicable) {
		t.Fatalf("BB8 everywhere: err = %v, want not-applicable", err)
	}

	// BB8 for the first object but BC0 for the second: a typo on the way is an error.
	mixed := map[string]uint32{}
	for _, p := range aspnetPathsFor("ASP.NET") {
		mixed[p] = 0xC0000BB8
	}
	for _, p := range aspnetPathsFor("ASP.NET v4.0.30319") {
		mixed[p] = 0xC0000BC0
	}
	installAddStatus(t, mixed)
	if _, _, err = openASPNETSource(); err == nil || errors.Is(err, errNotApplicable) {
		t.Fatalf("BB8 then BC0: err = %v, want a real error", err)
	}
}

func TestCLRBadCounterNameIsAnErrorNotSilence(t *testing.T) {
	pdhExpandOne := func(pattern *uint16, buf *uint16, size *uint32) uintptr {
		return expandOne(windows.UTF16PtrToString(pattern), buf, size)
	}
	bad := map[string]uint32{}
	for _, p := range clrPaths {
		bad[p] = 0xC0000BC0
	}
	installAddStatus(t, bad)
	pdhExpandCall = pdhExpandOne
	if _, err := openCLRSource(); err == nil || errors.Is(err, errNotApplicable) {
		t.Fatalf("BC0 on every wildcard: err = %v, want a real error", err)
	}

	gone := map[string]uint32{}
	for _, p := range clrPaths {
		gone[p] = 0xC0000BB8
	}
	installAddStatus(t, gone)
	pdhExpandCall = pdhExpandOne
	_, err := openCLRSource()
	if !errors.Is(err, errNotApplicable) || notApplicableReason(err) != clrAbsentWhy {
		t.Fatalf("BB8 on every wildcard: err = %v, want not-applicable with the CLR reason", err)
	}
}

func TestTolerantWildBC0IsNotLeftOut(t *testing.T) {
	installAddStatus(t, map[string]uint32{wildExc: 0xC0000BC0})
	pdhExpandCall = func(pattern *uint16, buf *uint16, size *uint32) uintptr {
		return expandOne(windows.UTF16PtrToString(pattern), buf, size)
	}
	if src, err := NewPDHSourceTolerantWild([]string{wildMemID, wildExc}); err == nil {
		_ = src.Close()
		t.Fatal("a bad counter name on a wildcard must fail the source, not be left out")
	} else if errors.Is(err, errPDHMissing) {
		t.Fatalf("err = %v, BC0 must not look missing", err)
	}
}
