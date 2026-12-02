package pull

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

const (
	pruneSrvA = "srv-aaaaaaaaaaaaaaaaaaaaaaaa"
	pruneSrvB = "srv-bbbbbbbbbbbbbbbbbbbbbbbb"
	jobOld1   = "job-0000000000000001"
	jobOld2   = "job-0000000000000002"
	jobNew    = "job-0000000000000003"
	jobRun    = "job-0000000000000004"
)

var pruneNow = time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)

func days(n int) time.Time { return pruneNow.Add(-time.Duration(n) * 24 * time.Hour) }

// makeJob writes a job folder with two files and a sub folder, all dated at when.
func makeJob(t *testing.T, root, server, job string, when time.Time) string {
	t.Helper()
	dir := filepath.Join(root, server, job)
	sub := filepath.Join(dir, "sub")
	if err := os.MkdirAll(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		filepath.Join(dir, "a.log"):       "0123456789",
		filepath.Join(dir, "a.log.state"): "{}",
		filepath.Join(sub, "b.log"):       "abcde",
	}
	for p, body := range files {
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	setAll(t, dir, when)
	return dir
}

func setAll(t *testing.T, dir string, when time.Time) {
	t.Helper()
	var paths []string
	_ = filepath.WalkDir(dir, func(p string, _ os.DirEntry, err error) error {
		if err == nil {
			paths = append(paths, p)
		}
		return nil
	})
	for i := len(paths) - 1; i >= 0; i-- { // children first, so a folder keeps its date
		if err := os.Chtimes(paths[i], when, when); err != nil {
			t.Fatal(err)
		}
	}
}

func exists(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}

func noKeep() ([]string, error) { return nil, nil }

func keepOf(paths ...string) func() ([]string, error) {
	return func() ([]string, error) { return paths, nil }
}

func byJob(rep PruneReport, job string) PruneItem {
	for _, it := range rep.Items {
		if it.Job == job {
			return it
		}
	}
	return PruneItem{Reason: "missing from report"}
}

func TestPruneDecisions(t *testing.T) {
	root := t.TempDir()
	old1 := makeJob(t, root, pruneSrvA, jobOld1, days(30))
	old2 := makeJob(t, root, pruneSrvA, jobOld2, days(20))
	fresh := makeJob(t, root, pruneSrvA, jobNew, days(3))
	// An old folder with one file touched yesterday is in use.
	touched := makeJob(t, root, pruneSrvB, jobOld1, days(40))
	if err := os.Chtimes(filepath.Join(touched, "sub", "b.log"), days(1), days(1)); err != nil {
		t.Fatal(err)
	}

	rep := Prune(PruneOptions{Root: root, Now: pruneNow, Keep: keepOf(old2), DryRun: true})
	if rep.Err != "" {
		t.Fatal(rep.Err)
	}
	cases := []struct {
		server, job string
		remove      bool
		reason      string
	}{
		{pruneSrvA, jobOld1, true, "would remove"},
		{pruneSrvA, jobOld2, false, "saved Blackbox"},
		{pruneSrvA, jobNew, false, "last 14 days"},
		{pruneSrvB, jobOld1, false, "last 14 days"},
	}
	for _, c := range cases {
		var got PruneItem
		for _, it := range rep.Items {
			if it.Server == c.server && it.Job == c.job {
				got = it
			}
		}
		if got.Remove != c.remove || !strings.Contains(got.Reason, c.reason) {
			t.Errorf("%s/%s: remove=%v reason=%q, want remove=%v containing %q", c.server, c.job, got.Remove, got.Reason, c.remove, c.reason)
		}
	}
	it := byJob(rep, jobOld1)
	if it.Bytes != 17 {
		t.Errorf("bytes = %d, want 17", it.Bytes)
	}
	for _, p := range []string{old1, old2, fresh, touched} {
		if !exists(p) {
			t.Errorf("dry run deleted %s", p)
		}
	}
	removed, rb, kept, _ := rep.Counts()
	if removed != 1 || rb != 17 || kept != 3 {
		t.Errorf("counts = %d %d %d", removed, rb, kept)
	}
	if !strings.Contains(rep.Line(), "would remove 1 folders (17 bytes)") {
		t.Errorf("line = %q", rep.Line())
	}
}

func TestPruneRealRemovesOnlyCandidates(t *testing.T) {
	root := t.TempDir()
	old1 := makeJob(t, root, pruneSrvA, jobOld1, days(30))
	old2 := makeJob(t, root, pruneSrvA, jobOld2, days(30))
	fresh := makeJob(t, root, pruneSrvA, jobNew, days(1))
	lone := makeJob(t, root, pruneSrvB, jobOld1, days(60))
	other := filepath.Join(root, "notes.txt")
	if err := os.WriteFile(other, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	stranger := filepath.Join(root, "my-folder", "old-stuff")
	if err := os.MkdirAll(stranger, 0o700); err != nil {
		t.Fatal(err)
	}
	setAll(t, filepath.Join(root, "my-folder"), days(90))

	rep := Prune(PruneOptions{Root: root, Now: pruneNow, Keep: keepOf(old2)})
	if rep.Err != "" {
		t.Fatal(rep.Err)
	}
	if exists(old1) || exists(lone) {
		t.Error("old unused jobs were not removed")
	}
	for _, p := range []string{old2, fresh, other, stranger, root, filepath.Join(root, pruneSrvA)} {
		if !exists(p) {
			t.Errorf("%s was removed", p)
		}
	}
	if exists(filepath.Join(root, pruneSrvB)) {
		t.Error("the emptied server folder was not removed")
	}
	if it := byJob(rep, jobOld1); it.Reason == "" {
		t.Error("no reason recorded")
	}
	removed, _, _, _ := rep.Counts()
	if removed != 2 {
		t.Errorf("removed = %d, want 2", removed)
	}
}

func TestPruneKeepsWhenNoProofOfUnused(t *testing.T) {
	root := t.TempDir()
	dir := makeJob(t, root, pruneSrvA, jobOld1, days(30))

	nilKeep := Prune(PruneOptions{Root: root, Now: pruneNow})
	failKeep := Prune(PruneOptions{Root: root, Now: pruneNow, Keep: func() ([]string, error) { return nil, errors.New("sealed file damaged") }})
	for name, rep := range map[string]PruneReport{"nil keep": nilKeep, "failing keep": failKeep} {
		if it := byJob(rep, jobOld1); it.Remove || it.Done || !strings.HasPrefix(it.Reason, "kept") {
			t.Errorf("%s: %+v", name, it)
		}
	}
	if !exists(dir) {
		t.Fatal("job removed without a keep list")
	}
}

func TestPruneKeepMatchesBothDirections(t *testing.T) {
	root := t.TempDir()
	job := makeJob(t, root, pruneSrvA, jobOld1, days(30))
	cases := map[string][]string{
		"the folder itself":    {job},
		"a folder inside it":   {filepath.Join(job, "sub")},
		"the server folder":    {filepath.Join(root, pruneSrvA)},
		"the whole root":       {root},
		"with a trailing dot":  {job + string(filepath.Separator) + "."},
		"a file inside it":     {filepath.Join(job, "a.log")},
		"a missing path in it": {filepath.Join(job, "gone", "x")},
	}
	if runtime.GOOS == "windows" {
		cases["other letter case"] = []string{strings.ToUpper(job)}
	}
	for name, keep := range cases {
		rep := Prune(PruneOptions{Root: root, Now: pruneNow, Keep: keepOf(keep...), DryRun: true})
		if it := byJob(rep, jobOld1); it.Remove {
			t.Errorf("%s: folder would be removed", name)
		}
	}
	// A look-alike name is not a match.
	rep := Prune(PruneOptions{Root: root, Now: pruneNow, Keep: keepOf(job+"0", filepath.Join(root, "srv-other"), ""), DryRun: true})
	if it := byJob(rep, jobOld1); !it.Remove {
		t.Errorf("a different folder with a common prefix kept it: %s", it.Reason)
	}
}

func TestPruneClaimRefusedKeeps(t *testing.T) {
	root := t.TempDir()
	dir := makeJob(t, root, pruneSrvA, jobRun, days(30))
	claims := 0
	rep := Prune(PruneOptions{Root: root, Now: pruneNow, Keep: noKeep, Claim: func(server, job string) (func(), bool) {
		claims++
		return func() {}, false
	}})
	if !exists(dir) || byJob(rep, jobRun).Remove {
		t.Fatal("a job on a busy server was removed")
	}
	if claims != 1 || !strings.Contains(byJob(rep, jobRun).Reason, "running") {
		t.Errorf("claims = %d, reason %q", claims, byJob(rep, jobRun).Reason)
	}
}

func TestPruneClaimReleasedAndRechecked(t *testing.T) {
	root := t.TempDir()
	dir := makeJob(t, root, pruneSrvA, jobOld1, days(30))
	released := 0
	// The folder gets a new file between the first look and the deletion (a resume started).
	rep := Prune(PruneOptions{Root: root, Now: pruneNow, Keep: noKeep, Claim: func(server, job string) (func(), bool) {
		if job == "" {
			return func() {}, true
		}
		if err := os.WriteFile(filepath.Join(dir, "late.log"), []byte("new"), 0o600); err != nil {
			t.Fatal(err)
		}
		return func() { released++ }, true
	}})
	if !exists(dir) {
		t.Fatal("a folder changed after the first look was removed")
	}
	if released != 1 || byJob(rep, jobOld1).Remove {
		t.Errorf("released = %d, item %+v", released, byJob(rep, jobOld1))
	}
}

func TestPruneKeepListReadAgainBeforeDelete(t *testing.T) {
	root := t.TempDir()
	dir := makeJob(t, root, pruneSrvA, jobOld1, days(30))
	calls := 0
	Prune(PruneOptions{Root: root, Now: pruneNow, Keep: func() ([]string, error) {
		calls++
		if calls >= 2 { // the second read is the one right before the delete
			return []string{dir}, nil
		}
		return nil, nil
	}})
	if !exists(dir) || calls != 2 {
		t.Fatalf("exists=%v keep reads=%d", exists(dir), calls)
	}
}

func TestPruneSkipsLinks(t *testing.T) {
	root := t.TempDir()
	dir := makeJob(t, root, pruneSrvA, jobOld1, days(30))
	outside := t.TempDir()
	precious := filepath.Join(outside, "precious.txt")
	if err := os.WriteFile(precious, []byte("keep me"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !makeDirLink(t, filepath.Join(dir, "sub", "escape"), outside) {
		t.Skip("cannot create a junction or symbolic link here")
	}
	setAll(t, dir, days(30))

	for _, dry := range []bool{true, false} {
		rep := Prune(PruneOptions{Root: root, Now: pruneNow, Keep: noKeep, DryRun: dry})
		it := byJob(rep, jobOld1)
		if it.Remove || !strings.Contains(it.Reason, "link") {
			t.Fatalf("dry=%v: %+v", dry, it)
		}
	}
	if !exists(precious) || !exists(dir) {
		t.Fatal("a link was followed or the folder removed")
	}
}

func TestPruneSkipsLinkedJobFolder(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "precious.txt"), []byte("keep me"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, pruneSrvA), 0o700); err != nil {
		t.Fatal(err)
	}
	if !makeDirLink(t, filepath.Join(root, pruneSrvA, jobOld1), outside) {
		t.Skip("cannot create a junction or symbolic link here")
	}
	rep := Prune(PruneOptions{Root: root, Now: pruneNow, Keep: noKeep})
	if it := byJob(rep, jobOld1); it.Remove || it.Done {
		t.Fatalf("linked job folder: %+v", it)
	}
	if !exists(filepath.Join(outside, "precious.txt")) {
		t.Fatal("followed a link out of the staging folder")
	}
}

func TestPruneLinkedServerFolderAndRoot(t *testing.T) {
	outside := t.TempDir()
	makeJob(t, outside, pruneSrvA, jobOld1, days(30))
	target := filepath.Join(outside, pruneSrvA, jobOld1)

	root := t.TempDir()
	if !makeDirLink(t, filepath.Join(root, pruneSrvA), filepath.Join(outside, pruneSrvA)) {
		t.Skip("cannot create a junction or symbolic link here")
	}
	rep := Prune(PruneOptions{Root: root, Now: pruneNow, Keep: noKeep})
	if len(rep.Items) != 1 || rep.Items[0].Remove || !exists(target) {
		t.Fatalf("linked server folder followed: %+v", rep.Items)
	}

	holder := t.TempDir()
	linkedRoot := filepath.Join(holder, "pulled")
	if !makeDirLink(t, linkedRoot, outside) {
		t.Skip("cannot create a junction or symbolic link here")
	}
	rep = Prune(PruneOptions{Root: linkedRoot, Now: pruneNow, Keep: noKeep})
	if rep.Err == "" || len(rep.Items) != 0 || !exists(target) {
		t.Fatalf("linked staging folder followed: %+v", rep)
	}
}

func TestPruneUnreadableMeansKeep(t *testing.T) {
	root := t.TempDir()
	dir := makeJob(t, root, pruneSrvA, jobOld1, days(30))
	other := makeJob(t, root, pruneSrvB, jobOld1, days(30))

	realRead, realLstat, realInfo := pruneReadDir, pruneLstat, pruneInfo
	t.Cleanup(func() { pruneReadDir, pruneLstat, pruneInfo = realRead, realLstat, realInfo })

	pruneReadDir = func(name string) ([]os.DirEntry, error) {
		if filepath.Base(name) == "sub" {
			return nil, errors.New("access denied")
		}
		return realRead(name)
	}
	rep := Prune(PruneOptions{Root: root, Now: pruneNow, Keep: noKeep})
	if !exists(dir) || !exists(other) {
		t.Fatal("a folder that could not be read was removed")
	}
	if it := byJob(rep, jobOld1); it.Remove || !strings.Contains(it.Reason, "could not be read") {
		t.Fatalf("%+v", it)
	}

	pruneReadDir = realRead
	pruneInfo = func(e os.DirEntry) (os.FileInfo, error) {
		if e.Name() == "a.log" {
			return nil, errors.New("access denied")
		}
		return realInfo(e)
	}
	Prune(PruneOptions{Root: root, Now: pruneNow, Keep: noKeep})
	if !exists(dir) || !exists(other) {
		t.Fatal("a folder with an unreadable file was removed")
	}

	pruneLstat, pruneInfo = realLstat, realInfo
	pruneReadDir = func(name string) ([]os.DirEntry, error) {
		if name == root {
			return nil, errors.New("access denied")
		}
		return realRead(name)
	}
	if rep := Prune(PruneOptions{Root: root, Now: pruneNow, Keep: noKeep}); rep.Err == "" || len(rep.Items) != 0 || !exists(dir) {
		t.Fatalf("unreadable staging folder: %+v", rep)
	}
}

func TestPruneRefusesBadRootsAndNames(t *testing.T) {
	for _, root := range []string{"", ".", "relative/path", filepath.VolumeName(os.TempDir()) + string(filepath.Separator)} {
		if rep := Prune(PruneOptions{Root: root, Now: pruneNow, Keep: noKeep}); rep.Err == "" {
			t.Errorf("root %q accepted", root)
		}
	}
	// A missing staging folder is fine and has nothing to do.
	if rep := Prune(PruneOptions{Root: filepath.Join(t.TempDir(), "none"), Now: pruneNow, Keep: noKeep}); rep.Err != "" || len(rep.Items) != 0 {
		t.Errorf("missing root: %+v", rep)
	}

	// Folder names that are not ids this app makes are never touched, whatever they hold.
	root := t.TempDir()
	var dirs []string
	for _, name := range []string{"..", "srv-", "srv-AAAAAAAAAAAAAAAAAAAAAAAA", "srv-aaaaaaaaaaaaaaaaaaaaaaaa.bak", "srv-aaaaaaaaaaaaaaaaaaaaaaa", " srv-aaaaaaaaaaaaaaaaaaaaaaaa"} {
		if name == ".." {
			continue
		}
		d := filepath.Join(root, name, jobOld1)
		if err := os.MkdirAll(d, 0o700); err != nil {
			continue // not a legal name on this system
		}
		dirs = append(dirs, d)
	}
	for _, job := range []string{"", "job-", "job-ZZZZZZZZZZZZZZZZ", "job-00000000000000011", "job-0000000000000001.old"} {
		d := filepath.Join(root, pruneSrvA, job)
		if job == "" {
			continue
		}
		if err := os.MkdirAll(d, 0o700); err != nil {
			continue
		}
		dirs = append(dirs, d)
	}
	for _, d := range dirs {
		setAll(t, d, days(90))
	}
	rep := Prune(PruneOptions{Root: root, Now: pruneNow, Keep: noKeep})
	for _, it := range rep.Items {
		if it.Remove || it.Done {
			t.Errorf("odd name removed: %+v", it)
		}
	}
	for _, d := range dirs {
		if !exists(d) {
			t.Errorf("%s was removed", d)
		}
	}
}

func TestPruneFutureDatesAreKept(t *testing.T) {
	root := t.TempDir()
	dir := makeJob(t, root, pruneSrvA, jobOld1, pruneNow.Add(48*time.Hour))
	rep := Prune(PruneOptions{Root: root, Now: pruneNow, Keep: noKeep})
	if !exists(dir) || byJob(rep, jobOld1).Remove {
		t.Fatal("a folder dated in the future was removed")
	}
}

func TestPruneKeepsServerFolderWithOtherJobs(t *testing.T) {
	root := t.TempDir()
	makeJob(t, root, pruneSrvA, jobOld1, days(30))
	fresh := makeJob(t, root, pruneSrvA, jobNew, days(1))
	Prune(PruneOptions{Root: root, Now: pruneNow, Keep: noKeep})
	if !exists(fresh) || !exists(filepath.Join(root, pruneSrvA)) {
		t.Fatal("server folder with a newer job was removed")
	}
}

// A later job reuses files from an earlier one by hard link (or a copy), so deleting the earlier folder leaves the later data readable.
func TestPruneLeavesReusedFilesOfLaterJob(t *testing.T) {
	root := t.TempDir()
	older := makeJob(t, root, pruneSrvA, jobOld1, days(30))
	newer := filepath.Join(root, pruneSrvA, jobNew)
	if err := os.MkdirAll(newer, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(filepath.Join(older, "a.log"), filepath.Join(newer, "a.log")); err != nil {
		t.Skipf("hard links not available: %v", err)
	}
	if err := os.WriteFile(filepath.Join(newer, "fresh.log"), []byte("now"), 0o600); err != nil {
		t.Fatal(err)
	}
	setAll(t, older, days(30)) // the link shares the old file's date; the new job has its own fresh file
	if err := os.Chtimes(filepath.Join(newer, "fresh.log"), days(1), days(1)); err != nil {
		t.Fatal(err)
	}

	Prune(PruneOptions{Root: root, Now: pruneNow, Keep: noKeep})
	if exists(older) {
		t.Fatal("older job was kept")
	}
	got, err := os.ReadFile(filepath.Join(newer, "a.log")) //nolint:gosec // test path in t.TempDir
	if err != nil || string(got) != "0123456789" {
		t.Fatalf("reused file after pruning the older job: %q, %v", got, err)
	}
}

func TestPruneReportCounts(t *testing.T) {
	rep := PruneReport{DryRun: false, Items: []PruneItem{
		{Remove: true, Done: true, Bytes: 5},
		{Remove: true, Done: false, Bytes: 7}, // the delete did not happen
		{Bytes: 3},
	}}
	removed, rb, kept, kb := rep.Counts()
	if removed != 1 || rb != 5 || kept != 2 || kb != 10 {
		t.Errorf("counts = %d %d %d %d", removed, rb, kept, kb)
	}
}

// makeDirLink makes a directory junction on Windows (no privilege needed) or a symbolic link elsewhere.
func makeDirLink(t *testing.T, link, target string) bool {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(link), 0o700); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput() //nolint:gosec // test-only junction in t.TempDir
		if err != nil {
			t.Logf("mklink: %v %s", err, out)
			return false
		}
		return true
	}
	return os.Symlink(target, link) == nil
}
