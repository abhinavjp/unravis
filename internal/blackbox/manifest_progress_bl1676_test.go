package blackbox

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

type bl1676Rig struct {
	s           *Store
	dir         string
	now         time.Time
	full, small int
	bytes       int64
}

// bl1676Store is a recorder folder with a history (30 days of hours, 200 runs, 500 gaps) and every manifest write counted.
func bl1676Store(t *testing.T) *bl1676Rig {
	t.Helper()
	r := &bl1676Rig{dir: t.TempDir(), now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	s, err := OpenStore(r.dir, StoreOptions{Name: "x", IntervalSeconds: 15, RunID: "r", Now: func() time.Time { return r.now }})
	if err != nil {
		t.Fatal(err)
	}
	r.s = s
	// Windows cannot remove the temp folder while the current hour file is still open.
	t.Cleanup(func() { _ = s.Close("test done") })
	for i := range 720 {
		h := r.now.Add(-time.Duration(720-i) * time.Hour)
		s.m.Files = append(s.m.Files, FileEntry{Name: FileNameFor(h), Hour: h, Bytes: 1_600_000, Samples: 240, First: h, Last: h.Add(59*time.Minute + 45*time.Second)})
	}
	for i := range 200 {
		at := r.now.Add(-time.Duration(200-i) * time.Hour)
		s.m.Runs = append([]RunEntry{{ID: newRunID(), Start: at, Version: "0.1.0-rc.125", Stop: &at, Reason: "stopped", Self: &SelfStats{HeapMB: 11.5, PrivateMB: 73.1, Updated: at}}}, s.m.Runs...)
	}
	for i := range 500 {
		at := r.now.Add(-time.Duration(500-i) * time.Hour)
		s.m.Gaps = append(s.m.Gaps, Gap{From: at, To: at.Add(time.Minute), Seconds: 60, Cause: CauseLate})
	}
	prev := manifestWriteFn
	t.Cleanup(func() { manifestWriteFn = prev })
	manifestWriteFn = func(path string, data []byte, perm os.FileMode, sync bool) error {
		if filepath.Base(path) == ManifestName {
			r.full++
		} else {
			r.small++
		}
		r.bytes += int64(len(data))
		return prev(path, data, perm, false)
	}
	return r
}

func (r *bl1676Rig) run(t *testing.T, samples int) {
	t.Helper()
	for range samples {
		r.now = r.now.Add(15 * time.Second)
		if err := r.s.Append(Sample{T: r.now}, ""); err != nil {
			t.Fatal(err)
		}
		r.s.SetSelf(SelfStats{HeapMB: 12, PeakPrivateMB: 74, Updated: r.now})
	}
}

// A quiet day writes the whole manifest once an hour and the small file in between; before, all 145 writes were the whole file.
func TestBL1676QuietDayWritesTheWholeManifestHourly(t *testing.T) {
	r := bl1676Store(t)
	r.run(t, 24*60*4)
	whole, err := os.Stat(filepath.Join(r.dir, ManifestName))
	if err != nil {
		t.Fatal(err)
	}
	before := int64(r.full+r.small) * whole.Size()
	t.Logf("whole=%d small=%d bytes=%d, all whole=%d", r.full, r.small, r.bytes, before)
	if r.full > 26 || r.small < 100 || r.bytes*4 > before {
		t.Fatalf("whole=%d small=%d bytes=%d of %d", r.full, r.small, r.bytes, before)
	}
	if n, b := r.s.ManifestWritten(); n != r.full+r.small+1 || b <= r.bytes { // +1: the write of the open
		t.Fatalf("the store counts %d writes, %d bytes", n, b)
	}
}

// What a reader and the next start see between two whole writes is what the recorder holds, as when the whole file was written.
func TestBL1676ProgressLosesNothing(t *testing.T) {
	r := bl1676Store(t)
	r.run(t, 2*60*4+25*4) // 25 minutes into an hour
	if r.small == 0 {
		t.Fatal("no small write in 25 quiet minutes")
	}
	want := r.s.Manifest()
	disk, err := ReadManifest(r.dir)
	if err != nil {
		t.Fatal(err)
	}
	mr, err := NewFolderSource(Location{Kind: LocFolder, Path: r.dir}).Manifest(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for name, m := range map[string]Manifest{"start": disk, "folder reader": mr.Manifest} {
		w, g := want.Files[len(want.Files)-1], m.Files[len(m.Files)-1]
		if g.Name != w.Name || w.Samples-g.Samples > 10*4 || g.Samples < 15*4 || !m.Updated.Equal(want.Updated) {
			t.Errorf("%s: newest file %+v, the recorder holds %+v", name, g, w)
		}
		if self := m.Runs[len(m.Runs)-1].Self; self == nil || self.PeakPrivateMB != 74 {
			t.Errorf("%s: the run's own figures are gone: %+v", name, self)
		}
		if len(m.Files) != len(want.Files) || len(m.Gaps) != len(want.Gaps) || len(m.Events) != len(want.Events) {
			t.Errorf("%s: history differs", name)
		}
	}
	if !mr.Manifest.LastSample.Equal(r.now) || !mr.Manifest.Files[len(mr.Manifest.Files)-1].Last.Equal(r.now) {
		t.Errorf("a folder reader sees the newest sample at %v, want %v", mr.Manifest.LastSample, r.now)
	}

	// A crash here (no Close): the next start counts every sample and keeps the run's figures.
	r.now = r.now.Add(20 * time.Second)
	s2, err := OpenStore(r.dir, StoreOptions{Name: "x", IntervalSeconds: 15, RunID: "r2", Now: func() time.Time { return r.now }})
	if err != nil {
		t.Fatal(err)
	}
	m := s2.Manifest()
	if got, w := m.Files[len(m.Files)-1], want.Files[len(want.Files)-1]; got.Samples != w.Samples || got.Bytes != w.Bytes {
		t.Errorf("after a crash: %+v, want %+v", got, w)
	}
	if self := m.Runs[len(m.Runs)-2].Self; self == nil || self.PeakPrivateMB != 74 {
		t.Errorf("after a crash the run's own figures are gone: %+v", self)
	}
	_ = s2.Close("stopped")
}

// Anything the small file does not carry still causes a whole write, and a small file that is stale, of another run or broken is ignored.
func TestBL1676ProgressNeverHidesAChange(t *testing.T) {
	r := bl1676Store(t)
	r.run(t, 11*4)
	full := r.full
	r.s.mu.Lock()
	r.s.event(r.now, EventHousekeeping, "noted in memory only")
	r.s.mu.Unlock()
	r.run(t, 11*4)
	m, err := ReadManifest(r.dir)
	if err != nil || r.full == full || m.Events[len(m.Events)-1].Detail != "noted in memory only" {
		t.Fatalf("an event held in memory was not written by the periodic write (whole writes %d to %d, err %v)", full, r.full, err)
	}

	r.run(t, 11*4)
	good, err := os.ReadFile(filepath.Join(r.dir, ManifestProgressName))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(r.dir, ManifestName))
	if err != nil {
		t.Fatal(err)
	}
	var p manifestProgress
	if err := json.Unmarshal(good, &p); err != nil {
		t.Fatal(err)
	}
	edit := func(f func(*manifestProgress)) []byte { q := p; f(&q); b, _ := json.Marshal(q); return b }
	for name, b := range map[string][]byte{
		"another run":  edit(func(q *manifestProgress) { q.Run = "other" }),
		"older":        edit(func(q *manifestProgress) { q.Updated = time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC) }),
		"another file": edit(func(q *manifestProgress) { q.File.Name = "../x" }),
		"half written": good[:len(good)/2],
	} {
		var got, want Manifest
		if json.Unmarshal(raw, &got) != nil || json.Unmarshal(raw, &want) != nil {
			t.Fatal("manifest does not read")
		}
		if got.applyProgress(b) || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: the progress file was used", name)
		}
	}
	var got Manifest
	_ = json.Unmarshal(raw, &got)
	if !got.applyProgress(good) {
		t.Error("the good progress file was ignored")
	}
	if err := r.s.Close("stopped"); err != nil {
		t.Fatal(err)
	}
	if m, err := ReadManifest(r.dir); err != nil || m.State != ManifestStopped {
		t.Errorf("after a stop: state %q, err %v", m.State, err)
	}
	if _, err := RemoveRecordings(r.dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(r.dir, ManifestProgressName)); !errors.Is(err, os.ErrNotExist) {
		t.Error("the progress file stays after the recordings are removed")
	}
}

