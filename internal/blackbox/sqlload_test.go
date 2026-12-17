package blackbox

import (
	"slices"
	"strings"
	"testing"
)

func TestSQLHeavyOutsideDeep(t *testing.T) {
	for _, tc := range []struct {
		name string
		sql  *SQLSettings
		want bool
	}{
		{"no sql", nil, false},
		{"standard", &SQLSettings{}, false},
		{"everything", &SQLSettings{Profile: SQLProfileEverything}, false},
		{"deep", &SQLSettings{Profile: SQLProfileDeep}, false},
		{"standard plus extra", &SQLSettings{Extras: []string{"qhash"}}, true},
		{"everything plus extra", &SQLSettings{Profile: SQLProfileEverything, Extras: []string{"qhash"}}, true},
		{"chosen list", &SQLSettings{Checks: []string{"qhash"}}, true},
	} {
		c := Config{SQL: tc.sql}
		if got := c.SQLHeavyOutsideDeep(); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
		// The warning goes with a check the recorder really runs.
		if tc.want && !slices.Contains(c.SQLEffectiveExtras(), "qhash") {
			t.Errorf("%s: qhash is not run", tc.name)
		}
	}
}

func TestHeavyQueriesDoctorEntry(t *testing.T) {
	list := evalCollections(collectionInput{cfgOK: true, cfg: Config{SQL: &SQLSettings{Extras: []string{"qhash"}}}, unconfigured: map[string]bool{}, absent: map[string]bool{}})
	i := slices.IndexFunc(list, func(c DoctorCollection) bool { return c.Reason == CollectionHeavy })
	if i < 0 || list[i].Say != SQLHeavyWarning {
		t.Fatalf("no load warning entry: %+v", list)
	}
	if got, ok := RebuildCollection(list[i].Group, list[i].Reason); !ok || got.Say != SQLHeavyWarning {
		t.Fatalf("a door cannot rebuild it: %+v", got)
	}
	if !strings.Contains(strings.Join(CollectionLines(list), "\n"), "[load] sql-service sql:qhash: "+SQLHeavyWarning) {
		t.Fatal("the text form leaves the warning out")
	}
	if _, ok := RebuildCollection("sql:blocking", CollectionHeavy); ok {
		t.Fatal("the heavy reason is for qhash only")
	}
}
