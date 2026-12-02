package blackbox

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// BL-805: a host with no SQL Server is a silent absence, never "sqlHost" in
// Missing; a host with SQL whose counters fail stays visible.

// sqlAbsentSeams fakes discovery and the counter source for one test.
func sqlAbsentSeams(t *testing.T, disc func() ([]string, error), src func([]string) (CounterSource, error)) {
	t.Helper()
	savedDisc, savedSrc := discoverSQLInstances, sqlHostNewSource
	discoverSQLInstances, sqlHostNewSource = disc, src
	t.Cleanup(func() { discoverSQLInstances, sqlHostNewSource = savedDisc, savedSrc })
}

func sqlAbsentCollector(t *testing.T) *groupCollector {
	t.Helper()
	swapRegistry(t)
	RegisterGroup("sqlHost", true, newSQLHostGroup)
	groups := BuildGroups(GroupDeps{Cores: 4})
	if len(groups) != 1 {
		t.Fatalf("BuildGroups returned %d groups, want 1", len(groups))
	}
	return NewGroupCollector(&stubCollector{}, groups, NewBudget(15)).(*groupCollector)
}

func TestSQLHostAbsentIsNeverMissing(t *testing.T) {
	cases := []struct {
		name string
		disc func() ([]string, error)
	}{
		{"no SQL object in PDH", func() ([]string, error) { return nil, nil }},
		{"empty list", func() ([]string, error) { return []string{}, nil }},
		{"no PDH on this OS", func() ([]string, error) { return nil, errSQLHostNoPDH }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			src := func([]string) (CounterSource, error) {
				t.Fatal("no SQL instance: no counter source may be opened")
				return nil, nil
			}
			sqlAbsentSeams(t, tc.disc, src)
			c := sqlAbsentCollector(t)
			t0 := time.Unix(1_000_000, 0)
			for i := 0; i < 4; i++ {
				s, err := c.Collect(t0.Add(time.Duration(i) * 15 * time.Second))
				if err != nil {
					t.Fatalf("tick %d: %v", i, err)
				}
				if missingHas(s, "sqlHost") || len(s.Missing) != 0 {
					t.Fatalf("tick %d: Missing = %v, want empty", i, s.Missing)
				}
				if s.SQLHost != nil {
					t.Fatalf("tick %d: SQLHost = %+v, want nil", i, s.SQLHost)
				}
			}
		})
	}
}

func TestSQLHostAbsentGroupCollectIsNotApplicable(t *testing.T) {
	g := newSQLHostTestGroup(t, nil, &sqlHostFakeSource{})
	if _, err := g.Collect(time.Unix(1000, 0), 15); !errors.Is(err, errNotApplicable) {
		t.Fatalf("err = %v, want errNotApplicable", err)
	}
}

func TestSQLHostPresentButUnreadableStaysMissing(t *testing.T) {
	sqlAbsentSeams(t,
		func() ([]string, error) { return []string{"SQLServer:"}, nil },
		func([]string) (CounterSource, error) { return nil, errors.New("raw provider text") })
	c := sqlAbsentCollector(t)
	s, err := c.Collect(time.Unix(1_000_000, 0))
	if err != nil {
		t.Fatal(err)
	}
	if !missingHas(s, "sqlHost") {
		t.Fatalf("Missing = %v, want sqlHost (SQL present, counters unreadable)", s.Missing)
	}
	if strings.Contains(strings.Join(s.Missing, ","), "raw provider") {
		t.Fatalf("provider text leaked into Missing: %v", s.Missing)
	}
}

func TestSQLHostDiscoveryFailureStaysMissing(t *testing.T) {
	sqlAbsentSeams(t,
		func() ([]string, error) { return nil, errors.New("enum failed") },
		func([]string) (CounterSource, error) { return &sqlHostFakeSource{}, nil })
	c := sqlAbsentCollector(t)
	s, err := c.Collect(time.Unix(1_000_000, 0))
	if err != nil {
		t.Fatal(err)
	}
	if !missingHas(s, "sqlHost") {
		t.Fatalf("Missing = %v, want sqlHost (discovery itself failed)", s.Missing)
	}
}
