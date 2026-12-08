package auditlog

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

var day1 = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

// clock replaces the time of the log for one test.
func clock(t *testing.T, at time.Time) *time.Time {
	t.Helper()
	cur := at
	old := now
	now = func() time.Time { return cur }
	t.Cleanup(func() { now = old })
	return &cur
}

// auditDir is a log folder that does not exist yet: Open makes it (on Windows with the protected ACL, which a folder that the test
// framework made with the ACL of the temp folder would not have).
func auditDir(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "ops-audit")
}

func rec(i int) Record {
	return Record{Verb: "blackbox", Args: fmt.Sprintf("--group g%02d", i), From: "2026-12-06T10:00:00Z", To: "2026-12-06T11:00:00Z",
		CallerSID: "S-1-5-18", ParentImage: `C:\salt\minion.exe`, Rows: i % 10, Outcome: OK} // winok: a fake image path kept as text in the record, never opened
}

func dayName(t time.Time) string { return filePrefix + t.UTC().Format("20060102") + fileSuffix }

// chain writes n records on day1 and returns the folder and the day file.
func chain(t *testing.T, n int) (string, string) {
	t.Helper()
	clock(t, day1)
	dir := auditDir(t)
	l, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= n; i++ {
		if err := l.Append(rec(i)); err != nil {
			t.Fatal(err)
		}
	}
	return dir, filepath.Join(dir, dayName(day1))
}

func lines(t *testing.T, path string) []string {
	t.Helper()
	b, err := os.ReadFile(path) //nolint:gosec // G304: test reads its own temp file and re-runs its own test binary
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.SplitAfter(string(b), "\n") // every part keeps its newline
	return parts[:len(parts)-1]
}

// put rewrites a file from lines that each still end in a newline except where the test wants otherwise.
func put(t *testing.T, path string, parts ...string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(strings.Join(parts, "")), 0o600); err != nil {
		t.Fatal(err)
	}
}

func nl(s string) string { return strings.TrimSuffix(s, "\n") + "\n" }

// wantBroken asserts that Verify of the folder names the line. Open does not read every line (it checks the first line of the oldest
// file and the last line of the newest), so it is checked apart, in wantOpenRefuses, for the damage that it must catch.
func wantBroken(t *testing.T, dir string, line int) {
	t.Helper()
	n, err := Verify(dir)
	var le *LineError
	if !errors.Is(err, ErrChainBroken) || !errors.As(err, &le) {
		t.Fatalf("Verify: err = %v, want a broken chain", err)
	}
	if le.Line != line || n != line-1 {
		t.Errorf("Verify named line %d with %d valid records, want line %d with %d", le.Line, n, line, line-1)
	}
	if n2, err2 := VerifyDir(dir); n2 != n || !errors.Is(err2, ErrChainBroken) {
		t.Errorf("VerifyDir = %d, %v: not the same as Verify", n2, err2)
	}
}

func wantOpenRefuses(t *testing.T, dir string) {
	t.Helper()
	if _, err := Open(dir); !errors.Is(err, ErrChainBroken) {
		t.Errorf("Open: err = %v, want ErrChainBroken", err)
	}
}

func TestChainVerifiesAndLinks(t *testing.T) {
	dir, path := chain(t, 5)
	n, err := Verify(dir)
	if n != 5 || err != nil {
		t.Fatalf("Verify = %d, %v", n, err)
	}
	if n, err := Verify(path); n != 5 || err != nil {
		t.Fatalf("Verify of the day file = %d, %v", n, err)
	}
	ls := lines(t, path)
	var first Record
	if err := jsonUnmarshal(ls[0], &first); err != nil {
		t.Fatal(err)
	}
	if first.Seq != 1 || first.Prev != strings.Repeat("0", 64) || first.Time != "2026-12-01T10:00:00Z" {
		t.Errorf("first line: %+v", first)
	}
	var second Record
	if err := jsonUnmarshal(ls[1], &second); err != nil {
		t.Fatal(err)
	}
	if second.Prev != digest([]byte(strings.TrimSuffix(ls[0], "\n"))) {
		t.Error("prev is not the sha256 of the line before, without its newline")
	}
	// A new Log continues the same chain.
	l, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Append(rec(6)); err != nil {
		t.Fatal(err)
	}
	if n, err := Verify(dir); n != 6 || err != nil {
		t.Fatalf("after reopen: %d, %v", n, err)
	}
}

