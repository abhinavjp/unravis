package matrix

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/blackbox"
)

var update = flag.Bool("update", false, "rewrite docs/blackbox/collection-matrix.json")

// TestMatrixFile is the file's contract: a change to any registry this package reads shows up as a diff of one
// generated JSON file. Update it on purpose (go test ./internal/blackbox/matrix -run TestMatrixFile -update) and
// say why in the PR.
// BL-1171: the collection matrix is generated and current.
func TestMatrixFile(t *testing.T) {
	m, err := Build(Sources{})
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	data = append(data, '\n')

	root, err := repoRoot()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "docs", "blackbox", "collection-matrix.json")

	if *update {
		if err := os.WriteFile(path, data, 0o644); err != nil { //nolint:gosec // the generated matrix is a public repo file, 0644 like every doc
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path) //nolint:gosec // a fixed path inside the repo
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	// A Windows checkout may turn the file's line ends into CRLF; the content is what counts.
	want = bytes.ReplaceAll(want, []byte("\r\n"), []byte("\n"))
	if !bytes.Equal(want, data) {
		t.Fatalf("docs/blackbox/collection-matrix.json is stale: run `go test ./internal/blackbox/matrix -run TestMatrixFile -update`")
	}
}

// TestEveryRegisteredCollectionIsARow walks the real registries directly (not the generated JSON) and fails if
// Build left any of them out of the matrix.
func TestEveryRegisteredCollectionIsARow(t *testing.T) {
	m, err := Build(Sources{})
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]bool{}
	for _, r := range m.Rows {
		ids[r.ID] = true
	}

	for _, g := range blackbox.RegisteredGroups() {
		if !ids["group:"+g.Name] {
			t.Errorf("missing row for recorder group %q", g.Name)
		}
	}
	for _, c := range blackbox.Catalogue() {
		if c.Group == "" && !ids["catalogue:"+c.ID] {
			t.Errorf("missing row for standalone catalogue id %q", c.ID)
		}
	}
	for name := range bbsql.SampleKinds {
		if !ids["sqlkind:"+name] {
			t.Errorf("missing row for served SQL kind %q", name)
		}
	}
	for name := range bbsql.NotServedKinds {
		if !ids["sqlkind:"+name] {
			t.Errorf("missing row for withheld SQL kind %q", name)
		}
	}
	for _, sel := range realSQLSelectors() {
		if !ids["sqlselector:"+sel] {
			t.Errorf("missing row for SQL selector %q", sel)
		}
	}
}

// TestFakeGroupDetected proves the coverage test above would actually catch a real omission: a recorder group
// that no door's list has ever heard of must appear as its own row, with every door reported "no" and every door
// listed in gaps.
func TestFakeGroupDetected(t *testing.T) {
	const fakeName = "zzFakeGroupNoDoorKnows"
	src := Sources{
		Groups: func() []GroupInfo {
			return append(realGroups(), GroupInfo{Name: fakeName, Optional: true})
		},
	}
	m, err := Build(src)
	if err != nil {
		t.Fatal(err)
	}
	var row *Row
	for i := range m.Rows {
		if m.Rows[i].ID == "group:"+fakeName {
			row = &m.Rows[i]
		}
	}
	if row == nil {
		t.Fatal("fake group did not get a row")
	}
	wantGaps := []string{"chart", "mcp", "codemode", "cli", "opsReader", "coverage", "salt"}
	if !reflect.DeepEqual(row.Gaps, wantGaps) {
		t.Errorf("gaps for an unknown group = %v, want every door: %v", row.Gaps, wantGaps)
	}
}

// TestKnownDoorGapsAreListed pins the chart and MCP series door gaps this work order found and did not fix.
// Delete a name from the matching set below (and from the work order's own list) the day its door is fixed: this
// test then fails because the actual set of gaps no longer equals the pinned one, which is the point.
func TestKnownDoorGapsAreListed(t *testing.T) {
	m, err := Build(Sources{})
	if err != nil {
		t.Fatal(err)
	}

	gotChart := map[string]bool{}
	gotMCP := map[string]bool{}
	for _, r := range m.Rows {
		if r.Kind != "group" {
			continue
		}
		name := strings.TrimPrefix(r.ID, "group:")
		for _, g := range r.Gaps {
			switch g {
			case "chart":
				gotChart[name] = true
			case "mcp":
				gotMCP[name] = true
			}
		}
	}

	// The server facts are shown by the Server details screen (groupDoorOverrides); the watched paths have no screen yet.
	wantChart := map[string]bool{
		"paths": true,
	}
	wantMCP := map[string]bool{}

	if !reflect.DeepEqual(gotChart, wantChart) {
		t.Errorf("chart door gaps (groups) = %v, want %v", gotChart, wantChart)
	}
	if !reflect.DeepEqual(gotMCP, wantMCP) {
		t.Errorf("mcp door gaps (groups) = %v, want %v", gotMCP, wantMCP)
	}
}
