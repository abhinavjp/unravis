package pull

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// swapStat makes pruneStat fail for chosen paths and, for a "drive", answer with another folder: a path at or under drive is looked up
// under target instead, the way a subst or mapped drive (or a share) shows a folder under another name. It restores the seam after the test.
func swapStat(t *testing.T, drive, target string, fail map[string]error) {
	t.Helper()
	real := pruneStat
	t.Cleanup(func() { pruneStat = real })
	pruneStat = func(name string) (fs.FileInfo, error) {
		if err, ok := fail[name]; ok {
			return nil, err
		}
		if drive != "" && within(name, drive) {
			return real(filepath.Join(target, strings.TrimPrefix(name, drive)))
		}
		return real(name)
	}
}

// A keep path that is another spelling of the folder (a subst or mapped drive, a share, a \?\ path) is found by file identity, not text.
func TestPruneKeepMatchesByFileIdentity(t *testing.T) {
	root := t.TempDir()
	job := makeJob(t, root, pruneSrvA, jobOld1, days(30))
	makeJob(t, root, pruneSrvB, jobOld1, days(1)) // a neighbour that is not the job
	server := filepath.Join(root, pruneSrvA)
	cases := []struct{ name, target, rel string }{
		{"the job folder", job, ""},
		{"a folder inside", job, "sub"},
		{"a file inside", job, "a.log"},
		{"a missing path inside", job, filepath.Join("gone", "x")},
		{"the server folder", server, ""},
		{"the job through the server folder", server, jobOld1},
		{"the staging folder", root, ""},
		{"the job through the staging folder", root, filepath.Join(pruneSrvA, jobOld1, "sub")},
	}
	for _, c := range cases {
		drive := t.TempDir() // text with nothing in common with the job: the drive letter or share
		swapStat(t, drive, c.target, nil)
		rep := Prune(PruneOptions{Root: root, Now: pruneNow, Keep: keepOf(filepath.Join(drive, c.rel)), DryRun: true})
		if it := byJob(rep, jobOld1); it.Remove || !strings.Contains(it.Reason, "still uses") {
			t.Errorf("%s: %+v", c.name, it)
		}
	}

	// A drive that shows the neighbour, or an unrelated folder, is not a match, so the job can go.
	for name, target := range map[string]string{"the neighbour": filepath.Join(root, pruneSrvB), "an unrelated folder": t.TempDir()} {
		drive := t.TempDir()
		swapStat(t, drive, target, nil)
		rep := Prune(PruneOptions{Root: root, Now: pruneNow, Keep: keepOf(drive, filepath.Join(drive, "gone")), DryRun: true})
		if it := byJob(rep, jobOld1); it.Server != pruneSrvA || !it.Remove {
			t.Errorf("%s kept the job: %+v", name, it)
		}
	}
}

