package investigate

import (
	"strings"
	"testing"
	"time"
)

// R-08 scenario tests: the recorder's newer evidence reaches the host lanes. Each lane lights only on evidence inside the
// incident window; with no evidence it stays unanswered (cannot test), never No.

// calmWith is a calm hour of samples with extra fields set by f.
func calmWith(f func(*HostSample)) []HostSample {
	ss := hostSamples(hostT0, hostT0.Add(60*time.Minute), calm, nil)
	for i := range ss {
		f(&ss[i])
	}
	return ss
}

// withEvent puts one event count on the sample nearest at.
func withEvent(ss []HostSample, at time.Time, e HostEvent) []HostSample {
	for i := range ss {
		if !ss[i].T.Before(at) {
			e.T = at
			ss[i].Events = append(ss[i].Events, e)
			return ss
		}
	}
	return ss
}

func TestR08_StorageResetBurstInWindowLightsH6(t *testing.T) {
	inc := hostT0.Add(45 * time.Minute)
	ss := calmWith(func(*HostSample) {})
	for k := 0; k < 4; k++ {
		ss = withEvent(ss, inc.Add(time.Duration(k)*time.Minute), HostEvent{Provider: "storvsc", Code: 64, ID: 129, Count: 2, StorageDriver: true})
	}
	res := HostLane(hostInput(), hostH(ss))
	if res.Lanes["H6"] != Yes {
		t.Fatalf("H6 = %v (%s)", res.Lanes["H6"], res.Note)
	}
	if res.Lanes["H1"] != No {
		t.Fatalf("H1 = %v: a calm CPU must still read flat", res.Lanes["H1"])
	}
	// An unlisted source's 129 (usually an unlisted storage driver) also lights it.
	ss = withEvent(calmWith(func(*HostSample) {}), inc, HostEvent{Code: 254, ID: 129, Count: 1, StorageDriver: true})
	if res := HostLane(hostInput(), hostH(ss)); res.Lanes["H6"] != Yes || !strings.Contains(res.Note, "does not list") {
		t.Fatalf("unlisted 129: H6 = %v (%s)", res.Lanes["H6"], res.Note)
	}
}

func TestR08_TimeServiceAndOutOfWindowEventsDoNotLight(t *testing.T) {
	ss := calmWith(func(*HostSample) {})
	ss = withEvent(ss, hostT0.Add(45*time.Minute), HostEvent{Provider: "Microsoft-Windows-Time-Service", Code: 17, ID: 129, Count: 5})
	ss = withEvent(ss, hostT0.Add(10*time.Minute), HostEvent{Provider: "storvsc", Code: 64, ID: 129, Count: 9, StorageDriver: true}) // reference window
	ss = withEvent(ss, hostT0.Add(10*time.Minute), HostEvent{Provider: "Microsoft-Windows-WAS", Code: 5, ID: 5002, Count: 1})
	res := HostLane(hostInput(), hostH(ss))
	for _, id := range []string{"H3", "H4", "H6"} {
		if v, ok := res.Lanes[id]; ok {
			t.Errorf("%s = %v, want unanswered", id, v)
		}
	}
}

func TestR08_NoEvidenceIsCannotTestNeverNo(t *testing.T) {
	res := HostLane(hostInput(), hostH(calmWith(func(*HostSample) {})))
	for _, id := range []string{"H2", "H3", "H4", "H5", "H6"} {
		if v, ok := res.Lanes[id]; ok {
			t.Errorf("%s = %v with no evidence, want unanswered (cannot test)", id, v)
		}
	}
	in := hostInput()
	in.ApplyHost(hostH(calmWith(func(*HostSample) {})))
	for _, id := range []string{"H3", "H4", "H6"} {
		if v, ok := in.Lanes[id]; ok {
			t.Errorf("ApplyHost set %s = %v without evidence", id, v)
		}
	}
}

