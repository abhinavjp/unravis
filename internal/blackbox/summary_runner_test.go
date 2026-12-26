package blackbox

import "testing"

// The per-minute summaries are on by default (BL-1009, owner decision D-1 A), so every recorder a test builds would start
// summary passes on its own goroutine once its clock passes an hour. Most tests never stop their recorder: a pass left
// running would write into a temp folder that is being removed and would count in another test's allocation numbers. So in
// this package's tests a pass does nothing unless the test asks for the real runner (realSummaryRunner). The default itself
// is tested by TestBL1009RecorderWritesSummariesOnlyWhenAsked.
func init() { summaryRunner = func(func()) {} }

// realSummaryRunner gives the test the recorder's real summary runner.
func realSummaryRunner(t *testing.T) {
	t.Helper()
	was := summaryRunner
	summaryRunner = runBelowNormal
	t.Cleanup(func() { summaryRunner = was })
}
