package matrix

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

var statusDocRowRe = regexp.MustCompile(`(?m)^\| (\d+) \| (.*?) \| .*? \| .*? \| (DONE|IN PROGRESS|PENDING) \|`)

// TestPlannedRowsMatchTheStatusTable ties the hand-kept plannedCollections to docs/blackbox/COLLECTIONS-STATUS.md in both directions:
// every planned row is a PENDING row of the table with the same name, and every PENDING row that no registry builds is planned. A row
// that is built (or whose status moves) therefore has to leave this table in the same change.
func TestPlannedRowsMatchTheStatusTable(t *testing.T) {
	root, err := repoRoot()
	if err != nil {
		t.Fatal(err)
	}
	doc, err := os.ReadFile(filepath.Join(root, "docs", "blackbox", "COLLECTIONS-STATUS.md")) //nolint:gosec // a fixed path inside the repo
	if err != nil {
		t.Fatal(err)
	}
	type rec struct{ name, status string }
	table := map[int]rec{}
	for _, m := range statusDocRowRe.FindAllStringSubmatch(strings.ReplaceAll(string(doc), "\r\n", "\n"), -1) {
		n, _ := strconv.Atoi(m[1])
		table[n] = rec{m[2], m[3]}
	}
	if len(table) < 100 {
		t.Fatalf("found only %d numbered rows in COLLECTIONS-STATUS.md: the table format changed", len(table))
	}
	planned := map[int]bool{}
	for _, p := range plannedCollections {
		if planned[p.Row] {
			t.Errorf("row %d is listed twice", p.Row)
		}
		planned[p.Row] = true
		r, ok := table[p.Row]
		switch {
		case !ok:
			t.Errorf("planned row %d is not a numbered row of COLLECTIONS-STATUS.md", p.Row)
		case r.status != "PENDING":
			t.Errorf("planned row %d (%s) is %s in the status table: a built or moving row leaves plannedCollections", p.Row, p.Title, r.status)
		case r.name != p.Title:
			t.Errorf("planned row %d is %q here and %q in the status table", p.Row, p.Title, r.name)
		}
		if len(p.Source) == 0 {
			t.Errorf("planned row %d has no source", p.Row)
		}
	}
	// A PENDING row is planned unless a registry row already stands for it: the status table says "built, then switched off" for
	// row 51 (bb:health), which is the sqlkind:health row, and row 94 only shortens what other rows record.
	built := map[int]string{
		51: "built, then switched off: the sqlkind:health row",
		94: "built (BL-1009): summaries of the recorded figures, not a collection of their own, so no row",
	}
	for n, r := range table {
		if r.status == "PENDING" && !planned[n] && built[n] == "" {
			t.Errorf("PENDING row %d (%s) is neither planned nor named as built: add it to plannedCollections", n, r.name)
		}
	}
}

func TestPlannedRowsAreNotBuilt(t *testing.T) {
	m, err := Build(Sources{})
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, r := range m.Rows {
		if r.Kind != "planned" {
			continue
		}
		n++
		if r.Implemented || len(r.Gaps) != 0 || r.Persisted != nil || r.Title == "" {
			t.Errorf("%s: a planned row must be not implemented, with no gaps, nothing persisted and a title: %+v", r.ID, r)
		}
		for name, d := range map[string]DoorState{"chart": r.Doors.Chart, "mcp": r.Doors.MCP, "cli": r.Doors.CLI, "salt": r.Doors.Salt} {
			if d.State != "not_applicable" || len(d.Reason) < 12 {
				t.Errorf("%s: door %s = %+v, want not_applicable with a reason", r.ID, name, d)
			}
		}
	}
	if n != len(plannedCollections) {
		t.Errorf("%d planned rows in the matrix, %d in the table", n, len(plannedCollections))
	}
}
