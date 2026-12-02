package releasedash

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/localci"
)

// cacheOn lets the rows cache trust files older than 50 ms (it is 2 s in production) and starts it empty.
func cacheOn(t *testing.T) {
	t.Helper()
	old := ciRowsRacy
	ciRowsRacy = 50 * time.Millisecond
	ciRowsMu.Lock()
	clear(ciRowsCache)
	ciRowsMu.Unlock()
	t.Cleanup(func() {
		ciRowsRacy = old
		ciRowsMu.Lock()
		clear(ciRowsCache)
		ciRowsMu.Unlock()
	})
}

// settle waits until what the test wrote is older than the racy window, so the next ask may keep its rows.
func settle() { time.Sleep(120 * time.Millisecond) }

func (f *ciFixture) view(t *testing.T) *ciView {
	t.Helper()
	v, ok := f.d.ci("unravis")
	if !ok || !v.found {
		t.Fatal("the fixture project has no CI store")
	}
	return v
}

func (f *ciFixture) addRuns(t *testing.T, n, from int) {
	t.Helper()
	st := &localci.Store{Dir: f.dir}
	for i := from; i < from+n; i++ {
		start := f.now.Add(-24*time.Hour - time.Duration(i)*time.Minute)
		must(t, st.AppendIndex(localci.IndexEntry{RunID: fmt.Sprintf("20261101-%06d-pr%d-fast-gate", i, i), Workflow: "fast-gate.yml", Event: "pull_request", Repo: "o/r", PR: 1000 + i,
			Author: "ann", BaseRef: "develop", HeadRef: fmt.Sprintf("feat-%d", i), HeadSHA: fmt.Sprintf("%040x", i+1), CommitSHA: fmt.Sprintf("%040x", i+1), Conclusion: "success", Reason: "ok",
			Start: start, End: start.Add(time.Minute)}, nil))
	}
}

type counters struct{ builds, parsed, redactions int64 }

func readCounters() counters {
	return counters{ciRowsBuilds.Load(), localci.IndexLinesParsed(), ciRedactions.Load()}
}

func (c counters) since(then counters) counters {
	return counters{c.builds - then.builds, c.parsed - then.parsed, c.redactions - then.redactions}
}

// outFields is how many texts out can redact in one row (the release version too).
const outFields = 9

func TestCIRowsAreKeptWhileTheStoreIsUnchanged(t *testing.T) {
	f := newCIFixture(t)
	cacheOn(t)
	f.addRuns(t, 300, 0)
	settle()

	before := readCounters()
	first := f.view(t).Page(CIFilter{}, 5, "")
	cold := readCounters().since(before)
	if first.Total != 304 || len(first.Runs) != 5 || first.Next == "" {
		t.Fatalf("total %d, %d rows, next %q", first.Total, len(first.Runs), first.Next)
	}
	// Even the poll that builds the rows redacts only the 5 rows it returns, not the 304.
	if cold.builds != 1 || cold.redactions > 5*outFields {
		t.Fatalf("first poll: %+v", cold)
	}

	before = readCounters()
	var second CIPage
	for i := 0; i < 3; i++ {
		second = f.view(t).Page(CIFilter{}, 5, "")
	}
	warm := readCounters().since(before)
	if warm.builds != 0 || warm.parsed != 0 {
		t.Fatalf("three polls of an unchanged store built %d times and parsed %d index lines, want 0 and 0", warm.builds, warm.parsed)
	}
	if warm.redactions > 3*5*outFields {
		t.Fatalf("three polls of 5 rows made %d redactions, want at most %d: rows that are not returned must not be redacted", warm.redactions, 3*5*outFields)
	}
	for _, p := range []*CIPage{&first, &second} { // the time so far of a running request moves with the clock
		for i := range p.Runs {
			if p.Runs[i].Status == stRunning {
				p.Runs[i].Ms = 0
			}
		}
	}
	a, _ := json.Marshal(first)
	b, _ := json.Marshal(second)
	if string(a) != string(b) {
		t.Fatalf("the kept rows answer differently:\n%s\n%s", a, b)
	}

	// The overview and the second page of the list come from the same kept rows.
	before = readCounters()
	o := f.view(t).Overview()
	next := f.view(t).Page(CIFilter{}, 5, first.Next)
	warm = readCounters().since(before)
	if warm.builds != 0 || warm.parsed != 0 || warm.redactions > 40*outFields {
		t.Fatalf("overview and next page: %+v", warm)
	}
	if !o.CIFound || len(o.Running) != 1 || len(o.Waiting) != 1 || len(next.Runs) != 5 || next.Runs[0].ID == first.Runs[0].ID {
		t.Fatalf("overview %+v, next page %d rows", o, len(next.Runs))
	}
}

