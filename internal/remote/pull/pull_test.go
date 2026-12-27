package pull

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"api-audit-explorer/internal/remote/transport"
)

type fakeFile struct {
	data  []byte
	mtime time.Time
}

type fakeT struct {
	mu        sync.Mutex
	files     map[string]*fakeFile
	failAfter int64 // when > 0, the next Open from offset 0 delivers this many bytes then errors, once
	opens     []int64
	badDigest bool
	afterRead func() // runs after a stream is fully delivered
}

var t0 = time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)

func newFake(files map[string]string) *fakeT {
	f := &fakeT{files: map[string]*fakeFile{}}
	for n, c := range files {
		f.files[n] = &fakeFile{data: []byte(c), mtime: t0}
	}
	return f
}

func (f *fakeT) Probe(context.Context) (transport.HostInfo, error) { return transport.HostInfo{}, nil }
func (f *fakeT) Close() error                                      { return nil }
func (f *fakeT) List(_ context.Context, dir string) ([]transport.FileInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []transport.FileInfo
	for n, ff := range f.files {
		out = append(out, transport.FileInfo{Name: n, Size: int64(len(ff.data)), MTime: ff.mtime})
	}
	return out, nil
}
func (f *fakeT) Digest(_ context.Context, p string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	ff := f.files[baseOf(p)]
	if ff == nil {
		return "", errors.New("no such file")
	}
	if f.badDigest {
		return strings.Repeat("0", 64), nil
	}
	s := sha256.Sum256(ff.data)
	return hex.EncodeToString(s[:]), nil
}
func (f *fakeT) Open(ctx context.Context, p string, off int64) (io.ReadCloser, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	ff := f.files[baseOf(p)]
	if ff == nil {
		return nil, errors.New("no such file")
	}
	f.opens = append(f.opens, off)
	data := ff.data[off:]
	if off == 0 && f.failAfter > 0 {
		n := f.failAfter
		f.failAfter = 0
		return io.NopCloser(io.MultiReader(bytes.NewReader(data[:n]), errReader{})), nil
	}
	after := f.afterRead
	if after != nil {
		return io.NopCloser(io.MultiReader(bytes.NewReader(data), hookReader{after})), nil
	}
	return io.NopCloser(bytes.NewReader(data)), nil
}

type errReader struct{}

func (errReader) Read([]byte) (int, error) { return 0, errors.New("connection reset") }

type hookReader struct{ f func() }

func (h hookReader) Read([]byte) (int, error) { h.f(); return 0, io.EOF }

func baseOf(p string) string { return p[strings.LastIndexAny(p, `\/`)+1:] }

func run(t *testing.T, f *fakeT, kind, pattern string, lim Limits, job string, dir string) (Result, error) {
	t.Helper()
	req := Request{Kind: kind, Dir: "/var/log/x", Pattern: pattern}
	plan, err := BuildPlan(context.Background(), f, req, lim)
	if err != nil {
		t.Fatal(err)
	}
	return Run(context.Background(), f, req, plan, Options{StagingDir: dir, JobID: job, Server: "srv", Limits: lim, Free: func(string) (int64, error) { return 1 << 40, nil }})
}

