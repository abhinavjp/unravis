package iislog

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAttachedOnlyWhileTheCursorHoldsAFile(t *testing.T) {
	t.Run("a folder with nothing readable never attaches", func(t *testing.T) {
		folder := t.TempDir()
		// Hourly, weekly and size-based names, and a stray file: none is a daily file.
		for _, name := range []string{"u_ex26120612.log", "u_extend1.log", "u_inex261206.log", "notes.txt"} {
			putLog(t, folder, name, header+goodRow)
		}
		r := newTestReader(t, folder)
		for i := 0; i < 5; i++ {
			if got := round(t, r); got != (Stats{}) || r.Attached() {
				t.Fatalf("round %d: %+v attached=%v", i, got, r.Attached())
			}
		}
		if !r.Started() {
			t.Fatal("the folder was looked at")
		}
	})
	t.Run("attached after a file appears and not after it vanishes", func(t *testing.T) {
		folder := t.TempDir()
		r := newTestReader(t, folder)
		round(t, r)
		if r.Attached() {
			t.Fatal("empty folder")
		}
		path := putLog(t, folder, dayOne, header+goodRow)
		r.unchanged = rescanInterval // find the file on this round whatever the folder's write time says
		if got := round(t, r); got.Requests != 1 || !r.Attached() {
			t.Fatalf("new file: %+v attached=%v", got, r.Attached())
		}
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		if got := round(t, r); got.Markers != Reset || got.Requests != 0 || r.Attached() {
			t.Fatalf("file removed: %+v attached=%v", got, r.Attached())
		}
		if got := round(t, r); got != (Stats{}) || r.Attached() {
			t.Fatalf("still gone: %+v attached=%v", got, r.Attached())
		}
	})
	t.Run("a folder removed after attach is not attached", func(t *testing.T) {
		parent := t.TempDir()
		folder := filepath.Join(parent, "W3SVC1")
		if err := os.Mkdir(folder, 0o700); err != nil {
			t.Fatal(err)
		}
		putLog(t, folder, dayOne, header+goodRow)
		r := newTestReader(t, folder)
		round(t, r)
		if !r.Attached() {
			t.Fatal("not attached to an existing file")
		}
		if err := os.RemoveAll(folder); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 3; i++ {
			got, err := r.ReadRound()
			if !errors.Is(err, fs.ErrNotExist) || got.Requests != 0 || r.Attached() {
				t.Fatalf("round %d: %+v, %v, attached=%v", i, got, err, r.Attached())
			}
		}
	})
}

func TestEmptyStartedFolderIsNotListedEveryRound(t *testing.T) {
	folder := t.TempDir()
	r := newTestReader(t, folder)
	round(t, r) // attaches to nothing
	if r.unchanged != 0 {
		t.Fatalf("the listing that found nothing resets the count: %d", r.unchanged)
	}
	for i := 1; i <= 5; i++ {
		round(t, r)
		if r.unchanged != i {
			t.Fatalf("round %d listed the folder again (count %d)", i, r.unchanged)
		}
	}
	// The cadence fallback lists it again, and a file found then is read from its first byte.
	putLog(t, folder, dayOne, header+goodRow+goodRow)
	r.unchanged = rescanInterval
	if got := round(t, r); got.Requests != 2 || r.unchanged != 0 || !r.Attached() {
		t.Fatalf("file found by the fallback: %+v count=%d", got, r.unchanged)
	}
}

func TestListingOverSeveralRoundsKeepsNoHandle(t *testing.T) {
	folder := t.TempDir()
	for i := 0; i < maxDirEntries+44; i++ {
		putLog(t, folder, fmt.Sprintf("unrelated-%04d.log", i), "")
	}
	putLog(t, folder, dayOne, header+goodRow)
	r := newTestReader(t, folder)
	if got := round(t, r); got.Markers != DiscoveryPending || !r.scanning {
		t.Fatalf("first listing: %+v", got)
	}
	// The folder changes between the rounds: the listing starts over rather
	// than skipping entries that moved.
	putLog(t, folder, "zz-late.log", "")
	future := time.Now().Add(time.Hour)
	if err := os.Chtimes(folder, future, future); err != nil {
		t.Fatal(err)
	}
	if got := round(t, r); got.Markers != DiscoveryPending || r.scanPos != maxDirEntries {
		t.Fatalf("restarted listing: %+v pos=%d", got, r.scanPos)
	}
	if got := round(t, r); got.Markers != 0 || r.scanning || !r.Attached() {
		t.Fatalf("finished listing: %+v", got)
	}
}