func TestTamperingIsDetectedAndTheLineIsNamed(t *testing.T) {
	t.Run("one byte flipped", func(t *testing.T) {
		dir, path := chain(t, 6)
		ls := lines(t, path)
		b := []byte(ls[2])
		b[bytes.Index(b, []byte("blackbox"))]++
		ls[2] = string(b)
		put(t, path, ls...)
		wantBroken(t, dir, 3)
		if n, err := Verify(path); n != 2 || !errors.Is(err, ErrChainBroken) {
			t.Errorf("single file: %d, %v", n, err)
		}
	})
	t.Run("a middle line deleted", func(t *testing.T) {
		dir, path := chain(t, 6)
		ls := lines(t, path)
		put(t, path, append(ls[:2:2], ls[3:]...)...)
		wantBroken(t, dir, 3)
	})
	t.Run("a line truncated in the middle", func(t *testing.T) {
		dir, path := chain(t, 6)
		ls := lines(t, path)
		put(t, path, ls[0], ls[1], ls[2], nl(ls[3][:len(ls[3])/2]), ls[4], ls[5])
		wantBroken(t, dir, 4)
	})
	t.Run("the last line is complete but wrong", func(t *testing.T) {
		dir, path := chain(t, 6)
		ls := lines(t, path)
		b := []byte(ls[5])
		b[bytes.Index(b, []byte("blackbox"))]++
		ls[5] = string(b)
		put(t, path, ls...)
		wantBroken(t, dir, 6)
		wantOpenRefuses(t, dir)
	})
	t.Run("two lines swapped", func(t *testing.T) {
		dir, path := chain(t, 6)
		ls := lines(t, path)
		ls[1], ls[2] = ls[2], ls[1]
		put(t, path, ls...)
		wantBroken(t, dir, 2)
	})
	t.Run("a line repeated", func(t *testing.T) {
		dir, path := chain(t, 6)
		ls := lines(t, path)
		put(t, path, ls[0], ls[1], ls[2], ls[2], ls[3], ls[4], ls[5])
		wantBroken(t, dir, 4)
	})
	t.Run("a line that is not JSON", func(t *testing.T) {
		dir, path := chain(t, 3)
		ls := lines(t, path)
		put(t, path, ls[0], nl("garbage"), ls[2])
		wantBroken(t, dir, 2)
	})
	t.Run("the first line deleted", func(t *testing.T) {
		dir, path := chain(t, 3)
		ls := lines(t, path)
		put(t, path, ls[1], ls[2])
		wantBroken(t, dir, 1)
		wantOpenRefuses(t, dir)
	})
}

