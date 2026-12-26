package blackbox

import (
	"context"
	"testing"
	"time"
)

type panickingLister struct{}

func (panickingLister) Volumes() []VolumeRead { panic("boom") }

// BL-1504: a panic in a background read must not end the recorder process.
func TestBL1504BackgroundReadPanicsDoNotEndTheRecorder(t *testing.T) {
	c := &volumeCache{lister: panickingLister{}}
	if got := c.get(time.Unix(1000, 0)); len(got) != 0 {
		t.Errorf("volumes = %v", got)
	}

	opened := make(chan struct{})
	g := &tcpGroup{owned: true, openWild: func([]string) (CounterSource, error) {
		defer close(opened)
		panic("boom")
	}}
	g.upgrade()
	<-opened
	select {
	case p := <-g.warm:
		if p != nil {
			t.Errorf("source = %v, want none", p)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the failed open never answered")
	}

	was := openNetCoreSession
	defer func() { openNetCoreSession = was }()
	openNetCoreSession = func(context.Context, uint32, int64) (netCoreSession, error) { panic("boom") }
	if s, err := openNetCoreSessionSafe(context.Background(), 1, 1); s != nil || err == nil {
		t.Errorf("session = %v, err = %v", s, err)
	}
}
