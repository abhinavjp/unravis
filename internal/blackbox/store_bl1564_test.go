package blackbox

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// goneDrive stands for a drive that goes away in the middle of a write: half the line lands, and nothing can be cut until the
// drive is back. The file is moved aside while the drive is away, so the cut by name fails too.
type goneDrive struct {
	*os.File
	path         string
	fail, locked *bool
}

func (g goneDrive) Write(b []byte) (int, error) {
	if !*g.fail {
		return g.File.Write(b)
	}
	n, _ := g.File.Write(b[:len(b)/2])
	return n, errors.New("the device is not ready")
}

func (g goneDrive) Truncate(n int64) error {
	if *g.fail || *g.locked {
		return errors.New("the device is not ready")
	}
	return g.File.Truncate(n)
}

func (g goneDrive) Close() error {
	err := g.File.Close()
	if *g.fail {
		err = errors.Join(err, os.Rename(g.path, g.path+".away"))
	}
	return err
}

// BL-1564: a half line that could not be cut when the write failed must not swallow the next sample.
func TestBL1564AHalfLineDoesNotSwallowTheNextSample(t *testing.T) {
	for name, locked := range map[string]bool{"cut when the drive is back": false, "still cannot be cut": true} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, FileNameFor(t0))
			s := openT(t, dir, "r1", &clock{t: t0})
			fail := false
			s.wrapFile = func(f *os.File) recFile { return goneDrive{File: f, path: path, fail: &fail, locked: &locked} }
			if err := s.Append(smp("r1", 1, t0), ""); err != nil {
				t.Fatal(err)
			}
			fail = true
			if err := s.Append(smp("r1", 2, t0.Add(15*time.Second)), ""); err == nil {
				t.Fatal("the failing write was reported as fine")
			}
			fail = false
			if err := os.Rename(path+".away", path); err != nil {
				t.Fatal(err)
			}
			for i := 3; i <= 4; i++ {
				if err := s.Append(smp("r1", uint64(i), t0.Add(time.Duration(i)*15*time.Second)), ""); err != nil {
					t.Fatal(err)
				}
			}
			e, _, err := scanFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if want := s.Manifest().SampleCount(); e.Samples != 3 || want != 3 {
				t.Fatalf("the file holds %d samples and the manifest says %d, want 3", e.Samples, want)
			}
			data, err := os.ReadFile(path) // #nosec G304 -- a file in the test's own temp folder
			if err != nil {
				t.Fatal(err)
			}
			if n := strings.Count(string(data), "\n"); !locked && n != 3 {
				t.Fatalf("%d lines, want 3: %q", n, data)
			}
			if got := s.Manifest().Files[0].Bytes; got != int64(len(data)) {
				t.Fatalf("the manifest says %d bytes, the file has %d", got, len(data))
			}
		})
	}
}