func TestTwoGoroutinesGiveOneChain(t *testing.T) {
	clock(t, day1)
	dir := auditDir(t)
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for g := 0; g < 2; g++ {
		l, err := Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 200; i++ {
				if err := l.Append(rec(i)); err != nil {
					errs <- err
					return
				}
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	if n, err := Verify(dir); n != 400 || err != nil {
		t.Fatalf("Verify = %d, %v, want 400 records in one chain", n, err)
	}
}

// TestHelperAppendProcess is the child of TestTwoProcessesGiveOneChain; run by itself it does nothing.
func TestHelperAppendProcess(t *testing.T) {
	dir := os.Getenv("AUDITLOG_TEST_DIR")
	if dir == "" {
		t.Skip("helper process")
	}
	l, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 200; i++ {
		if err := l.Append(rec(i)); err != nil {
			t.Fatal(err)
		}
	}
}

func TestTwoProcessesGiveOneChain(t *testing.T) {
	dir := auditDir(t)
	var cmds []*exec.Cmd
	var outs []*bytes.Buffer
	for i := 0; i < 2; i++ {
		cmd := exec.Command(os.Args[0], "-test.run=^TestHelperAppendProcess$") //nolint:gosec // G204: test reads its own temp file and re-runs its own test binary
		cmd.Env = append(os.Environ(), "AUDITLOG_TEST_DIR="+dir)
		out := &bytes.Buffer{}
		cmd.Stdout, cmd.Stderr = out, out
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		cmds, outs = append(cmds, cmd), append(outs, out)
	}
	for i, cmd := range cmds {
		if err := cmd.Wait(); err != nil {
			t.Fatalf("process %d: %v\n%s", i, err, outs[i])
		}
	}
	if n, err := Verify(dir); n != 400 || err != nil {
		t.Fatalf("Verify = %d, %v, want 400 records in one chain", n, err)
	}
}

func TestFailedWriteLeavesAVerifiableChain(t *testing.T) {
	dir, path := chain(t, 3)
	l, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(path) //nolint:gosec // G304: test reads its own temp file and re-runs its own test binary
	boom := errors.New("disk full")
	hooks := map[string]func(){
		"half a line written": func() {
			writeLine = func(f *os.File, b []byte) (int, error) { n, _ := f.Write(b[:len(b)/2]); return n, boom }
		},
		"sync failed": func() { syncFile = func(*os.File) error { return boom } },
	}
	for name, set := range hooks {
		set()
		err := l.Append(rec(4))
		writeLine = func(f *os.File, b []byte) (int, error) { return f.Write(b) }
		syncFile = func(f *os.File) error { return f.Sync() }
		if !errors.Is(err, boom) {
			t.Errorf("%s: err = %v, want the write error", name, err)
		}
		after, _ := os.ReadFile(path) //nolint:gosec // G304: test touches its own temp folder
		if !bytes.Equal(before, after) {
			t.Errorf("%s: partial bytes were left in the file", name)
		}
		if n, err := Verify(dir); n != 3 || err != nil {
			t.Errorf("%s: Verify = %d, %v", name, n, err)
		}
	}
	if err := l.Append(rec(4)); err != nil {
		t.Fatalf("the next append after a failure: %v", err)
	}
	if n, err := Verify(dir); n != 4 || err != nil {
		t.Fatalf("Verify = %d, %v", n, err)
	}
}

func TestFailedWriteOnANewDayRemovesTheEmptyFile(t *testing.T) {
	dir, _ := chain(t, 2)
	l, _ := Open(dir)
	clock(t, day1.AddDate(0, 0, 1))
	writeLine = func(f *os.File, b []byte) (int, error) { return 0, errors.New("boom") }
	defer func() { writeLine = func(f *os.File, b []byte) (int, error) { return f.Write(b) } }()
	if err := l.Append(rec(3)); err == nil {
		t.Fatal("no error")
	}
	files, _ := listFiles(dir)
	if len(files) != 1 {
		t.Errorf("%d files, want the one of day 1", len(files))
	}
	if n, err := Verify(dir); n != 2 || err != nil {
		t.Errorf("Verify = %d, %v", n, err)
	}
}

func TestFileThatCannotBeWrittenFailsTheAppend(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores file modes")
	}
	dir, path := chain(t, 2)
	l, _ := Open(dir)
	if err := os.Chmod(path, 0o400); err != nil { // winok: on Windows 0o400 sets the read-only attribute, which also fails the write (passes on Windows)
		t.Fatal(err)
	}
	if err := l.Append(rec(3)); err == nil {
		t.Error("an append to a read-only file succeeded")
	}
	if err := os.Chmod(path, 0o600); err != nil { // winok: on Windows 0o400 sets the read-only attribute, which also fails the write (passes on Windows)
		t.Fatal(err)
	}
	if n, err := Verify(dir); n != 2 || err != nil {
		t.Errorf("Verify = %d, %v", n, err)
	}
	if err := l.Append(rec(3)); err != nil {
		t.Errorf("after the file is writable again: %v", err)
	}
}

func TestRemovedFileOrFolderFailsTheAppend(t *testing.T) {
	dir, path := chain(t, 2)
	l, _ := Open(dir)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := l.Append(rec(3)); !errors.Is(err, ErrChainBroken) {
		t.Errorf("file removed: err = %v, want ErrChainBroken (the log was shortened)", err)
	}
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if err := l.Append(rec(3)); err == nil {
		t.Error("folder removed: no error")
	}
}

func TestAppendRefusesAnUnknownOutcome(t *testing.T) {
	clock(t, day1)
	dir := auditDir(t)
	l, _ := Open(dir)
	r := rec(1)
	r.Outcome = "great"
	if err := l.Append(r); err == nil {
		t.Error("accepted")
	}
	if files, _ := listFiles(dir); len(files) != 0 {
		t.Error("a file was made for a record that was refused")
	}
}

func TestAppendScrubsFreeText(t *testing.T) {
	clock(t, day1)
	dir := auditDir(t)
	l, _ := Open(dir)
	r := rec(1)
	r.Args = "--group web password=Zx9PlantedSecret77 --password FlagSecret88 mongodb://u:UrlSecret99@h/x"
	r.ParentImage = `C:\x\a.exe password=ImageSecret55`
	r.Guard = `{"token":"GuardSecret66"}`
	r.Caps = nil
	if err := l.Append(r); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(filepath.Join(dir, dayName(day1))) //nolint:gosec // G304: test touches its own temp folder
	for _, s := range []string{"Zx9PlantedSecret77", "FlagSecret88", "UrlSecret99", "ImageSecret55", "GuardSecret66"} {
		if bytes.Contains(raw, []byte(s)) {
			t.Errorf("%s was written to the log", s)
		}
	}
	if !bytes.Contains(raw, []byte("[redacted]")) || !bytes.Contains(raw, []byte(`"caps":[]`)) {
		t.Errorf("unexpected line: %s", raw)
	}
	if n, err := Verify(dir); n != 1 || err != nil {
		t.Errorf("Verify = %d, %v", n, err)
	}
}

func TestRotationChainsAcrossDays(t *testing.T) {
	cur := clock(t, day1)
	dir := auditDir(t)
	l, _ := Open(dir)
	for i := 1; i <= 3; i++ {
		if err := l.Append(rec(i)); err != nil {
			t.Fatal(err)
		}
	}
	*cur = day1.AddDate(0, 0, 1)
	for i := 4; i <= 5; i++ {
		if err := l.Append(rec(i)); err != nil {
			t.Fatal(err)
		}
	}
	files, _ := listFiles(dir)
	if len(files) != 2 || files[0].name != dayName(day1) || files[1].name != dayName(*cur) {
		t.Fatalf("files %v", files)
	}
	last1 := lines(t, filepath.Join(dir, files[0].name))
	var first2 Record
	if err := jsonUnmarshal(lines(t, filepath.Join(dir, files[1].name))[0], &first2); err != nil {
		t.Fatal(err)
	}
	if first2.Seq != 4 || first2.Prev != digest([]byte(strings.TrimSuffix(last1[len(last1)-1], "\n"))) {
		t.Errorf("the first line of the new day does not carry the last hash of the day before: %+v", first2)
	}
	if n, err := Verify(dir); n != 5 || err != nil {
		t.Fatalf("Verify = %d, %v", n, err)
	}
	// A clock that goes back never starts an older file.
	*cur = day1
	if err := l.Append(rec(6)); err != nil {
		t.Fatal(err)
	}
	if files, _ := listFiles(dir); len(files) != 2 {
		t.Errorf("%d files after the clock went back", len(files))
	}
	if n, err := Verify(dir); n != 6 || err != nil {
		t.Fatalf("Verify = %d, %v", n, err)
	}
}

func setRetention(t *testing.T, days int, max int64) {
	t.Helper()
	od, om := retentionDays, maxDirBytes
	retentionDays, maxDirBytes = days, max
	t.Cleanup(func() { retentionDays, maxDirBytes = od, om })
}

func TestRetentionDeletesOldDaysAndTheRestStillVerifies(t *testing.T) {
	setRetention(t, 2, 64<<20)
	cur := clock(t, day1)
	dir := auditDir(t)
	l, _ := Open(dir)
	for d := 0; d < 5; d++ { // days 1 to 5 of December, one record each
		*cur = day1.AddDate(0, 0, d)
		if err := l.Append(rec(d + 1)); err != nil {
			t.Fatal(err)
		}
	}
	files, _ := listFiles(dir)
	var names []string
	for _, f := range files {
		names = append(names, f.name)
	}
	want := []string{dayName(day1.AddDate(0, 0, 2)), dayName(day1.AddDate(0, 0, 3)), dayName(day1.AddDate(0, 0, 4))}
	if strings.Join(names, ",") != strings.Join(want, ",") {
		t.Fatalf("files %v, want %v (older than 2 days are deleted)", names, want)
	}
	anchors, err := readAnchors(dir)
	if err != nil || len(anchors) != 2 || anchors[0].Seq != 1 || anchors[1].Seq != 2 {
		t.Fatalf("anchors %+v, %v: want the positions of the deleted lines, in order", anchors, err)
	}
	if n, err := Verify(dir); n != 3 || err != nil {
		t.Fatalf("Verify of what is left = %d, %v", n, err)
	}
	// A new Log carries on from the anchored chain.
	l2, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := l2.Append(rec(6)); err != nil {
		t.Fatal(err)
	}
	if n, err := Verify(dir); n != 4 || err != nil {
		t.Fatalf("Verify = %d, %v", n, err)
	}

	// Without the anchor the cut start is reported, not accepted.
	saved, _ := os.ReadFile(filepath.Join(dir, anchorName)) //nolint:gosec // G304: test touches its own temp folder
	if err := os.Remove(filepath.Join(dir, anchorName)); err != nil {
		t.Fatal(err)
	}
	wantBroken(t, dir, 1)
	wantOpenRefuses(t, dir)
	// A wrong anchor too.
	if err := os.WriteFile(filepath.Join(dir, anchorName), bytes.Replace(saved, []byte(`"seq":2`), []byte(`"seq":9`), 1), 0o600); err != nil { //nolint:gosec // G703: test touches its own temp folder
		t.Fatal(err)
	}
	wantBroken(t, dir, 1)
	wantOpenRefuses(t, dir)
	// And a day file taken out by hand from the middle of what is left.
	if err := os.WriteFile(filepath.Join(dir, anchorName), saved, 0o600); err != nil { //nolint:gosec // G703: test touches its own temp folder
		t.Fatal(err)
	}
	if n, err := Verify(dir); n != 4 || err != nil {
		t.Fatalf("anchor restored: %d, %v", n, err)
	}
	if err := os.Remove(filepath.Join(dir, want[0])); err != nil {
		t.Fatal(err)
	}
	wantBroken(t, dir, 1)
	wantOpenRefuses(t, dir)
}

func TestSizeCapDeletesTheOldestFirst(t *testing.T) {
	cur := clock(t, day1)
	dir := auditDir(t)
	l, _ := Open(dir)
	if err := l.Append(rec(1)); err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(filepath.Join(dir, dayName(day1)))
	sz := info.Size()
	setRetention(t, 90, sz*3+sz/2)
	for d := 1; d < 8; d++ {
		*cur = day1.AddDate(0, 0, d)
		if err := l.Append(rec(d + 1)); err != nil {
			t.Fatal(err)
		}
	}
	files, _ := listFiles(dir)
	if dirSize(files) > maxDirBytes || len(files) != 3 {
		t.Errorf("%d files, %d bytes, cap %d", len(files), dirSize(files), maxDirBytes)
	}
	if files[2].name != dayName(*cur) {
		t.Errorf("the newest file is %s, want %s", files[2].name, dayName(*cur))
	}
	if n, err := Verify(dir); n != 3 || err != nil {
		t.Errorf("Verify = %d, %v", n, err)
	}
}

func TestFullFileOnTheSameDayStillRefusesToAppend(t *testing.T) {
	clock(t, day1)
	dir := auditDir(t)
	l, _ := Open(dir)
	if err := l.Append(rec(1)); err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(filepath.Join(dir, dayName(day1)))
	setRetention(t, 90, info.Size()+info.Size()/2)
	if err := l.Append(rec(2)); !errors.Is(err, ErrFull) {
		t.Fatalf("err = %v, want ErrFull: the only file is today's, the file the log writes to, and a call on the same day cannot delete it", err)
	}
	if n, err := Verify(dir); n != 1 || err != nil {
		t.Errorf("Verify = %d, %v", n, err)
	}
}

func TestDefaultDirIsFixed(t *testing.T) {
	if got := filepath.Base(DefaultDir()); got != "ops-audit" {
		t.Errorf("default folder %q", DefaultDir())
	}
	old := defaultDir
	defaultDir = func() string { return "X" }
	defer func() { defaultDir = old }()
	if DefaultDir() != "X" {
		t.Error("tests cannot replace the folder through the variable")
	}
	// No environment variable and no flag may move the log: the package does not read either.
	files, _ := filepath.Glob("*.go")
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, _ := os.ReadFile(f) //nolint:gosec // G304: fixed paths of this reader or its own test temp folder
		for _, bad := range []string{"Getenv", "LookupEnv", "ExpandEnv", "os.Environ", `"flag"`, "os.Args"} {
			if bytes.Contains(src, []byte(bad)) {
				t.Errorf("%s uses %s", f, bad)
			}
		}
	}
}

