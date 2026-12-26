//go:build windows

package blackbox

// Backlog: BL-818.

import (
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"testing"
	"time"
	"unsafe"
)

// netshRange is the range netsh shows. Its labels are translated, its two numbers are not: start port, then count.
func netshRange(t *testing.T, family string) portRange {
	t.Helper()
	out, err := exec.Command("netsh", "int", family, "show", "dynamicport", "tcp").CombinedOutput() //nolint:gosec // fixed words
	if err != nil {
		t.Skipf("netsh int %s: %v", family, err)
	}
	m := regexp.MustCompile(`(?m):\s*(\d+)\s*$`).FindAllStringSubmatch(string(out), -1)
	if len(m) != 2 {
		t.Skipf("netsh output has %d numbers, want 2: %q", len(m), out)
	}
	start, _ := strconv.Atoi(m[0][1])
	ports, _ := strconv.Atoi(m[1][1])
	return portRange{uint32(start), uint32(ports)} //nolint:gosec // port numbers
}

func TestRealDynamicPortRangeMatchesNetsh(t *testing.T) {
	began := time.Now()
	got, why := readDynamicPortRange()
	t.Logf("range %+v, reason %q, first read took %s", got, why, time.Since(began))
	switch why {
	case "":
	case noRangeWMIDown, noRangeDenied:
		t.Skipf("WMI cannot be read here: %s", why)
	default:
		t.Fatalf("the real read failed: %s", why)
	}
	if want := netshRange(t, "ipv4"); got != want {
		t.Fatalf("WMI says %+v, netsh ipv4 says %+v", got, want)
	}
	// Only logged: no document says the class gives the IPv6 range, so it is not recorded as such.
	t.Logf("netsh ipv6 says %+v", netshRange(t, "ipv6"))
}

func TestRealDynamicPortRangeLeavesNothingBehind(t *testing.T) {
	if _, why := readDynamicPortRange(); why != "" {
		t.Skipf("no range here: %s", why)
	}
	before := runtime.NumGoroutine()
	for range 20 {
		if _, why := readDynamicPortRange(); why != "" {
			t.Fatalf("a repeated read failed: %s", why)
		}
	}
	if after := runtime.NumGoroutine(); after > before {
		t.Fatalf("goroutines %d, then %d", before, after)
	}
}

func TestRealIPv6TableIsRead(t *testing.T) {
	n, full, err := tcp6TimeWaitCount()
	if err != nil || !full {
		t.Fatalf("GetTcp6Table2: %d %v %v", n, full, err)
	}
	t.Logf("IPv6 TIME_WAIT: %d", n)
}

func TestVariantAndRawCounterLayout(t *testing.T) {
	if want := uintptr(8) + 2*unsafe.Sizeof(uintptr(0)); unsafe.Sizeof(variant{}) < want {
		t.Fatalf("variant is %d bytes", unsafe.Sizeof(variant{}))
	}
	if off := unsafe.Offsetof(pdhRawCounter{}.firstValue); off != 16 {
		t.Fatalf("firstValue at %d, want 16", off)
	}
}

// TestRealRawCounter proves the raw read vm-probe uses, on a counter every Windows has: uptime ticks never go back.
func TestRealRawCounter(t *testing.T) {
	const path = `\System\System Up Time`
	src, err := NewPDHSource([]string{path})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = src.Close() }()
	if _, err := src.Collect(); err != nil {
		t.Fatal(err)
	}
	raw, ok := src.RawCounters()[path]
	if !ok || raw.First == 0 || raw.Type != "0x30240500" { // PERF_ELAPSED_TIME
		t.Fatalf("raw = %+v, %v", raw, ok)
	}
}
