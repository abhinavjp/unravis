package cmdtree

import (
	"runtime"
	"testing"
)

// A reader that cannot tell who runs it refuses the per-user logs on Windows (fail closed), and the service accounts of session 0 count
// as SYSTEM: their per-user logs belong to no person.
func TestCallerIsSystemFailsClosed(t *testing.T) {
	for _, tc := range []struct {
		sid, goos string
		want      bool
	}{
		{"S-1-5-18", "windows", true},
		{"S-1-5-19", "windows", true},
		{"S-1-5-20", "windows", true},
		{"unknown", "windows", true},
		{"", "windows", true},
		{"S-1-5-21-1-2-3-1001", "windows", false},
		{"unknown", "linux", false},
	} {
		if got := callerIsSystem(tc.sid, tc.goos); got != tc.want {
			t.Errorf("callerIsSystem(%q, %q) = %v, want %v", tc.sid, tc.goos, got, tc.want)
		}
	}
}

// The real environment of the ops logs verbs uses it: on Windows an unreadable token (callerInfo's "unknown") refuses the per-user logs.
func TestOpsLogsEnvTreatsAnUnknownCallerAsSystemOnWindows(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("callerInfo says unknown for every caller off Windows")
	}
	old := opsCaller
	t.Cleanup(func() { opsCaller = old })
	opsCaller = func() (string, string) { return "unknown", "unknown" }
	if !opsLogsEnv().CallerSystem {
		t.Fatal("a caller whose identity could not be read may read the per-user logs")
	}
}
