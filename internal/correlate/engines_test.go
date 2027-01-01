package correlate

import (
	"testing"

	"api-audit-explorer/internal/blackbox"
)

// BL-1172: the .NET, SQL memory and HTTP.sys readings are named, ruled out or said to be unreadable.
func TestBL1172FigureSuspects(t *testing.T) {
	quiet := func(m int, s *blackbox.Sample) {
		s.CLR = &blackbox.CLRGroup{Targets: []blackbox.CLRTarget{{Target: "api", PctTimeInGC: f(2)}}}
		s.SQLHost = &blackbox.SQLHostGroup{Instances: []blackbox.SQLHostInstance{{Instance: "MSSQLSERVER", MemoryGrantsPending: f(0)}}}
	}
	r := Run(input(quiet))
	want(t, r, "dotnetGC", RuledOut, "")
	want(t, r, "sqlMemory", RuledOut, "")
	loud := Run(input(func(m int, s *blackbox.Sample) {
		quiet(m, s)
		if m >= 40 {
			s.CLR.Targets[0].PctTimeInGC = f(45)
			s.SQLHost.Instances[0].MemoryGrantsPending, s.SQLHost.Instances[0].PageLifeExpectancy = f(3), f(12)
			s.HTTPErr = &blackbox.HTTPErrGroup{Lines: 20, Status: 20, Pools: map[string]int{"api": 20}}
		}
	}))
	want(t, loud, "dotnetGC", Named, "api")
	want(t, loud, "sqlMemory", Named, "MSSQLSERVER")
	web := want(t, loud, "webRequests", Named, "api")
	if len(web.Evidence) == 0 || web.Evidence[0].Collection != "httpErr" {
		t.Errorf("evidence %+v", web.Evidence)
	}
	none := Run(input(nil))
	for _, id := range []string{"dotnetGC", "sqlMemory"} {
		if s := want(t, none, id, CannotTell, ""); s.Reason != ReasonNotRecorded {
			t.Errorf("%s: reason %q", id, s.Reason)
		}
	}
}
