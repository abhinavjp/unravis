package bbsource

import (
	"strings"
	"testing"

	"api-audit-explorer/internal/evidence"
	"api-audit-explorer/internal/importer"
)

const groupLine = `{"v":1,"run":"r","seq":2,"t":"2001-09-09T01:47:00Z","cpu":5,` +
	`"sqlHost":{"instances":[{"instance":"PROD2","batchRequestsPerSec":120,"pageLifeExpectancy":3000,"deadlocksPerSec":0},` +
	`{"instance":"MSSQLSERVER","batchRequestsPerSec":80,"memoryGrantsPending":2}]},` +
	`"http":{"queues":[{"pool":"Pool A","currentQueueSize":3,"maxQueueItemAge":1500,"rejectedRequests":0}]},` +
	`"iis":{"workers":[{"pool":"Pool A","pid":4,"activeRequests":7,"pingLatencyMs":12},{"pool":"Pool A","pid":9,"activeRequests":1}]},` +
	`"tcp":{"retransmitsPerSec":1.5,"outboundQueue":0}}` + "\n"

func find(evs []evidence.Event, object, counter, sqlinst string) *evidence.Event {
	for i := range evs {
		a := evs[i].Attrs
		if evs[i].Kind == KindCounter && a["object"] == object && a["counter"] == counter && a["sqlinstance"] == sqlinst {
			return &evs[i]
		}
	}
	return nil
}

func TestGroupsBecomeCountersWithTheWindowsNames(t *testing.T) {
	evs, rep, err := parse(t, good+groupLine, importer.Options{})
	if err != nil {
		t.Fatal(err)
	}
	// Two SQL instances are told apart by their place (the default instance first), never by name.
	p1, p2 := find(evs, "SQLServer:SQL Statistics", "Batch Requests/sec", "1"), find(evs, "SQLServer:SQL Statistics", "Batch Requests/sec", "2")
	if p1 == nil || p2 == nil || *p1.Value != 80 || *p2.Value != 120 {
		t.Fatalf("batch requests: %v %v", p1, p2)
	}
	for _, e := range evs {
		for _, v := range e.Attrs {
			if strings.Contains(v, "PROD") || strings.Contains(v, "Pool") || strings.Contains(v, "MSSQL") {
				t.Errorf("an instance name reached the timeline: %v", e.Attrs)
			}
		}
	}
	if e := find(evs, "SQLServer:Buffer Manager", "Page life expectancy", "2"); e == nil || *e.Value != 3000 || e.Unit != "" {
		t.Errorf("page life expectancy: %+v", e)
	}
	if e := find(evs, "SQLServer:Locks", "Number of Deadlocks/sec", "2"); e == nil || *e.Value != 0 || e.Attrs["instance"] != "_Total" {
		t.Errorf("a zero that was read stays a zero: %+v", e)
	}
	if find(evs, "SQLServer:Locks", "Lock Waits/sec", "1") != nil {
		t.Error("a figure that was not read became an event")
	}
	if e := find(evs, "HTTP Service Request Queues", "MaxQueueItemAge", ""); e == nil || *e.Value != 1500 || e.Attrs["instance"] != "queue-1" {
		t.Errorf("http queue: %+v", e)
	}
	if e := find(evs, "HTTP Service Request Queues", "RejectedRequests", ""); e == nil {
		t.Error("the HTTP.sys counter keeps the name the recorder reads")
	}
	// Two workers of one pool are two series, told apart by process id.
	seen := map[string]float64{}
	for _, e := range evs {
		if e.Attrs["object"] == "W3SVC_W3WP" && e.Attrs["counter"] == "Active Requests" {
			seen[e.Attrs["instance"]] = *e.Value
		}
	}
	if seen["pid-4"] != 7 || seen["pid-9"] != 1 || len(seen) != 2 {
		t.Errorf("iis workers: %v", seen)
	}
	if e := find(evs, "Blackbox IIS", "Worker Ping Latency (ms)", ""); e == nil || e.Unit != "ms" {
		t.Errorf("ping: %+v", e)
	}
	if e := find(evs, "Blackbox TCP", "Retransmits/sec", ""); e == nil || *e.Value != 1.5 || e.Unit != "per-sec" {
		t.Errorf("tcp: %+v", e)
	}
	// A single SQL instance is number 1, so a second one never renames it.
	one := `{"v":1,"run":"r","seq":3,"t":"2001-09-09T01:47:15Z","sqlHost":{"instances":[{"instance":"X","userConnections":9}]}}` + "\n"
	evs, _, _ = parse(t, good+one, importer.Options{})
	if e := find(evs, "SQLServer:General Statistics", "User Connections", "1"); e == nil || *e.Value != 9 {
		t.Errorf("single instance: %+v", e)
	}
	if !contains(rep.KnownGaps, GapGroupsNotRead) {
		t.Error("the groups still not read must be said")
	}
	ids := map[string]bool{}
	for _, e := range evs {
		if ids[e.EvidenceID] {
			t.Fatalf("duplicate evidence id %s", e.EvidenceID)
		}
		ids[e.EvidenceID] = true
	}
}

