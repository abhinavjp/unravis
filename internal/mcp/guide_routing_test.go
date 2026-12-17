package mcp

import (
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// GAP-35 (BL-610): the guide places every tool, and MCP.md says the real number of tools.

func TestGuideRoutingNamesEveryToolOfTheCatalog(t *testing.T) {
	routing := guideRouting
	for _, d := range allTools() {
		name := d["name"].(string)
		if !regexp.MustCompile(`\b` + regexp.QuoteMeta(name) + `\b`).MatchString(routing) {
			t.Errorf("the guide's 'Which tool for which question' does not place %s: add it to guide_routing.go", name)
		}
	}
	for _, name := range regexp.MustCompile(`\b(?:audit|blackbox|connections|servers|cases|ops|logs|diag)_[a-z_]+\b`).FindAllString(routing, -1) {
		found := false
		for _, d := range allTools() {
			found = found || d["name"] == name
		}
		if !found {
			t.Errorf("the guide names %s, which is not a tool", name)
		}
	}
	got := guideAnswer()
	if !strings.Contains(got, "## Which tool for which question") || !strings.Contains(got, "## What has no door yet") || !strings.Contains(got, "## What Unravis offers an AI client") {
		t.Errorf("the guide answer lacks a part")
	}
}

// MCP.md says how many tools there are; the number is checked against the catalog (run: go test ./internal/mcp -run TestMCPDocSaysTheRealToolCount -update).
func TestMCPDocSaysTheRealToolCount(t *testing.T) {
	raw, err := os.ReadFile("../../MCP.md")
	if err != nil {
		t.Skipf("MCP.md is not here: %v", err)
	}
	re := regexp.MustCompile(`provides (\d+) MCP tools`)
	m := re.FindSubmatch(raw)
	want := strconv.Itoa(len(allTools()))
	if m == nil {
		t.Fatalf("MCP.md does not say 'provides N MCP tools'")
	}
	if string(m[1]) != want {
		t.Errorf("MCP.md says %s tools, the catalog has %s: change the number in the first paragraph of MCP.md", m[1], want)
	}
}
