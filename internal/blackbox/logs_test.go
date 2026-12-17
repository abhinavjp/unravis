package blackbox

import (
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"testing"
)

type lgFakeEntry struct{ name string }

func (e lgFakeEntry) Name() string               { return e.name }
func (e lgFakeEntry) IsDir() bool                { return false }
func (e lgFakeEntry) Type() fs.FileMode          { return 0 }
func (e lgFakeEntry) Info() (fs.FileInfo, error) { return lgFakeStat{name: e.name, mode: 0o644}, nil }

// lgFakeDir is a directory entry the fake read serves, so a scan has a subfolder to descend into.
type lgFakeDir struct{ name string }

func (e lgFakeDir) Name() string               { return e.name }
func (e lgFakeDir) IsDir() bool                { return true }
func (e lgFakeDir) Type() fs.FileMode          { return fs.ModeDir }
func (e lgFakeDir) Info() (fs.FileInfo, error) { return lgFakeStat{name: e.name, mode: fs.ModeDir | 0o755}, nil }

// SWP-1129-1: the scan reads at most logMaxVisited directory entries in all, however many a folder holds, and it
// reads them in batches no bigger than logReadBatch. A folder of 100,000 names must cost the budget, not 100,000.
func TestCatalogueLogsReadsAtMostTheBudget(t *testing.T) {
	root, other := t.TempDir(), t.TempDir()
	const names = 100000
	var served, calls, biggest int
	old := logReadDir
	t.Cleanup(func() { logReadDir = old })
	logReadDir = func(f *os.File, n int) ([]fs.DirEntry, error) {
		if f.Name() != root {
			t.Errorf("a folder was opened after the budget was spent: %s", f.Name())
			return nil, nil
		}
		calls++
		biggest = max(biggest, n)
		var out []fs.DirEntry
		for i := 0; i < n && served < names; i++ {
			out = append(out, lgFakeEntry{"u_ex" + strconv.Itoa(served) + ".log"})
			served++
		}
		return out, nil
	}
	got, st := CatalogueLogsStatus([]string{root, other})
	if served > logMaxVisited {
		t.Fatalf("read %d entries, budget %d", served, logMaxVisited)
	}
	if biggest > logReadBatch {
		t.Errorf("one read asked for %d entries, batch limit %d", biggest, logReadBatch)
	}
	if !st.Truncated || st.Visited != logMaxVisited {
		t.Errorf("status %+v: a spent budget must say so", st)
	}
	if len(got) != MaxLogEntries {
		t.Errorf("kept %d entries, want the newest %d", len(got), MaxLogEntries)
	}
	if calls == 0 {
		t.Fatal("the fake was never read")
	}
}

