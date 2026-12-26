package main

import (
	"context"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// BL-1552: a recorder that does not end when it is told to stop (a disk write that never returns) must not keep the service in
// "stopping" for good: the update waits 30 seconds for that stop and then gives up.
func TestBL1552RecorderServiceStopDoesNotWaitForever(t *testing.T) {
	old := hostStopLimit
	hostStopLimit = 50 * time.Millisecond
	defer func() { hostStopLimit = old }()
	started, release := make(chan struct{}), make(chan struct{})
	defer close(release)
	d := deps{hostRun: func(context.Context, blackbox.HostOptions) error {
		close(started)
		<-release // deaf to the stop
		return nil
	}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- runHostService(ctx, d, blackbox.HostOptions{}) }()
	<-started
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("a stop is not a failure (Windows would start the service again): %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the recorder service still waits for its recorder")
	}
}
