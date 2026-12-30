package localci

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"
	"sync"
	"time"
)

// prTextHash is the pull request text a check can read: title, description and label names.
func prTextHash(title, body string, labels []PRLabel) string {
	names := make([]string, len(labels))
	for i, l := range labels {
		names[i] = l.Name
	}
	slices.Sort(names)
	text := title + "\x00" + strings.TrimSpace(strings.ReplaceAll(body, "\r\n", "\n")) + "\x00" + strings.Join(names, "\x00")
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

// failedOnPRText says whether the run failed and every step that failed reads the pull request text. A step that
// only sums up the results of other jobs (needs.*) is not counted. One other failure is enough for false: an edited
// description must not become a second try for a failing test.
func failedOnPRText(wf *Workflow, run *RunResult) bool {
	found := false
	for _, j := range run.Jobs {
		for _, s := range j.Steps {
			if s.Conclusion != "failure" {
				continue
			}
			step := workflowStep(wf, j.ID, s.Index)
			switch {
			case step == nil:
				return false
			case stepMentions(step, "pr-body.md", "pr-title.txt", "PR_LABELS", "github.event.pull_request.title", "github.event.pull_request.body", "github.event.pull_request.labels"):
				found = true
			case !stepMentions(step, "needs."):
				return false
			}
		}
		if j.Status == "failure" && !slices.ContainsFunc(j.Steps, func(s StepResult) bool { return s.Conclusion == "failure" }) {
			return false // the job failed without a failed step: a time limit or the runner itself
		}
	}
	return found
}

func workflowStep(wf *Workflow, jobID string, index int) *Step {
	for _, j := range wf.Jobs {
		if j.ID == jobID && index >= 1 && index <= len(j.Steps) {
			return j.Steps[index-1]
		}
	}
	return nil
}

func stepMentions(s *Step, words ...string) bool {
	texts := []string{s.Run, s.If}
	for _, v := range s.Env {
		texts = append(texts, v)
	}
	for _, v := range s.With {
		texts = append(texts, v)
	}
	return slices.ContainsFunc(texts, func(t string) bool {
		return slices.ContainsFunc(words, func(w string) bool { return strings.Contains(t, w) })
	})
}

// IndexTextStale returns the TextStale function of the poller: the newest success or failure of this commit and
// workflow failed on the pull request text, and the text is now another one.
func IndexTextStale(store *Store) func(Request) bool {
	var mu sync.Mutex
	var loaded time.Time
	var entries []IndexEntry
	return func(r Request) bool {
		mu.Lock()
		defer mu.Unlock()
		if time.Since(loaded) > 5*time.Second {
			if es, err := store.ReadIndex(); err == nil {
				entries, loaded = es, time.Now()
			}
		}
		stale := false
		for _, e := range entries { // oldest first: the last one that counts wins
			if e.Repo == r.Repo && e.Event == "pull_request" && e.PR == r.Number && e.HeadSHA == r.SHA && e.Workflow == r.Workflow &&
				(e.Conclusion == "success" || e.Conclusion == "failure") {
				stale = e.Conclusion == "failure" && e.TextFailed && e.TextHash != prTextHash(r.PRTitle, r.PRBody, r.PRLabels)
			}
		}
		return stale
	}
}
