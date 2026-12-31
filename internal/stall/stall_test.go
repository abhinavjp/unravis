package stall

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"
)

// It runs on synctest's own clock: on a busy PC a real sleep of 80 ms can take longer than the 400 ms limit.
func TestTouchKeepsItAliveAndSilenceEndsIt(t *testing.T) {
	synctest.Test(t, touchKeepsItAliveAndSilenceEndsIt)
}

func touchKeepsItAliveAndSilenceEndsIt(t *testing.T) {
	outer, stopOuter := With(context.Background(), 400*time.Millisecond)
	defer stopOuter()
	inner, stopInner := With(outer, 400*time.Millisecond)
	defer stopInner()
	child, stopChild := context.WithCancel(inner)
	defer stopChild()
	for range 10 {
		time.Sleep(80 * time.Millisecond)
		Touch(child)
	}
	if child.Err() != nil || outer.Err() != nil {
		t.Fatalf("a read that keeps moving was cut: %v, %v", child.Err(), outer.Err())
	}
	select {
	case <-child.Done():
	case <-time.After(10 * time.Second):
		t.Fatal("a silent read never ended")
	}
	if !errors.Is(child.Err(), context.DeadlineExceeded) || !errors.Is(context.Cause(child), context.DeadlineExceeded) {
		t.Fatalf("a stall must read as a time limit, got %v / %v", child.Err(), context.Cause(child))
	}
	Touch(child) // after the end: nothing
}

func TestCancelStillEndsIt(t *testing.T) {
	parent, cancelParent := context.WithCancel(context.Background())
	c, stop := With(parent, time.Hour)
	defer stop()
	cancelParent()
	select {
	case <-c.Done():
	case <-time.After(10 * time.Second):
		t.Fatal("the parent's cancel did not end it")
	}
	if !errors.Is(c.Err(), context.Canceled) {
		t.Fatalf("got %v", c.Err())
	}
	d, stopD := With(context.Background(), time.Hour)
	stopD()
	if !errors.Is(d.Err(), context.Canceled) {
		t.Fatalf("got %v", d.Err())
	}
	Touch(context.Background())
}
