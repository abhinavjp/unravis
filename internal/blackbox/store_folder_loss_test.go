package blackbox

import (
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
