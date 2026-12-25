package server

import (
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/correlate"
)

// R-08: the host lane's feeder hands over the busiest core, the pools' recycle totals and the event counts by provider and
// id. A storage driver's 129 is marked as a storage reset, Time-Service 129 is not, and the events of a round whose host
// read was skipped are kept (on the next sample, with their own time) without filling the hole.
func TestR08_HostSamplesCarryEventsCoreAndRecycles(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	cpu, core, rec := 20.0, 99.0, 4.0
	ev := func(prov uint8, id uint32) blackbox.EventEntry {
		return blackbox.EventEntry{Channel: 1, Provider: prov, EventID: id, Level: 3, Count: 2, T: t0}
	}
	storvsc, timeSvc := blackbox.EventProviderCode("storvsc"), blackbox.EventProviderCode("Microsoft-Windows-Time-Service")
	in := []blackbox.Sample{
		{T: t0, CPU: &cpu, DiskCPU: &blackbox.DiskCPUGroup{CPU: &blackbox.CPUSplit{MaxCorePct: &core}},
			HTTP:   &blackbox.HTTPGroup{Pools: []blackbox.AppPoolWAS{{Pool: "Shop", Recycles: &rec}, {Pool: "NoReading"}}},
			Events: &blackbox.EventsGroup{Events: []blackbox.EventEntry{ev(storvsc, 129), ev(timeSvc, 129)}}},
		{T: t0.Add(15 * time.Second), Missing: []string{blackbox.MissingHostSlow},
			Events: &blackbox.EventsGroup{Events: []blackbox.EventEntry{ev(blackbox.EventProviderUnlisted, 129)}}},
		{T: t0.Add(30 * time.Second), CPU: &cpu},
	}
	out := correlate.HostSamples(in)
	if len(out) != 2 {
		t.Fatalf("%d samples, want 2 (the skipped round leaves its hole)", len(out))
	}
	a := out[0]
	if a.MaxCorePct == nil || *a.MaxCorePct != 99 || a.PoolRecycles["shop"] != 4 || len(a.PoolRecycles) != 1 {
		t.Fatalf("core %v recycles %v", a.MaxCorePct, a.PoolRecycles)
	}
	if len(a.Events) != 2 || !a.Events[0].StorageDriver || a.Events[0].Provider != "storvsc" || a.Events[1].StorageDriver {
		t.Fatalf("events %+v", a.Events)
	}
	b := out[1]
	if b.MaxCorePct != nil || len(b.Events) != 1 || !b.Events[0].StorageDriver || b.Events[0].Provider != "" || b.Events[0].Code != blackbox.EventProviderUnlisted {
		t.Fatalf("carried events %+v core %v", b.Events, b.MaxCorePct)
	}
}

// Fresh review of R-08: when every round in the range was host-skipped, the events still reach the host lane, on a sample
// with no time, so the gap check sees no host reading at all.
func TestR08_EventsSurviveWhenEveryRoundIsHostSkipped(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	ev := blackbox.EventEntry{Channel: 1, Provider: blackbox.EventProviderCode("storvsc"), EventID: 129, Level: 3, Count: 1, T: t0}
	in := []blackbox.Sample{{T: t0, Missing: []string{blackbox.MissingHostSlow}, Events: &blackbox.EventsGroup{Events: []blackbox.EventEntry{ev}}}}
	out := correlate.HostSamples(in)
	if len(out) != 1 || !out[0].T.IsZero() || out[0].CPU != nil || len(out[0].Events) != 1 || !out[0].Events[0].T.Equal(t0) {
		t.Fatalf("samples %+v", out)
	}
}
