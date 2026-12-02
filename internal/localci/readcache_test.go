package localci

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// ageFiles makes the request files old enough for the cache to trust their modified time.
func ageFiles(t *testing.T, dir string) []string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(QueueDir(dir), "*", "*.json"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("no request files: %v %v", paths, err)
	}
	old := time.Now().Add(-time.Hour)
	for _, p := range paths {
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
	}
	return paths
}

func TestListRequestsSkipsUnchangedFilesAndSeesChangedOnes(t *testing.T) {
	dir := t.TempDir()
	q, err := OpenQueue(QueueDir(dir))
	if err != nil {
		t.Fatal(err)
	}
	for _, sha := range []string{"aaa1111", "bbb2222", "ccc3333"} {
		if _, _, err := q.Enqueue(Request{Kind: KindPush, Repo: "o/r", Ref: "b-" + sha, SHA: sha, Workflow: "fast-gate.yml"}); err != nil {
			t.Fatal(err)
		}
	}
	paths := ageFiles(t, dir)

	before := reqFileReads.Load()
	first, err := ListRequests(dir)
	if err != nil || len(first) != 3 {
		t.Fatalf("%+v %v", first, err)
	}
	if got := reqFileReads.Load() - before; got != 3 {
		t.Fatalf("the first poll reads every file once, read %d", got)
	}

	before = reqFileReads.Load()
	second, err := ListRequests(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := reqFileReads.Load() - before; got != 0 {
		t.Fatalf("the second poll read %d unchanged files", got)
	}
	if len(second) != len(first) {
		t.Fatalf("%d rows then %d", len(first), len(second))
	}
	byID := map[string]Request{}
	for _, r := range first {
		byID[r.ID] = r
	}
	for _, r := range second {
		o, ok := byID[r.ID]
		if !ok || o.SHA != r.SHA || o.State != r.State || o.Ref != r.Ref {
			t.Fatalf("a cached row differs: %+v vs %+v", r, o)
		}
	}

	// A caller that changes a returned row must not change what the next poll answers.
	for i := range second {
		second[i].SHA = "changed"
		second[i].Labels = append(second[i].Labels, "x")
	}
	third, _ := ListRequests(dir)
	for _, r := range third {
		if r.SHA == "changed" || len(r.Labels) != 0 {
			t.Fatalf("the cache was changed through a returned row: %+v", r)
		}
	}

	// A changed file (a new size) is read again and its new content is what comes back.
	var target Request
	b, err := os.ReadFile(paths[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &target); err != nil {
		t.Fatal(err)
	}
	target.Reason = "changed on purpose, longer than before"
	nb, _ := json.MarshalIndent(target, "", "  ")
	if err := os.WriteFile(paths[0], nb, 0o600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Hour)
	_ = os.Chtimes(paths[0], old, old) // the same old time: the size alone must tell
	before = reqFileReads.Load()
	fourth, _ := ListRequests(dir)
	if got := reqFileReads.Load() - before; got != 1 {
		t.Fatalf("one changed file should be read once, read %d", got)
	}
	found := false
	for _, r := range fourth {
		if r.ID == target.ID {
			found = r.Reason == target.Reason
		}
	}
	if !found {
		t.Fatalf("the changed file was not picked up: %+v", fourth)
	}

	// A file that is gone leaves the list and the cache.
	if err := os.Remove(paths[1]); err != nil {
		t.Fatal(err)
	}
	fifth, _ := ListRequests(dir)
	if len(fifth) != 2 {
		t.Fatalf("%d rows after a delete", len(fifth))
	}
	reqCacheMu.Lock()
	_, stale := reqCacheFiles[paths[1]]
	reqCacheMu.Unlock()
	if stale {
		t.Fatal("a deleted file stayed in the cache")
	}
}

func TestListRequestsDoesNotTrustAFreshFile(t *testing.T) {
	dir := t.TempDir()
	q, err := OpenQueue(QueueDir(dir))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := q.Enqueue(Request{Kind: KindPush, Repo: "o/r", Ref: "main", SHA: "abc1234", Workflow: "fast-gate.yml"}); err != nil {
		t.Fatal(err)
	}
	if _, err := ListRequests(dir); err != nil {
		t.Fatal(err)
	}
	before := reqFileReads.Load()
	if _, err := ListRequests(dir); err != nil {
		t.Fatal(err)
	}
	if reqFileReads.Load()-before != 1 {
		t.Fatal("a file written a moment ago may be written again with the same stamp, so it is read again")
	}
}

func TestRequestCacheIsBounded(t *testing.T) {
	reqCacheMu.Lock()
	clear(reqCacheFiles)
	for i := 0; i < reqCacheMax; i++ {
		reqCacheFiles[filepath.Join("x", string(rune('a'+i%26)), "f"+time.Duration(i).String())] = reqCacheEntry{}
	}
	reqCacheMu.Unlock()
	dir := t.TempDir()
	q, err := OpenQueue(QueueDir(dir))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := q.Enqueue(Request{Kind: KindPush, Repo: "o/r", Ref: "main", SHA: "abc1234", Workflow: "fast-gate.yml"}); err != nil {
		t.Fatal(err)
	}
	ageFiles(t, dir)
	if _, err := ListRequests(dir); err != nil {
		t.Fatal(err)
	}
	reqCacheMu.Lock()
	n := len(reqCacheFiles)
	clear(reqCacheFiles)
	reqCacheMu.Unlock()
	if n > reqCacheMax {
		t.Fatalf("the cache grew to %d", n)
	}
}
