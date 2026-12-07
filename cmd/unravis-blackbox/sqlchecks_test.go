package main

import (
	"slices"
	"strings"
	"testing"

	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/blackbox"
)

// BBCK-3 / BBCK-4: the service side of sql.checks. An explicit list replaces the profile's extras; absent keys read as today.

func list(s ...string) []string { return append([]string{}, s...) }

func TestBBCK3ExplicitChecksReplaceTheProfileInTheService(t *testing.T) {
	deep := &blackbox.SQLSettings{Profile: blackbox.SQLProfileDeep, Checks: list("waiting", "locks")}
	if got := sqlEnabledExtras(blackbox.Config{SQL: deep}); !slices.Equal(got, []string{"locks", "waiting"}) {
		t.Fatalf("explicit list on Deep ran %v", got)
	}
	if got := sqlEnabledExtras(blackbox.Config{SQL: &blackbox.SQLSettings{Profile: blackbox.SQLProfileEverything, Checks: list()}}); len(got) != 0 {
		t.Fatalf("an empty list is the Standard checks only, got %v", got)
	}
	// Absent keys: the same set as before, for each profile (BBCK-4 d).
	for _, p := range []string{blackbox.SQLProfileStandard, blackbox.SQLProfileEverything, blackbox.SQLProfileDeep} {
		got := sqlEnabledExtras(blackbox.Config{SQL: &blackbox.SQLSettings{Profile: p}})
		if want := bbsql.ExtrasForProfile(p); !slices.Equal(got, sortedCopy(want)) {
			t.Errorf("%s: %v, want %v", p, got, want)
		}
	}
}

func sortedCopy(s []string) []string {
	out := slices.Clone(s)
	slices.Sort(out)
	return out
}

// Query text stays off unless the query-hash check is also ticked: nothing can read a statement text the owner did not pick.
func TestBBCK3QueryTextNeedsTheQueryHashCheckWhenListed(t *testing.T) {
	base := blackbox.SQLSettings{Profile: blackbox.SQLProfileDeep, QueryText: true, QueryTextMaxChars: 700}
	with, without := base, base
	with.Checks, without.Checks = list("qhash"), list("locks")
	if n := sqlQueryTextChars(blackbox.Config{SQL: &with}); n != 700 {
		t.Errorf("qhash ticked: cap %d, want 700", n)
	}
	if n := sqlQueryTextChars(blackbox.Config{SQL: &without}); n != 0 {
		t.Errorf("qhash not ticked: cap %d, want 0", n)
	}
	if n := sqlQueryTextChars(blackbox.Config{SQL: &base}); n != 700 {
		t.Errorf("no list: cap %d, want 700 as before", n)
	}
}

func TestBBCK3DiffAndShowSeeThePerItemLists(t *testing.T) {
	a := &blackbox.SQLSettings{}
	for name, b := range map[string]*blackbox.SQLSettings{
		"checks":          {Checks: list("locks")},
		"empty checks":    {Checks: list()},
		"host counters":   {HostCounters: list("userConnections")},
		"no host counter": {HostCounters: list()},
	} {
		if !sqlSettingsDiffer(a, b) || !sqlSettingsDiffer(b, a) {
			t.Errorf("%s: a change was not seen", name)
		}
	}
	if sqlSettingsDiffer(&blackbox.SQLSettings{Checks: list("a")}, &blackbox.SQLSettings{Checks: list("a")}) {
		t.Error("equal lists reported as a change")
	}
	cfg := blackbox.Default()
	cfg.SQL = &blackbox.SQLSettings{Checks: list("locks", "mem"), HostCounters: list("userConnections")}
	got := sqlShowText(cfg)
	for _, want := range []string{"sql.checks locks, mem", "sql.hostCounters userConnections"} {
		if !strings.Contains(got, want) {
			t.Errorf("config show lacks %q:\n%s", want, got)
		}
	}
	cfg.SQL = &blackbox.SQLSettings{Checks: list(), HostCounters: list()}
	got = sqlShowText(cfg)
	if !strings.Contains(got, "sql.checks none") || !strings.Contains(got, "sql.hostCounters none") {
		t.Errorf("empty lists must show as none:\n%s", got)
	}
}