// BL-1597: a Redis password is removed in every way Redis writes it, not only as a plain word.
func TestBL1597PullRemovesRedisPasswordsInEverySpelling(t *testing.T) {
	lines := []string{
		`1700000000.1 [0 127.0.0.1:1] "config" "set" "requirepass" "S3cretPw"`,
		`1700000000.1 [0 127.0.0.1:1] "CONFIG" "SET" "masterauth" "S3cretPw"`,
		`>>> 'requirepass "my S3cretPw"'`,
		`config set requirepass 'my S3cretPw'`,
		`"auth" "app" "a\"S3cretPw"`,
		`AUTH app "my S3cretPw"`,
		`"ACL" "SETUSER" "bob" "on" ">S3cretPw" "~*"`,
		`>>> 'user alice on ~* >S3cretPw +@all'`,
		`>>> 'sentinel auth-pass mymaster S3cretPw'`,
	}
	keep := "1234:M 20 Nov 2026 10:00:00.000 # User requested shutdown..."
	f := newFake(map[string]string{"a.log": strings.Join(append(lines, keep), "\n") + "\n"})
	dir := t.TempDir()
	if res, err := run(t, f, "redis", "", Limits{}, "job1", dir); err != nil || !res.OK() {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	got, _ := os.ReadFile(filepath.Join(dir, "job1", "a.log")) //nolint:gosec // path comes from a checked, app-owned location
	out := strings.Split(strings.TrimSpace(string(got)), "\n")
	if len(out) != len(lines)+1 || out[len(lines)] != keep {
		t.Fatalf("a line without a password changed: %q", out)
	}
	for i, l := range lines {
		if strings.Contains(out[i], "S3cretPw") {
			t.Errorf("the password of %s reached this PC: %s", l, out[i])
		}
	}
}

func TestPullScrubsHashesAndLeavesNoRawSecretOnDisk(t *testing.T) {
	f := newFake(map[string]string{
		"a.log": "ok line\npassword=hunter2 here\nconnect mongodb://u:pw@h/db now\nlast line no newline",
		"b.log": "AUTH s3cretpw\r\nfine\r\n",
	})
	dir := t.TempDir()
	res, err := run(t, f, "redis", "", Limits{}, "job1", dir)
	if err != nil || !res.OK() {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	for _, fr := range res.Files {
		if !fr.Verified || fr.Status != statusDone {
			t.Errorf("%+v", fr)
		}
	}
	got, _ := os.ReadFile(filepath.Join(dir, "job1", "a.log")) //nolint:gosec // path comes from a checked, app-owned location
	want := "ok line\n[removed]\nconnect [removed] now\nlast line no newline\n"
	if string(got) != want {
		t.Errorf("a.log = %q", got)
	}
	if res.Files[0].Scrubbed != 2 {
		t.Errorf("scrubbed = %d", res.Files[0].Scrubbed)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "job1", "b.log")) //nolint:gosec // path comes from a checked, app-owned location
	if string(b) != "[removed]\nfine\n" {
		t.Errorf("b.log = %q", b)
	}
	filepath.Walk(dir, func(p string, fi os.FileInfo, _ error) error { //nolint:errcheck,gosec // test helper, error not needed
		if fi != nil && !fi.IsDir() {
			c, _ := os.ReadFile(p) //nolint:gosec // path comes from a checked, app-owned location
			for _, s := range []string{"hunter2", "pw@h", "s3cretpw"} {
				if bytes.Contains(c, []byte(s)) {
					t.Errorf("%s holds %q", p, s)
				}
			}
		}
		return nil
	})
	if _, err := os.Stat(filepath.Join(dir, "job1", RecordName)); err != nil {
		t.Error("no manifest")
	}
}

func TestResumeAfterADroppedConnection(t *testing.T) {
	var sb strings.Builder
	for i := 0; i < 50; i++ {
		sb.WriteString("line number " + string(rune('A'+i%26)) + " token=abc123\n")
	}
	content := sb.String()
	for _, tc := range []struct {
		name  string
		after int64
	}{{"on a line boundary", int64(len("line number A token=abc123\n")) * 10}, {"mid line", 205}} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFake(map[string]string{"big.log": content})
			f.failAfter = tc.after
			dir := t.TempDir()
			res, err := run(t, f, "applog", "", Limits{}, "j", dir)
			if err != nil || !res.Interrupted || res.Files[0].Status != statusInterrupt {
				t.Fatalf("first run: %+v %v", res, err)
			}
			res, err = run(t, f, "applog", "", Limits{}, "j", dir)
			if err != nil || !res.OK() || !res.Files[0].Verified {
				t.Fatalf("second run: %+v %v", res, err)
			}
			got, _ := os.ReadFile(filepath.Join(dir, "j", "big.log")) //nolint:gosec // path comes from a checked, app-owned location
			if strings.Count(string(got), "[removed]") != 50 || strings.Count(string(got), "\n") != 50 {
				t.Errorf("output wrong: %d lines", strings.Count(string(got), "\n"))
			}
			if tc.after%27 == 0 && f.opens[len(f.opens)-1] == 0 {
				t.Errorf("a boundary drop should resume from an offset, opens=%v", f.opens)
			}
		})
	}
}

