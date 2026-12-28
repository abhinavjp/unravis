package localci

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

// A pull request arrives before every claim, as on a busy evening. Scheduled runs must still start, one at a time.
func TestBL1651ScheduledRunsStartWhilePullRequestsKeepComing(t *testing.T) {
	now := time.Date(2026, 12, 28, 19, 8, 0, 0, time.UTC)
	q, err := OpenQueue(QueueDir(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	q.Now = func() time.Time { return now }
	add := func(r Request) Request {
		t.Helper()
		r.Repo = "o/r"
		got, _, err := q.Enqueue(r)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	number := 0
	pr := func() Request {
		number++
		return add(Request{Kind: KindPR, Number: number, SHA: fmt.Sprintf("%040d", number), Workflow: "fast-gate.yml"})
	}
	claim := func() *Request {
		t.Helper()
		r, err := q.Claim("a", nil)
		if err != nil || r == nil {
			t.Fatalf("claim: %v %v", r, err)
		}
		return r
	}
	finish := func(r *Request) {
		t.Helper()
		if _, err := q.Complete(r.ID, "run", "success", ""); err != nil {
			t.Fatal(err)
		}
	}
	scheduled := func(wf string) Request {
		return add(Request{Kind: KindSchedule, Ref: "develop", SHA: strings.Repeat("a", 40), Workflow: wf, Cron: "7 * * * *"})
	}
	first, second := scheduled("release-scope.yml"), scheduled("other.yml")
	for now.Sub(first.EnqueuedAt) < scheduleMaxWait {
		pr()
		if r := claim(); r.Kind != KindPR {
			t.Fatalf("%s started after %s, before the pull request", r.Workflow, now.Sub(first.EnqueuedAt))
		} else {
			finish(r)
		}
		now = now.Add(10 * time.Minute)
	}
	pr()
	list, err := q.List()
	if err != nil {
		t.Fatal(err)
	}
	if list[0].ID != first.ID {
		t.Fatalf("the list starts with %s, want the overdue run", list[0].Label())
	}
	one := claim()
	if one.ID != first.ID {
		t.Fatalf("claimed %s, want the overdue run", one.Label())
	}
	if r := claim(); r.Kind != KindPR {
		t.Fatalf("a second scheduled run (%s) started beside the first one", r.Workflow)
	}
	finish(one)
	pr()
	if r := claim(); r.Kind != KindPR {
		t.Fatalf("%s started right after the first scheduled run, want a pull request between them", r.Workflow)
	}
	now = now.Add(scheduleGap)
	pr()
	if r := claim(); r.ID != second.ID {
		t.Fatalf("claimed %s, want the next overdue run", r.Label())
	}
}

// A move made before a scheduled run turns overdue must hold after it does.
func TestBL1651APersonsChoiceStaysBeforeAnOverdueRun(t *testing.T) {
	for _, kind := range []string{KindSchedule, KindPush, KindPR} {
		for _, alone := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/alone=%t", kind, alone), func(t *testing.T) {
				now := time.Date(2026, 12, 28, 19, 8, 0, 0, time.UTC)
				q, err := OpenQueue(QueueDir(t.TempDir()))
				if err != nil {
					t.Fatal(err)
				}
				q.Now = func() time.Time { return now }
				add := func(r Request) Request {
					t.Helper()
					r.Repo = "o/r"
					got, _, err := q.Enqueue(r)
					if err != nil {
						t.Fatal(err)
					}
					now = now.Add(time.Minute)
					return got
				}
				scheduled := func() {
					add(Request{Kind: KindSchedule, Ref: "develop", SHA: strings.Repeat("a", 40), Workflow: "release-scope.yml", Cron: "7 * * * *"})
				}
				if !alone {
					scheduled()
				}
				moved := add(Request{Kind: kind, Ref: "develop", Number: 1, SHA: strings.Repeat("b", 40), Workflow: "other.yml", Cron: "8 * * * *"})
				got, err := q.MoveToTop(moved.ID)
				if err != nil {
					t.Fatal(err)
				}
				if (got.Priority != moved.Priority) == got.AlreadyFirst {
					t.Fatalf("priority %d -> %d, but AlreadyFirst is %t", moved.Priority, got.Priority, got.AlreadyFirst)
				}
				if alone {
					scheduled()
				}
				now = now.Add(2 * scheduleMaxWait)
				if r, err := q.Claim("a", nil); err != nil || r == nil || r.ID != moved.ID {
					t.Fatalf("claimed %v (%v), want the request moved to the top", r, err)
				}
			})
		}
	}
}

// Two agents that claim at the same moment never start two scheduled runs.
func TestBL1651TwoClaimersStartOneOverdueRun(t *testing.T) {
	for range 20 {
		now := time.Date(2026, 12, 28, 19, 8, 0, 0, time.UTC)
		q, err := OpenQueue(QueueDir(t.TempDir()))
		if err != nil {
			t.Fatal(err)
		}
		q.Now = func() time.Time { return now }
		reqs := []Request{
			{Kind: KindSchedule, Ref: "develop", SHA: strings.Repeat("a", 40), Workflow: "a.yml", Cron: "7 * * * *"},
			{Kind: KindSchedule, Ref: "develop", SHA: strings.Repeat("a", 40), Workflow: "b.yml", Cron: "7 * * * *"},
			{Kind: KindPR, Number: 1, SHA: strings.Repeat("b", 40), Workflow: "fast-gate.yml"},
			{Kind: KindPR, Number: 2, SHA: strings.Repeat("c", 40), Workflow: "fast-gate.yml"},
		}
		for _, r := range reqs {
			r.Repo = "o/r"
			if _, _, err := q.Enqueue(r); err != nil {
				t.Fatal(err)
			}
		}
		now = now.Add(time.Hour)
		var wg sync.WaitGroup
		got := make([]*Request, 2)
		for k := range got {
			wg.Go(func() { got[k], _ = q.Claim("a", nil) })
		}
		wg.Wait()
		scheduled := 0
		for _, r := range got {
			if r != nil && r.Kind == KindSchedule {
				scheduled++
			}
		}
		if scheduled > 1 {
			t.Fatal("two scheduled runs started together")
		}
	}
}