func TestOpenRefusesEmptyPath(t *testing.T) {
	if _, err := Open(""); !errors.Is(err, ErrNoAudit) {
		t.Errorf("err = %v", err)
	}
	var l *Log
	if err := l.Append(rec(1)); !errors.Is(err, ErrNoAudit) {
		t.Errorf("err = %v", err)
	}
}

// ---- F1: the anchor is an append-only list; a delete that fails or a crash between the two steps never breaks the chain ----

// retentionRun appends one record a day for days 0..n-1 with a retention of two days. failOn names a file whose removal fails (after the
// anchor was written) once the day index reaches failFrom; crash makes the removal panic instead.
func retentionRun(t *testing.T, n, failFrom int, failOn string, crash bool) (dir string, l *Log, cur *time.Time) {
	t.Helper()
	setRetention(t, 2, 64<<20)
	cur = clock(t, day1)
	dir = auditDir(t)
	l, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	failing := false
	old := removeFile
	removeFile = func(p string) error {
		if failing && filepath.Base(p) == failOn {
			if crash {
				panic("simulated crash between the anchor write and the remove")
			}
			return errors.New("the file is held by another program")
		}
		return os.Remove(p) //nolint:gosec,nolintlint // version-dependent; G703: fixed paths of this reader or its own test temp folder
	}
	t.Cleanup(func() { removeFile = old })
	for d := 0; d < n; d++ {
		*cur = day1.AddDate(0, 0, d)
		failing = d >= failFrom
		func() {
			defer func() {
				if r := recover(); r != nil && !crash {
					panic(r)
				}
			}()
			if err := l.Append(rec(d + 1)); err != nil && !crash {
				t.Fatalf("day %d: Append: %v", d, err)
			}
		}()
	}
	return dir, l, cur
}

