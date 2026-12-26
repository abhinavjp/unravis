package localci

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLocalFailFast(t *testing.T) {
	needBash(t)
	for _, tc := range []struct {
		name               string
		slots              int
		failFast, advisory bool
	}{
		{"queued and priority", 1, true, false},
		{"running and queued", 2, true, false},
		{"ordinary failure", 2, false, false},
		{"advisory failure", 2, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wait := ""
			long := "echo finished"
			if tc.failFast && !tc.advisory && tc.slots == 2 {
				wait = "while [ ! -f ready ]; do sleep 0.05; done; "
				long = "touch ready; sleep 30"
			}
			h := newHarness(t, fmt.Sprintf(`name: fail fast
on: push
jobs:
  ordinary:
    runs-on: ubuntu-24.04
    steps:
      - run: %s
  quick:
    runs-on: ubuntu-24.04
    steps:
      - name: Parity
        run: |
          %secho 'the pull request has no ## Parity section'; echo ''; exit 1
  queued:
    runs-on: ubuntu-24.04
    steps:
      - run: %s
  fast-build:
    needs: [ordinary, quick, queued]
    if: ${{ always() }}
    runs-on: ubuntu-24.04
    steps:
      - run: exit 1
`, long, wait, long))
			ov := JobOverride{First: true}
			if tc.failFast {
				ov.FailFast = "quick check"
			}
			if tc.advisory {
				ov.Advisory = "report only"
			}
			h.opts.Config = &LocalConfig{Jobs: map[string]map[string]JobOverride{"wf.yml": {"quick": ov}}}
			h.opts.Slots = tc.slots
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			res, err := Run(ctx, h.opts)
			if err != nil {
				t.Fatal(err)
			}
			if ctx.Err() != nil {
				t.Fatal("siblings were not stopped promptly")
			}
			if !tc.advisory && !strings.Contains(failureReason(res), "quick, step 1 Parity: the pull request has no ## Parity section") {
				t.Fatal(failureReason(res))
			}
			for _, j := range res.Jobs {
				if j.ID != "ordinary" && j.ID != "queued" {
					continue
				}
				if tc.failFast && !tc.advisory {
					if j.Status != "cancelled" || j.Reason != "not run: stopped because quick failed" {
						t.Fatalf("%+v", j)
					}
					if tc.slots == 1 && !j.Ran.IsZero() {
						t.Fatalf("queued job started: %+v", j)
					}
				} else if j.Status != "success" {
					t.Fatalf("sibling cancelled: %+v", j)
				}
			}
		})
	}
}

type metadataHost struct {
	fakeHost
	body   string
	labels []PRLabel
	err    error
	calls  int
}

func (h *metadataHost) PRMetadata(context.Context, string, int) (string, string, []PRLabel, error) {
	h.calls++
	return "BL-2 edited", h.body, h.labels, h.err
}

func TestFreshPRMetadataAndFallback(t *testing.T) {
	for _, fail := range []bool{false, true} {
		t.Run(fmt.Sprint(fail), func(t *testing.T) {
			h := &metadataHost{body: "edited while queued", labels: []PRLabel{{Name: "gate-change"}}}
			if fail {
				h.err = errors.New("offline")
			}
			var log bytes.Buffer
			title, body, labels := refreshPRMetadata(context.Background(), h, "o/r", 1, "BL-1 queued", "queued body", []PRLabel{{Name: "old"}}, func(f string, a ...any) { fmt.Fprintf(&log, f, a...) })
			wantTitle, wantBody, wantLabel := "BL-2 edited", "edited while queued", "gate-change"
			if fail {
				wantTitle, wantBody, wantLabel = "BL-1 queued", "queued body", "old"
			}
			g := prGitHubContext("o/r", PullRequest{Title: title, Body: body, Labels: labels}, &Worktree{}, "wf", time.Now())
			pr := g["event"].(map[string]any)["pull_request"].(map[string]any)
			if pr["title"] != wantTitle || pr["body"] != wantBody || pr["labels"].([]any)[0].(map[string]any)["name"] != wantLabel || h.calls != 1 {
				t.Fatalf("%+v, calls %d", pr, h.calls)
			}
			if fail != strings.Contains(log.String(), "using queued copy") {
				t.Fatal(log.String())
			}
		})
	}
}

func TestFailFastGateStatusDescription(t *testing.T) {
	r := newSvcRig(t, testNaming(true))
	req := r.claimNew(quickPR(1, shaA))
	r.svc.Started(req)
	why := "job ci-tools, step 6 Parity: the pull request has no ## Parity section"
	done, err := r.q.Complete(req.ID, "run", "failure", why)
	if err != nil {
		t.Fatal(err)
	}
	r.svc.Finished(req, r.now, nil, done)
	r.lines() // flush asynchronous posts
	calls := r.fake.Calls()
	last := calls[len(calls)-1]
	if last.State != StatusFailure || !strings.Contains(last.Description, why) || len([]rune(last.Description)) > StatusDescMax {
		t.Fatalf("%+v", last)
	}
}