func TestADoneFileIsNotCopiedAgain(t *testing.T) {
	f := newFake(map[string]string{"a.log": "x\n"})
	dir := t.TempDir()
	if res, err := run(t, f, "applog", "", Limits{}, "j", dir); err != nil || !res.OK() {
		t.Fatal(res, err)
	}
	n := len(f.opens)
	if res, err := run(t, f, "applog", "", Limits{}, "j", dir); err != nil || !res.OK() || len(f.opens) != n {
		t.Fatalf("second run opened again: %v", f.opens)
	}
}

func TestAStableFileWithTheWrongDigestIsThrownAway(t *testing.T) {
	f := newFake(map[string]string{"a.log": "hello\n"})
	f.badDigest = true
	dir := t.TempDir()
	res, _ := run(t, f, "applog", "", Limits{}, "j", dir)
	if res.Files[0].Status != statusFailed || !strings.Contains(res.Files[0].Note, "does not match") {
		t.Fatalf("%+v", res.Files[0])
	}
	if _, err := os.Stat(filepath.Join(dir, "j", "a.log")); err == nil {
		t.Error("a bad copy was kept")
	}
}

func TestAFileThatChangedWhileCopyingIsKeptAsAnUncheckedSnapshot(t *testing.T) {
	f := newFake(map[string]string{"a.log": "one\n"})
	f.afterRead = func() {
		f.mu.Lock()
		f.files["a.log"].data = append(f.files["a.log"].data, "two\n"...)
		f.files["a.log"].mtime = t0.Add(time.Minute)
		f.mu.Unlock()
	}
	dir := t.TempDir()
	res, _ := run(t, f, "applog", "", Limits{}, "j", dir)
	fr := res.Files[0]
	if fr.Status != statusDone || fr.Verified || !fr.Changed {
		t.Fatalf("%+v", fr)
	}
}

func TestPlanLimits(t *testing.T) {
	f := newFake(map[string]string{"big.log": strings.Repeat("x", 100), "ok1.log": "aaaa", "ok2.log": "bbbb", "old.log": "zz", "skip.txt": "t"})
	f.files["old.log"].mtime = t0.Add(-48 * time.Hour)
	p, _ := BuildPlan(context.Background(), f, Request{Kind: "applog", Dir: "/var/log/x", Pattern: "*.log", Since: t0.Add(-time.Hour)}, Limits{PerFile: 50})
	names := []string{}
	for _, x := range p.Files {
		names = append(names, x.Name)
	}
	if strings.Join(names, ",") != "ok1.log,ok2.log" || len(p.Skipped) != 2 || p.Problem != "" {
		t.Fatalf("%+v", p)
	}
	p, _ = BuildPlan(context.Background(), f, Request{Kind: "applog", Dir: "/var/log/x", Pattern: "ok*"}, Limits{PerJob: 6})
	if p.Problem == "" {
		t.Error("job size limit not reported")
	}
	if _, err := Run(context.Background(), f, Request{}, p, Options{StagingDir: t.TempDir(), JobID: "j"}); !errors.As(err, &ErrPlanTooLarge{}) {
		t.Errorf("Run ran a refused plan: %v", err)
	}
	if _, err := BuildPlan(context.Background(), f, Request{Dir: "/var/log/x", Pattern: "[x"}, Limits{}); err == nil {
		t.Error("bad pattern accepted")
	}
	p, _ = BuildPlan(context.Background(), f, Request{Dir: "/var/log/x"}, Limits{MaxFiles: 2})
	if p.Problem == "" {
		t.Error("file count limit not reported")
	}
}