func TestABadGroupNumberLeavesOutOnlyThatNumber(t *testing.T) {
	bad := `{"v":1,"run":"r","seq":1,"t":"2001-09-09T01:47:00Z","cpu":5,"tcp":{"retransmitsPerSec":-3}}` + "\n"
	evs, rep, err := parse(t, bad+good2, importer.Options{Limits: importer.Limits{MaxRejectFraction: 1}})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Rejected != 1 || len(counters(evs, "% Processor Time")) != 2 || find(evs, "Blackbox TCP", "Retransmits/sec", "") != nil {
		t.Errorf("rejected %d, cpu events %d", rep.Rejected, len(counters(evs, "% Processor Time")))
	}
	starts := 0
	for _, e := range evs {
		if e.Kind == KindRunStart {
			starts++
		}
	}
	if starts != 1 {
		t.Errorf("%d run starts", starts)
	}
}

func TestTooManyInstancesAreCut(t *testing.T) {
	var b strings.Builder
	b.WriteString(`{"v":1,"run":"r","seq":1,"t":"2001-09-09T01:47:00Z","http":{"queues":[`)
	for i := 0; i < maxPools+30; i++ {
		if i > 0 {
			b.WriteString(",")
		}
		b.WriteString(`{"pool":"p` + itoa(int64(i)) + `","currentQueueSize":1}`)
	}
	b.WriteString("]}}\n")
	evs, rp, err := parse(t, b.String(), importer.Options{Limits: importer.Limits{MaxRejectFraction: 1}})
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, e := range evs {
		if e.Attrs["counter"] == "CurrentQueueSize" {
			n++
		}
	}
	if n != maxPools {
		t.Errorf("%d queue events, want the cap %d", n, maxPools)
	}
	if !contains(rp.KnownGaps, GapGroupCut) {
		t.Errorf("the cut must be said: %v", rp.KnownGaps)
	}
}

func TestPartialTCPSumsAreLeftOutAndSaid(t *testing.T) {
	data := `{"v":1,"run":"r","seq":1,"t":"2001-09-09T01:47:00Z","tcp":{"outboundQueue":3,"outboundQueuePartial":true,"discardedPerSec":1,"retransmitsPerSec":2}}` + "\n"
	evs, rep, err := parse(t, data, importer.Options{Limits: importer.Limits{MaxRejectFraction: 1}})
	if err != nil {
		t.Fatal(err)
	}
	if find(evs, "Blackbox TCP", "Outbound Queue", "") != nil || find(evs, "Blackbox TCP", "Discarded Packets/sec", "") == nil {
		t.Error("only the partial sum is left out")
	}
	if !contains(rep.KnownGaps, GapPartialSum) {
		t.Errorf("known gaps %v", rep.KnownGaps)
	}
}

func TestADamagedGroupCostsOnlyItself(t *testing.T) {
	data := `{"v":1,"run":"r","seq":1,"t":"2001-09-09T01:47:00Z","cpu":5,"tcp":"x","http":{"queues":"y"}}` + "\n"
	evs, rep, err := parse(t, data, importer.Options{Limits: importer.Limits{MaxRejectFraction: 1}})
	if err != nil {
		t.Fatal(err)
	}
	if len(counters(evs, "% Processor Time")) != 1 || rep.Rejected != 0 {
		t.Errorf("cpu events %d, rejected %d", len(counters(evs, "% Processor Time")), rep.Rejected)
	}
	if !contains(rep.KnownGaps, GapGroupDamaged) {
		t.Errorf("known gaps %v", rep.KnownGaps)
	}
}