func anchorSeqs(t *testing.T, dir string) []int {
	t.Helper()
	list, err := readAnchors(dir)
	if err != nil {
		t.Fatal(err)
	}
	var seqs []int
	for _, a := range list {
		seqs = append(seqs, a.Seq)
	}
	return seqs
}

func TestFailedRemoveAfterTheAnchorWriteDoesNotBreakTheChain(t *testing.T) {
	failOn := dayName(day1.AddDate(0, 0, 1)) // the second file to be deleted
	dir, _, cur := retentionRun(t, 5, 4, failOn, false)
	if _, err := os.Stat(filepath.Join(dir, failOn)); err != nil {
		t.Fatalf("the file that could not be removed is gone: %v", err)
	}
	if got := anchorSeqs(t, dir); !reflect.DeepEqual(got, []int{1, 2}) {
		t.Errorf("anchor seqs %v: the entry of the file that is still there must stay", got)
	}
	// The next process opens the log, appends, and the whole chain verifies: the file that stayed starts right after anchor entry 1.
	l2, err := Open(dir)
	if err != nil {
		t.Fatalf("Open after the failed remove: %v", err)
	}
	if err := l2.Append(rec(6)); err != nil {
		t.Fatalf("Append after the failed remove: %v", err)
	}
	if n, err := VerifyDir(dir); n != 5 || err != nil {
		t.Fatalf("VerifyDir = %d, %v, want the 5 records from seq 2 on", n, err)
	}
	// When the file can be removed again the entry is not written twice and the list goes on.
	*cur = day1.AddDate(0, 0, 5)
	removeFile = os.Remove
	if err := l2.Append(rec(7)); err != nil {
		t.Fatal(err)
	}
	if got := anchorSeqs(t, dir); !reflect.DeepEqual(got, []int{1, 2, 3}) {
		t.Errorf("anchor seqs %v after the file went", got)
	}
	if n, err := VerifyDir(dir); err != nil || n < 3 {
		t.Errorf("VerifyDir = %d, %v", n, err)
	}
}

