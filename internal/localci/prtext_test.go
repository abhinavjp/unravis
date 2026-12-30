package localci

import (
	"context"
	"os"
	"testing"
)

// An edited description runs a commit again only when its run failed on the text, also when the edit arrived while
// that run was still going (pull request 1671).
func TestPollerQueuesAgainWhenTheTextThatFailedIsEdited(t *testing.T) {
	for _, c := range []struct {
		name, conclusion string
		textFailed, edit bool
		want             int
	}{
		{"failed on the text, then edited", "failure", true, true, 1},
		{"failed on the text, not edited", "failure", true, false, 0},
		{"failed on a test, then edited", "failure", false, true, 0},
		{"passed, then edited", "success", false, true, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			p, h, q, _, _ := newTestPoller(t)
			store := newStore(t)
			p.TextStale = IndexTextStale(store)
			ctx := context.Background()
			pr := PullRequest{Number: 5, State: "OPEN", BaseRef: "develop", HeadRef: "f", HeadSHA: sha1, Body: "first"}
			h.setPR(pr)
			poll := func() {
				t.Helper()
				if err := p.Poll(ctx); err != nil {
					t.Fatal(err)
				}
			}
			poll()
			run, err := q.Claim("pc", nil)
			if err != nil || run == nil {
				t.Fatalf("claim: %v %v", run, err)
			}
			if c.edit {
				pr.Body = "second"
				h.setPR(pr)
			}
			poll() // while the run is still going: nothing is queued beside it
			if n := len(queuedOf(t, q)); n != 0 {
				t.Fatalf("%d queued during the run", n)
			}
			if err := store.AppendIndex(IndexEntry{RunID: "r1", Workflow: "gate.yml", Event: "pull_request", Repo: "o/r", PR: 5, HeadSHA: sha1,
				Conclusion: c.conclusion, TextFailed: c.textFailed, TextHash: prTextHash("", "first", nil)}, nil); err != nil {
				t.Fatal(err)
			}
			if _, err := q.Complete(run.ID, "r1", c.conclusion, ""); err != nil {
				t.Fatal(err)
			}
			p.TextStale = IndexTextStale(store) // the index is read again, not the copy of a few seconds ago
			before := h.notMod
			poll()
			if h.notMod == before {
				t.Fatal("the list was not answered with not-modified")
			}
			got := queuedOf(t, q)
			if len(got) != c.want {
				t.Fatalf("%d queued, want %d: %+v", len(got), c.want, got)
			}
			if c.want == 0 {
				return
			}
			if !got[0].NewText || got[0].Rerun || got[0].PRBody != "second" || got[0].SHA != sha1 {
				t.Fatalf("queued request: %+v", got[0])
			}
			// one edit starts one run, even if that run ends without a verdict
			if run, err = q.Claim("pc", nil); err != nil || run == nil {
				t.Fatalf("claim: %v %v", run, err)
			}
			if _, err := q.Complete(run.ID, "r2", "cancelled", ""); err != nil {
				t.Fatal(err)
			}
			poll()
			if n := len(queuedOf(t, q)); n != 0 {
				t.Fatalf("queued again for the same text: %d", n)
			}
		})
	}
}

func TestFailedOnPRTextWithTheRealFastGate(t *testing.T) {
	data, err := os.ReadFile("../../.github/workflows/fast-gate.yml")
	if err != nil {
		t.Fatal(err)
	}
	wf, _, err := ParseWorkflow("fast-gate.yml", data)
	if err != nil {
		t.Fatal(err)
	}
	at := func(job, name string) *JobResult {
		t.Helper()
		for _, j := range wf.Jobs {
			for i, s := range j.Steps {
				if j.ID == job && s.Name == name {
					return &JobResult{ID: job, Status: "failure", Steps: []StepResult{{Index: i + 1, Conclusion: "failure"}}}
				}
			}
		}
		t.Fatalf("no step %q in job %s", name, job)
		return nil
	}
	text := at("ci-tools", "Pull request text (backlog id, reuse map, parity, attestation, owner citation)")
	other := at("ci-tools", "Checks that always run (tests of the CI tools, action pins)")
	sum := at("fast-build", "Everything the fast gate runs passed")
	for _, c := range []struct {
		name string
		jobs []*JobResult
		want bool
	}{
		{"the text step", []*JobResult{text}, true},
		{"the text step and the job that sums up", []*JobResult{text, sum}, true},
		{"another step too", []*JobResult{text, other}, false},
		{"another step only", []*JobResult{other}, false},
		{"a job stopped by its time limit too", []*JobResult{text, {ID: "go", Status: "failure"}}, false},
		{"nothing failed", nil, false},
	} {
		if got := failedOnPRText(wf, &RunResult{Jobs: c.jobs}); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}