type bl1676Elev struct {
	runs int
	err  error
}

func (e *bl1676Elev) Run(context.Context, string, []string, bool) ([]byte, error) {
	e.runs++
	if e.err != nil {
		return nil, e.err
	}
	return []byte(`{"ok":true}`), nil
}

// A recorder program that cannot answer is started once per statusFreshFor, not on every load of the page; "Check again" still asks.
func TestBL1676FailedStatusAskIsReused(t *testing.T) {
	e := &bl1676Elev{err: errors.New("no answer")}
	a := &SQLStatusAsker{Elev: e, Program: "p"}
	for range 10 {
		if _, err := a.SQLStatus(context.Background()); err == nil {
			t.Fatal("the failure was hidden")
		}
	}
	if e.runs != 1 {
		t.Fatalf("10 loads started the program %d times", e.runs)
	}
	e.err = nil
	if out, err := a.SQLStatus(FreshSQLStatus(context.Background())); err != nil || len(out) == 0 || e.runs != 2 {
		t.Fatalf("a fresh ask: %s, %v, %d runs", out, err, e.runs)
	}
	if out, err := a.SQLStatus(context.Background()); err != nil || len(out) == 0 || e.runs != 2 {
		t.Fatalf("after a good answer: %s, %v, %d runs", out, err, e.runs)
	}

	// A caller that left (a closed page) is not a failure of the program.
	gone, cancel := context.WithCancel(context.Background())
	cancel()
	e2 := &bl1676Elev{err: context.Canceled}
	b := &SQLStatusAsker{Elev: e2, Program: "p"}
	_, _ = b.SQLStatus(gone)
	e2.err = nil
	if _, err := b.SQLStatus(context.Background()); err != nil {
		t.Fatalf("a cancelled ask was kept: %v", err)
	}
}
