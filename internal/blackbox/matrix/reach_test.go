package matrix

import (
	"os"
	"strings"
	"testing"
)

// BL-1171 is done when the expectations check runs in the fast gate and in the release check.
func TestBL1171ChecksRunInFastGateAndRelease(t *testing.T) {
	has := func(name string, b []byte, err error, want string) {
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(b), want) {
			t.Errorf("%s does not run the check: missing %q", name, want)
		}
	}
	b, err := os.ReadFile("../../../.github/workflows/fast-gate.yml")
	has("fast gate", b, err, "node tools/ci/check-blackbox-expectations.mjs --base")
	b, err = os.ReadFile("../../../tools/release/Preflight-Release.ps1")
	has("release pre-flight", b, err, "Invoke-PreflightGate 'Blackbox expectations'")
}
