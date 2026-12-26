package main

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// BL-1551: a runner that does not end when it is told to stop (a driver call or a disk write that never returns) must not keep
// the SQL service in "stopping" for good: the update waits 30 seconds for that stop and then gives up.
func TestBL1551SQLServiceStopDoesNotWaitForeverForItsRunner(t *testing.T) {
	g := newSQLRig(t)
	old := sqlStopLimit
	sqlStopLimit = 50 * time.Millisecond
	defer func() { sqlStopLimit = old }()
	started, release, ended := make(chan struct{}), make(chan struct{}), make(chan struct{})
	g.d.sqlRun = func(context.Context, sqlRunOptions) error {
		defer close(ended)
		close(started)
		<-release // deaf to the stop
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- runSQLService(ctx, blackbox.Paths{ConfigPath: filepath.Join(g.env.prog, defaultConfigName)}, g.d, nil)
	}()
	defer func() { close(release); <-ended }()
	select {
	case <-started:
	case err := <-done:
		t.Fatalf("the service ended before the runner started: %v", err)
	}
	select {
	case err := <-done:
		t.Fatalf("the run ended without a stop: %v", err)
	case <-time.After(4 * sqlStopLimit): // the limit counts from the stop, never from the start
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("a stop is not a failure (Windows would start the service again): %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the SQL service still waits for its runner")
	}
}
