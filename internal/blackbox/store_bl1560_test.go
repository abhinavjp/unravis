package blackbox

import (
	"errors"
	"os"
	"testing"
	"time"
)

// staleFile stands for an open file whose drive went away and came back: Windows refuses every call on the old handle for
// good (ERROR_FILE_INVALID), while the same file opens again without trouble.
type staleFile struct {
	*os.File
	stale *bool
}

var errStale = errors.New("the volume of the open file is no longer valid")

func (f staleFile) Seek(off int64, whence int) (int64, error) {
	if *f.stale {
		return 0, errStale
	}
	return f.File.Seek(off, whence)
}

// BL-1560: one short loss of the recording drive must cost the samples of that moment, not the rest of the hour.
func TestBL1560RecordingGoesOnAfterItsOpenFileWentStale(t *testing.T) {
	c := &clock{t: t0}
	s := openT(t, t.TempDir(), "r1", c)
	var handles []*bool
	s.wrapFile = func(f *os.File) recFile {
		h := new(bool)
		handles = append(handles, h)
		return staleFile{File: f, stale: h}
	}
	if err := s.Append(smp("r1", 1, t0), ""); err != nil {
		t.Fatal(err)
	}
	*handles[0] = true
	if err := s.Append(smp("r1", 2, t0.Add(15*time.Second)), ""); !errors.Is(err, errStale) {
		t.Fatalf("the lost sample must be reported: %v", err)
	}
	if err := s.Append(smp("r1", 3, t0.Add(30*time.Second)), ""); err != nil {
		t.Fatalf("the file was not opened again: %v", err)
	}
	if n := s.Manifest().SampleCount(); n != 2 {
		t.Fatalf("%d samples, want 2", n)
	}
}
