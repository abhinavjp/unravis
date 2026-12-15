//go:build windows

package blackbox

import (
	"strings"
	"testing"
)

// The optional-wildcard open (review R-11): diskCpu's per-processor wildcards may fail for any reason without costing the
// group its disk and machine counters. Rigged on the fake PDH; no real counter is touched.

// diskCPURig answers the disk wildcards with one disk, and \Processor(*) with two cores and _Total, or with procStatus when
// it is not zero.
func diskCPURig(t *testing.T, procStatus uintptr) *fakePDHRig {
	t.Helper()
	return installFakePDH(t, func(pattern string, buf *uint16, size *uint32) uintptr {
		if strings.HasPrefix(pattern, `\Processor(*)`) {
			if procStatus != 0 {
				return procStatus
			}
			var out []string
			for _, inst := range []string{"0", "1", "_Total"} {
				out = append(out, strings.Replace(pattern, "(*)", "("+inst+")", 1))
			}
			return fillExpandBuf(out, buf, size)
		}
		return fillExpandBuf([]string{strings.Replace(pattern, "(*)", "(0 C:)", 1)}, buf, size)
	})
}

func pathSet(paths []string) map[string]int {
	m := map[string]int{}
	for _, p := range paths {
		m[p]++
	}
	return m
}

func TestDiskCPUProcessorWildcardFailureKeepsDiskAndTotals(t *testing.T) {
	for name, status := range map[string]uintptr{"no object": 0xC0000BB8, "other failure": 0xC0000BC6, "no instance": 0x800007D1} {
		t.Run(name, func(t *testing.T) {
			diskCPURig(t, status)
			src, err := NewPDHSourceTolerantOptional(diskCPUPaths(), diskCPUCorePaths())
			if err != nil {
				t.Fatalf("a failed \\Processor(*) must not fail diskCpu: %v", err)
			}
			defer func() { _ = src.Close() }()
			have := pathSet(src.Paths())
			for _, want := range []string{`\PhysicalDisk(0 C:)\Avg. Disk sec/Read`, `\Processor(_Total)\% DPC Time`, `\Processor(_Total)\% Interrupt Time`} {
				if have[want] != 1 {
					t.Errorf("%s held %d times, want 1 (Paths %v)", want, have[want], src.Paths())
				}
			}
			fields := map[string]bool{}
			for _, s := range diskCPUSpecs(src.Paths()) {
				fields[s.Field] = true
			}
			if !fields["dpcPct"] || !fields["interruptPct"] {
				t.Errorf("dpcPct/interruptPct specs missing: %v", fields)
			}
			for p := range have {
				if _, _, ok := cpuCoreCounter(p); ok {
					t.Errorf("a per-core counter was kept after the wildcard failed: %s", p)
				}
			}
			// A refresh while the wildcard still fails goes on and keeps the disk.
			if err := src.RefreshInstances(); err != nil {
				t.Fatalf("refresh with a failing optional wildcard: %v", err)
			}
			if pathSet(src.Paths())[`\PhysicalDisk(0 C:)\Avg. Disk sec/Read`] != 1 {
				t.Errorf("the disk counter left on refresh: %v", src.Paths())
			}
		})
	}
}

func TestDiskCPUProcessorWildcardAddsCoresNeverTotalTwice(t *testing.T) {
	diskCPURig(t, 0)
	src, err := NewPDHSourceTolerantOptional(diskCPUPaths(), diskCPUCorePaths())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = src.Close() }()
	check := func(when string) {
		have := pathSet(src.Paths())
		cores := 0
		for p, n := range have {
			if n != 1 {
				t.Errorf("%s: %s held %d times", when, p, n)
			}
			if _, _, ok := cpuCoreCounter(p); ok {
				cores++
			}
		}
		if cores != 3*2 {
			t.Errorf("%s: %d per-core handles, want 3 x 2 cores (Paths %v)", when, cores, src.Paths())
		}
		if have[`\Processor(_Total)\% Processor Time`] != 0 {
			t.Errorf("%s: the optional wildcard added _Total", when)
		}
	}
	check("open")
	if err := src.RefreshInstances(); err != nil {
		t.Fatal(err)
	}
	check("refresh")
}

func TestOptionalWildcardAddFailureRollsBack(t *testing.T) {
	rig := diskCPURig(t, 0)
	add := pdhAddCounterCall
	pdhAddCounterCall = func(query uintptr, path string) (uintptr, error) {
		if path == `\Processor(1)\% Processor Time` {
			return 0, &pdhStatusErr{call: "PdhAddCounter", path: path, code: 0xC0000BC6}
		}
		return add(query, path)
	}
	src, err := NewPDHSourceTolerantOptional(diskCPUPaths(), []string{`\Processor(*)\% Processor Time`})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = src.Close() }()
	if pathSet(src.Paths())[`\Processor(0)\% Processor Time`] != 0 {
		t.Errorf("core 0 was kept after core 1 failed to add: the pattern must be all or nothing (%v)", src.Paths())
	}
	removed := false
	for _, e := range rig.events {
		removed = removed || strings.HasPrefix(e, "remove:")
	}
	if !removed {
		t.Error("the handle added for core 0 was not removed again")
	}
}
