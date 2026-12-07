package cmdtree

import "testing"

// TestBL961BlackboxReads is the named proof of BL-961 for the completeness gate: it runs the read path of each of the three verbs
// (status, series, events) and their error paths through the real command line, handler and MCP bridge code, over a fake dashboard.
// Built, not live-verified: no real recorder was read.
func TestBL961BlackboxReads(t *testing.T) {
	for name, fn := range map[string]func(*testing.T){
		"status":        TestBlackboxStatusLists,
		"status one":    TestBlackboxStatusOne,
		"status none":   TestBlackboxStatusNoneSaved,
		"series":        TestBlackboxSeriesReads,
		"events":        TestBlackboxEventsReads,
		"errors":        TestBlackboxReadErrors,
		"required flag": TestBlackboxReadsNeedTheirFlags,
	} {
		t.Run(name, fn)
	}
}