func TestCIRowsAreBuiltAgainWhenAnyInputChanges(t *testing.T) {
	f := newCIFixture(t)
	cacheOn(t)
	settle()
	total := func() int { return f.view(t).Page(CIFilter{}, 200, "").Total }
	if n := total(); n != 4 {
		t.Fatalf("fixture has %d rows, want 4", n)
	}
	before := readCounters()
	_ = total()
	if d := readCounters().since(before); d.builds != 0 {
		t.Fatalf("an unchanged store was built again: %+v", d)
	}

	// An index line is appended: the rows are built again, and only that line is parsed.
	ciRowsRacy = time.Hour // every key counts as young, however slow this machine is
	before = readCounters()
	f.addRuns(t, 1, 0)
	if n := total(); n != 5 {
		t.Fatalf("after an index append: %d rows, want 5", n)
	}
	if d := readCounters().since(before); d.builds != 1 || d.parsed != 1 {
		t.Fatalf("an append of one index line: %+v, want 1 build and 1 parsed line", d)
	}

	// While the index is younger than the racy window the rows are not kept: every poll builds again.
	before = readCounters()
	_, _ = total(), total()
	if d := readCounters().since(before); d.builds != 2 || d.parsed != 0 {
		t.Fatalf("two polls right after a write: %+v, want 2 builds and no parsing", d)
	}
	ciRowsRacy = 50 * time.Millisecond
	settle()
	_ = total()
	before = readCounters()
	_ = total()
	if d := readCounters().since(before); d.builds != 0 {
		t.Fatalf("settled store built again: %+v", d)
	}

	// A new queue request.
	q, err := localci.OpenQueue(localci.QueueDir(f.dir))
	must(t, err)
	_, _, err = q.Enqueue(localci.Request{Kind: localci.KindPush, Repo: "o/r", Ref: "release", SHA: "eeeeeee5555555555555555555555555555555ee", Workflow: "fast-gate.yml"})
	must(t, err)
	if n := total(); n != 6 {
		t.Fatalf("after a new request: %d rows, want 6", n)
	}
	settle()
	_ = total()

	// A request is claimed: it moves from queued to running.
	if got := f.view(t).Overview(); len(got.Waiting) != 2 {
		t.Fatalf("waiting before the claim: %d", len(got.Waiting))
	}
	_, err = q.Claim("a1", nil)
	must(t, err)
	if got := f.view(t).Overview(); len(got.Waiting) != 1 || len(got.Running) != 2 {
		t.Fatalf("after a claim: %d waiting, %d running", len(got.Waiting), len(got.Running))
	}
	settle()
	_ = total()

	// A run folder that was going gets its run.json. That changes neither the index nor a queue folder, and the row must still change.
	ids := func() map[string]string {
		m := map[string]string{}
		for _, r := range f.view(t).Page(CIFilter{}, 200, "").Runs {
			m[r.ID] = r.Kind
		}
		return m
	}
	if got := ids(); got[f.liveID] != "run" {
		t.Fatalf("the live run is a run row: %v", got)
	}
	ldir := filepath.Join(f.dir, "runs", f.liveID)
	must(t, localci.WriteRunRecord(ldir, &localci.RunResult{Workflow: "fast-gate.yml", Conclusion: "success", Start: f.now, End: f.now.Add(time.Minute)}))
	if got := ids(); got[f.liveID] != "" || got[f.liveReq] != "request" {
		t.Fatalf("a run that has its record is no longer live: %v", got)
	}
}

func TestCIRowsWorkOutTheTimeSoFarAndTheStaleNoteWhenAsked(t *testing.T) {
	f := newCIFixture(t)
	cacheOn(t)
	settle()
	running := func(v *ciView) CIRun {
		rs := v.Page(CIFilter{Status: stRunning}, 10, "").Runs
		if len(rs) != 1 {
			t.Fatalf("%d running rows", len(rs))
		}
		return rs[0]
	}
	v1 := f.view(t)
	a := running(v1)
	if a.Stale || a.Ms <= 0 {
		t.Fatalf("a running request with a live agent: %+v", a)
	}
	before := readCounters()
	v2 := f.view(t)
	v2.now = v1.now.Add(3 * time.Second)
	b := running(v2)
	if b.Ms <= a.Ms || b.Stale {
		t.Fatalf("the time so far must follow the moment of the ask: %d then %d, %+v", a.Ms, b.Ms, b)
	}
	// The agent goes quiet: the heartbeat file is not part of the kept rows, and the note appears at once.
	must(t, os.Remove(filepath.Join(f.dir, "agents", "a1.json")))
	c := running(f.view(t))
	if !c.Stale || c.Note == "" {
		t.Fatalf("a running request whose agent is gone must say so: %+v", c)
	}
	if d := readCounters().since(before); d.builds != 0 {
		t.Fatalf("the rows were built again for the time and the agent: %+v", d)
	}
}

