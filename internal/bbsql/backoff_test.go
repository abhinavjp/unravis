package bbsql

import (
	"encoding/json"
	"io/fs"
	"testing"
	"time"
)

// fakeDisk swaps the persistence seam for an in-memory map (no real disk).
func fakeDisk(t *testing.T) map[string][]byte {
	t.Helper()
	files := map[string][]byte{}
	oldRead, oldWrite := readFile, writeFile
	readFile = func(p string) ([]byte, error) {
		b, ok := files[p]
		if !ok {
			return nil, fs.ErrNotExist
		}
		return b, nil
	}
	writeFile = func(p string, b []byte) error {
		files[p] = append([]byte(nil), b...)
		return nil
	}
	t.Cleanup(func() { readFile, writeFile = oldRead, oldWrite })
	return files
}

func TestBackoffDoubles(t *testing.T) {
	s := NewState()
	want := []time.Duration{
		30 * time.Second, 60 * time.Second, 120 * time.Second,
		240 * time.Second, 480 * time.Second,
		15 * time.Minute, 15 * time.Minute, 15 * time.Minute, 15 * time.Minute,
	}
	for i, w := range want {
		s.OnFailure(false, false)
		if s.Interval != w {
			t.Fatalf("failure %d: interval = %v, want %v", i+1, s.Interval, w)
		}
		if s.Interval < BaseInterval || s.Interval > MaxInterval {
			t.Fatalf("failure %d: interval %v out of bounds", i+1, s.Interval)
		}
		if s.State != StateBackingOff || s.AutoOff {
			t.Fatalf("failure %d: state = %q autoOff = %v", i+1, s.State, s.AutoOff)
		}
	}
}

func TestBackoffTenFailuresAutoOff(t *testing.T) {
	s := NewState()
	for i := 0; i < 9; i++ {
		s.OnFailure(false, false)
	}
	if s.AutoOff {
		t.Fatal("auto-off before ten failures")
	}
	s.OnFailure(false, false)
	if !s.AutoOff || s.State != StateAutoOff {
		t.Fatalf("after ten failures: autoOff = %v state = %q", s.AutoOff, s.State)
	}
	if s.Interval != MaxInterval {
		t.Fatalf("interval = %v, want cap %v", s.Interval, MaxInterval)
	}
}

func TestBackoffPermissionAutoOff(t *testing.T) {
	s := NewState()
	s.OnFailure(true, false)
	if !s.AutoOff || s.State != StateDenied {
		t.Fatalf("permission failure: autoOff = %v state = %q", s.AutoOff, s.State)
	}
}

func TestBackoffCeilingAutoOff(t *testing.T) {
	s := NewState()
	s.OnFailure(false, true)
	if !s.AutoOff || s.State != StateDenied {
		t.Fatalf("ceiling failure: autoOff = %v state = %q", s.AutoOff, s.State)
	}
}

func TestAutoOffSurvivesReload(t *testing.T) {
	files := fakeDisk(t)
	path := StatePath(`C:\svc`)
	s := NewState()
	s.OnFailure(true, false) // immediate denied auto-off
	if err := Save(path, s); err != nil {
		t.Fatal(err)
	}
	// Only fixed fields are persisted (no error text or instance names).
	var raw map[string]any
	if err := json.Unmarshal(files[path], &raw); err != nil {
		t.Fatal(err)
	}
	for k := range raw {
		switch k {
		case "interval", "failures", "autoOff", "slowStrikes", "state":
		default:
			t.Fatalf("unexpected persisted field %q", k)
		}
	}
	// Two "restarts": Load keeps auto-off; success cannot clear it either.
	for i := 0; i < 2; i++ {
		got, err := Load(path)
		if err != nil {
			t.Fatal(err)
		}
		if !got.AutoOff || got.State != StateDenied {
			t.Fatalf("reload %d: autoOff = %v state = %q", i, got.AutoOff, got.State)
		}
		got.OnSuccess()
		if !got.AutoOff {
			t.Fatal("OnSuccess cleared persisted auto-off")
		}
	}
	// Ten-failure auto-off also survives, and a tampered "on" label cannot
	// re-enable a persisted auto-off.
	s2 := NewState()
	for i := 0; i < 10; i++ {
		s2.OnFailure(false, false)
	}
	if err := Save(path, s2); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil || !got.AutoOff || got.State != StateAutoOff {
		t.Fatalf("ten-failure reload: %+v err = %v", got, err)
	}
	// W7-04: an incomplete record whose latch disagrees with its label is REFUSED
	// outright, not silently relabelled. The outcome is still fail-closed auto-off,
	// but now with an explicit fixed reason instead of a guessed enabled state.
	files[path] = []byte(`{"autoOff":true,"state":"on","interval":15000000000}`)
	got, err = Load(path)
	if err == nil || !got.AutoOff || got.State != StateAutoOff {
		t.Fatalf("tampered reload: %+v err = %v, want a refusal and auto-off", got, err)
	}
}