const hostGroupLine = `{"v":1,"run":"r","seq":2,"t":"2001-09-09T01:47:00Z","cpu":5,` +
	`"aspnet":{"requestsQueued":2,"requestsCurrent":9,"requestsRejected":0,"requestWaitTimeMs":40,"applicationRestarts":1},` +
	`"memPressure":{"hardFaultsPerSec":3,"poolPagedBytes":1000,"poolNonPagedBytes":500,"pageFileUsagePct":12.5,"pagesPerSec":7,"pageFaultsPerSec":90,` +
	`"standbyBytes":4096,"modifiedBytes":64,"freeBytes":32},` +
	`"vm":{"balloonBytes":1048576},` +
	`"diskCpu":{"total":{"readMs":4,"writeMs":6},"disks":[{"name":"1 D:","readMs":20,"writesPerSec":4},{"name":"0 C:","readMs":5,"writeMs":8,"readsPerSec":2,"splitIOPerSec":1}],` +
	`"cpu":{"queueLength":3,"privilegedPct":10,"dpcPct":1,"interruptPct":2,"utilityPct":120,"perfPct":137.5,"contextSwitchesPerSec":5000}}}` + "\n"

func TestHostGroupsBecomeCountersWithTheWindowsNames(t *testing.T) {
	evs, rep, err := parse(t, good+hostGroupLine, importer.Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		object, counter, inst, unit string
		v                           float64
	}{
		{"ASP.NET", "Requests Queued", "", "", 2},
		{"ASP.NET", "Request Wait Time", "", "", 40},
		// Requests Rejected is a running total in Windows; the recorder gives a rate, so it is not filed as the Windows counter.
		{"Blackbox ASP.NET", "Requests Rejected", "", "per-sec", 0},
		{"ASP.NET", "Requests Current", "", "", 9},
		{"Memory", "Pages Input/sec", "", "", 3},
		{"Memory", "Pool Nonpaged Bytes", "", "", 500},
		{"Memory", "Free & Zero Page List Bytes", "", "", 32},
		{"Paging File", "% Usage", "_Total", "", 12.5},
		{"Blackbox Memory", "Standby Bytes", "", "bytes", 4096},
		{"Blackbox VM", "Memory Ballooned", "", "bytes", 1048576},
		{"System", "Processor Queue Length", "", "", 3},
		{"Processor", "% Privileged Time", "_Total", "", 10},
		{"Processor Information", "% Processor Utility", "_Total", "", 120},
		// The processor speed against its normal speed: a boost above 100 is kept as it is.
		{"Processor Information", "% Processor Performance", "_Total", "", 137.5},
		// Disks are told apart by their place in the sorted names; latency is in seconds, as the Windows counter.
		// All disks together: the Windows "_Total" instance, seconds like the Windows counter, and never a disk-N row.
		{"PhysicalDisk", "Avg. Disk sec/Read", "_Total", "", 0.004},
		{"PhysicalDisk", "Avg. Disk sec/Write", "_Total", "", 0.006},
		{"PhysicalDisk", "Avg. Disk sec/Read", "disk-1", "", 0.005},
		{"PhysicalDisk", "Avg. Disk sec/Read", "disk-2", "", 0.02},
		{"PhysicalDisk", "Avg. Disk sec/Write", "disk-1", "", 0.008},
		{"PhysicalDisk", "Disk Writes/sec", "disk-2", "", 4},
	} {
		var got *evidence.Event
		for i := range evs {
			a := evs[i].Attrs
			if a["object"] == c.object && a["counter"] == c.counter && a["instance"] == c.inst {
				got = &evs[i]
			}
		}
		if got == nil || got.Value == nil || *got.Value != c.v || got.Unit != c.unit {
			t.Errorf("%s\\%s(%s): %+v", c.object, c.counter, c.inst, got)
		}
	}
	for _, e := range evs {
		for _, v := range e.Attrs {
			if strings.Contains(v, "C:") || strings.Contains(v, "D:") {
				t.Errorf("a disk name reached the timeline: %v", e.Attrs)
			}
		}
	}
	if len(counters(evs, "Avg. Disk sec/Write")) != 2 { // disk-1 and the all-disks-together total; disk-2 had no write time
		t.Errorf("a figure that was not read became an event")
	}
	if !contains(rep.KnownGaps, GapGroupsNotRead) {
		t.Error("the groups still not read must be said")
	}
}