func TestPlanPatternAlternation(t *testing.T) {
	f := newFake(map[string]string{"manifest.json": "{}", "bb-1.ndjson": "a", "BB-2.NDJSON": "b", "other.log": "c"})
	p, err := BuildPlan(context.Background(), f, Request{Dir: "/d", Pattern: " manifest.json | bb-*.ndjson "}, Limits{})
	if err != nil || len(p.Files) != 3 {
		t.Fatalf("%v %+v", err, p)
	}
	if _, err := BuildPlan(context.Background(), f, Request{Dir: "/d", Pattern: "ok|[x"}, Limits{}); err == nil {
		t.Error("a bad second pattern was accepted")
	}
	if p, _ = BuildPlan(context.Background(), f, Request{Dir: "/d", Pattern: "a*|"}, Limits{}); len(p.Files) != 4 {
		t.Errorf("an empty alternative should match everything: %+v", p)
	}
}

func TestLongLinesBinaryAndDisk(t *testing.T) {
	f := newFake(map[string]string{"long.log": "short\n" + strings.Repeat("y", 5000) + "\nafter\n", "bin.log": "ab\x00cd\n"})
	dir := t.TempDir()
	res, _ := run(t, f, "applog", "", Limits{MaxLine: 1000}, "j", dir)
	var long, bin FileResult
	for _, fr := range res.Files {
		if fr.Name == "long.log" {
			long = fr
		} else {
			bin = fr
		}
	}
	got, _ := os.ReadFile(filepath.Join(dir, "j", "long.log")) //nolint:gosec // path comes from a checked, app-owned location
	if string(got) != "short\nafter\n" || long.Dropped != 1 || !long.Verified {
		t.Errorf("long: %q %+v", got, long)
	}
	if bin.Status != statusFailed || !strings.Contains(bin.Note, "plain text") {
		t.Errorf("bin: %+v", bin)
	}
	req := Request{Kind: "applog", Dir: "/var/log/x"}
	plan, _ := BuildPlan(context.Background(), f, req, Limits{})
	_, err := Run(context.Background(), f, req, plan, Options{StagingDir: t.TempDir(), JobID: "k", Free: func(string) (int64, error) { return 10, nil }})
	if err == nil || !strings.Contains(err.Error(), "free disk space") {
		t.Errorf("disk check: %v", err)
	}
	_, err = Run(context.Background(), f, req, plan, Options{StagingDir: t.TempDir(), JobID: "../x"})
	if err == nil {
		t.Error("bad job id accepted")
	}
}

func TestSafeName(t *testing.T) {
	used := map[string]bool{}
	cases := map[string]string{
		`..\..\evil.log`: "evil.log",
		"a b?.log":       "a_b_.log",
		"CON.log":        "_CON.log",
		"x.part":         "x.part_",
		RecordName:       RecordName + "_",
		"...":            "file",
	}
	for in, want := range cases {
		if got := safeName(in, used); got != want {
			t.Errorf("safeName(%q) = %q, want %q", in, got, want)
		}
	}
	if a, b := safeName("Dup.log", used), safeName("dup.LOG", used); a == b || strings.EqualFold(a, b) {
		t.Errorf("duplicates collide: %q %q", a, b)
	}
}

// WO16-F03: cutting a long name at 100 characters could leave a dot at its end; Windows drops that dot when it creates the file, so
// "<99 a>.x" and "<99 a>" became one staged file and the second copy overwrote the first.
func TestSafeNameCutNeverEndsInADot(t *testing.T) {
	used := map[string]bool{}
	stem := strings.Repeat("a", 99)
	a, b := safeName(stem+".x", used), safeName(stem, used)
	if strings.HasSuffix(a, ".") || strings.HasSuffix(b, ".") {
		t.Fatalf("a staged name ends in a dot: %q %q", a, b)
	}
	if strings.EqualFold(a, b) {
		t.Fatalf("two files share one staged name: %q", a)
	}
}

func TestPullOriginNameIsReserved(t *testing.T) {
	for _, name := range []string{"pull-origin.txt", "PULL-ORIGIN.TXT"} {
		if got := safeName(name, map[string]bool{}); got != name+"_" {
			t.Errorf("safeName(%q) = %q, want %q", name, got, name+"_")
		}
	}
}

