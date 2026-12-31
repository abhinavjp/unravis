package server

import (
	"slices"
	"testing"

	"api-audit-explorer/internal/blackbox"
)

// BL-1008f: a recorder that found none of the watched Windows services writes no services block and names the group in each
// sample's absent list. The series route already turns that into notHere (BL-1173), which the Windows services card reads to say
// "None of the watched services is installed on this server." An older recording without the list says nothing. Synthetic samples.
func TestBL1008fSeriesSaysServicesNotHere(t *testing.T) {
	absent := func(i int) blackbox.Sample {
		s := svcSample(i, nil)
		s.Absent = []string{"services"}
		return s
	}
	ans := svcBuild(t, []blackbox.Sample{absent(0), absent(1), absent(2)})
	if !slices.Contains(ans.NotHere, "services") {
		t.Fatalf("notHere = %v, want services", ans.NotHere)
	}
	if old := svcBuild(t, []blackbox.Sample{svcSample(0, nil), svcSample(1, nil)}); slices.Contains(old.NotHere, "services") {
		t.Errorf("an older recording says services do not apply: %v", old.NotHere)
	}
	// A window that read services is never "not here", even when the newest reading says so.
	mixed := svcBuild(t, []blackbox.Sample{svcSample(0, &blackbox.ServicesGroup{Items: []blackbox.ServiceRow{svcRow("W3SVC", 4, 0, nil)}}), absent(1)})
	if slices.Contains(mixed.NotHere, "services") {
		t.Errorf("services read in the window, yet notHere = %v", mixed.NotHere)
	}
}
