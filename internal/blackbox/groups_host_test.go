package blackbox

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// A real host error is returned as it always was; it is not a slow read.
func TestHostErrorStillFailsTheRound(t *testing.T) {
	boom := errors.New("boom")
	tcp := &deadlineGroup{name: "tcp", result: &TCPGroup{}}
	c := NewGroupCollector(&stubCollector{err: boom}, []Group{tcp}, NewBudget(15))
	if _, err := c.Collect(time.Unix(1000, 0)); !errors.Is(err, boom) {
		t.Fatalf("err = %v, want the host error", err)
	}
}

// gateHost is a host collector that can be made to hang inside its read, the way
// a stalled process enumeration does. While slow is false it answers at once.
type gateHost struct {
	slow    atomic.Bool
	release chan struct{}
}

func (h *gateHost) Collect(time.Time) (Sample, error) {
	if h.slow.Load() {
		<-h.release
	}
	v := 10.0
	return Sample{CPU: &v}, nil
}
func (h *gateHost) Close() error { return nil }

// TestSlowHostReadEndToEndThroughTheRecorder drives a real recorder, store and
// group collector through a 55 minute in-flight host read and back. The samples on
// disk keep the group but never a CPU of 0, the events open, repeat and close,
// and the state shows the plain warning only while it lasts (RV-BB-1, W-03).
func TestSlowHostReadEndToEndThroughTheRecorder(t *testing.T) {
	host := &gateHost{release: make(chan struct{})}
	host.slow.Store(true)
	tcp := &deadlineGroup{name: "tcp", result: &TCPGroup{RetransmitsPerSec: fp64(4)}}
	gc := NewGroupCollector(host, []Group{tcp}, NewBudget(15)).(*groupCollector)

	cfg := Default()
	cfg.Name = "box"
	cfg.Folder = t.TempDir()
	cfg.Record.LogsCatalogue = false
	clk := &clock{t: t0}
	st := openT(t, cfg.Folder, "run1", clk)
	var mono time.Duration
	r := NewRecorder(RecorderOptions{Config: cfg, Store: st, Collector: gc, Disk: &pctDisk{pct: 80}, RunID: "run1",
		Now: clk.now, Mono: func() time.Duration { return mono }})
	tick := func(d time.Duration) {
		clk.t = clk.t.Add(d)
		mono += d
		r.Tick(clk.t)
	}

	r.roundDeadline = time.Now().Add(100 * time.Millisecond)
	r.Tick(clk.t) // +0: the host read remains in flight
	r.roundDeadline = time.Time{}
	for i := 1; i <= 10; i++ {
		tick(5 * time.Minute) // +5 .. +50: the earlier read is still running (busy)
	}
	readBack := func() []Sample {
		t.Helper()
		got, _, err := ReadSamples(context.Background(), folderSource(t, st.Dir()), st.Manifest(), t0, t0.Add(8*time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	deriveNow := func() StateInfo {
		return DeriveState(StateInput{Placed: true, Reading: stReading(st.Manifest(), clk.t, nil), Recent: readBack()})
	}
	mid := deriveNow()
	if !strings.Contains(mid.Detail, HostSlowSentence) || mid.Tone != ToneWarn {
		t.Fatalf("state during the slow read: %+v", mid)
	}

	// The stuck read ends. Wait for the recorder's own slot to notice, then read.
	close(host.release)
	host.slow.Store(false)
	gc.innerW.wait(15 * time.Second)
	tick(5 * time.Minute) // +55: a full sample again

	m := st.Manifest()
	markers := eventsOfKinds(m, EventThrottled)
	if len(markers) != 6 {
		t.Fatalf("rate-limited host markers = %v, want six", markers)
	}
	for i, ev := range markers {
		if ev.Detail != "still-running:host" || !ev.T.Equal(t0.Add(time.Duration(i)*10*time.Minute)) {
			t.Fatalf("host marker %d = %+v", i, ev)
		}
	}
	if m.SampleCount() != 12 {
		t.Fatalf("samples %d, want 12: a slow host read must not cost the sample", m.SampleCount())
	}
	got, _, err := ReadSamples(context.Background(), folderSource(t, st.Dir()), m, t0, t0.Add(2*time.Hour))
	if err != nil || len(got) != 12 {
		t.Fatalf("read back %d samples: %v", len(got), err)
	}
	for i, s := range got {
		if s.TCP == nil || s.TCP.RetransmitsPerSec == nil || *s.TCP.RetransmitsPerSec != 4 {
			t.Fatalf("sample %d lost the group: %+v", i, s.TCP)
		}
		if i < 11 {
			word := MissingHostBusy
			if s.CPU != nil || !s.HostSkipped() || !missingHas(s, word) {
				t.Fatalf("sample %d: cpu %v missing %v, want no CPU and %q", i, s.CPU, s.Missing, word)
			}
			continue
		}
		if s.CPU == nil || *s.CPU != 10 || s.HostSkipped() {
			t.Fatalf("sample %d after the recovery: cpu %v missing %v", i, s.CPU, s.Missing)
		}
	}

	ev := eventsOfKinds(m, EventHostSlow, EventHostStillSlow, EventHostRecovered)
	want := []struct {
		at           time.Duration
		kind, detail string
	}{
		{0, EventHostSlow, codeHostBusy},
		{15 * time.Minute, EventHostStillSlow, "code=host-busy rounds=3"},
		{30 * time.Minute, EventHostStillSlow, "code=host-busy rounds=3"},
		{45 * time.Minute, EventHostStillSlow, "code=host-busy rounds=3"},
		{55 * time.Minute, EventHostRecovered, "rounds=11 seconds=3300"},
	}
	if len(ev) != len(want) {
		t.Fatalf("%d events, want %d: %+v", len(ev), len(want), ev)
	}
	for i, w := range want {
		if ev[i].Kind != w.kind || ev[i].Detail != w.detail || !ev[i].T.Equal(t0.Add(w.at)) {
			t.Fatalf("event %d = %s %q at +%s, want %s %q at +%s", i, ev[i].Kind, ev[i].Detail, ev[i].T.Sub(t0), w.kind, w.detail, w.at)
		}
	}
	// 11 of the 12 samples are still skipped, so the warning stays until the host read has been back for a while.
	if still := deriveNow(); !strings.Contains(still.Detail, HostSlowSentence) {
		t.Fatalf("one good round must not clear the warning at once: %+v", still)
	}
	for i := 0; i < 10; i++ {
		tick(5 * time.Minute) // full samples again; the newest 20 now hold 9 skipped
	}
	if after := deriveNow(); strings.Contains(after.Detail, HostSlowSentence) || after.Tone != ToneGood {
		t.Fatalf("the warning must go once the host read has been back: %+v", after)
	}
}
