package blackbox

import (
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

type lgFakeEntry struct{ name string }

func (e lgFakeEntry) Name() string               { return e.name }
func (e lgFakeEntry) IsDir() bool                { return false }
func (e lgFakeEntry) Type() fs.FileMode          { return 0 }
func (e lgFakeEntry) Info() (fs.FileInfo, error) { return lgFakeStat{name: e.name, mode: 0o644}, nil }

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
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{filepath.Join(root, "a.log"), filepath.Join(deep, "c.log"), filepath.Join(deep, "4.txt")} {
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, st := CatalogueLogsStatus([]string{root, filepath.Join(root, "missing")})
	if len(got) != 2 || st.Truncated || st.Unreadable != 0 {
		t.Fatalf("got %+v status %+v", got, st)
	}
}
