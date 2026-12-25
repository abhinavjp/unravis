package localci

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBL1272UrgentPullRequestsAreClaimedFirst(t *testing.T) {
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	fresh := fmt.Sprintf(`{"version":1,"repo":"o/r","at":%q,"pulls":{"1":3,"2":2,"3":1}}`, now.Add(-time.Minute).Format(time.RFC3339))
	pr := func(n, waited int) Request {
		return Request{ID: fmt.Sprintf("q-%d", n), Kind: KindPR, Repo: "o/r", Number: n, Priority: PriorityPR, EnqueuedAt: now.Add(-time.Duration(waited) * time.Minute)}
	}
	first := pr(9, 1)
	first.Priority = 0
	push := Request{ID: "q-push", Kind: KindPush, Repo: "o/r", Priority: PriorityPush, EnqueuedAt: now.Add(-3 * time.Hour)}
	other := pr(3, 1)
	other.ID, other.Repo = "q-other", "o/elsewhere"
	for _, c := range []struct {
		name, file, want string
		rs               []Request
	}{
		{"urgent work first, an unlisted one with the rest", fresh, "q-3 q-2 q-1 q-7", []Request{pr(1, 20), pr(2, 10), pr(3, 5), pr(7, 15)}},
		{"waiting raises a run, so none is stuck", fresh, "q-1 q-3 q-2", []Request{pr(1, 61), pr(2, 10), pr(3, 5)}},
		{"a person's choice and the kind of run stay ahead", fresh, "q-9 q-3 q-1 q-push", []Request{push, pr(1, 5), pr(3, 1), first}},
		{"no file: first in, first out", "", "q-1 q-2 q-3", []Request{pr(1, 20), pr(2, 10), pr(3, 5)}},
		{"broken file", "{", "q-1 q-3", []Request{pr(1, 20), pr(3, 5)}},
		{"old file", strings.Replace(fresh, "T11:", "T09:", 1), "q-1 q-3", []Request{pr(1, 20), pr(3, 5)}},
		{"file of a later version", strings.Replace(fresh, `"version":1`, `"version":2`, 1), "q-1 q-3", []Request{pr(1, 20), pr(3, 5)}},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			q, err := OpenQueue(QueueDir(dir))
			if err != nil {
				t.Fatal(err)
			}
			q.Now = func() time.Time { return now }
			if c.file != "" {
				if err := os.WriteFile(filepath.Join(dir, urgencyFile), []byte(c.file), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			for _, r := range c.rs {
				if err := writeAtomic(q.path("queued", r.ID), r); err != nil {
					t.Fatal(err)
				}
			}
			all, err := q.List()
			if err != nil {
				t.Fatal(err)
			}
			var listed, claimed []string
			for _, r := range all {
				listed = append(listed, r.ID)
			}
			if got := strings.Join(listed, " "); got != c.want {
				t.Fatalf("listed %s, want %s", got, c.want)
			}
			for range c.rs {
				r, err := q.Claim("a", nil)
				if err != nil || r == nil {
					t.Fatalf("claim: %v %v", r, err)
				}
				claimed = append(claimed, r.ID)
			}
			if got := strings.Join(claimed, " "); got != c.want {
				t.Fatalf("claimed %s, want %s", got, c.want)
			}
		})
	}
	t.Run("another project keeps its own order", func(t *testing.T) {
		u := &urgency{Version: 1, Repo: "o/r", At: now, Pulls: map[int]int{3: 1}}
		if got := u.turn(other, now); got != 0 {
			t.Fatalf("turn %d", got)
		}
	})
}