// The same on the real file system, with the spellings Windows really has.
func TestPruneKeepMatchesWindowsSpellings(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("drive, share and extended-length spellings are a Windows thing")
	}
	root := t.TempDir()
	job := makeJob(t, root, pruneSrvA, jobOld1, days(30))
	spellings := map[string]string{
		"extended-length": `\\?\` + job,
	}
	if vol := filepath.VolumeName(job); len(vol) == 2 && vol[1] == ':' {
		share := `\\localhost\` + vol[:1] + `$` + job[2:]
		if _, err := os.Stat(share); err == nil {
			spellings["admin share"] = share
		} else {
			t.Logf("the admin share is not reachable here, so only the other spelling is tried: %v", err)
		}
	}
	for name, keep := range spellings {
		rep := Prune(PruneOptions{Root: root, Now: pruneNow, Keep: keepOf(keep), DryRun: true})
		if it := byJob(rep, jobOld1); it.Remove {
			t.Errorf("%s (%s): the folder would be removed", name, keep)
		}
		// and the parent of the job spelled the same way
		rep = Prune(PruneOptions{Root: root, Now: pruneNow, Keep: keepOf(filepath.Dir(keep)), DryRun: true})
		if it := byJob(rep, jobOld1); it.Remove {
			t.Errorf("%s: the server folder spelled that way did not keep the job", name)
		}
	}
}

// A saved path that cannot be checked is no proof that nothing there uses a pulled folder, so nothing is removed.
func TestPruneUncheckableKeepPathKeepsEverything(t *testing.T) {
	root := t.TempDir()
	a := makeJob(t, root, pruneSrvA, jobOld1, days(30))
	b := makeJob(t, root, pruneSrvB, jobOld1, days(30))
	offline := filepath.Join(t.TempDir(), "offline-share")
	swapStat(t, "", "", map[string]error{offline: errors.New("the network path was not found")})
	for _, dry := range []bool{true, false} {
		rep := Prune(PruneOptions{Root: root, Now: pruneNow, Keep: keepOf(offline), DryRun: dry})
		for _, it := range rep.Items {
			if it.Remove || it.Done || !strings.Contains(it.Reason, "could not be checked") {
				t.Errorf("dry=%v: %+v", dry, it)
			}
		}
	}
	if !exists(a) || !exists(b) {
		t.Fatal("a folder was removed although a keep path could not be checked")
	}
	// A path that only does not exist yet is fine: its nearest parent says it is not in a job folder.
	rep := Prune(PruneOptions{Root: root, Now: pruneNow, Keep: keepOf(filepath.Join(t.TempDir(), "not", "yet")), DryRun: true})
	if n, _, _, _ := rep.Counts(); n != 2 {
		t.Errorf("would remove %d, want 2: %+v", n, rep.Items)
	}
}

func TestResolveChain(t *testing.T) {
	dir := t.TempDir()
	chain, exists, problem := resolveChain(dir)
	if problem != "" || !exists || len(chain) < 2 {
		t.Fatalf("existing: %d %v %q", len(chain), exists, problem)
	}
	chain, exists, problem = resolveChain(filepath.Join(dir, "a", "b"))
	if problem != "" || exists || len(chain) < 2 || !os.SameFile(chain[0], mustStat(t, dir)) {
		t.Fatalf("missing child: %d %v %q", len(chain), exists, problem)
	}
}

func mustStat(t *testing.T, p string) fs.FileInfo {
	t.Helper()
	info, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	return info
}

func TestPruneKeepFormsResolvedOncePerRun(t *testing.T) {
	root := t.TempDir()
	for i, job := range []string{jobOld1, jobOld2, jobNew} {
		makeJob(t, root, pruneSrvA, job, days(30+i))
	}
	other := t.TempDir()
	calls := map[string]int{}
	real := pruneStat
	t.Cleanup(func() { pruneStat = real })
	pruneStat = func(name string) (fs.FileInfo, error) {
		calls[name]++
		return real(name)
	}
	reads := 0
	rep := Prune(PruneOptions{Root: root, Now: pruneNow, DryRun: true, Keep: func() ([]string, error) {
		reads++
		return []string{other}, nil
	}})
	if n, _, _, _ := rep.Counts(); n != 3 {
		t.Fatalf("would remove %d, want 3", n)
	}
	if calls[other] != 1 {
		t.Errorf("the keep path was resolved %d times for 3 jobs, want 1", calls[other])
	}
	if reads != 3 {
		t.Errorf("the keep list was read %d times, want once per job", reads)
	}
}

// The age walk of a job stops at the first entry younger than the limit, and reads each entry once.
func TestPruneAgeWalkStopsAtFirstYoungEntry(t *testing.T) {
	root := t.TempDir()
	job := makeJob(t, root, pruneSrvA, jobOld1, days(30))
	if err := os.Chtimes(filepath.Join(job, "a.log"), days(1), days(1)); err != nil { // a.log sorts first
		t.Fatal(err)
	}
	realRead, realInfo, realLstat := pruneReadDir, pruneInfo, pruneLstat
	t.Cleanup(func() { pruneReadDir, pruneInfo, pruneLstat = realRead, realInfo, realLstat })
	var infos, subReads, lstats int
	pruneInfo = func(e fs.DirEntry) (fs.FileInfo, error) { infos++; return realInfo(e) }
	pruneLstat = func(n string) (fs.FileInfo, error) { lstats++; return realLstat(n) }
	pruneReadDir = func(n string) ([]os.DirEntry, error) {
		if filepath.Base(n) == "sub" {
			subReads++
		}
		return realRead(n)
	}
	rep := Prune(PruneOptions{Root: root, Now: pruneNow, Keep: noKeep, DryRun: true})
	it := byJob(rep, jobOld1)
	if it.Remove || !strings.Contains(it.Reason, "last 14 days") {
		t.Fatalf("%+v", it)
	}
	if infos != 1 || subReads != 0 {
		t.Errorf("entries read = %d, sub folders read = %d; the walk should stop at the first young entry", infos, subReads)
	}
	if lstats > 3 { // the staging folder, the server folder and the job folder
		t.Errorf("%d extra Lstat calls", lstats)
	}

	// An old job is still read in full and sized.
	makeJob(t, root, pruneSrvB, jobOld1, days(30))
	infos = 0
	rep = Prune(PruneOptions{Root: root, Now: pruneNow, Keep: noKeep, DryRun: true})
	for _, it := range rep.Items {
		if it.Server == pruneSrvB && (it.Bytes != 17 || !it.Remove) {
			t.Errorf("old job: %+v", it)
		}
	}
	if infos != 1+4 { // a.log of the young job, then a.log, a.log.state, sub and sub/b.log of the old one
		t.Errorf("entries read = %d, want 5", infos)
	}
}

// --- removal through the trash folder -------------------------------------------------------------------------------------------

func trashEntries(t *testing.T, root string) []string {
	t.Helper()
	list, err := os.ReadDir(filepath.Join(root, pruneTrashDir))
	if err != nil {
		return nil
	}
	var names []string
	for _, e := range list {
		names = append(names, e.Name())
	}
	return names
}

func TestPruneMovesToTrashBeforeDeleting(t *testing.T) {
	root := t.TempDir()
	dir := makeJob(t, root, pruneSrvA, jobOld1, days(30))
	makeJob(t, root, pruneSrvA, jobNew, days(1)) // keeps the server folder
	realRemove := pruneRemoveAll
	t.Cleanup(func() { pruneRemoveAll = realRemove })
	seen := 0
	pruneRemoveAll = func(h *os.Root, name string) error {
		seen++
		if exists(dir) {
			t.Error("the job folder was still in its place when the deletion began: a pull could list a half-deleted folder")
		}
		if filepath.Dir(name) != pruneTrashDir || !strings.HasPrefix(filepath.Base(name), pruneSrvA+"-"+jobOld1+"-") {
			t.Errorf("deleting %q, want an entry of the trash folder named after the job", name)
		}
		if !exists(filepath.Join(root, name)) {
			t.Error("the folder being deleted is not in the trash folder")
		}
		return realRemove(h, name)
	}
	removed := 0
	rep := Prune(PruneOptions{Root: root, Now: pruneNow, Keep: noKeep, Removed: func(server, job string) {
		removed++
		if server != pruneSrvA || job != jobOld1 {
			t.Errorf("Removed(%s, %s)", server, job)
		}
	}})
	if it := byJob(rep, jobOld1); !it.Done || it.Reason != "removed" {
		t.Fatalf("%+v", it)
	}
	if seen != 1 || removed != 1 {
		t.Errorf("delete calls = %d, Removed calls = %d", seen, removed)
	}
	if left := trashEntries(t, root); len(left) != 0 {
		t.Errorf("trash not empty: %v", left)
	}
}

func TestPruneRemovedRunsUnderTheClaim(t *testing.T) {
	root := t.TempDir()
	makeJob(t, root, pruneSrvA, jobOld1, days(30))
	makeJob(t, root, pruneSrvA, jobOld2, days(30))
	held := false
	var order []string
	Prune(PruneOptions{Root: root, Now: pruneNow, Keep: noKeep,
		Claim: func(server, job string) (func(), bool) {
			if job == "" {
				return func() {}, true
			}
			held = true
			return func() { held = false; order = append(order, "release "+job) }, true
		},
		Removed: func(server, job string) {
			if !held {
				t.Errorf("Removed(%s) ran after the claim was released", job)
			}
			order = append(order, "removed "+job)
		}})
	want := []string{"removed " + jobOld1, "release " + jobOld1, "removed " + jobOld2, "release " + jobOld2}
	if strings.Join(order, ",") != strings.Join(want, ",") {
		t.Errorf("order = %v, want one removal and release per job, in turn", order)
	}
}

func TestPruneRenameFailureKeepsFolderWhole(t *testing.T) {
	root := t.TempDir()
	dir := makeJob(t, root, pruneSrvA, jobOld1, days(30))
	real := pruneRename
	t.Cleanup(func() { pruneRename = real })
	pruneRename = func(*os.Root, string, string) error { return errors.New("the folder is open in another program") }
	removed := 0
	rep := Prune(PruneOptions{Root: root, Now: pruneNow, Keep: noKeep, Removed: func(string, string) { removed++ }})
	it := byJob(rep, jobOld1)
	if it.Remove || it.Done || !strings.Contains(it.Reason, "kept whole") || !strings.Contains(it.Reason, "open in another program") {
		t.Fatalf("%+v", it)
	}
	if !exists(filepath.Join(dir, "sub", "b.log")) || removed != 0 {
		t.Fatal("the folder was touched although it could not be moved aside")
	}
}

func TestPruneLeftoversInTrashAreRetriedNextRun(t *testing.T) {
	root := t.TempDir()
	dir := makeJob(t, root, pruneSrvA, jobOld1, days(30))
	real := pruneRemoveAll
	t.Cleanup(func() { pruneRemoveAll = real })
	pruneRemoveAll = func(*os.Root, string) error { return errors.New("a file is in use") }
	removed := 0
	rep := Prune(PruneOptions{Root: root, Now: pruneNow, Keep: noKeep, Removed: func(string, string) { removed++ }})
	it := byJob(rep, jobOld1)
	if !it.Done || !strings.Contains(it.Reason, "retried next run") || removed != 1 {
		t.Fatalf("%+v removed=%d", it, removed)
	}
	if exists(dir) {
		t.Fatal("the job folder is still where a pull would list it")
	}
	if left := trashEntries(t, root); len(left) != 1 {
		t.Fatalf("trash = %v, want the one leftover", left)
	}

	// A dry run neither creates nor empties anything.
	Prune(PruneOptions{Root: root, Now: pruneNow, Keep: noKeep, DryRun: true})
	if left := trashEntries(t, root); len(left) != 1 {
		t.Fatalf("a dry run changed the trash folder: %v", left)
	}

	// The next real run deletes the leftover first, and the trash folder is not reported as a pull.
	pruneRemoveAll = real
	rep = Prune(PruneOptions{Root: root, Now: pruneNow, Keep: noKeep})
	if left := trashEntries(t, root); len(left) != 0 {
		t.Fatalf("leftover not retried: %v", left)
	}
	for _, it := range rep.Items {
		if strings.Contains(it.Server, pruneTrashDir) || strings.Contains(it.Path, pruneTrashDir) {
			t.Errorf("the trash folder was scanned: %+v", it)
		}
	}
}

func TestPruneDryRunNeverCreatesTrashOrLastFile(t *testing.T) {
	root := t.TempDir()
	makeJob(t, root, pruneSrvA, jobOld1, days(30))
	rep := Prune(PruneOptions{Root: root, Now: pruneNow, Keep: noKeep, DryRun: true})
	if n, _, _, _ := rep.Counts(); n != 1 {
		t.Fatalf("would remove %d", n)
	}
	for _, name := range []string{pruneTrashDir, pruneLastFile, pruneLastFile + ".tmp"} {
		if exists(filepath.Join(root, name)) {
			t.Errorf("a dry run created %s", name)
		}
	}
}

// Names inside the trash folder look like job folders to nobody: the scan skips the folder whatever it holds.
func TestPruneScanIgnoresTrashFolder(t *testing.T) {
	root := t.TempDir()
	inTrash := filepath.Join(root, pruneTrashDir, pruneSrvA, jobOld1)
	if err := os.MkdirAll(inTrash, 0o700); err != nil {
		t.Fatal(err)
	}
	setAll(t, filepath.Join(root, pruneTrashDir), days(90))
	rep := Prune(PruneOptions{Root: root, Now: pruneNow, Keep: noKeep, DryRun: true})
	if len(rep.Items) != 0 {
		t.Fatalf("the trash folder was scanned: %+v", rep.Items)
	}
}

func TestPruneSweepNeverFollowsLinksInTrash(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	precious := filepath.Join(outside, "precious.txt")
	if err := os.WriteFile(precious, []byte("keep me"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, pruneTrashDir), 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, pruneTrashDir, "srv-x-job-y-link")
	if !makeDirLink(t, link, outside) {
		t.Skip("cannot create a junction or symbolic link here")
	}
	plain := filepath.Join(root, pruneTrashDir, "srv-x-job-y-plain", "sub")
	if err := os.MkdirAll(plain, 0o700); err != nil {
		t.Fatal(err)
	}
	Prune(PruneOptions{Root: root, Now: pruneNow, Keep: noKeep})
	if !exists(precious) {
		t.Fatal("the sweep followed a link out of the trash folder")
	}
	if left := trashEntries(t, root); len(left) != 0 {
		t.Errorf("the sweep left %v", left)
	}
}

func TestPruneTrashFolderThatIsALinkIsNotUsed(t *testing.T) {
	root := t.TempDir()
	dir := makeJob(t, root, pruneSrvA, jobOld1, days(30))
	outside := t.TempDir()
	if !makeDirLink(t, filepath.Join(root, pruneTrashDir), outside) {
		t.Skip("cannot create a junction or symbolic link here")
	}
	rep := Prune(PruneOptions{Root: root, Now: pruneNow, Keep: noKeep})
	if it := byJob(rep, jobOld1); it.Done || !strings.Contains(it.Reason, "kept whole") {
		t.Fatalf("%+v", it)
	}
	if !exists(dir) {
		t.Fatal("the job folder was removed through a linked trash folder")
	}
	if list, _ := os.ReadDir(outside); len(list) != 0 {
		t.Fatal("something was moved out of the staging folder")
	}
}

// --- clock-jump guard -----------------------------------------------------------------------------------------------------------

func TestPruneClockJumpGuard(t *testing.T) {
	root := t.TempDir()
	makeJob(t, root, pruneSrvA, jobOld1, days(30))
	makeJob(t, root, pruneSrvA, jobNew, days(1))
	up := func(d time.Duration) func() time.Duration { return func() time.Duration { return d } }
	run := func(now time.Time, uptime time.Duration, dry bool) PruneReport {
		return Prune(PruneOptions{Root: root, Now: now, Keep: noKeep, DryRun: dry, Uptime: up(uptime)})
	}
	last := func() string {
		b, err := os.ReadFile(filepath.Join(root, pruneLastFile)) //nolint:gosec // test path in t.TempDir
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(b))
	}

	// A dry run with a suspicious clock is not held back and writes nothing.
	if rep := run(pruneNow.Add(30*24*time.Hour), time.Minute, true); rep.Skipped != "" || len(rep.Items) == 0 || last() != "" {
		t.Fatalf("dry run: %+v last=%q", rep, last())
	}

	// A first real run has no file and is normal. It writes its time.
	t0 := pruneNow
	if rep := run(t0, time.Minute, false); rep.Skipped != "" || !byJob(rep, jobOld1).Done {
		t.Fatalf("first run: %+v", rep)
	}
	if last() != t0.Format(time.RFC3339) || exists(filepath.Join(root, pruneLastFile+".tmp")) {
		t.Fatalf("stored time %q, tmp left: %v", last(), exists(filepath.Join(root, pruneLastFile+".tmp")))
	}

	// A day later is normal.
	makeJob(t, root, pruneSrvA, jobOld2, days(30))
	if rep := run(t0.Add(24*time.Hour), time.Minute, false); rep.Skipped != "" || !byJob(rep, jobOld2).Done {
		t.Fatalf("one day later: %+v", rep)
	}

	// Ten days later with a process that has run for a minute: the date may have jumped. Skipped once, nothing removed, time stored.
	t1 := t0.Add(24*time.Hour + 10*24*time.Hour)
	again := makeJob(t, root, pruneSrvB, jobOld1, days(30))
	rep := run(t1, time.Minute, false)
	if rep.Skipped == "" || len(rep.Items) != 0 || !exists(again) {
		t.Fatalf("jump: %+v", rep)
	}
	if !strings.Contains(rep.Line(), "skipped: ") || last() != t1.Format(time.RFC3339) {
		t.Errorf("line %q, stored %q", rep.Line(), last())
	}

	// The next run goes on.
	if rep := run(t1.Add(time.Hour), time.Minute, false); rep.Skipped != "" || !byJob(rep, jobOld1).Done || exists(again) {
		t.Fatalf("run after the skip: %+v", rep)
	}

	// A long gap that the process lived through (it has run for most of it) is real time, not a jump.
	t2 := t1.Add(10 * 24 * time.Hour)
	long := makeJob(t, root, pruneSrvB, jobOld2, days(30))
	if rep := run(t2, 9*24*time.Hour, false); rep.Skipped != "" || exists(long) {
		t.Fatalf("long uptime: %+v", rep)
	}

	// A damaged time file counts as no file.
	if err := os.WriteFile(filepath.Join(root, pruneLastFile), []byte("not a time"), 0o600); err != nil {
		t.Fatal(err)
	}
	if rep := run(t2.Add(30*24*time.Hour), time.Second, false); rep.Skipped != "" {
		t.Fatalf("damaged file: %+v", rep)
	}
	// A clock that went back is not a jump forward.
	if rep := run(t2, time.Second, false); rep.Skipped != "" {
		t.Fatalf("clock back: %+v", rep)
	}
}

func TestPruneDefaultUptimeIsTheProcessOwn(t *testing.T) {
	// With no Uptime given the process clock is used: this test process has run for far less than a year, so a year-old stored time
	// with a clock a year on looks like a jump.
	root := t.TempDir()
	makeJob(t, root, pruneSrvA, jobOld1, days(30))
	Prune(PruneOptions{Root: root, Now: pruneNow, Keep: noKeep})
	rep := Prune(PruneOptions{Root: root, Now: pruneNow.Add(400 * 24 * time.Hour), Keep: noKeep})
	if rep.Skipped == "" {
		t.Fatalf("not skipped: %+v", rep)
	}
}
