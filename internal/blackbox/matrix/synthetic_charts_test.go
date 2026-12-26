package matrix

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// journeyMustProve is the sentence a chart door carries when the door list cannot say and a journey test has to (build.go).
const journeyMustProve = "a journey test must prove it"

// The synthetic chart evidence (docs/blackbox/synthetic-charts.json, written by the chart journey in internal/server) covers exactly
// the rows this builder says have a chart or leaves to a journey: a new such row with no proof, or a proof for a row that is gone,
// fails here by its id. The journey itself cannot import this package (this package imports internal/server), so this is the half
// that holds the file against the builder.
func TestSyntheticChartEvidenceMatchesTheMatrix(t *testing.T) {
	m, err := Build(Sources{})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{}
	for _, r := range m.Rows {
		c := r.Doors.Chart
		if r.Implemented && (c.State == "yes" || c.State == "not_applicable" && strings.Contains(c.Reason, journeyMustProve)) {
			want[r.ID] = true
		}
	}
	root, err := repoRoot()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(root, "docs", "blackbox", "synthetic-charts.json")) //nolint:gosec // a fixed path inside the repo
	if err != nil {
		t.Fatal(err)
	}
	var ev struct {
		Charts   []struct{ ID, How string }    `json:"charts"`
		NotDrawn []struct{ ID, Reason string } `json:"notDrawn"`
	}
	if err := json.Unmarshal(raw, &ev); err != nil {
		t.Fatal(err)
	}
	have := map[string]bool{}
	for _, c := range ev.Charts {
		if c.How == "" || have[c.ID] {
			t.Errorf("%s: listed twice or without how it was proven", c.ID)
		}
		have[c.ID] = true
	}
	for _, c := range ev.NotDrawn {
		if len(c.Reason) < 12 || have[c.ID] {
			t.Errorf("%s: not drawn needs a reason and cannot also be proven", c.ID)
		}
		have[c.ID] = true
	}
	var problems []string
	for id := range want {
		if !have[id] {
			problems = append(problems, id+": the matrix says it has a chart and the synthetic journey has no proof for it")
		}
	}
	for id := range have {
		if !want[id] {
			problems = append(problems, id+": listed in the evidence file but the matrix has no chart claim for it")
		}
	}
	sort.Strings(problems)
	for _, p := range problems {
		t.Error(p + " (regenerate: SYNTH_EVIDENCE_WRITE=1 go test ./internal/server -run TestSynthChartJourneyDrawsEveryMatrixRow)")
	}
}

// The server facts have a chart door through the Server details screen, and so have the watched paths, which ride on the same route
// answer and are listed by the same screen (BL-1178).
func TestFactsChartDoorIsTheServerDetailsScreen(t *testing.T) {
	m, err := Build(Sources{})
	if err != nil {
		t.Fatal(err)
	}
	doors := map[string]Doors{}
	for _, r := range m.Rows {
		doors[r.ID] = r.Doors
	}
	facts := doors["group:facts"]
	if facts.Chart.State != "yes" || !strings.Contains(facts.Chart.Reason, "BL-1325") || !strings.Contains(facts.Chart.Reason, "ServerDetails.svelte") || !strings.Contains(facts.Chart.Reason, "blackbox_facts.go") {
		t.Errorf("group:facts chart = %+v", facts.Chart)
	}
	if facts.MCP.State != "yes" {
		t.Errorf("group:facts mcp = %+v: the facts tool override was lost", facts.MCP)
	}
	paths := doors["group:paths"]
	if paths.Chart.State != "yes" || !strings.Contains(paths.Chart.Reason, "Logs and settings files") || !strings.Contains(paths.Chart.Reason, "blackbox_facts.go") || paths.MCP.State != "yes" {
		t.Errorf("group:paths chart %+v, mcp %+v", paths.Chart, paths.MCP)
	}
	root, err := repoRoot()
	if err != nil {
		t.Fatal(err)
	}
	// The hand-asserted door of the paths holds only while the screen reads them from the facts answer.
	for rel, want := range map[string]string{"web/src/components/ServerDetails.svelte": "pathsModel(answer?.paths)", "web/src/lib/serverDetails.ts": "pathsAt"} {
		src, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel))) //nolint:gosec // a fixed path inside the repo
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(src), want) {
			t.Errorf("%s no longer reads the watched paths (%s): the hand-asserted chart door of group:paths is stale", rel, want)
		}
	}
	lib, _ := os.ReadFile(filepath.Join(root, "web", "src", "lib", "serverDetails.ts")) //nolint:gosec // a fixed path inside the repo
	if !strings.Contains(string(lib), "/facts") {
		t.Errorf("web/src/lib/serverDetails.ts no longer reads the facts route: the hand-asserted chart door of group:facts is stale")
	}
}
