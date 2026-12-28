package blackbox

import (
	"testing"
	"time"
)

// BL-1501. A clock set back by an hour is ONE thing that happened. Every sample until the clock passed the old
// newest time raised its own clock-back event (and its own manifest write), so one correction pushed every earlier
// event (a crash, a disk-low pause, a restart) out of the 200-event window.
func TestStoreClockSetBackRaisesOneEventNotOnePerSample(t *testing.T) {
	dir := t.TempDir()
	c := &clock{t: t0}
	s := openT(t, dir, "r1", c)
	s.Event(EventCrashed, "crashes=1 at=2026-10-27T09:59:00Z") // evidence that must survive
	if err := s.Append(smp("r1", 1, t0.Add(time.Hour)), ""); err != nil {
		t.Fatal(err)
	}
	// The clock is set back one hour; 300 samples follow, 10 s apart, all before the old newest time.
	back := t0.Add(5 * time.Second)
	for i := 0; i < 300; i++ {
		c.t = back.Add(time.Duration(i) * 10 * time.Second)
		if err := s.Append(smp("r1", uint64(i+2), c.t), ""); err != nil {
			t.Fatal(err)
		}
	}
	m := s.Manifest()
	if n := countEvents(m, EventClockBack); n != 1 {
		t.Fatalf("%d clock-back events for one clock change, want 1", n)
	}
	if countEvents(m, EventCrashed) != 1 {
		t.Fatal("the crash event was pushed out of the event window")
	}
	if m.SampleCount() != 301 {
		t.Fatalf("samples %d, want 301", m.SampleCount())
	}

	// A second step back inside the same stretch is a new thing that happened.
	c.t = back.Add(-10 * time.Minute)
	if err := s.Append(smp("r1", 400, c.t), ""); err != nil {
		t.Fatal(err)
	}
	if n := countEvents(s.Manifest(), EventClockBack); n != 2 {
		t.Fatalf("%d clock-back events after a second step back, want 2", n)
	}
}

// While the clock is behind the old newest time, a hole in the samples is still a gap: the recorder was down for
// those minutes, whatever the newest time on record says.
func TestStoreGapIsStillSeenWhileTheClockIsBehind(t *testing.T) {
	dir := t.TempDir()
	c := &clock{t: t0}
	s := openT(t, dir, "r1", c)
	_ = s.Append(smp("r1", 1, t0.Add(time.Hour)), "")
	_ = s.Append(smp("r1", 2, t0.Add(10*time.Second)), "") // set back
	_ = s.Append(smp("r1", 3, t0.Add(25*time.Second)), "")
	if g := s.Manifest().Gaps; len(g) != 0 {
		t.Fatalf("no gap yet: %+v", g)
	}
	_ = s.Append(smp("r1", 4, t0.Add(10*time.Minute)), "") // nothing for almost ten minutes
	g := s.Manifest().Gaps
	if len(g) != 1 || !g[0].From.Equal(t0.Add(25*time.Second)) || !g[0].To.Equal(t0.Add(10*time.Minute)) {
		t.Fatalf("gaps %+v, want one from the last sample to this one", g)
	}
	// Once the clock is past the old newest time, the stretch it "jumped over" is not a second gap.
	_ = s.Append(smp("r1", 5, t0.Add(10*time.Minute+15*time.Second)), "")
	_ = s.Append(smp("r1", 6, t0.Add(time.Hour+10*time.Second)), "")
	if g := s.Manifest().Gaps; len(g) != 2 || !g[1].From.Equal(t0.Add(10*time.Minute+15*time.Second)) {
		t.Fatalf("gaps %+v", g)
	}
}