func TestQueuedPRUsesCurrentMetadataAtExecution(t *testing.T) {
	needBash(t)
	for _, fail := range []bool{false, true} {
		t.Run(fmt.Sprint(fail), func(t *testing.T) {
			o := newOrigin(t)
			gitT(t, o.work, "checkout", "-q", "develop") // the run reads the workflow from the base branch
			writeT(t, o.work, ".github/workflows/fast-gate.yml", `name: metadata
on: pull_request
jobs:
  metadata:
    runs-on: ubuntu-24.04
    steps:
      - env:
          PR_BODY: ${{ github.event.pull_request.body }}
          PR_LABELS: ${{ toJson(github.event.pull_request.labels) }}
        run: |
          echo "$PR_BODY"
          echo "$PR_LABELS"
`)
			commitT(t, o.work, "read PR metadata")
			gitT(t, o.work, "push", "-q", "origin", "develop")
			h := &metadataHost{fakeHost: fakeHost{pr: okPR(o, 1, o.feature, "acme")}, body: "current body", labels: []PRLabel{{Name: "current-label"}}}
			if fail {
				h.err = errors.New("offline")
			}
			store := newStore(t)
			var log bytes.Buffer
			ir := &ItemRunner{Store: store, Host: h, OriginURL: o.bare, TrustedBases: []string{"develop"}, Env: os.Environ(), Log: &log}
			out, err := ir.Run(context.Background(), Request{ID: "metadata", Kind: KindPR, Repo: "acme/widgets", Number: 1, Base: "develop", SHA: o.feature, Workflow: "fast-gate.yml", PRBody: "queued body", PRLabels: []PRLabel{{Name: "queued-label"}}})
			if err != nil || out.Conclusion != "success" {
				t.Fatalf("%+v %v\n%s", out, err, log.String())
			}
			wantBody, wantLabel := "current body", "current-label"
			if fail {
				wantBody, wantLabel = "queued body", "queued-label"
			}
			output := logOf(t, store, out.RunID, "metadata")
			if !strings.Contains(output, wantBody) || !strings.Contains(output, wantLabel) || h.calls != 1 {
				t.Fatalf("%s (calls %d)", output, h.calls)
			}
			if fail != strings.Contains(log.String(), "using queued copy") {
				t.Fatal(log.String())
			}
		})
	}
}

func TestFailFastConfigAndBodyStepOrder(t *testing.T) {
	root := filepath.Join("..", "..")
	b, err := os.ReadFile(filepath.Join(root, ".github", "local-ci.yml")) //nolint:gosec // a test reading the repo's own local-ci.yml
	if err != nil {
		t.Fatal(err)
	}
	c, err := ParseLocalConfig(b)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range [][2]string{{"fast-gate.yml", "ci-tools"}, {"ci.yml", "changes"}} {
		if ov := c.Override(key[0], key[1]); ov.FailFast == "" || !ov.First {
			t.Fatalf("missing quick check override: %v", key)
		}
	}
	b, err = os.ReadFile(filepath.Join(root, ".github", "workflows", "fast-gate.yml")) //nolint:gosec // a test reading the repo's own workflow
	if err != nil {
		t.Fatal(err)
	}
	w, uns, err := ParseWorkflow("fast-gate.yml", b)
	if err != nil || len(uns) != 0 {
		t.Fatalf("parse: %v %v", err, uns)
	}
	check := func(steps []*Step) bool {
		seen := 0
		for _, s := range steps {
			switch s.Name {
			case "Completeness (pull requests)", "Pull request text (backlog id, reuse map, parity, attestation, owner citation)", "Factory routing (product code needs a work item)":
				seen++
			case "Checks that always run (tests of the CI tools, action pins)":
				return seen == 3
			}
		}
		return false
	}
	steps := w.JobByID("ci-tools").Steps
	if !check(steps) {
		t.Fatal("body checks must precede long checks")
	}
	mutant := append([]*Step{}, steps...)
	for i, s := range mutant {
		if strings.HasPrefix(s.Name, "Checks that always run") {
			mutant[0], mutant[i] = mutant[i], mutant[0]
			break
		}
	}
	if check(mutant) {
		t.Fatal("order mutant accepted")
	}
}

func TestLocalFailFastWaitsForFinalMatrixResult(t *testing.T) {
	needBash(t)
	h := newHarness(t, `name: matrix final
on: push
jobs:
  quick:
    runs-on: ubuntu-24.04
    strategy:
      fail-fast: false
      matrix:
        leg: [1, 2]
    steps:
      - name: Check
        run: |
          if [ '${{ matrix.leg }}' = 1 ]; then echo bad; exit 1; fi
          sleep 0.2
          echo finished
  sibling:
    runs-on: ubuntu-24.04
    steps:
      - run: sleep 30
`)
	h.opts.Config = &LocalConfig{Jobs: map[string]map[string]JobOverride{"wf.yml": {"quick": {FailFast: "quick checks"}}}}
	h.opts.Slots = 2
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	res, err := Run(ctx, h.opts)
	if err != nil || ctx.Err() != nil {
		t.Fatalf("%v %v", err, ctx.Err())
	}
	var failed, succeeded, cancelled int
	for _, j := range res.Jobs {
		switch j.Status {
		case "failure":
			failed++
		case "success":
			succeeded++
		case "cancelled":
			cancelled++
		}
	}
	if failed != 1 || succeeded != 1 || cancelled != 1 {
		t.Fatalf("matrix was cancelled before its result was final: %+v", res.Jobs)
	}
}

func TestLocalFailFastHonorsContinueOnError(t *testing.T) {
	needBash(t)
	h := newHarness(t, `name: allowed failure
on: push
jobs:
  quick:
    runs-on: ubuntu-24.04
    continue-on-error: true
    steps:
      - run: exit 1
  sibling:
    runs-on: ubuntu-24.04
    steps:
      - run: echo finished
`)
	h.opts.Config = &LocalConfig{Jobs: map[string]map[string]JobOverride{"wf.yml": {"quick": {FailFast: "quick check"}}}}
	h.opts.Slots = 1
	res := h.run()
	if res.Conclusion != "success" {
		t.Fatalf("%+v", res)
	}
	for _, j := range res.Jobs {
		if j.ID == "sibling" && j.Status != "success" {
			t.Fatalf("%+v", j)
		}
	}
}
