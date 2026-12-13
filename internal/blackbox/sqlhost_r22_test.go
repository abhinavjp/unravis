package blackbox

import (
	"slices"
	"strings"
	"testing"
)

// R-22: a saved picker selection (sql.hostCounters) no longer drops the added counters silently: they are read unless the
// list names one as off (no<Field>), an empty list still reads nothing, and the help text says so.
func TestR22_SavedSelectionKeepsAddedCountersUnlessNamedOff(t *testing.T) {
	extras := counterFields(sqlHostExtraCounters)
	if len(extras) != 11 {
		t.Fatalf("%d added counters, want 11", len(extras))
	}
	saved := Config{SQL: &SQLSettings{HostCounters: []string{"userConnections", "batchRequestsPerSec"}}}
	got := counterFields(selectSQLHostCounters(saved))
	for _, f := range extras {
		if !slices.Contains(got, f) {
			t.Errorf("a saved selection dropped %s: %v", f, got)
		}
	}
	if slices.Contains(got, "pageLifeExpectancy") {
		t.Errorf("an unticked picker counter was read: %v", got)
	}
	off := Config{SQL: &SQLSettings{HostCounters: []string{"userConnections", "noLazyWritesPerSec", "noAttentionsPerSec"}}}
	if err := off.SQL.validate(); err != nil {
		t.Fatalf("the off words must pass the list's check: %v", err)
	}
	got = counterFields(selectSQLHostCounters(off))
	if slices.Contains(got, "lazyWritesPerSec") || slices.Contains(got, "attentionsPerSec") || !slices.Contains(got, "loginsPerSec") || !slices.Contains(got, "userConnections") {
		t.Errorf("off words: %v", got)
	}
	for _, l := range [][]string{{}, {"noSuchCounter"}, {"noLazyWritesPerSec"}} {
		if got := selectSQLHostCounters(Config{SQL: &SQLSettings{HostCounters: l}}); len(got) != 0 {
			t.Errorf("a list that ticks nothing (%v) read %v", l, counterFields(got))
		}
	}
	if sqlHostCounterOff("lazyWritesPerSec") != "noLazyWritesPerSec" {
		t.Fatal("off word")
	}
	n := SQLHostCountersNote()
	if !strings.Contains(n, "noLazyWritesPerSec") || !strings.Contains(n, "always read") || !strings.Contains(n, "lazyWritesPerSec") {
		t.Fatalf("note %q", n)
	}
}
