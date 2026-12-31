package server

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// BL-843: a hung service scan must not stall the tray.
func TestBL843HungScanDoesNotStallTheTrayLook(t *testing.T) {
	old := glanceScanWait
	glanceScanWait = 20 * time.Millisecond
	release := make(chan struct{})
	var calls atomic.Int32
	g := &BlackboxGlancer{hub: newBlackboxHub(BlackboxDeps{Scan: func() (blackbox.LocalFound, error) {
		calls.Add(1)
		<-release
		return blackbox.LocalFound{Installed: true}, nil
	}})}
	t.Cleanup(func() { glanceScanWait = old })
	for range 3 {
		if f := g.scanWithin(context.Background()); f != nil {
			t.Fatalf("a hung scan answered %+v", f)
		}
	}
	if n := calls.Load(); n != 1 {
		t.Fatalf("%d scans started while one hangs, want 1", n)
	}
	close(release)
	glanceScanWait = 5 * time.Second
	if f := g.scanWithin(context.Background()); f == nil || !f.Installed {
		t.Fatalf("after the hang the scan answered %+v", f)
	}
}
