package pull

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

const reuseOrigin = "machine|redis|/var/log/x"

func runReuseJob(t *testing.T, f *fakeT, opt Options) Result {
	t.Helper()
	ctx := context.Background()
	req := Request{Kind: "redis", Dir: "/var/log/x"} // winok: remote Unix path sent as data, never opened locally
	opt.Free = testFree
	plan, err := BuildPlan(ctx, f, req, opt.Limits)
	if err != nil {
		t.Fatal(err)
	}
	res, err := Run(ctx, f, req, plan, opt)
	if err != nil || !res.OK() {
		t.Fatalf("pull %s: %+v, %v", opt.JobID, res, err)
	}
	return res
}

func readReuseTestFile(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(name) //nolint:gosec // test helper reads a file the test just wrote
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestReuseEarlierJobAndItsSeededState(t *testing.T) {
	f := newFake(map[string]string{
		"a.log": "AUTH secret\n",
		"b.log": "two\n",
		"c.log": "three\n",
	})
	opt := Options{StagingDir: t.TempDir(), JobID: "a", Origin: reuseOrigin}
	first := runReuseJob(t, f, opt)
	if len(f.opens) != 3 || first.Bytes == 0 || first.ReusedFiles != 0 {
		t.Fatalf("first job: %+v, opens %v", first, f.opens)
	}

	var updates []Progress
	opt.JobID = "b"
	opt.Progress = func(p Progress) { updates = append(updates, p) }
	second := runReuseJob(t, f, opt)
	if len(updates) != 1 || updates[0].FilesDone != 3 || updates[0].BytesDone != first.Bytes ||
		updates[0].JobBytes != 0 || updates[0].CompletedFile != nil {
		t.Fatalf("reused job progress: %+v", updates)
	}
	var wantBytes int64
	for i, prev := range first.Files {
		got := second.Files[i]
		want := prev
		want.Reused, want.ReusedFrom, want.readAttempted = true, "a", false
		if got != want {
			t.Errorf("reused result = %+v, want %+v", got, want)
		}
		wantBytes += got.OutBytes
		old := readReuseTestFile(t, filepath.Join(first.StagedAt, prev.OutName))
		copied := readReuseTestFile(t, filepath.Join(second.StagedAt, got.OutName))
		if string(copied) != string(old) {
			t.Errorf("staged bytes for %s differ", got.Name)
		}
		var st fileState
		if err := json.Unmarshal(readReuseTestFile(t, filepath.Join(second.StagedAt, got.OutName+".state")), &st); err != nil {
			t.Fatal(err)
		}
		if st.ScrubRev != scrubRev || st.Result == nil || *st.Result != got {
			t.Errorf("new state = %+v, want result %+v", st, got)
		}
	}
	if len(f.opens) != 3 || second.Bytes != 0 || second.ReusedFiles != 3 || second.ReusedBytes != wantBytes {
		t.Fatalf("second job: %+v, opens %v", second, f.opens)
	}

	opt.JobID, opt.Progress = "c", nil
	third := runReuseJob(t, f, opt)
	if len(f.opens) != 3 || third.Bytes != 0 || third.ReusedFiles != 3 || third.ReusedBytes != wantBytes {
		t.Fatalf("third job: %+v, opens %v", third, f.opens)
	}
	for _, file := range third.Files {
		if !file.Reused || file.ReusedFrom != "b" {
			t.Errorf("third job should reuse b: %+v", file)
		}
	}

	opt.JobID, opt.Fresh = "d", true
	fresh := runReuseJob(t, f, opt)
	if len(f.opens) != 6 || fresh.Bytes != first.Bytes || fresh.ReusedFiles != 0 || fresh.ReusedBytes != 0 {
		t.Fatalf("fresh job: %+v, opens %v", fresh, f.opens)
	}
}

func TestReuseCopiesAgainWhenEarlierJobIsIneligible(t *testing.T) {
	for _, name := range []string{
		"size", "mtime", "different origin", "empty origin", "missing staged file",
		"wrong staged size", "scrub revision", "running job", "unsafe out name",
	} {
		t.Run(name, func(t *testing.T) {
			f := newFake(map[string]string{"a.log": "old\n"})
			opt := Options{StagingDir: t.TempDir(), JobID: "a", Origin: reuseOrigin}
			old := runReuseJob(t, f, opt)
			staged := filepath.Join(old.StagedAt, old.Files[0].OutName)
			var err error
			switch name {
			case "size":
				f.files["a.log"].data = []byte("longer\n")
			case "mtime":
				f.files["a.log"].mtime = t0.Add(time.Second)
			case "different origin":
				opt.Origin = "another|" + reuseOrigin
			case "empty origin":
				opt.Origin = ""
			case "missing staged file":
				err = os.Remove(staged)
			case "wrong staged size":
				err = os.WriteFile(staged, nil, 0o600)
			case "scrub revision":
				var st fileState
				if err := json.Unmarshal(readReuseTestFile(t, staged+".state"), &st); err != nil {
					t.Fatal(err)
				}
				st.ScrubRev = scrubRev + 1
				err = writeJSON(staged+".state", st)
			case "running job":
				err = os.Remove(filepath.Join(old.StagedAt, RecordName))
			case "unsafe out name":
				old.Files[0].OutName = "../a/a.log"
				err = writeJSON(filepath.Join(old.StagedAt, RecordName), old)
			}
			if err != nil {
				t.Fatal(err)
			}
			opt.JobID = "b"
			got := runReuseJob(t, f, opt)
			if len(f.opens) != 2 || f.opens[1] != 0 || got.Bytes != int64(len(f.files["a.log"].data)) ||
				got.ReusedFiles != 0 || got.ReusedBytes != 0 || got.Files[0].Reused {
				t.Fatalf("file was not copied again: %+v, opens %v", got, f.opens)
			}
		})
	}
}

func TestReuseFallsBackToCopyFromOlderJob(t *testing.T) {
	f := newFake(map[string]string{"a.log": "AUTH secret\n"})
	opt := Options{StagingDir: t.TempDir(), JobID: "older", Origin: reuseOrigin}
	older := runReuseJob(t, f, opt)
	if scrubRev == 1 {
		// Simulate a completed job from before scrubRev was recorded.
		statePath := filepath.Join(older.StagedAt, "a.log.state")
		var st fileState
		if err := json.Unmarshal(readReuseTestFile(t, statePath), &st); err != nil {
			t.Fatal(err)
		}
		st.ScrubRev = 0
		if err := writeJSON(statePath, st); err != nil {
			t.Fatal(err)
		}
	}

	opt.JobID, opt.Fresh = "newer", true
	newer := runReuseJob(t, f, opt)
	if err := os.Remove(filepath.Join(newer.StagedAt, "a.log")); err != nil {
		t.Fatal(err)
	}
	link := linkFile
	t.Cleanup(func() { linkFile = link })
	linkAttempts := 0
	linkFile = func(*os.Root, string, string) error {
		linkAttempts++
		return errors.New("hard link unavailable")
	}
	opt.JobID, opt.Fresh = "next", false
	got := runReuseJob(t, f, opt)
	if linkAttempts != 1 || len(f.opens) != 2 || got.Bytes != 0 || got.ReusedFiles != 1 || got.Files[0].ReusedFrom != "older" {
		t.Fatalf("fallback job: %+v, link attempts %d, opens %v", got, linkAttempts, f.opens)
	}
	src := readReuseTestFile(t, filepath.Join(older.StagedAt, "a.log"))
	dst := readReuseTestFile(t, filepath.Join(got.StagedAt, "a.log"))
	if string(src) != string(dst) {
		t.Errorf("fallback content = %q, want %q", dst, src)
	}
	if _, err := os.Lstat(filepath.Join(got.StagedAt, "a.log.tmp")); !os.IsNotExist(err) {
		t.Errorf("fallback left its temporary path: %v", err)
	}
}
