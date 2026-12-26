package clioffline

import (
	"encoding/json"
	"strings"
	"testing"

	"api-audit-explorer/internal/blackbox"
)

// TestBL818GroupTCPShowsTheShare: --group tcp prints the share worked out from the recorded counts.
func TestBL818GroupTCPShowsTheShare(t *testing.T) {
	var s blackbox.Sample
	line := `{"v":1,"run":"r","seq":1,"t":"2026-12-26T10:00:00Z","tcp":{"dynamicPorts":{"v4":{"rangeStart":49152,"rangePorts":16384,"timeWait":9000,"timeWaitInRange":8192}}}}`
	if err := json.Unmarshal([]byte(line), &s); err != nil {
		t.Fatal(err)
	}
	out, err := json.Marshal(onlyGroup([]blackbox.Sample{s}, "tcp"))
	if err != nil || !strings.Contains(string(out), `"timeWaitPctOfRange":50`) {
		t.Fatalf("%s %v", out, err)
	}
}
