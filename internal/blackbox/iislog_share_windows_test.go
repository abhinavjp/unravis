//go:build windows

package blackbox

import (
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// lockLog opens a file with no sharing at all (what a backup agent or an editor can do), so nobody else can open it.
func lockLog(t *testing.T, path string) windows.Handle {
	t.Helper()
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(p, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestIISLogGroupAFileThatCannotBeOpenedWritesNoCountsAndLosesNone(t *testing.T) {
	fx := newIISFixture(t, 1, 2)
	g := fx.group(t)
	collectIISLog(t, g, iisT0)
	fx.append(1, iisRow(200, 1), iisRow(503, 2))
	fx.append(2, iisRow(200, 3))
	h := lockLog(t, filepath.Join(fx.dir(1), iisDay))
	for i := 1; i <= 3; i++ {
		out := collectIISLog(t, g, iisT0.Add(time.Duration(i)*15*time.Second))
		one := iisRowOf(t, out, "W3SVC1")
		if one.IISLogCounts != nil || one.IISLogTimes != nil || !iisHasFlag(one, IISLogFlagUnreadable) || iisHasFlag(one, IISLogFlagReset) {
			t.Fatalf("round %d: a log that cannot be opened is a flag with no counts, never zeros: %+v", i, one)
		}
		if two := iisRowOf(t, out, "W3SVC2"); i == 1 && two.Requests != 1 || two.IISLogCounts == nil {
			t.Fatalf("round %d: the other site is read as usual: %+v", i, two)
		}
	}
	if err := windows.CloseHandle(h); err != nil {
		t.Fatal(err)
	}
	// The cursor did not move while the file was locked: nothing was lost, and nothing is flagged as a reset.
	back := iisRowOf(t, collectIISLog(t, g, iisT0.Add(time.Minute)), "W3SVC1")
	if back.IISLogCounts == nil || back.Requests != 2 || back.Status503 != 1 || iisHasFlag(back, IISLogFlagReset) || iisHasFlag(back, IISLogFlagUnreadable) {
		t.Fatalf("after the lock is released: %+v", back)
	}
}