func TestPullLimitsBytesBeyondPlannedSize(t *testing.T) {
	const mib = 1 << 20
	for _, tc := range []struct {
		name       string
		size, grow int64
		tooBig     bool
	}{
		{"within one MiB", 1, mib, false},
		{"over one MiB without a newline", 1, mib + 1, true},
		{"within ten percent", 12 * mib, 12 * mib / 10, false},
		{"over ten percent", 12 * mib, 12*mib/10 + 1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Extra bytes make it possible to check that copying stops early, even in a single long line.
			length := tc.size + tc.grow
			if tc.tooBig {
				length += mib
			}
			f := newFake(map[string]string{"a.log": strings.Repeat("x", int(length))})
			req := Request{Kind: "applog", Dir: "/var/log/x"}
			plan := Plan{Files: []PlanFile{{Name: "a.log", Size: tc.size, MTime: t0}}, Bytes: tc.size}
			res, err := Run(context.Background(), f, req, plan, Options{
				StagingDir: t.TempDir(), JobID: "j", Free: testFree, Limits: Limits{BytesPerSec: 1 << 30},
			})
			if err != nil {
				t.Fatal(err)
			}
			fr := res.Files[0]
			if tc.tooBig {
				if fr.Status != statusFailed || fr.Reason != "too-big" || res.Bytes != tc.size+tc.grow {
					t.Fatalf("read %d bytes, result %+v", res.Bytes, fr)
				}
			} else if !res.OK() || !fr.Verified || fr.RawBytes != length {
				t.Fatalf("result %+v", fr)
			}
		})
	}
}

