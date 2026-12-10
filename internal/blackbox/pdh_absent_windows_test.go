//go:build windows

package blackbox

import (
	"errors"
	"strings"
	"testing"
)

// installAddStatus makes every plain add answer from status: a path missing from
// the map is added, a path with a code fails with that PDH status. It rides on
// the fake rig so no real counter is touched.
func installAddStatus(t *testing.T, status map[string]uint32) {
	t.Helper()
	installFakePDH(t, nil)
	add := pdhAddEnglishCall
	pdhAddEnglishCall = func(query uintptr, path string) (uintptr, error) {
		if code, bad := status[path]; bad {
			return 0, &pdhStatusErr{call: "PdhAddEnglishCounter", path: path, code: code}
		}
		return add(query, path)
	}
}

func TestPDHTolerantAllAbsentIsErrPDHAbsent(t *testing.T) {
	a, b := `\VM Memory\A`, `\VM Memory\B`

	installAddStatus(t, map[string]uint32{a: 0xC0000BB8, b: 0xC0000BB9})
	src, err := NewPDHSourceTolerant([]string{a, b})
	if err == nil {
		src.Close()
		t.Fatal("all adds absent: want an error")
	}
	if !errors.Is(err, errPDHNoCounters) || !errors.Is(err, errPDHAbsent) {
		t.Fatalf("all absent: err = %v, want both errPDHNoCounters and errPDHAbsent", err)
	}

	// A mixed failure (one absent, one other status) is not "absent".
	installAddStatus(t, map[string]uint32{a: 0xC0000BB8, b: 0xC0000BBC})
	src, err = NewPDHSourceTolerant([]string{a, b})
	if err == nil {
		src.Close()
		t.Fatal("mixed failure: want an error")
	}
	if !errors.Is(err, errPDHNoCounters) || errors.Is(err, errPDHAbsent) {
		t.Fatalf("mixed: err = %v, want errPDHNoCounters only", err)
	}

	// One counter added is a success even when the other is absent.
	installAddStatus(t, map[string]uint32{a: 0xC0000BB8})
	src, err = NewPDHSourceTolerant([]string{a, b})
	if err != nil {
		t.Fatalf("one counter added: err = %v, want success", err)
	}
	if got := src.Paths(); len(got) != 1 || got[0] != b {
		t.Errorf("Paths = %v, want only %q", got, b)
	}
	src.Close()
}

// A host that has no "% Processor Performance" counter (older Windows, a VM, a server edition): the diskCpu query still opens, keeps
// every other processor counter, and the missing one has no spec, so the series simply has no points for it.
func TestDiskCPUOpensWithoutProcessorPerformance(t *testing.T) {
	var fixed []string
	for _, p := range diskCPUPaths() {
		if !strings.HasPrefix(p, `\PhysicalDisk(`) { // the disk wildcards need a provider; the machine counters are the point here
			fixed = append(fixed, p)
		}
	}
	installAddStatus(t, map[string]uint32{perfPath: 0xC0000BB8}) // PDH_CSTATUS_NO_COUNTER
	src, err := NewPDHSourceTolerant(fixed)
	if err != nil {
		t.Fatalf("one absent counter must not fail the query: %v", err)
	}
	defer src.Close()
	have := map[string]bool{}
	for _, p := range src.Paths() {
		have[p] = true
	}
	if have[perfPath] {
		t.Errorf("Paths() lists the absent %s", perfPath)
	}
	if !have[`\Processor Information(_Total)\% Processor Utility`] || len(have) != len(fixed)-1 {
		t.Errorf("Paths() = %v, want every other machine counter kept", src.Paths())
	}
	for _, s := range diskCPUSpecs(src.Paths()) {
		if s.Field == "perfPct" {
			t.Errorf("a spec for the absent counter: %+v", s)
		}
	}
}
