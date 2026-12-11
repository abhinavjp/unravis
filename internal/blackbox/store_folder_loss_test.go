package blackbox

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func countEvents(m Manifest, kind string) int {
	n := 0
	for _, e := range m.Events {
		if e.Kind == kind {
			n++
		}
	}
	return n
}

func TestFolderLossManifestDeletedWhileOpen(t *testing.T) {
	dir := t.TempDir()
	c := &clock{t: t0}
	s := openT(t, dir, "r1", c)

	if err := s.Append(smp("r1", 1, t0), ""); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, ManifestName)); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadManifest(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected missing manifest, got %v", err)
	}

	c.t = t0.Add(folderCheckEvery)
	if err := s.Append(smp("r1", 2, c.t), ""); err != nil {
		t.Fatal(err)
	}

	m, err := ReadManifest(dir)
	if err != nil {
		t.Fatalf("manifest should be readable after tick: %v", err)
	}
	if !hasEvent(m, EventManifestRebuilt) {
		t.Fatalf("expected %s event, got %+v", EventManifestRebuilt, m.Events)
	}

	c.t = c.t.Add(5 * time.Second)
	if err := s.Append(smp("r1", 3, c.t), ""); err != nil {
		t.Fatalf("append after rebuild failed: %v", err)
	}
}

func TestFolderLossWholeFolderRemoved(t *testing.T) {
	dir := t.TempDir()
	c := &clock{t: t0}
	s := openT(t, dir, "r1", c)

	if err := s.Append(smp("r1", 1, t0), ""); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(dir); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("Windows refuses os.RemoveAll while hour file is open: %v", err)
		}
		t.Fatal(err)
	}

	c.t = t0.Add(folderCheckEvery)
	if err := s.Append(smp("r1", 2, c.t), ""); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("folder should exist again: %v", err)
	}
	hourPath := filepath.Join(dir, FileNameFor(c.t))
	data, err := os.ReadFile(hourPath) //nolint:gosec // test reads its own temp-dir path
	if err != nil {
		t.Fatalf("new hour file should exist: %v", err)
	}
	if !strings.Contains(string(data), `"seq":2`) {
		t.Fatalf("new hour file missing sample 2: %s", data)
	}

	m, err := ReadManifest(dir)
	if err != nil {
		t.Fatalf("manifest should be readable: %v", err)
	}
	if !hasEvent(m, EventFileMissing) {
		t.Fatalf("expected %s event, got %+v", EventFileMissing, m.Events)
	}
}

func TestFolderLossHourFileUnlinkedWhileOpen(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows refuses deleting an open hour file")
	}
	dir := t.TempDir()
	c := &clock{t: t0}
	s := openT(t, dir, "r1", c)

	if err := s.Append(smp("r1", 1, t0), ""); err != nil {
		t.Fatal(err)
	}
	hourPath := filepath.Join(dir, FileNameFor(t0))
	if err := os.Remove(hourPath); err != nil {
		t.Fatal(err)
	}

	c.t = t0.Add(folderCheckEvery)
	if err := s.Append(smp("r1", 2, c.t), ""); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(hourPath) //nolint:gosec // test reads its own temp-dir path
	if err != nil {
		t.Fatalf("hour file should be recreated: %v", err)
	}
	if !strings.Contains(string(data), `"seq":2`) {
		t.Fatalf("recreated hour file should have sample 2: %s", data)
	}

	m, err := ReadManifest(dir)
	if err != nil {
		t.Fatalf("manifest should be readable: %v", err)
	}
	if n := countEvents(m, EventFileMissing); n != 1 {
		t.Fatalf("%s count = %d, want 1", EventFileMissing, n)
	}
}