func TestCrashBetweenTheAnchorWriteAndTheRemoveDoesNotBreakTheChain(t *testing.T) {
	failOn := dayName(day1.AddDate(0, 0, 1))
	dir, _, _ := retentionRun(t, 5, 4, failOn, true)
	if _, err := os.Stat(filepath.Join(dir, failOn)); err != nil {
		t.Fatalf("the file should still be there: %v", err)
	}
	removeFile = os.Remove
	l2, err := Open(dir) // a new process after the crash
	if err != nil {
		t.Fatalf("Open after the crash: %v", err)
	}
	if err := l2.Append(rec(5)); err != nil {
		t.Fatalf("Append after the crash: %v", err)
	}
	if n, err := VerifyDir(dir); err != nil || n < 3 {
		t.Fatalf("VerifyDir = %d, %v", n, err)
	}
}

func TestPruneStopsAtTheFirstFailedRemove(t *testing.T) {
	cur := clock(t, day1)
	dir := auditDir(t)
	l, _ := Open(dir)
	for d := 0; d < 3; d++ {
		*cur = day1.AddDate(0, 0, d)
		if err := l.Append(rec(d + 1)); err != nil {
			t.Fatal(err)
		}
	}
	info, _ := os.Stat(filepath.Join(dir, dayName(day1)))
	setRetention(t, 90, info.Size()*2+info.Size()/2) // two files and a half: a new file means deleting two
	var tried []string
	old := removeFile
	removeFile = func(p string) error { tried = append(tried, filepath.Base(p)); return errors.New("held") }
	defer func() { removeFile = old }()
	*cur = day1.AddDate(0, 0, 3)
	if err := l.Append(rec(4)); !errors.Is(err, ErrFull) {
		t.Fatalf("err = %v, want ErrFull: nothing could be deleted", err)
	}
	if len(tried) != 1 {
		t.Errorf("the prune tried %v: it must stop at the first failure and not go on to newer files", tried)
	}
	if files, _ := listFiles(dir); len(files) != 3 {
		t.Errorf("%d files", len(files))
	}
	if n, err := VerifyDir(dir); n != 3 || err != nil {
		t.Errorf("VerifyDir = %d, %v", n, err)
	}
}