func TestPullStopsWhenDiskSpaceDropsAtCheckpoint(t *testing.T) {
	const line = "log entry\n"
	content := strings.Repeat(line, 2*checkpointEvery/len(line))
	f := newFake(map[string]string{"a.log": content, "b.log": "another file\n"})
	ctx := context.Background()
	req := Request{Kind: "applog", Dir: "/var/log/x"}
	plan, err := BuildPlan(ctx, f, req, Limits{})
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	res, err := Run(ctx, f, req, plan, Options{
		StagingDir: t.TempDir(), JobID: "j", Limits: Limits{Parallel: 1, BytesPerSec: 1 << 30},
		Free: func(string) (int64, error) {
			calls++
			if calls == 1 {
				return diskMargin + plan.Bytes, nil
			}
			return diskMargin - 1, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if calls < 2 || len(f.opens) != 1 || res.Bytes >= int64(len(content)) {
		t.Errorf("disk checks = %d, files opened = %d, bytes read = %d", calls, len(f.opens), res.Bytes)
	}
	for _, fr := range res.Files {
		if fr.Status != statusFailed || fr.Reason != "disk" || !strings.Contains(fr.Note, "free disk space") {
			t.Errorf("result %+v", fr)
		}
	}
}

func TestJobLimitStopsAFileThatGrew(t *testing.T) {
	f := newFake(map[string]string{"a.log": strings.Repeat("x\n", 100)})
	req := Request{Kind: "applog", Dir: "/var/log/x"}
	plan, _ := BuildPlan(context.Background(), f, req, Limits{})
	res, _ := Run(context.Background(), f, req, plan, Options{StagingDir: t.TempDir(), JobID: "j", Limits: Limits{PerJob: 50}, Free: func(string) (int64, error) { return 1 << 40, nil }})
	if res.Files[0].Status != statusFailed || !strings.Contains(res.Files[0].Note, "total limit") {
		t.Fatalf("%+v", res.Files[0])
	}
}

func TestCancelledRunIsResumable(t *testing.T) {
	f := newFake(map[string]string{"a.log": "one\ntwo\n"})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	req := Request{Kind: "applog", Dir: "/var/log/x"}
	plan, _ := BuildPlan(ctx, f, req, Limits{})
	dir := t.TempDir()
	res, err := Run(ctx, f, req, plan, Options{StagingDir: dir, JobID: "j", Free: func(string) (int64, error) { return 1 << 40, nil }})
	if err != nil || !res.Interrupted {
		t.Fatalf("%+v %v", res, err)
	}
	res, err = run(t, f, "applog", "", Limits{}, "j", dir)
	if err != nil || !res.OK() {
		t.Fatalf("%+v %v", res, err)
	}
}

func TestProgressOnResumeIncludesCachedFilesAndOffsets(t *testing.T) {
	f := newFake(map[string]string{"a.log": "cached\n", "b.log": "one\ntwo\n"})
	dir := t.TempDir()
	if res, err := run(t, f, "applog", "a.log", Limits{}, "j", dir); err != nil || !res.OK() {
		t.Fatal(res, err)
	}
	f.failAfter = 4
	if res, err := run(t, f, "applog", "b.log", Limits{}, "j", dir); err != nil || res.StopReason != "connection" {
		t.Fatal(res, err)
	}
	ctx := context.Background()
	req := Request{Kind: "applog", Dir: "/var/log/x"}
	plan, err := BuildPlan(ctx, f, req, Limits{})
	if err != nil {
		t.Fatal(err)
	}
	var updates []Progress
	res, err := Run(ctx, f, req, plan, Options{StagingDir: dir, JobID: "j", Free: testFree,
		Progress: func(p Progress) { updates = append(updates, p) }})
	if err != nil || !res.OK() || res.StopReason != "" || len(updates) < 3 {
		t.Fatalf("resume: %+v, %v, progress: %+v", res, err, updates)
	}
	initial, started, done := updates[0], updates[1], updates[len(updates)-1]
	if initial.PlanBytes != 15 || initial.BytesDone != 7 || initial.FilesDone != 1 || initial.JobBytes != 0 || !initial.LastDataAt.IsZero() {
		t.Errorf("initial: %+v", initial)
	}
	if len(started.Active) != 1 || started.Active[0] != (ActiveFile{Name: "b.log", Bytes: 4, Size: 8}) || started.BytesDone != 11 || started.JobBytes != 0 {
		t.Errorf("resumed file: %+v", started)
	}
	if done.BytesDone != plan.Bytes || done.JobBytes != 4 || done.FilesDone != 2 || len(done.Active) != 0 || done.LastDataAt.IsZero() || done.BytesPerSec != 0 {
		t.Errorf("done: %+v", done)
	}
}

func testFree(string) (int64, error) { return 1 << 40, nil }

type slowFakeT struct{ *fakeT }

func (f slowFakeT) Open(ctx context.Context, p string, off int64) (io.ReadCloser, error) {
	r, err := f.fakeT.Open(ctx, p, off)
	if err != nil {
		return nil, err
	}
	return slowFile{r}, nil
}

type slowFile struct{ io.ReadCloser }

func (r slowFile) Read(p []byte) (int, error) {
	time.Sleep(300 * time.Millisecond)
	return r.ReadCloser.Read(p[:min(len(p), 2)])
}

func TestProgressShowsActiveFilesAndReadRate(t *testing.T) {
	const line = "1234567890123\n"
	f := slowFakeT{newFake(map[string]string{"a.log": line, "b.log": line, "c.log": line, "d.log": line})}
	ctx := context.Background()
	req := Request{Kind: "applog", Dir: "/var/log/x"}
	plan, err := BuildPlan(ctx, f, req, Limits{})
	if err != nil {
		t.Fatal(err)
	}
	var maxActive int
	var sawLiveRate bool
	var starts []string
	res, err := Run(ctx, f, req, plan, Options{StagingDir: t.TempDir(), JobID: "j", Free: testFree, Limits: Limits{Parallel: 4},
		Progress: func(p Progress) {
			maxActive = max(maxActive, len(p.Active))
			if p.FileBytes == 0 && p.JobBytes == 0 && p.File != "" {
				starts = append(starts, p.File)
				for i, file := range p.Active {
					if file.Name != starts[i] || file.Size != int64(len(line)) {
						t.Errorf("active files out of start order: %+v, starts %v", p.Active, starts)
					}
				}
			}
			if p.BytesPerSec > 0 && len(p.Active) > 0 && !p.LastDataAt.IsZero() && p.FilesDone == 0 {
				sawLiveRate = true
			}
		}})
	if err != nil || !res.OK() || maxActive != 3 || !sawLiveRate {
		t.Fatalf("result: %+v, %v, max active: %d, live rate: %v", res, err, maxActive, sawLiveRate)
	}
}

type blockingFakeT struct {
	*fakeT
	opened chan struct{}
}

func (f blockingFakeT) Open(ctx context.Context, _ string, _ int64) (io.ReadCloser, error) {
	close(f.opened)
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestRunStopReasons(t *testing.T) {
	for _, reason := range []string{"time-limit", "user"} {
		t.Run(reason, func(t *testing.T) {
			f := blockingFakeT{fakeT: newFake(map[string]string{"a.log": "one\n"}), opened: make(chan struct{})}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			lim := Limits{MaxDuration: 10 * time.Millisecond}
			if reason == "user" {
				lim.MaxDuration = 5 * time.Second
				go func() { <-f.opened; cancel() }()
			}
			req := Request{Kind: "applog", Dir: "/var/log/x"}
			plan, err := BuildPlan(ctx, f, req, lim)
			if err != nil {
				t.Fatal(err)
			}
			var done Progress
			res, err := Run(ctx, f, req, plan, Options{StagingDir: t.TempDir(), JobID: "j", Free: testFree, Limits: lim,
				Progress: func(p Progress) { done = p }})
			if err != nil || !res.Interrupted || res.StopReason != reason || done.FilesDone != 0 || done.FilesFailed != 0 || len(done.Active) != 0 {
				t.Fatalf("result: %+v, %v, progress: %+v", res, err, done)
			}
		})
	}
}

func TestProgressCountsFailedFilesSeparately(t *testing.T) {
	f := newFake(map[string]string{"a.log": "one\n", "b.log": "b\x00in\n"})
	ctx := context.Background()
	req := Request{Kind: "applog", Dir: "/var/log/x"}
	plan, err := BuildPlan(ctx, f, req, Limits{})
	if err != nil {
		t.Fatal(err)
	}
	var done Progress
	res, err := Run(ctx, f, req, plan, Options{StagingDir: t.TempDir(), JobID: "j", Free: testFree,
		Progress: func(p Progress) { done = p }})
	if err != nil || res.OK() || res.Interrupted || res.Files[1].Reason != "not-plain-text" {
		t.Fatalf("result: %+v, %v", res, err)
	}
	if done.FilesTotal != 2 || done.FilesDone != 1 || done.FilesFailed != 1 || done.BytesDone != plan.Bytes {
		t.Errorf("progress: %+v", done)
	}
}

// BBCK-13: the recorder's SQL statement files are never planned, even when the pattern or the folder would take them.
func TestPlanNeverTakesSQLStatementFiles(t *testing.T) {
	f := newFake(map[string]string{"bb-sqlq-2026120412.ndjson": "x", "BB-SQLQ-2026120413.ndjson": "x", "bb-2026120412.ndjson": "y"})
	for _, pat := range []string{"", "*", "bb-*.ndjson"} {
		p, err := BuildPlan(context.Background(), f, Request{Kind: "sqlserver", Dir: "/d", Pattern: pat}, Limits{})
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range p.Files {
			if strings.Contains(strings.ToLower(x.Name), "sqlq") {
				t.Errorf("pattern %q planned %s", pat, x.Name)
			}
		}
		if len(p.Files) != 1 || len(p.Skipped) != 2 {
			t.Errorf("pattern %q: %+v", pat, p)
		}
	}
}

// A note that comes from a failed local file step never repeats the system's error text: it names a path on this PC.
func TestIOWhyIsFixedText(t *testing.T) {
	leakyPath := `C:\Users\someone\AppData\Local\Unravis\pulled\job-1\a.log.part`
	for _, err := range []error{
		&os.PathError{Op: "write", Path: leakyPath, Err: os.ErrPermission},
		&os.PathError{Op: "write", Path: leakyPath, Err: syscall.ENOSPC},
		&os.PathError{Op: "rename", Path: leakyPath, Err: errors.New("the process cannot access the file")},
		os.ErrNotExist,
	} {
		got := ioWhy(err)
		if got == "" || strings.Contains(got, "someone") || strings.Contains(got, `\`) || strings.Contains(got, "cannot access") {
			t.Errorf("ioWhy(%v) = %q", err, got)
		}
	}
	if got := ioWhy(&os.PathError{Op: "write", Path: leakyPath, Err: os.ErrPermission}); got != "access was denied" {
		t.Errorf("permission = %q", got)
	}
}
