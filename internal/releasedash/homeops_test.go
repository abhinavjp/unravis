package releasedash

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/localci"
)

// The agreement cell names the commit each side judged: the overview carries the compared rows, with their commits.
func TestOverviewCarriesTheComparedCommits(t *testing.T) {
	f := newCIFixture(t)
	sha := strings.Repeat("ab", 20)
	must(t, localci.SaveCompare(f.dir, &localci.CompareReport{Repo: "o/r", Generated: f.now, Gate: 20, Rows: []localci.CompareRow{
		{Kind: "pr", Number: 9, Branch: "develop", SHA: sha, Context: "fast-build " + fxTokenSecret, Local: &localci.LocalSide{Outcome: "fail"}, GitHub: "pass", Verdict: "disagree"},
		{Kind: "pr", Number: 9, Branch: "develop", SHA: "not-a-sha", Context: "x", GitHub: "pass", Verdict: "githubOnly"},
		{Kind: "push", Branch: "develop", SHA: strings.Repeat("cd", 20), Context: "build", GitHub: "pass", Verdict: "githubOnly"},
	}}))
	o := decode[CIOverview](t, f.get(t, "/api/overview"))
	rows := o.Shadow.Rows
	if len(rows) != 2 || rows[0].SHA != sha || rows[0].Local != "fail" || rows[0].GitHub != "pass" || rows[0].Number != 9 || rows[1].Local != "none" {
		t.Fatalf("rows %+v", rows)
	}
	if strings.Contains(rows[0].Context, fxTokenSecret) {
		t.Fatal("a secret reached the page")
	}
}

// A request that has said running for longer than any check runs is a stuck record, not work in progress.
func TestALongRunningRequestIsAStuckRecord(t *testing.T) {
	v := &ciView{now: time.Now()}
	agents := map[string]localci.Heartbeat{"a1": {Name: "a1", LastSeen: v.now}}
	fresh := v.out(ciRow{CIRun: CIRun{Agent: "a1"}, running: true, claimedAt: v.now.Add(-time.Hour)}, agents)
	if fresh.Stuck || fresh.Stale {
		t.Fatalf("an hour is a normal run: %+v", fresh)
	}
	old := v.out(ciRow{CIRun: CIRun{Agent: "a1"}, running: true, claimedAt: v.now.Add(-23 * 24 * time.Hour)}, agents)
	if !old.Stuck || !strings.Contains(old.Note, "23 days") {
		t.Fatalf("23 days is a stuck record: %+v", old)
	}
	gone := v.out(ciRow{CIRun: CIRun{Agent: "a2"}, running: true, claimedAt: v.now.Add(-23 * 24 * time.Hour)}, agents)
	if !gone.Stale || gone.Stuck {
		t.Fatalf("a gone agent keeps its own note: %+v", gone)
	}
}

// Merged pull requests come from GitHub's closed list; when GitHub cannot be read nothing is called merged.
func TestMergedReadsTheClosedPullRequests(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/pulls" || r.URL.Query().Get("state") != "closed" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`[{"number":1205,"merged_at":"2026-12-19T10:00:00Z","merge_commit_sha":"1ef6a84aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},{"number":1204,"merged_at":null}]`))
	}))
	defer srv.Close()
	d := &Dash{GH: &GH{Base: srv.URL}}
	a := d.merged(context.Background(), "abhinavjp/unravis")
	if a.Err != "" || len(a.Merged) != 1 || a.Merged[0].PR != 1205 || a.Merged[0].At != "2026-12-19T10:00:00Z" {
		t.Fatalf("%+v", a)
	}
	d2 := &Dash{GH: &GH{Base: "http://127.0.0.1:1"}}
	if b := d2.merged(context.Background(), "abhinavjp/unravis"); b.Err == "" || len(b.Merged) != 0 {
		t.Fatalf("unreachable GitHub: %+v", b)
	}
	if c := (&Dash{GH: &GH{}}).merged(context.Background(), "other/repo"); c.Err == "" || len(c.Merged) != 0 {
		t.Fatalf("another repository is never answered with this one's list: %+v", c)
	}
}

// An unreachable feed says since when, and when it last answered.
func TestFeedRemembersSinceWhenItIsUnknown(t *testing.T) {
	d := &Dash{}
	ok := Feed{Channel: "stable", Status: "ok"}
	d.noteFeed(&ok, "stable", "")
	if ok.DownSince != "" {
		t.Fatalf("%+v", ok)
	}
	down := Feed{Channel: "stable", Status: "unreachable"}
	d.noteFeed(&down, "stable", "dial tcp: timeout")
	if down.DownSince == "" || down.LastOK == "" || down.Watching == "" || down.Detail != "dial tcp: timeout" {
		t.Fatalf("%+v", down)
	}
	first := down.DownSince
	time.Sleep(1100 * time.Millisecond)
	again := Feed{Channel: "stable", Status: "unreachable"}
	d.noteFeed(&again, "stable", "")
	if again.DownSince != first {
		t.Fatalf("since stays the first failed check: %s then %s", first, again.DownSince)
	}
	never := Feed{Channel: "rc", Status: "unreachable"}
	d.noteFeed(&never, "rc", "")
	if never.LastOK != "" || never.DownSince == "" {
		t.Fatalf("never reached: %+v", never)
	}
}