func TestAnchorFileKeepsAtMost64EntriesAndReadsTheOldForm(t *testing.T) {
	dir := auditDir(t)
	if _, err := Open(dir); err != nil {
		t.Fatal(err)
	}
	var list []anchor
	for i := 1; i <= 70; i++ {
		list = append(list, anchor{Seq: i, Hash: digest([]byte{byte(i)})})
	}
	if err := writeAnchors(dir, list); err != nil {
		t.Fatal(err)
	}
	got, err := readAnchors(dir)
	if err != nil || len(got) != 64 || got[0].Seq != 7 || got[63].Seq != 70 {
		t.Fatalf("%d entries, first %+v, %v", len(got), got[0], err)
	}
	// The first version wrote one object.
	old := fmt.Sprintf(`{"seq":5,"hash":%q}`, digest([]byte("x")))
	if err := os.WriteFile(filepath.Join(dir, anchorName), []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := readAnchors(dir); err != nil || len(got) != 1 || got[0].Seq != 5 {
		t.Errorf("old form: %+v, %v", got, err)
	}
	// A list that is not increasing, or has a short hash, is refused.
	for _, bad := range []string{`[{"seq":3,"hash":"` + digest(nil) + `"},{"seq":3,"hash":"` + digest(nil) + `"}]`, `[{"seq":1,"hash":"ab"}]`, `nonsense`} {
		if err := os.WriteFile(filepath.Join(dir, anchorName), []byte(bad), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := readAnchors(dir); !errors.Is(err, ErrChainBroken) {
			t.Errorf("%q: err = %v", bad, err)
		}
	}
}

// ---- F6: Open is cheap; VerifyDir is the full check ----

// bigChain writes a valid chain of about size bytes into the day file of day1 and returns the path and the number of lines.
func bigChain(t *testing.T, dir string, size int) (string, int) {
	t.Helper()
	var buf bytes.Buffer
	prev, n := firstPrev, 0
	arg := strings.Repeat("x", 2000)
	for buf.Len() < size {
		n++
		line, err := encode(Record{Seq: n, Time: "2026-12-01T10:00:00Z", Verb: "blackbox", Args: arg, Caps: []string{}, Outcome: OK, Prev: prev})
		if err != nil {
			t.Fatal(err)
		}
		buf.Write(line)
		buf.WriteByte('\n')
		prev = digest(line)
	}
	path := filepath.Join(dir, dayName(day1))
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return path, n
}

func TestOpenOfALargeLogIsCheapAndVerifyDirStillFindsAFlippedByte(t *testing.T) {
	clock(t, day1)
	dir := auditDir(t)
	if _, err := Open(dir); err != nil {
		t.Fatal(err)
	}
	path, n := bigChain(t, dir, 40<<20)
	var readOpen int64
	readBytesHook = func(b int64) { readOpen += b }
	t.Cleanup(func() { readBytesHook = nil })
	l, err := Open(dir)
	readBytesHook = nil
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if readOpen == 0 || readOpen >= info.Size()/50 {
		t.Errorf("Open of a %d line (%d byte) log read %d bytes: it must not read the whole chain", n, info.Size(), readOpen)
	}
	if l.tail.seq != n {
		t.Errorf("tail seq %d, want %d", l.tail.seq, n)
	}
	if err := l.Append(rec(1)); err != nil {
		t.Fatal(err)
	}
	if got, err := VerifyDir(dir); got != n+1 || err != nil {
		t.Fatalf("VerifyDir = %d, %v, want %d", got, err, n+1)
	}
	// One flipped byte in the middle: the full check names the line; Open (cheap by design) does not look there.
	raw, err := os.ReadFile(path) //nolint:gosec // G304: fixed paths of this reader or its own test temp folder
	if err != nil {
		t.Fatal(err)
	}
	mid := bytes.Index(raw[len(raw)/2:], []byte("blackbox")) + len(raw)/2
	raw[mid]++
	if err := os.WriteFile(path, raw, 0o600); err != nil { //nolint:gosec // G703: fixed paths of this reader or its own test temp folder
		t.Fatal(err)
	}
	got, err := VerifyDir(dir)
	var le *LineError
	if !errors.Is(err, ErrChainBroken) || !errors.As(err, &le) || le.Line < n/3 || got != le.Line-1 {
		t.Fatalf("VerifyDir = %d, %v: want the broken line in the middle", got, err)
	}
	if _, err := Open(dir); err != nil {
		t.Errorf("Open is not the full check, but it failed: %v", err)
	}
}

// ---- F7: a full single file on a new day rotates; refused arguments are short ----

func TestFullFileOnANewDayRotatesAndPrunes(t *testing.T) {
	cur := clock(t, day1)
	dir := auditDir(t)
	l, _ := Open(dir)
	if err := l.Append(rec(1)); err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(filepath.Join(dir, dayName(day1)))
	setRetention(t, 90, info.Size()+info.Size()/2)
	*cur = day1.AddDate(0, 0, 1)
	if err := l.Append(rec(2)); err != nil {
		t.Fatalf("the file of the day before is full and the new day must still get a line: %v", err)
	}
	files, _ := listFiles(dir)
	if len(files) != 1 || files[0].name != dayName(*cur) {
		t.Fatalf("files %v, want only the file of the new day", files)
	}
	if got := anchorSeqs(t, dir); !reflect.DeepEqual(got, []int{1}) {
		t.Errorf("anchor seqs %v", got)
	}
	if n, err := Verify(dir); n != 1 || err != nil {
		t.Errorf("Verify = %d, %v", n, err)
	}
	l2, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	*cur = day1.AddDate(0, 0, 2)
	if err := l2.Append(rec(3)); err != nil {
		t.Fatalf("the next day: %v", err)
	}
	if n, err := Verify(dir); n != 1 || err != nil {
		t.Errorf("Verify = %d, %v", n, err)
	}
}

func TestRefusedLineStoresAtMost256BytesOfArguments(t *testing.T) {
	clock(t, day1)
	dir := auditDir(t)
	l, _ := Open(dir)
	long := strings.Repeat("--from 2026-12-0", 400)
	r := rec(1)
	r.Outcome, r.Args = Refused, long
	if err := l.Append(r); err != nil {
		t.Fatal(err)
	}
	r2 := rec(2)
	r2.Args = long
	if err := l.Append(r2); err != nil {
		t.Fatal(err)
	}
	ls := lines(t, filepath.Join(dir, dayName(day1)))
	var a, b Record
	_ = jsonUnmarshal(ls[0], &a)
	_ = jsonUnmarshal(ls[1], &b)
	if len(a.Args) > maxRefusedArgsBytes+len("…[cut]") || !strings.HasSuffix(a.Args, "…[cut]") {
		t.Errorf("refused line: %d bytes of arguments", len(a.Args))
	}
	if len(b.Args) <= 1000 {
		t.Errorf("an answered line was cut too: %d bytes", len(b.Args))
	}
}

// ---- F5(b): a torn last line is a line that was never written ----

func TestTornLastLineIsNeverWrittenAndTheNextAppendRemovesIt(t *testing.T) {
	dir, path := chain(t, 3)
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0o600) //nolint:gosec // G304: fixed paths of this reader or its own test temp folder
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(`{"seq":4,"time":"2026-12-01T10:00:00Z","ve`); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()

	if n, err := Verify(dir); n != 3 || err != nil {
		t.Fatalf("Verify = %d, %v: the torn line is not a record and not an error", n, err)
	}
	l, err := Open(dir)
	if err != nil {
		t.Fatalf("Open must warn, not fail: %v", err)
	}
	if l.Warning == "" {
		t.Error("no warning for the torn line")
	}
	if err := l.Append(rec(4)); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(path) //nolint:gosec // G304: fixed paths of this reader or its own test temp folder
	if bytes.Contains(raw, []byte(`"ve{`)) || !bytes.HasSuffix(raw, []byte("\n")) || bytes.Count(raw, []byte("\n")) != 4 {
		t.Errorf("the torn bytes are still in the file: %q", raw[len(raw)-200:])
	}
	if n, err := Verify(dir); n != 4 || err != nil {
		t.Fatalf("Verify after the append = %d, %v", n, err)
	}
	if l2, err := Open(dir); err != nil || l2.Warning != "" {
		t.Errorf("a clean log warns: %v, %q", err, l2.Warning)
	}
}

func TestTornLineBeforeANewDayIsCutOffBeforeTheRotation(t *testing.T) {
	dir, path := chain(t, 2)
	f, _ := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0o600) //nolint:gosec // G304: fixed paths of this reader or its own test temp folder
	_, _ = f.WriteString(`{"seq":3,"ti`)
	_ = f.Close()
	l, err := Open(dir)
	if err != nil || l.Warning == "" {
		t.Fatalf("Open: %v, warning %q", err, l.Warning)
	}
	clock(t, day1.AddDate(0, 0, 1))
	if err := l.Append(rec(3)); err != nil {
		t.Fatal(err)
	}
	if n, err := Verify(dir); n != 3 || err != nil {
		t.Fatalf("Verify = %d, %v: the old file must not end in a torn line", n, err)
	}
}

