package mcp

import (
	"strings"
	"testing"

	"api-audit-explorer/internal/audit"
)

// WO15-F01: a headline that names "User 12" while "User 1" is also a concentration row must read the label of user 12, whole, every time.
// The old code replaced the rename entries one by one in map order, so "User 1" could match inside "User 12" and leave "User hidden-12"
// (a label of nobody that carries the last digit of the real id).
func TestPatternsHeadlineUserIDsArePrefixSafe(t *testing.T) {
	b := newBridge(nil, nil) // the identifiers switch is off
	report := audit.PatternReport{
		Concentration: []audit.Concentration{
			{Dimension: audit.ConcentrationUser, Key: "1", StallN: 5, AllN: 50, Episodes: 3},
			{Dimension: audit.ConcentrationUser, Key: "12", StallN: 5, AllN: 50, Episodes: 3},
		},
		Findings: []audit.Finding{
			{Rule: "A3", Label: audit.EvidenceCorrelation, Headline: "User 12 had 80% of stall requests but 10% of all requests in this window (8x its traffic share).", N: 5},
			{Rule: "A3", Label: audit.EvidenceCorrelation, Headline: "User 777 had 80% of stall requests.", N: 5},
		},
	}
	for i := 0; i < 40; i++ { // map order is random: one run of the old code passed about half the time
		out := b.patternsAnswer(audit.PatternInput{}, report)
		findings := out["findings"].([]audit.Finding)
		conc := out["concentration"].([]PatternConcentration)
		label12 := conc[1].Key
		if conc[0].Key == label12 || !strings.HasPrefix(label12, "hidden-") {
			t.Fatalf("labels %q and %q", conc[0].Key, label12)
		}
		if want := "User " + label12 + " had 80%"; !strings.HasPrefix(findings[0].Headline, want) {
			t.Fatalf("headline %q, want it to start with %q", findings[0].Headline, want)
		}
		if h := findings[1].Headline; !strings.HasPrefix(h, "User hidden had") || strings.Contains(h, "777") {
			t.Fatalf("a user the rows do not list leaks: %q", h)
		}
	}
	// With the identifiers switch on the headline is passed as it is.
	shown := newBridge(nil, nil, WithIdentifiers(true))
	if h := shown.patternsAnswer(audit.PatternInput{}, report)["findings"].([]audit.Finding)[0].Headline; !strings.HasPrefix(h, "User 12 had") {
		t.Fatalf("identifiers allowed: %q", h)
	}
}
