package correlate

import (
	"testing"

	"api-audit-explorer/internal/blackbox"
)

func routeSample(m int, slow, failed uint64) blackbox.Sample {
	return blackbox.Sample{T: at(m), IISLog: &blackbox.IISLogGroup{Sites: []blackbox.IISLogSite{{
		Name:         "W3SVC1",
		IISLogCounts: &blackbox.IISLogCounts{Requests: 100},
		Routes: &blackbox.IISLogRoutes{List: []blackbox.IISLogRoute{{Method: "GET", Route: "/api/payroll",
			IISLogRouteFigures: blackbox.IISLogRouteFigures{IISLogCounts: &blackbox.IISLogCounts{Requests: 100, Status5xx: failed}, IISLogTimes: &blackbox.IISLogTimes{Timed: 100, Over1s: slow}, Hist: []uint64{0, 100}}}}},
	}}}}
}

// BL-1172: the web route suspect names a slow or failing route, rules it out only when every counted request was split, and says
// why it cannot tell.
func TestBL1172WebRouteSuspect(t *testing.T) {
	build := func(slow, failed uint64) Input {
		return input(func(m int, x *blackbox.Sample) {
			if m < 30 {
				x.IISLog = routeSample(m, 0, 0).IISLog
				return
			}
			x.IISLog = routeSample(m, slow, failed).IISLog
		})
	}
	s := want(t, Run(build(5, 0)), "webRoutes", Named, "W3SVC1 GET /api/payroll")
	if len(s.Evidence) == 0 || !s.Evidence[0].HostSay || !s.HostKey {
		t.Errorf("the route is the host's word: %+v", s)
	}
	want(t, Run(build(0, 3)), "webRoutes", Named, "W3SVC1 GET /api/payroll")
	want(t, Run(build(0, 0)), "webRoutes", RuledOut, "")
	gap := build(0, 0)
	for i := range gap.Samples {
		gap.Samples[i].IISLog.Sites[0].Routes = nil
	}
	if s := want(t, Run(gap), "webRoutes", CannotTell, ""); s.Reason != ReasonNotRecorded {
		t.Errorf("reason %q", s.Reason)
	}
}