func TestFileThatHoldsOnlyATornLineStartsTheChain(t *testing.T) {
	clock(t, day1)
	dir := auditDir(t)
	if _, err := Open(dir); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(dir, dayName(day1)), `{"seq":1,"ti`)
	l, err := Open(dir)
	if err != nil || l.Warning == "" {
		t.Fatalf("Open: %v, warning %q", err, l.Warning)
	}
	if err := l.Append(rec(1)); err != nil {
		t.Fatal(err)
	}
	if n, err := Verify(dir); n != 1 || err != nil {
		t.Fatalf("Verify = %d, %v", n, err)
	}
}

// ---- OpenExisting: a refused call must not make the folder ----

func TestOpenExistingNeverCreatesAnything(t *testing.T) {
	clock(t, day1)
	dir := auditDir(t)
	if _, err := OpenExisting(dir); !errors.Is(err, ErrNoAudit) {
		t.Fatalf("err = %v, want ErrNoAudit", err)
	}
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("OpenExisting made the folder: %v", err)
	}
	if _, err := OpenExisting(""); !errors.Is(err, ErrNoAudit) {
		t.Errorf("empty: %v", err)
	}
	// A folder with no log in it is the same: there is no chain.
	if _, err := Open(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenExisting(dir); !errors.Is(err, ErrNoAudit) {
		t.Fatalf("empty folder: err = %v, want ErrNoAudit", err)
	}
	// With a chain it opens and appends.
	l, _ := Open(dir)
	if err := l.Append(rec(1)); err != nil {
		t.Fatal(err)
	}
	l2, err := OpenExisting(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := l2.Append(rec(2)); err != nil {
		t.Fatal(err)
	}
	if n, err := Verify(dir); n != 2 || err != nil {
		t.Errorf("Verify = %d, %v", n, err)
	}
}

// ---- F3: no named machine-wide object, no process-wide side effect ----

func TestAuditlogNeverUsesTheSharedRootOrANamedMutex(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, _ := os.ReadFile(f) //nolint:gosec // G304: fixed paths of this reader or its own test temp folder
		for _, line := range strings.Split(string(src), "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), "//") {
				continue
			}
			for _, bad := range []string{"SetSharedRoot", "sealedfile.Lock", "CreateMutex", "OpenMutex"} {
				if strings.Contains(line, bad) {
					t.Errorf("%s uses %s: %s", f, bad, line)
				}
			}
		}
	}
}
