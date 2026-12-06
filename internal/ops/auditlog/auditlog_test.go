package auditlog

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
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

func rec(i int) Record {
	return Record{Verb: "blackbox", Args: fmt.Sprintf("--group g%02d", i), From: "2026-12-06T10:00:00Z", To: "2026-12-06T11:00:00Z",
		CallerSID: "S-1-5-18", ParentImage: `C:\salt\minion.exe`, Rows: i % 10, Outcome: OK}
}

func dayName(t time.Time) string { return filePrefix + t.UTC().Format("20060102") + fileSuffix }

// chain writes n records on day1 and returns the folder and the day file.
func chain(t *testing.T, n int) (string, string) {
	t.Helper()
	clock(t, day1)
	dir := t.TempDir()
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
	b, err := os.ReadFile(path)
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

// wantBroken asserts that Verify of the folder and Open name the line.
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
	t.Run("a line truncated", func(t *testing.T) {
		dir, path := chain(t, 6)
		ls := lines(t, path)
		put(t, path, ls[0], ls[1], ls[2], ls[3][:len(ls[3])/2])
		wantBroken(t, dir, 4)
	})
	t.Run("the last newline removed", func(t *testing.T) {
		dir, path := chain(t, 6)
		put(t, path, strings.TrimSuffix(strings.Join(lines(t, path), ""), "\n"))
		wantBroken(t, dir, 6)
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
	})
}

func TestTwoGoroutinesGiveOneChain(t *testing.T) {
	clock(t, day1)
	dir := t.TempDir()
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
	dir := t.TempDir()
	var cmds []*exec.Cmd
	var outs []*bytes.Buffer
	for i := 0; i < 2; i++ {
		cmd := exec.Command(os.Args[0], "-test.run=^TestHelperAppendProcess$")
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
	before, _ := os.ReadFile(path)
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
		after, _ := os.ReadFile(path)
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
	if err := os.Chmod(path, 0o400); err != nil {
		t.Fatal(err)
	}
	if err := l.Append(rec(3)); err == nil {
		t.Error("an append to a read-only file succeeded")
	}
	if err := os.Chmod(path, 0o600); err != nil {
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
	dir := t.TempDir()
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
	dir := t.TempDir()
	l, _ := Open(dir)
	r := rec(1)
	r.Args = "--group web password=Zx9PlantedSecret77 --password FlagSecret88 mongodb://u:UrlSecret99@h/x"
	r.ParentImage = `C:\x\a.exe password=ImageSecret55`
	r.Guard = `{"token":"GuardSecret66"}`
	r.Caps = nil
	if err := l.Append(r); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(filepath.Join(dir, dayName(day1)))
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
	dir := t.TempDir()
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
	dir := t.TempDir()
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
	a, err := readAnchor(dir)
	if err != nil || a == nil || a.Seq != 2 {
		t.Fatalf("anchor %+v, %v: want the position of the last deleted line", a, err)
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
	saved, _ := os.ReadFile(filepath.Join(dir, anchorName))
	if err := os.Remove(filepath.Join(dir, anchorName)); err != nil {
		t.Fatal(err)
	}
	wantBroken(t, dir, 1)
	// A wrong anchor too.
	if err := os.WriteFile(filepath.Join(dir, anchorName), bytes.Replace(saved, []byte(`"seq":2`), []byte(`"seq":9`), 1), 0o600); err != nil {
		t.Fatal(err)
	}
	wantBroken(t, dir, 1)
	// And a day file taken out by hand from the middle of what is left.
	if err := os.WriteFile(filepath.Join(dir, anchorName), saved, 0o600); err != nil {
		t.Fatal(err)
	}
	if n, err := Verify(dir); n != 4 || err != nil {
		t.Fatalf("anchor restored: %d, %v", n, err)
	}
	if err := os.Remove(filepath.Join(dir, want[0])); err != nil {
		t.Fatal(err)
	}
	wantBroken(t, dir, 1)
}

func TestSizeCapDeletesTheOldestFirst(t *testing.T) {
	cur := clock(t, day1)
	dir := t.TempDir()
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

func TestFullFolderRefusesToAppend(t *testing.T) {
	clock(t, day1)
	dir := t.TempDir()
	l, _ := Open(dir)
	if err := l.Append(rec(1)); err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(filepath.Join(dir, dayName(day1)))
	setRetention(t, 90, info.Size()+info.Size()/2)
	if err := l.Append(rec(2)); !errors.Is(err, ErrFull) {
		t.Fatalf("err = %v, want ErrFull: the only file is the newest and is never deleted", err)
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
		src, _ := os.ReadFile(f)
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