func TestFolderLossStatCadence(t *testing.T) {
	dir := t.TempDir()
	c := &clock{t: t0}
	s := openT(t, dir, "r1", c)

	stats := 0
	s.statFn = func(path string) (os.FileInfo, error) {
		stats++
		return os.Stat(path)
	}

	if err := s.Append(smp("r1", 1, t0), ""); err != nil {
		t.Fatal(err)
	}
	firstRound := stats
	if firstRound == 0 {
		t.Fatal("expected first stat round")
	}

	c.t = t0.Add(5 * time.Second)
	if err := s.Append(smp("r1", 2, c.t), ""); err != nil {
		t.Fatal(err)
	}
	if stats != firstRound {
		t.Fatalf("second tick inside 10s did %d extra stats, want 0", stats-firstRound)
	}

	c.t = t0.Add(folderCheckEvery)
	if err := s.Append(smp("r1", 3, c.t), ""); err != nil {
		t.Fatal(err)
	}
	secondRound := stats
	if secondRound <= firstRound {
		t.Fatalf("tick at 10s did not stat (stats=%d)", stats)
	}

	c.t = c.t.Add(5 * time.Second)
	if err := s.Append(smp("r1", 4, c.t), ""); err != nil {
		t.Fatal(err)
	}
	if stats != secondRound {
		t.Fatalf("tick inside next 10s window did %d extra stats, want 0", stats-secondRound)
	}
}

func TestFolderLossNoEventStormOnFailedRepair(t *testing.T) {
	dir := t.TempDir()
	c := &clock{t: t0}
	s := openT(t, dir, "r1", c)

	if err := s.Append(smp("r1", 1, t0), ""); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(dir); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("Windows refuses os.RemoveAll while hour file is open: %v", err)
		}
		t.Fatal(err)
	}
	s.mkdirFn = func(string, os.FileMode) error {
		return errors.New("mkdir failed")
	}

	for i := 1; i <= 5; i++ {
		c.t = t0.Add(time.Duration(i) * folderCheckEvery)
		if err := s.Append(smp("r1", uint64(i+1), c.t), ""); err == nil {
			t.Fatalf("tick %d: expected error when dir cannot be recreated", i)
		}
	}

	if n := countEvents(s.Manifest(), EventWriteFailed); n != 1 {
		t.Fatalf("%s count in first minute = %d, want 1", EventWriteFailed, n)
	}

	c.t = t0.Add(folderCheckEvery + time.Minute)
	if err := s.Append(smp("r1", 7, c.t), ""); err == nil {
		t.Fatal("expected error when dir still cannot be recreated")
	}
	if n := countEvents(s.Manifest(), EventWriteFailed); n != 2 {
		t.Fatalf("%s count after 1 minute = %d, want 2", EventWriteFailed, n)
	}
}

func TestFolderLossWindowsRealisticDeleteOlderAndManifest(t *testing.T) {
	dir := t.TempDir()
	c := &clock{t: t0}
	s := openT(t, dir, "r1", c)

	if err := s.Append(smp("r1", 1, t0), ""); err != nil {
		t.Fatal(err)
	}
	c.t = t0.Add(time.Minute)
	if err := s.Append(smp("r1", 2, c.t), ""); err != nil {
		t.Fatal(err)
	}

	t1 := t0.Add(time.Hour)
	c.t = t1
	if err := s.Append(smp("r1", 3, c.t), ""); err != nil {
		t.Fatal(err)
	}

	if err := os.Remove(filepath.Join(dir, ManifestName)); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, FileNameFor(t0))); err != nil {
		t.Fatal(err)
	}

	eventsBefore := len(s.Manifest().Events)
	c.t = t1.Add(folderCheckEvery)
	if err := s.Append(smp("r1", 4, c.t), ""); err != nil {
		t.Fatal(err)
	}

	m, err := ReadManifest(dir)
	if err != nil {
		t.Fatalf("manifest should be readable after tick: %v", err)
	}
	if len(m.Files) != 1 || m.Files[0].Name != FileNameFor(t1) {
		t.Fatalf("files = %+v, want only %s", m.Files, FileNameFor(t1))
	}
	if got := m.SampleCount(); got != 2 {
		t.Fatalf("SampleCount() = %d, want 2", got)
	}
	if got := len(m.Events) - eventsBefore; got != 1 {
		t.Fatalf("added events = %d, want 1 (%+v)", got, m.Events[eventsBefore:])
	}
	ev := m.Events[len(m.Events)-1]
	if ev.Kind != EventManifestRebuilt {
		t.Fatalf("event kind = %s, want %s", ev.Kind, EventManifestRebuilt)
	}
	if strings.Contains(ev.Detail, dir) {
		t.Fatalf("event detail must not contain dir path: %q", ev.Detail)
	}
	if !strings.Contains(ev.Detail, "1 earlier recording files were gone") {
		t.Fatalf("event detail = %q, want dropped file count", ev.Detail)
	}
	first, last, ok := m.Coverage()
	if !ok || !first.Equal(t1) || !last.Equal(c.t) {
		t.Fatalf("coverage = (%v, %v, %v), want (%v, %v, true)", first, last, ok, t1, c.t)
	}
}

