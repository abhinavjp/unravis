package dotnetdiag

import (
	"context"
	"os"
	"strconv"
	"testing"
	"time"
)

// Set UNRAVIS_DOTNET_PID to a running .NET process to read its counters for real.
func TestLiveCounters(t *testing.T) {
	pid, err := strconv.ParseUint(os.Getenv("UNRAVIS_DOTNET_PID"), 10, 32)
	if err != nil {
		t.Skip("UNRAVIS_DOTNET_PID not set")
	}
	s, err := OpenCounters(context.Background(), CLIDialer(), Target{PID: uint32(pid)})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(17 * time.Second)
	n := 0
	err = s.Latest(func(c Counter, v float64) {
		n++
		t.Logf("%s = %.2f", counterTable[c].name, v)
	})
	if err != nil {
		t.Fatal(err)
	}
	began := time.Now()
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	t.Logf("%d counters, stopped in %s", n, time.Since(began))
}