// Without the budget being reached, nothing is reported as cut short, and the depth limit still holds.
func TestCatalogueLogsStatusIsCleanWhenNothingIsCut(t *testing.T) {
	root := t.TempDir()
	deep := filepath.Join(root, "1", "2", "3")
	if err := os.MkdirAll(deep, 0o750); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{filepath.Join(root, "a.log"), filepath.Join(deep, "c.log"), filepath.Join(deep, "4.txt")} {
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got, st := CatalogueLogsStatus([]string{root, filepath.Join(root, "missing")})
	if len(got) != 2 || st.Truncated || st.Unreadable != 0 {
		t.Fatalf("got %+v status %+v", got, st)
	}
}

// SWP-1129-1: the stop channel is the only thing the walk adds to the scan. With a nil stop the public
// CatalogueLogsStatus is exactly what it was: the same entries, the same status, nothing cancelled.
func TestCatalogueLogsStatusIsTheScanWithANilStop(t *testing.T) {
	root := t.TempDir()
	deep := filepath.Join(root, "1", "2")
	if err := os.MkdirAll(deep, 0o750); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{filepath.Join(root, "a.log"), filepath.Join(deep, "b.log"), filepath.Join(deep, "4.txt")} {
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	roots := []string{root, filepath.Join(root, "missing")}

	got, st := CatalogueLogsStatus(roots)
	all, st2, ok := catalogueLogsStatus(roots, nil)
	if !ok {
		t.Fatal("a nil stop cancelled the scan: it must never fire")
	}
	if len(got) != 2 || len(all) != 2 {
		t.Fatalf("public scan kept %d entries, the nil-stop scan %d, want 2 each", len(got), len(all))
	}
	if st != st2 || st.Visited != 5 || st.Truncated || st.Unreadable != 0 {
		t.Fatalf("public status %+v, nil-stop status %+v: want one clean scan of 5 entries (root, 1, 1\\2)", st, st2)
	}
	for i := range got {
		if got[i].Path != all[i].Path || got[i].Size != all[i].Size || !got[i].MTime.Equal(all[i].MTime) {
			t.Fatalf("entry %d differs: public %+v, nil stop %+v", i, got[i], all[i])
		}
	}
}

// SWP-1129-1: closing stop from the read seam stops the scan at its next boundary. It then reports ok=false, so a
// cancelled walk never hands back a part-read catalogue, and it reads no more than the batches it had already taken.
// The three batch cases cover the halt at the top of the batch loop; the two boundary cases cover the halt before a
// subfolder and the halt before the next root.
func TestCatalogueLogsStatusStopsAtTheNextBoundaryWhenStopCloses(t *testing.T) {
	// fakeReads stands in for the directory read: read number i returns reads[i]
	// (an empty list means the folder is exhausted), cut to what the scan asked
	// for, and stop is closed while read number closeOn is out. It records how
	// many reads were made and which folders were opened.
	fakeReads := func(t *testing.T, reads [][]fs.DirEntry, closeOn int, stop chan struct{}) (*atomic.Int64, *[]string) {
		t.Helper()
		var calls atomic.Int64
		var opened []string
		old := logReadDir
		t.Cleanup(func() { logReadDir = old })
		logReadDir = func(f *os.File, n int) ([]fs.DirEntry, error) {
			nth := int(calls.Add(1))
			if len(opened) == 0 || opened[len(opened)-1] != f.Name() {
				opened = append(opened, f.Name())
			}
			var out []fs.DirEntry
			if nth-1 < len(reads) {
				out = reads[nth-1]
				if len(out) > n {
					out = out[:n]
				}
			}
			if nth == closeOn {
				close(stop) // the walk is cancelled while this read is out
			}
			if len(out) == 0 {
				return nil, io.EOF
			}
			return out, nil
		}
		return &calls, &opened
	}

	// aBatch is one full batch of fake .log names.
	aBatch := func(read int) []fs.DirEntry {
		out := make([]fs.DirEntry, logReadBatch)
		for i := range out {
			out[i] = lgFakeEntry{"u_ex" + strconv.Itoa(read) + "_" + strconv.Itoa(i) + ".log"}
		}
		return out
	}

	for _, batch := range []int{1, 2, 3} {
		t.Run("batch"+strconv.Itoa(batch), func(t *testing.T) {
			root := t.TempDir()
			stop := make(chan struct{})
			reads := make([][]fs.DirEntry, batch)
			for i := range reads {
				reads[i] = aBatch(i + 1)
			}
			calls, _ := fakeReads(t, reads, batch, stop)

			got, st, ok := catalogueLogsStatus([]string{root}, stop)
			if ok {
				t.Fatalf("a scan whose stop closed on batch %d must report ok=false", batch)
			}
			if n := int(calls.Load()); n != batch {
				t.Fatalf("read %d batches after stop closed on batch %d: it must stop at its next boundary", n, batch)
			}
			if want := batch * logReadBatch; st.Visited != want {
				t.Fatalf("visited %d, want %d: a cancelled scan reads no further", st.Visited, want)
			}
			if len(got) > MaxLogEntries {
				t.Fatalf("kept %d entries, want at most %d", len(got), MaxLogEntries)
			}
		})
	}

	t.Run("before a subfolder", func(t *testing.T) {
		root := t.TempDir()
		if err := os.MkdirAll(filepath.Join(root, "sub"), 0o750); err != nil {
			t.Fatal(err)
		}
		stop := make(chan struct{})
		// The first read names the subfolder, the second ends the folder and closes stop.
		calls, opened := fakeReads(t, [][]fs.DirEntry{{lgFakeDir{"sub"}}, nil}, 2, stop)

		_, st, ok := catalogueLogsStatus([]string{root}, stop)
		if ok {
			t.Fatal("a scan whose stop closed must report ok=false")
		}
		if n := int(calls.Load()); n != 2 {
			t.Fatalf("read %d batches, want 2", n)
		}
		if len(*opened) != 1 {
			t.Fatalf("opened %v: a subfolder must not be opened after stop closed", *opened)
		}
		if st.Visited != 1 {
			t.Fatalf("visited %d, want 1", st.Visited)
		}
	})

	t.Run("before the next root", func(t *testing.T) {
		first, second := t.TempDir(), t.TempDir()
		stop := make(chan struct{})
		// One full batch, then the end of the folder closes stop.
		calls, opened := fakeReads(t, [][]fs.DirEntry{aBatch(1), nil}, 2, stop)

		_, st, ok := catalogueLogsStatus([]string{first, second}, stop)
		if ok {
			t.Fatal("a scan whose stop closed must report ok=false")
		}
		if n := int(calls.Load()); n != 2 {
			t.Fatalf("read %d batches, want 2", n)
		}
		if len(*opened) != 1 {
			t.Fatalf("opened %v: a second root must not be opened after stop closed", *opened)
		}
		if st.Visited != logReadBatch {
			t.Fatalf("visited %d, want %d", st.Visited, logReadBatch)
		}
	})
}