func TestFolderLossSameHourReuseAfterUnlink(t *testing.T) {
	dir := t.TempDir()
	c := &clock{t: t0}
	s := openT(t, dir, "r1", c)

	for i := 0; i < 3; i++ {
		c.t = t0.Add(time.Duration(i) * time.Second)
		if err := s.Append(smp("r1", uint64(i+1), c.t), ""); err != nil {
			t.Fatal(err)
		}
	}

	hourPath := filepath.Join(dir, FileNameFor(t0))
	if err := os.Remove(hourPath); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("Windows refuses deleting an open hour file: %v", err)
		}
		t.Fatal(err)
	}

	c.t = t0.Add(folderCheckEvery)
	if err := s.Append(smp("r1", 4, c.t), ""); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(hourPath) //nolint:gosec // test reads its own temp-dir path
	if err != nil {
		t.Fatalf("recreated hour file should exist: %v", err)
	}
	if lines := bytes.Count(data, []byte("\n")); lines != 1 {
		t.Fatalf("recreated hour file lines = %d, want 1", lines)
	}

	m, err := ReadManifest(dir)
	if err != nil {
		t.Fatalf("manifest should be readable: %v", err)
	}
	if len(m.Files) != 1 || m.Files[0].Samples != 1 {
		t.Fatalf("files = %+v, want 1 entry with 1 sample", m.Files)
	}
}

func TestFolderLossGapRecordedAfterOpenFileLoss(t *testing.T) {
	dir := t.TempDir()
	c := &clock{t: t0}
	s, err := OpenStore(dir, StoreOptions{
		Name:            "r1",
		IntervalSeconds: 2,
		RunID:           "run1",
		Now:             func() time.Time { return c.t },
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close("test") }()

	if err := s.Append(smp("r1", 1, t0), ""); err != nil {
		t.Fatal(err)
	}
	hourPath := filepath.Join(dir, FileNameFor(t0))
	if err := os.Remove(hourPath); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("Windows refuses deleting an open hour file: %v", err)
		}
		t.Fatal(err)
	}

	c.t = t0.Add(folderCheckEvery)
	if err := s.Append(smp("r1", 2, c.t), ""); err != nil {
		t.Fatal(err)
	}

	m, err := ReadManifest(dir)
	if err != nil {
		t.Fatalf("manifest should be readable: %v", err)
	}
	if len(m.Gaps) != 1 {
		t.Fatalf("gaps = %+v, want 1 gap", m.Gaps)
	}
	g := m.Gaps[0]
	if g.Cause != CauseLate || !g.From.Equal(t0) || !g.To.Equal(c.t) {
		t.Fatalf("gap = %+v, want CauseLate from %v to %v", g, t0, c.t)
	}
	var detail string
	for _, ev := range m.Events {
		if ev.Kind == EventFileMissing {
			detail = ev.Detail
		}
	}
	if !strings.Contains(detail, "recording may have missed up to 10 seconds") {
		t.Fatalf("event detail = %q, want missed-seconds notice", detail)
	}
}