func TestR08_WASEventOrRecycleRiseLightsH3(t *testing.T) {
	ss := withEvent(calmWith(func(*HostSample) {}), hostT0.Add(50*time.Minute), HostEvent{Provider: "Microsoft-Windows-WAS", Code: 5, ID: 5002, Count: 1})
	if res := HostLane(hostInput(), hostH(ss)); res.Lanes["H3"] != Yes {
		t.Fatalf("WAS 5002: H3 = %v", res.Lanes["H3"])
	}
	for _, id := range []uint32{5011, 5013, 5074, 5186} {
		ss := withEvent(calmWith(func(*HostSample) {}), hostT0.Add(50*time.Minute), HostEvent{Provider: "Microsoft-Windows-WAS", Code: 5, ID: id, Count: 1})
		if res := HostLane(hostInput(), hostH(ss)); res.Lanes["H3"] != Yes {
			t.Errorf("WAS %d: H3 = %v", id, res.Lanes["H3"])
		}
	}
	// A WAS id that is not a recycle or failure does not light it.
	ss = withEvent(calmWith(func(*HostSample) {}), hostT0.Add(50*time.Minute), HostEvent{Provider: "Microsoft-Windows-WAS", Code: 5, ID: 5057, Count: 1})
	if res := HostLane(hostInput(), hostH(ss)); res.Lanes["H3"] == Yes {
		t.Fatal("WAS 5057 lit H3")
	}
	// The pool's recycle total steps up inside the incident window.
	step := hostT0.Add(42 * time.Minute)
	ss = calmWith(func(s *HostSample) {
		v := 7.0
		if !s.T.Before(step) {
			v = 8
		}
		s.PoolRecycles = map[string]float64{"apppool": v}
	})
	if res := HostLane(hostInput(), hostH(ss)); res.Lanes["H3"] != Yes {
		t.Fatalf("recycle rise: H3 = %v (%s)", res.Lanes["H3"], res.Note)
	}
	// A flat total, or one that falls (WAS restarted), is not a recycle.
	ss = calmWith(func(s *HostSample) {
		v := 7.0
		if !s.T.Before(step) {
			v = 0
		}
		s.PoolRecycles = map[string]float64{"apppool": v}
	})
	if res := HostLane(hostInput(), hostH(ss)); res.Lanes["H3"] == Yes {
		t.Fatal("a falling recycle total lit H3")
	}
}

func TestR08_PortExhaustionOrDNSTimeoutLightsH4(t *testing.T) {
	for _, e := range []HostEvent{{Provider: "Tcpip", Code: 15, ID: 4227, Count: 3}, {Provider: "Tcpip", Code: 15, ID: 4231, Count: 1},
		{Provider: "Microsoft-Windows-DNS-Client", Code: 20, ID: 1014, Count: 2}} {
		ss := withEvent(calmWith(func(*HostSample) {}), hostT0.Add(35*time.Minute), e)
		if res := HostLane(hostInput(), hostH(ss)); res.Lanes["H4"] != Yes {
			t.Errorf("%s %d: H4 = %v", e.Provider, e.ID, res.Lanes["H4"])
		}
	}
}

func TestR08_OneCorePeggedUnderLowTotalLightsH1(t *testing.T) {
	from := hostT0.Add(40 * time.Minute)
	ss := calmWith(func(s *HostSample) {
		v := 30.0
		if !s.T.Before(from) {
			v = 100
		}
		s.MaxCorePct = &v
	})
	res := HostLane(hostInput(), hostH(ss))
	if res.Lanes["H1"] != Yes || res.Onset == nil || !res.Onset.Equal(from) {
		t.Fatalf("H1 = %v onset %v (%s)", res.Lanes["H1"], res.Onset, res.Note)
	}
	// One pegged minute is not a run: the host is not called flat either.
	ss = calmWith(func(s *HostSample) {
		v := 30.0
		if !s.T.Before(from) && s.T.Before(from.Add(time.Minute)) {
			v = 100
		}
		s.MaxCorePct = &v
	})
	if res := HostLane(hostInput(), hostH(ss)); res.Lanes["H1"] != Unknown {
		t.Fatalf("one pegged minute: H1 = %v, want unknown (%s)", res.Lanes["H1"], res.Note)
	}
	// No per-core reading: unchanged behaviour (flat).
	if res := HostLane(hostInput(), hostH(calmWith(func(*HostSample) {}))); res.Lanes["H1"] != No {
		t.Fatalf("no per-core reading: H1 = %v", res.Lanes["H1"])
	}
}

// An event in the window lights its lane even when the CPU readings are too few to read H1.
func TestR08_EventLanesDoNotNeedCPUCoverage(t *testing.T) {
	var ss []HostSample
	ss = append(ss, HostSample{T: hostT0.Add(45 * time.Minute), Events: []HostEvent{{Provider: "storvsc", Code: 64, ID: 129, Count: 1, T: hostT0.Add(45 * time.Minute), StorageDriver: true}}})
	res := HostLane(hostInput(), hostH(ss))
	if res.Lanes["H1"] != Unknown || res.Lanes["H6"] != Yes {
		t.Fatalf("H1 %v H6 %v", res.Lanes["H1"], res.Lanes["H6"])
	}
}
