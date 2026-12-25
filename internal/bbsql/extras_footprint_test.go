package bbsql

import (
	"slices"
	"testing"
	"time"
)

// BBCK-4 (a): with N extra checks chosen, a due tick sends exactly N extra statements on top of the two control statements and the
// Standard ones, and never the statement of an extra that was not chosen. Fewer ticks mean fewer statements, never more.
// A gated extra (agdetail) sends only the shared closed-gate statement when the instance has no availability group.
func TestBBCK4NChosenChecksSendExactlyNStatements(t *testing.T) {
	now := time.Date(2026, 5, 1, 9, 0, 0, 0, time.UTC)
	kinds := ExtraKinds()
	if len(kinds) < 10 {
		t.Fatalf("only %d selectable extras", len(kinds))
	}
	idOf := map[string]string{}
	for _, s := range Extras(kinds) {
		idOf[s.Kind()] = s.ID()
	}
	if len(idOf) != len(kinds) {
		t.Fatalf("built %d of %d extras", len(idOf), len(kinds))
	}
	// This test counts what is sent, not how fast: on a busy PC 19 statements and their writes pass the 5 s tick budget.
	old := tickBudget
	tickBudget = time.Minute
	t.Cleanup(func() { tickBudget = old })

	const base = 3 // two ceiling statements plus the one Standard sampler of this fixture

	sent := func(chosen []string) []string {
		q := &recQuery{replies: map[string][]Row{Statements["bb:waits"]: fakeWaitRows(1)}}
		r := newFakeRunner(t, q, runnerOpts{now: now, samplers: []Sampler{baseSampler("bb:waits", "waits")}})
		r.EnabledExtras = chosen
		if err := r.Tick(now); err != nil {
			t.Fatalf("tick: %v", err)
		}
		return q.texts()
	}

	previous := -1
	for n := 0; n <= len(kinds); n++ {
		chosen := kinds[:n]
		texts := sent(chosen)
		want := base + n
		gated := slices.Contains(chosen, "agdetail")
		if gated { // its own statement is replaced by the shared gate statement while the gate is closed
			if !slices.Contains(texts, Statements["bb:hadr"]) {
				t.Fatalf("n=%d: the gate statement was not sent", n)
			}
		}
		if len(texts) != want {
			t.Errorf("%d checks chosen: %d statements sent, want %d (%v)", n, len(texts), want, chosen)
		}
		for _, k := range kinds {
			own, _ := Statement(idOf[k])
			wantCount := 0
			if slices.Contains(chosen, k) && k != "agdetail" {
				wantCount = 1
			}
			if got := countText(texts, own); got != wantCount {
				t.Errorf("%d chosen: %s sent %d times, want %d", n, k, got, wantCount)
			}
		}
		if len(texts) < previous {
			t.Errorf("%d checks sent fewer statements than %d", n, n-1)
		}
		previous = len(texts)
		if n == 0 || n == len(kinds) {
			t.Logf("effective statements per due tick: %d checks chosen = %d statements (2 control + 1 Standard fixture + %d)", n, len(texts), n)
		}
	}
}

func countText(texts []string, want string) int {
	n := 0
	for _, s := range texts {
		if s == want {
			n++
		}
	}
	return n
}