func TestFolderLossRepairEventThrottle(t *testing.T) {
	dir := t.TempDir()
	c := &clock{t: t0}
	s := openT(t, dir, "r1", c)

	if err := s.Append(smp("r1", 1, t0), ""); err != nil {
		t.Fatal(err)
	}

	wipe := func() {
		if err := os.RemoveAll(dir); err != nil {
			if runtime.GOOS == "windows" {
				t.Skipf("Windows refuses os.RemoveAll while hour file is open: %v", err)
			}
			t.Fatal(err)
		}
	}

	wipe()
	c.t = t0.Add(folderCheckEvery)
	if err := s.Append(smp("r1", 2, c.t), ""); err != nil {
		t.Fatal(err)
	}
	if n := countEvents(s.Manifest(), EventFileMissing); n != 1 {
		t.Fatalf("first wipe %s count = %d, want 1", EventFileMissing, n)
	}

	wipe()
	c.t = t0.Add(2 * folderCheckEvery)
	if err := s.Append(smp("r1", 3, c.t), ""); err != nil {
		t.Fatal(err)
	}
	if n := countEvents(s.Manifest(), EventFileMissing); n != 1 {
		t.Fatalf("second wipe inside minute %s count = %d, want 1", EventFileMissing, n)
	}
	if _, err := os.Stat(filepath.Join(dir, FileNameFor(c.t))); err != nil {
		t.Fatalf("second wipe should still repair folder and hour file: %v", err)
	}

	wipe()
	c.t = t0.Add(folderCheckEvery + folderErrorEvery)
	if err := s.Append(smp("r1", 4, c.t), ""); err != nil {
		t.Fatal(err)
	}
	m := s.Manifest()
	if n := countEvents(m, EventFileMissing); n != 2 {
		t.Fatalf("third wipe after minute %s count = %d, want 2", EventFileMissing, n)
	}
	var lastDetail string
	for _, ev := range m.Events {
		if ev.Kind == EventFileMissing {
			lastDetail = ev.Detail
		}
	}
	if !strings.Contains(lastDetail, "1 earlier repairs suppressed") {
		t.Fatalf("post-throttle detail = %q, want suppressed count", lastDetail)
	}
}

func TestFolderLossNonNotExistStatError(t *testing.T) {
	dir := t.TempDir()
	c := &clock{t: t0}
	s := openT(t, dir, "r1", c)

	if err := s.Append(smp("r1", 1, t0), ""); err != nil {
		t.Fatal(err)
	}

	s.statFn = func(string) (os.FileInfo, error) {
		return nil, errors.New("permission denied")
	}

	for i := 1; i <= 3; i++ {
		c.t = t0.Add(time.Duration(i) * folderCheckEvery)
		if err := s.Append(smp("r1", uint64(i+1), c.t), ""); err != nil {
			t.Fatalf("tick %d failed: %v", i, err)
		}
	}

	m := s.Manifest()
	if n := countEvents(m, EventFileMissing); n != 0 {
		t.Fatalf("%s count = %d, want 0", EventFileMissing, n)
	}
	if n := countEvents(m, EventManifestRebuilt); n != 0 {
		t.Fatalf("%s count = %d, want 0", EventManifestRebuilt, n)
	}
	if n := countEvents(m, EventWriteFailed); n != 1 {
		t.Fatalf("%s count in first minute = %d, want 1", EventWriteFailed, n)
	}
	if got := s.CurrentFile(); got != FileNameFor(t0) {
		t.Fatalf("CurrentFile() = %q, want %q", got, FileNameFor(t0))
	}

	c.t = t0.Add(folderCheckEvery + folderErrorEvery)
	if err := s.Append(smp("r1", 5, c.t), ""); err != nil {
		t.Fatal(err)
	}
	if n := countEvents(s.Manifest(), EventWriteFailed); n != 2 {
		t.Fatalf("%s count after minute = %d, want 2", EventWriteFailed, n)
	}
}

func TestFolderLossBackwardsClockTriggersCheck(t *testing.T) {
	dir := t.TempDir()
	c := &clock{t: t0}
	s := openT(t, dir, "r1", c)

	stats := 0
	s.statFn = func(path string) (os.FileInfo, error) {
		stats++
		return os.Stat(path)
	}

	if err := s.Append(smp("r1", 1, t0), ""); err != nil {
		t.Fatal(err)
	}
	firstRound := stats
	if firstRound == 0 {
		t.Fatal("expected first stat round")
	}

	c.t = t0.Add(-5 * time.Second)
	if err := s.Append(smp("r1", 2, c.t), ""); err != nil {
		t.Fatal(err)
	}
	if stats <= firstRound {
		t.Fatalf("backwards clock did not trigger folder check (stats=%d, firstRound=%d)", stats, firstRound)
	}
}