func TestCIRowsNeverLeakASecretFromTheKeptRows(t *testing.T) {
	f := newCIFixture(t)
	cacheOn(t)
	const pw = "hunter2hunter2"
	st := &localci.Store{Dir: f.dir}
	start := f.now.Add(-5 * time.Hour)
	must(t, st.AppendIndex(localci.IndexEntry{RunID: "20261101-000001-pr77-fast-gate", Workflow: "fast-gate.yml", Event: "pull_request", Repo: "o/r", PR: 77,
		Author: fxTokenSecret, BaseRef: "develop", HeadRef: "zed/topic", HeadSHA: fxPassSHA, CommitSHA: fxPassSHA, Conclusion: "failure",
		Reason: "password=" + pw + " on BUILDBOX " + fxTokenSecret, Start: start, End: start.Add(time.Minute)}, nil))
	// A finished request with a secret in the agent name and the reason, and a running one.
	done := localci.Request{ID: "q-20261101-000000-001-aaaa", Kind: localci.KindPush, Repo: "o/r", Ref: "master", SHA: fxFailSHA, Workflow: "fast-gate.yml",
		EnqueuedAt: start, State: "done", ClaimedBy: "BUILDBOX-" + fxTokenSecret, ClaimedAt: start, FinishedAt: start.Add(time.Minute), Conclusion: "failure",
		Reason: "token=" + pw + " " + fxTokenSecret}
	b, err := json.Marshal(done)
	must(t, err)
	writeFile(t, filepath.Join(localci.QueueDir(f.dir), "done", done.ID+".json"), string(b))
	run := localci.Request{ID: "q-20261101-000000-002-bbbb", Kind: localci.KindPR, Repo: "o/r", Ref: "zed/other", Base: "develop", Number: 78, SHA: fxFailSHA, Workflow: "fast-gate.yml",
		EnqueuedAt: start, State: "running", ClaimedBy: "agent-" + fxTokenSecret, ClaimedAt: start, Reason: "password=" + pw}
	b, err = json.Marshal(run)
	must(t, err)
	writeFile(t, filepath.Join(localci.QueueDir(f.dir), "running", run.ID+".json"), string(b))
	settle()

	check := func(label string) {
		t.Helper()
		var all strings.Builder
		for _, p := range []string{"/api/runs?limit=200", "/api/overview", "/api/runs?limit=200&branch=" + url.QueryEscape("<name>/topic")} {
			w := f.get(t, p)
			if w.Code != 200 {
				t.Fatalf("%s %s: %d", label, p, w.Code)
			}
			all.WriteString(w.Body.String())
		}
		for _, id := range []string{"20261101-000001-pr77-fast-gate", done.ID, run.ID} {
			w := f.get(t, "/api/run?id="+id)
			all.WriteString(w.Body.String())
		}
		for _, secret := range []string{fxTokenSecret, pw, "BUILDBOX", "hunter2"} {
			if strings.Contains(all.String(), secret) {
				t.Fatalf("%s: %q reached the output", label, secret)
			}
		}
	}
	check("cold")
	before := readCounters()
	check("kept rows")
	check("kept rows again")
	if d := readCounters().since(before); d.builds != 0 {
		t.Fatalf("the kept rows were not used: %+v", d)
	}

	// The branch filter compares the branch as the page shows it, and still finds it on kept rows.
	got := f.view(t).Page(CIFilter{Branch: "<name>/topic"}, 10, "")
	if got.Total != 1 || got.Runs[0].Branch != "<name>/topic" {
		t.Fatalf("branch filter on a redacted branch: %+v", got)
	}
	if got := f.view(t).Page(CIFilter{Branch: "zed/topic"}, 10, ""); got.Total != 0 {
		t.Fatalf("a filter must not match the hidden text: %+v", got)
	}
}

func TestCIRowsOfOneStoreAreNotMixedWithAnother(t *testing.T) {
	a, b := newCIFixture(t), newCIFixture(t)
	cacheOn(t)
	b.addRuns(t, 3, 0)
	settle()
	if x, y := a.view(t).Page(CIFilter{}, 200, "").Total, b.view(t).Page(CIFilter{}, 200, "").Total; x != 4 || y != 7 {
		t.Fatalf("totals %d and %d", x, y)
	}
	if x, y := a.view(t).Page(CIFilter{}, 200, "").Total, b.view(t).Page(CIFilter{}, 200, "").Total; x != 4 || y != 7 {
		t.Fatalf("kept totals %d and %d", x, y)
	}
}