func TestABadHostGroupNumberLeavesOutOnlyThatNumber(t *testing.T) {
	data := `{"v":1,"run":"r","seq":1,"t":"2001-09-09T01:47:00Z","cpu":5,"vm":{"balloonBytes":1},"aspnet":{"requestsQueued":-1}}` + "\n"
	evs, rep, err := parse(t, data, importer.Options{Limits: importer.Limits{MaxRejectFraction: 1}})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Rejected != 1 || len(counters(evs, "% Processor Time")) != 1 {
		t.Errorf("rejected %d, cpu events %d", rep.Rejected, len(counters(evs, "% Processor Time")))
	}
}

// The three machine totals of the http group are read next to the queues: the first two under the Windows names, the
// derived rate as the recorder's own figure. A zero that was read stays a zero, a field not read is no event, and the
// totals still come through when the group has no queue at all.
func TestHTTPTotalsAreCarriedWithoutQueues(t *testing.T) {
	for _, tc := range []struct {
		name  string
		http  string
		want  map[string]float64 // object|counter -> value
		other int                // events expected besides these (queue figures)
	}{
		{"all three with a queue", `{"queues":[{"pool":"Pool","currentQueueSize":2}],"applicationQueueRequests":4,"blockedAsyncIORequests":1,"blockedAsyncIORequestsPerSec":0.5}`,
			map[string]float64{"ASP.NET Applications|Requests In Application Queue": 4, "Web Service|Current Blocked Async I/O Requests": 1, "Blackbox IIS|Blocked Async I/O Requests/sec": 0.5}, 1},
		{"zeros stay zeros and no queue", `{"applicationQueueRequests":0,"blockedAsyncIORequests":0,"blockedAsyncIORequestsPerSec":0}`,
			map[string]float64{"ASP.NET Applications|Requests In Application Queue": 0, "Web Service|Current Blocked Async I/O Requests": 0, "Blackbox IIS|Blocked Async I/O Requests/sec": 0}, 0},
		{"only one read", `{"blockedAsyncIORequests":7}`, map[string]float64{"Web Service|Current Blocked Async I/O Requests": 7}, 0},
		{"unknown and wrong-typed fields", `{"applicationQueueRequests":"many","extra":1}`, nil, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			line := `{"v":1,"run":"r","seq":2,"t":"2001-09-09T01:47:00Z","cpu":5,"http":` + tc.http + `}` + "\n"
			evs, _, err := parse(t, good+line, importer.Options{Limits: importer.Limits{MaxRejectFraction: 1}})
			if err != nil {
				t.Fatal(err)
			}
			got := map[string]float64{}
			for _, e := range evs {
				if e.Kind != KindCounter || e.Value == nil {
					continue
				}
				o, c := e.Attrs["object"], e.Attrs["counter"]
				switch o {
				case "ASP.NET Applications", "Web Service", "Blackbox IIS", "HTTP Service Request Queues":
					got[o+"|"+c] = *e.Value
				}
			}
			for k, v := range tc.want {
				if g, ok := got[k]; !ok || g != v {
					t.Errorf("%s = %v (present %v), want %v", k, g, ok, v)
				}
				delete(got, k)
			}
			if len(got) != tc.other {
				t.Errorf("unexpected extra figures: %v", got)
			}
		})
	}
	// Instances and units follow the names a counter export gives.
	evs, _, err := parse(t, good+`{"v":1,"run":"r","seq":2,"t":"2001-09-09T01:47:00Z","cpu":5,"http":{"applicationQueueRequests":1,"blockedAsyncIORequestsPerSec":2}}`+"\n", importer.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if e := find(evs, "ASP.NET Applications", "Requests In Application Queue", ""); e == nil || e.Attrs["instance"] != "__Total__" || e.Unit != "" {
		t.Errorf("application queue: %+v", e)
	}
	if e := find(evs, "Blackbox IIS", "Blocked Async I/O Requests/sec", ""); e == nil || e.Unit != "per-sec" {
		t.Errorf("blocked rate: %+v", e)
	}
}
