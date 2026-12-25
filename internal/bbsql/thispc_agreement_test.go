package bbsql

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

type thisPCTable struct {
	Machine struct {
		Names, Addresses, Aliases []string
	}
	Rows []struct {
		Input string
		Go    bool
		Page  bool
	}
}

// HOTFIX-TRUST (BL-1208): the form and the server had two rules for "this PC" and no test compared them. This table is read by this test (the
// server rule, bbsql.ThisPCServer) and by web/tests/blackbox.status.advice.test.cjs (the page rule), so a change to either that leaves the other
// behind fails one of them.
func TestThisPCServerAgreesWithTheSharedTable(t *testing.T) {
	raw, err := os.ReadFile("testdata/this-pc-table.json")
	if err != nil {
		t.Fatal(err)
	}
	var table thisPCTable
	if err := json.Unmarshal(raw, &table); err != nil {
		t.Fatal(err)
	}
	own := map[string]bool{}
	for _, group := range [][]string{table.Machine.Names, table.Machine.Addresses, table.Machine.Aliases} {
		for _, n := range group {
			own[strings.ToLower(n)] = true
		}
	}
	t.Cleanup(SetThisMachineHostForTest(func(h string) bool { return own[strings.ToLower(h)] }))
	if len(table.Rows) < 30 {
		t.Fatalf("the table has %d rows", len(table.Rows))
	}
	for _, row := range table.Rows {
		if got := ThisPCServer(row.Input); got != row.Go {
			t.Errorf("ThisPCServer(%q) = %v, the table says %v", row.Input, got, row.Go)
		}
		if row.Page && !row.Go {
			t.Errorf("%q: the page would call it this PC and the server would not", row.Input)
		}
	}
}