// A scheduled run that no agent here can take waits for ever; the next one must not wait with it.
func TestBL1651ABlockedRunDoesNotHoldBackTheOthers(t *testing.T) {
	now := time.Date(2026, 12, 28, 19, 8, 0, 0, time.UTC)
	q, err := OpenQueue(QueueDir(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	q.Now = func() time.Time { return now }
	add := func(r Request) Request {
		t.Helper()
		r.Repo = "o/r"
		got, _, err := q.Enqueue(r)
		if err != nil {
			t.Fatal(err)
		}
		now = now.Add(time.Second)
		return got
	}
	blocked := add(Request{Kind: KindSchedule, Ref: "develop", SHA: strings.Repeat("a", 40), Workflow: "a.yml", Cron: "7 * * * *", Labels: []string{"mac"}})
	next := add(Request{Kind: KindSchedule, Ref: "develop", SHA: strings.Repeat("a", 40), Workflow: "b.yml", Cron: "7 * * * *"})
	now = now.Add(scheduleMaxWait)
	add(Request{Kind: KindPR, Number: 1, SHA: strings.Repeat("c", 40), Workflow: "fast-gate.yml"})
	r, err := q.Claim("a", nil)
	if err != nil || r == nil || r.ID != next.ID {
		t.Fatalf("claimed %+v %v; want %s", r, err, next.ID)
	}
	if _, err := q.Complete(r.ID, "run", "success", ""); err != nil {
		t.Fatal(err)
	}
	now = now.Add(scheduleGap)
	if r, err = q.Claim("b", []string{"mac"}); err != nil || r == nil || r.ID != blocked.ID {
		t.Fatalf("an agent that can take it claimed %+v %v; want %s", r, err, blocked.ID)
	}
}

// Scheduled runs that could not start yet do not pile up: only the newest commit is checked, and it keeps the waiting
// time of the ones it replaced. An older commit checked later fails against the release tags made since.
func TestBL1655NewerScheduledRunReplacesTheWaitingOne(t *testing.T) {
	now := time.Date(2026, 12, 28, 19, 7, 0, 0, time.UTC)
	q, err := OpenQueue(QueueDir(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	q.Now = func() time.Time { return now }
	start := now
	add := func(wf, cron, sha string) Request {
		t.Helper()
		r, added, err := q.Enqueue(Request{Kind: KindSchedule, Repo: "o/r", Ref: "develop", SHA: strings.Repeat(sha, 40), Workflow: wf, Cron: cron, Slot: now.Format("20060102T1504")})
		if err != nil || !added {
			t.Fatalf("enqueue: added %v, %v", added, err)
		}
		return r
	}
	const wf, cron = "release-scope.yml", "7 * * * *"
	running := add(wf, cron, "a")
	if r, err := q.Claim("a", nil); err != nil || r == nil || r.ID != running.ID {
		t.Fatalf("claim: %v %v", r, err)
	}
	now = now.Add(time.Hour)
	waiting := now
	old := add(wf, cron, "b")
	if _, err := q.MoveToTop(old.ID); err != nil {
		t.Fatal(err)
	}
	otherTime := add(wf, "30 1 * * *", "b")
	otherWorkflow := add("other.yml", cron, "b")
	for _, sha := range []string{"c", "d"} {
		now = now.Add(time.Hour)
		add(wf, cron, sha)
	}
	if got, err := q.Get(old.ID); err != nil || got.State != StateSuperseded {
		t.Fatalf("the older waiting run is %q (%v), want superseded", got.State, err)
	}
	if got, err := q.Get(running.ID); err != nil || got.State != StateRunning {
		t.Fatalf("the running one is %q (%v), want it left alone", got.State, err)
	}
	if _, err := q.Complete(running.ID, "run", "success", ""); err != nil {
		t.Fatal(err)
	}
	queued, err := q.folderOf("queued")
	if err != nil {
		t.Fatal(err)
	}
	if len(queued) != 3 {
		t.Fatalf("%d runs wait, want 3 (one for each workflow and time)", len(queued))
	}
	for _, r := range queued {
		if r.ID == otherTime.ID || r.ID == otherWorkflow.ID {
			continue
		}
		if r.SHA != strings.Repeat("d", 40) || r.Slot != now.Format("20060102T1504") {
			t.Fatalf("the waiting run checks %s of %s, want the newest", r.SHA[:1], r.Slot)
		}
		if !r.EnqueuedAt.Equal(waiting) {
			t.Fatalf("it waits since %s, want %s (first run asked at %s)", r.EnqueuedAt, waiting, start)
		}
		if r.Priority >= PrioritySchedule {
			t.Fatalf("priority %d: the place at the top that a person gave it was lost", r.Priority)
		}
	}
	// It is overdue at once, though it was asked for only now: a pull request does not go first.
	if _, _, err := q.Enqueue(Request{Kind: KindPR, Repo: "o/r", Number: 1, SHA: strings.Repeat("e", 40), Workflow: "fast-gate.yml"}); err != nil {
		t.Fatal(err)
	}
	if r, err := q.Claim("a", nil); err != nil || r == nil || r.Kind != KindSchedule {
		t.Fatalf("claimed %v (%v), want the overdue scheduled run", r, err)
	}
}
