package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"api-audit-explorer/internal/keeper"
)

// deafListener accepts nothing and ignores Close until it is released: a call that never returns.
type deafListener struct{ accepting, release chan struct{} }

func newDeafListener() *deafListener {
	return &deafListener{accepting: make(chan struct{}), release: make(chan struct{})}
}

func (l *deafListener) Accept() (keeper.Conn, error) {
	close(l.accepting)
	<-l.release
	return nil, keeper.ErrListenerClosed
}

func (l *deafListener) Close() error { return nil }

// BL-1552: the service may say "running" only when the keeper can answer.
func TestBL1552KeeperIsReadyOnlyWhenItsPipeIsOpen(t *testing.T) {
	d := testDeps(nil)
	d.listen = func(string) (keeper.Listener, error) { return nil, errors.New("the pipe name is taken") }
	if err := serve(context.Background(), d, t.TempDir(), "p", nil, func() { t.Error("ready without a pipe") }); err == nil {
		t.Fatal("a keeper without a pipe must fail")
	}
	ctx, cancel := context.WithCancel(context.Background())
	ready, done := make(chan struct{}), make(chan error, 1)
	go func() {
		done <- serve(ctx, testDeps(keeper.NewMemoryListener()), t.TempDir(), "p", nil, func() { close(ready) })
	}()
	select {
	case <-ready:
	case <-time.After(5 * time.Second):
		t.Error("never ready")
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

// BL-1552: a call that never returns must not keep the key keeper in "stopping" for good.
func TestBL1552KeeperStopDoesNotWaitForever(t *testing.T) {
	old := stopLimit
	stopLimit = 50 * time.Millisecond
	defer func() { stopLimit = old }()
	l := newDeafListener()
	defer close(l.release)
	d := testDeps(nil)
	d.listen = func(string) (keeper.Listener, error) { return l, nil }
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- serveService(ctx, d, t.TempDir(), "p", nil, nil) }()
	<-l.accepting
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("a stop is not a failure (Windows would start the service again): %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the key keeper still waits for its call")
	}
}
