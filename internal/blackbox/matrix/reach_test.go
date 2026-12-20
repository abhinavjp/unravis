package matrix

import (
	"os"
	"strings"
	"testing"
)

// BL-1171 is done when the expectations check runs in the fast gate and in the release check.
func TestBL1171ChecksRunInFastGateAndRelease(t *testing.T) {
	for file, want := range map[string]string{
		"../../../.github/workflows/fast-gate.yml":     "node tools/ci/check-blackbox-expectations.mjs --base",
		"../../../tools/release/Preflight-Release.ps1": "Invoke-PreflightGate 'Blackbox expectations'",
	} {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(b), want) {
			t.Errorf("%s does not run the check: missing %q", file, want)
		}
	}
}
