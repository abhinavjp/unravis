package server

import (
	"testing"
	"time"
)

// BL-731: a pulled recording is picked by a name that says which machine and when it was pulled.
func TestPulledRecordingNameHasMachineAndPullTime(t *testing.T) {
	at := time.Date(2026, 11, 28, 15, 20, 0, 0, time.Local)
	for _, c := range []struct{ machine, want string }{
		{"BG-SRV-01", "web / BG-SRV-01 (pulled 28 Nov 15:20)"},
		{"", "web (pulled 28 Nov 15:20)"},
	} {
		if got := srvPulledName("web", c.machine, at); got != c.want {
			t.Errorf("name = %q, want %q", got, c.want)
		}
	}
}
