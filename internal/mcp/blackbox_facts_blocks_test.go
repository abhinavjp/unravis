package mcp

import (
	"testing"

	"api-audit-explorer/internal/blackbox"
)

// The diagnostic blocks reach the tool's answer, cleaned of control characters.
func TestBlackboxFactsBlocksAreKeptAndCleaned(t *testing.T) {
	out := bbCleanFactsLatest(&BlackboxFactsLatest{Host: &blackbox.HostFacts{CPUModel: "Xeon\u0007", MemoryBytes: 1 << 60}})
	if out.Host == nil || out.Host.CPUModel != "Xeon" || out.Host.MemoryBytes != 1<<60 {
		t.Fatalf("host = %+v", out.Host)
	}
}