func TestOwnerEnableClears(t *testing.T) {
	fakeDisk(t)
	path := StatePath(`C:\svc`)
	s := NewState()
	s.OnFailure(true, false)
	s.OnSuccess()
	if !s.AutoOff {
		t.Fatal("success cleared auto-off")
	}
	OwnerEnable(&s)
	if s.AutoOff || s.State != StateOn || s.Interval != BaseInterval || s.Failures != 0 {
		t.Fatalf("after OwnerEnable: %+v", s)
	}
	if err := Save(path, s); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil || got.AutoOff || got.State != StateOn {
		t.Fatalf("reload after owner enable: %+v err = %v", got, err)
	}
}

// BL-812: slow demotion by duration is removed. OnSlow is a no-op.
func TestSlowDemotionRemoved(t *testing.T) {
	limit := 15 * time.Second
	s := NewState()
	// OnSlow no longer changes the interval or increments SlowStrikes.
	s.OnSlow(8*time.Second, limit)
	s.OnSlow(8*time.Second, limit)
	s.OnSlow(8*time.Second, limit)
	if s.Interval != BaseInterval {
		t.Fatalf("OnSlow changed interval: %v", s.Interval)
	}
	if s.SlowStrikes != 0 {
		t.Fatalf("OnSlow incremented SlowStrikes: %d", s.SlowStrikes)
	}
}

// BL-812: OnSuccess no longer has a slow floor; recovery is always to BaseInterval.
func TestOnSuccessNoSlowFloor(t *testing.T) {
	s := NewState()
	s.Interval = 60 * time.Second // simulate old demoted state
	s.OnSuccess()
	// After BL-812, OnSuccess always recovers toward BaseInterval.
	if s.Interval != 30*time.Second {
		t.Fatalf("interval after success = %v, want 30s (no slow floor)", s.Interval)
	}
	s.OnSuccess()
	if s.Interval != BaseInterval {
		t.Fatalf("interval after second success = %v, want %v", s.Interval, BaseInterval)
	}
}

func TestSuccessRecoversBackoff(t *testing.T) {
	s := NewState()
	for i := 0; i < 3; i++ {
		s.OnFailure(false, false)
	}
	if s.Interval != 120*time.Second || s.State != StateBackingOff {
		t.Fatalf("setup: %+v", s)
	}
	want := []time.Duration{60 * time.Second, 30 * time.Second, 15 * time.Second, 15 * time.Second}
	for _, w := range want {
		s.OnSuccess()
		if s.Interval != w {
			t.Fatalf("interval = %v, want %v", s.Interval, w)
		}
		if s.AutoOff || s.State != StateOn || s.Failures != 0 {
			t.Fatalf("unexpected state: %+v", s)
		}
	}
}

func TestLoadMissingFileStartsOn(t *testing.T) {
	fakeDisk(t)
	s, err := Load(StatePath(`C:\svc`))
	if err != nil || s.AutoOff || s.State != StateOn || s.Interval != BaseInterval {
		t.Fatalf("fresh load: %+v err = %v", s, err)
	}
}

func TestLoadCorruptFailsClosed(t *testing.T) {
	files := fakeDisk(t)
	path := StatePath(`C:\svc`)
	files[path] = []byte("{not json")
	s, err := Load(path)
	if err == nil {
		t.Fatal("expected error for corrupt state")
	}
	if !s.AutoOff || s.State != StateAutoOff {
		t.Fatalf("corrupt state must fail closed (auto-off): %+v", s)
	}
}

// BL-812: an old state.json holding "slowStrikes": 5 still loads and the
// interval is not forced to 60 s.
func TestLoadOldStateWithSlowStrikes(t *testing.T) {
	files := fakeDisk(t)
	path := StatePath(`C:\svc`)
	// Persisted state with slowStrikes from before BL-812.
	files[path] = []byte(`{"interval":60000000000,"failures":0,"autoOff":false,"slowStrikes":5,"state":"on"}`)
	s, err := Load(path)
	if err != nil {
		t.Fatalf("load failed: %v", err)
	}
	// The old slowStrikes value is loaded but has no effect on the interval.
	if s.SlowStrikes != 5 {
		t.Fatalf("SlowStrikes = %d, want 5 (loaded from old state)", s.SlowStrikes)
	}
	// The interval is whatever was persisted, not forced to DemotedInterval.
	if s.Interval != 60*time.Second {
		t.Fatalf("Interval = %v, want 60s (as persisted)", s.Interval)
	}
	// OnSuccess recovers from the loaded 60 s, not bound by the old slow floor: the old floor would hold it at 60 s.
	s.OnSuccess()
	if s.Interval != 30*time.Second {
		t.Fatalf("after OnSuccess: interval = %v, want 30s (halved from the loaded 60s, no slow floor)", s.Interval)
	}
}
