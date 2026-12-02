package blackbox

import (
	"sync/atomic"
	"testing"
	"time"
)

// blockingVolumes holds every read until release is closed.
type blockingVolumes struct {
	release chan struct{}
	calls   atomic.Int32
	list    []VolumeRead
}

func (b *blockingVolumes) Volumes() []VolumeRead {
	b.calls.Add(1)
	<-b.release
	return b.list
}

func TestVolumesHungReadDoesNotStallTick(t *testing.T) {
	old := volumesWait
	volumesWait = 50 * time.Millisecond
	t.Cleanup(func() { volumesWait = old })
	b := &blockingVolumes{release: make(chan struct{}), list: []VolumeRead{fixedVol("C")}}
	c := volumeCache{lister: b}
	t0 := time.Unix(1000, 0)
	begin := time.Now()
	if got := c.get(t0); got != nil {
		t.Fatalf("got %+v, want none while the first read hangs", got)
	}
	if d := time.Since(begin); d > time.Second {
		t.Fatalf("get held the tick for %v", d)
	}
	begin = time.Now()
	c.get(t0.Add(2 * time.Minute))
	if d := time.Since(begin); d > time.Second || b.calls.Load() != 1 {
		t.Fatalf("second get took %v and made %d reads, want quick and 1", d, b.calls.Load())
	}
	close(b.release)
	var got []VolumeFree
	for i := 0; i < 200 && got == nil; i++ {
		got = c.get(t0.Add(3 * time.Minute))
		time.Sleep(5 * time.Millisecond)
	}
	if len(got) != 1 || got[0].D != "C" {
		t.Fatalf("got %+v, want C from the late read", got)
	}
	if b.calls.Load() != 1 {
		t.Fatalf("%d reads, want 1", b.calls.Load())
	}
}
