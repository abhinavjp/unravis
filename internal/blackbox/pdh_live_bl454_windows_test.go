//go:build windows

package blackbox

import (
	"testing"
	"time"
)

// BL-454: the real PDH provider on a Windows machine gives a readable processor counter and lists real processes. It asks for no
// particular load, so it does not depend on how busy the machine is. PDH needs no administrator rights for these counters.
func TestBL454RealPDHCountersReadable(t *testing.T) {
	src, err := NewPDHSource([]string{`\Processor(_Total)\% Processor Time`, `\Memory\Available Bytes`})
	if err != nil {
		t.Skipf("PDH is not available on this machine: %v", err)
	}
	defer src.Close()
	if _, err := src.Collect(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1100 * time.Millisecond) // a rate counter needs two samples; a longer gap is harmless
	rs, err := src.Collect()
	if err != nil {
		t.Fatal(err)
	}
	if len(rs) != 2 {
		t.Fatalf("readings = %+v, want two", rs)
	}
	for _, r := range rs {
		if !r.OK || r.Value < 0 {
			t.Errorf("reading %+v, want a readable value of zero or more", r)
		}
	}

	procs, err := NewPDHSource([]string{`\Process(*)\ID Process`})
	if err != nil {
		t.Fatal(err)
	}
	defer procs.Close()
	if len(procs.Paths()) == 0 {
		t.Fatal("the process wildcard expanded to no instances")
	}
	if err := procs.RefreshInstances(); err != nil {
		t.Fatal(err)
	}
	if len(procs.Paths()) == 0 {
		t.Fatal("RefreshInstances lost all instances")
	}
}
