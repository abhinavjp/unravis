package blackbox

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"testing"
	"time"
)

// Synthetic server shapes for the space a per-minute summary takes (BL-1009, docs/blackbox/BL-1009-footprint.md).
type sumShape struct {
	name         string
	pools, sites int
	procs        int
	// moving is the share of the figures that change from one reading to the next; the rest hold one value (a pool state, a
	// queue that stays empty), which a summary stores in fewer bytes.
	moving float64
}

var sumShapes = []sumShape{
	{"small, quiet", 3, 1, 15, 0.4},
	{"small, all figures moving", 3, 1, 15, 1},
	{"busy, quiet", 30, 20, 25, 0.4},
	{"busy, all figures moving", 30, 20, 25, 1},
}

// sumShapeHour is one hour of a shape at the given interval, as the lines of a recording file. The host, disk, SQL Server and
// other figures are those of a recorded sample line (testdata/pk_counters_sample.ndjson).
func sumShapeHour(t testing.TB, sh sumShape, start time.Time, every time.Duration) []byte {
	t.Helper()
	base, err := os.ReadFile("testdata/pk_counters_sample.ndjson")
	if err != nil {
		t.Fatal(err)
	}
	rng := rand.New(rand.NewSource(1009)) //nolint:gosec // a fixed synthetic workload
	// Which figure moves is fixed for the hour: the n-th figure of every sample is the same one.
	moves := map[int]bool{}
	n := 0
	value := func(size float64) *float64 {
		n++
		m, known := moves[n]
		if !known {
			m = rng.Float64() < sh.moving
			moves[n] = m
		}
		if !m {
			return sumF(1)
		}
		return sumF(float64(int(rng.Float64()*size*1000)) / 1000)
	}
	count := func(size float64) uint64 { return uint64(*value(size)) }
	var out bytes.Buffer
	var netIn, netOut uint64
	for i := range int(time.Hour / every) {
		n = 0
		var s Sample
		if err := json.Unmarshal(base, &s); err != nil {
			t.Fatal(err)
		}
		netIn += uint64(20000 + rng.Intn(60000))  //nolint:gosec // synthetic test data
		netOut += uint64(40000 + rng.Intn(90000)) //nolint:gosec // synthetic test data
		s.V, s.Run, s.Seq, s.T, s.NetIn, s.NetOut = FormatVersion, "run-20261201", uint64(i+1), start.Add(time.Duration(i)*every), &netIn, &netOut
		s.CPU, s.DiskQueue, s.DiskMs = sumF(rng.Float64()*100), sumF(rng.Float64()*4), sumF(rng.Float64()*20)
		s.MemAvail, s.MemCommit = sumU(uint64(rng.Intn(1<<33))), sumU(uint64(rng.Intn(1<<35))) //nolint:gosec // synthetic test data
		s.Procs = sumProcs(rng, sh.procs)
		for p := range s.Procs {
			h := uint32(rng.Intn(4000))                                                                                                                            //nolint:gosec // synthetic test data
			s.Procs[p].Start, s.Procs[p].CPUSec, s.Procs[p].Handles, s.Procs[p].Threads = 1764500000+int64(p), sumF(rng.Float64()*9000), &h, uint32(rng.Intn(200)) //nolint:gosec // synthetic test data
		}
		s.SQLHost = &SQLHostGroup{Instances: []SQLHostInstance{{Instance: "MSSQLSERVER", BatchRequestsPerSec: value(900), UserConnections: value(300), LockWaitsPerSec: value(20), ProcessesBlocked: value(4),
			MemoryGrantsPending: value(3), PageLifeExpectancy: value(9000), FreeListStallsPerSec: value(3), CompilationsPerSec: value(90), ReCompilationsPerSec: value(9), DeadlocksPerSec: value(1), LockWaitTimeMs: value(900),
			LogFlushWaitTimeMs: value(90), ForwardedRecordsPerSec: value(90), AttentionsPerSec: value(3), LoginsPerSec: value(30), LogoutsPerSec: value(30), PlanCachePages: value(90000), LogUsedBytes: value(1e9), LogSizeBytes: value(1e9),
			VersionStoreBytes: value(1e7), TempdbFreeBytes: value(1e9), TargetServerMemoryBytes: value(1e9), TotalServerMemoryBytes: value(1e9), LazyWritesPerSec: value(9)}}}
		s.Volumes = []VolumeFree{{D: "C", P: 41.5, F: 50 << 30}, {D: "D", P: 70, F: 300 << 30}}
		s.TCP = &TCPGroup{RetransmitsPerSec: value(9), States: []TCPStateCount{{State: 5, Count: uint32(count(400))}, {State: 11, Count: uint32(count(90))}, {State: 8, Count: uint32(count(9))}}} //nolint:gosec // synthetic test data
		s.HTTP, s.IIS, s.IISLog, s.IISSites = &HTTPGroup{}, &IISGroup{}, &IISLogGroup{CoverSec: uint32(every / time.Second)}, &IISSitesGroup{}                                                     //nolint:gosec // synthetic test data
		for p := range sh.pools {
			pool := fmt.Sprintf("AppPool-%02d", p)
			s.HTTP.Queues = append(s.HTTP.Queues, HTTPQueue{Pool: pool, CurrentQueueSize: value(20), MaxQueueItemAge: value(900), RejectedRequests: value(3), ArrivalRate: value(300)})
			s.HTTP.Pools = append(s.HTTP.Pools, AppPoolWAS{Pool: pool, State: sumF(3), WorkerProcesses: sumF(1), WorkerFailures: sumF(0), WorkerStartupFailures: sumF(0), Recycles: sumF(2), WorkerPingFailures: sumF(0)})
			s.IIS.Workers = append(s.IIS.Workers, IISWorker{Pool: pool, PID: uint32(4000 + p), ActiveRequests: value(60), ActiveThreads: value(80), PingLatencyMs: value(40)})
		}
		for w := range sh.sites {
			s.IISSites.Rows = append(s.IISSites.Rows, IISSiteRow{Name: fmt.Sprintf("Site %02d", w), CurrentConnections: value(200), RequestsPerSec: value(300), ReceivedBytesPerSec: value(1e6), SentBytesPerSec: value(1e7), NotFoundPerSec: value(3), UptimeSec: sumF(float64(90000 + i*int(every/time.Second)))})
			s.IISLog.Sites = append(s.IISLog.Sites, IISLogSite{Name: fmt.Sprintf("W3SVC%d", w+1), SiteName: fmt.Sprintf("Site %02d", w),
				IISLogCounts: &IISLogCounts{Requests: count(4000), Status2xx: count(3800), Status3xx: count(90), Status4xx: count(60), Status5xx: count(9)},
				IISLogTimes:  &IISLogTimes{Timed: count(4000), Over1s: count(9), Over5s: count(3), P50Ms: uint32(count(40)), P95Ms: uint32(count(400)), P99Ms: uint32(count(2000)), MaxMs: uint32(count(9000))}}) //nolint:gosec // synthetic test data
		}
		line, err := json.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}
		out.Write(append(line, '\n'))
	}
	return out.Bytes()
}

// TestBL1009MeasureShare prints the space table of docs/blackbox/BL-1009-footprint.md: the size of one hour's summary as a
// share of its recording, before the recorder's own limits (the 30 s rule and the quarter rule), per shape and interval,
// and the work of building it. It runs only when asked:
//
//	UNRAVIS_BL1009_MEASURE=1 go test ./internal/blackbox -run TestBL1009MeasureShare -count=1 -v
func TestBL1009MeasureShare(t *testing.T) {
	if os.Getenv("UNRAVIS_BL1009_MEASURE") != "1" {
		t.Skip("set UNRAVIS_BL1009_MEASURE=1 to measure")
	}
	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	for _, sh := range sumShapes {
		for _, every := range []time.Duration{5 * time.Second, 15 * time.Second, 30 * time.Second, time.Minute} {
			raw := sumShapeHour(t, sh, start, every)
			t0 := time.Now()
			h := summaryHeader{Hour: start, Src: summarySrc{Name: FileNameFor(start), Bytes: int64(len(raw))}}
			r, samples, n, skipped := sumFoldAll(t, raw, start, &h)
			data, err := encodeSummary(h, r, samples)
			if err != nil {
				t.Fatal(err)
			}
			took := time.Since(t0)
			t.Logf("| %s | %d s | %d | %.2f MiB (%d bytes a sample) | %d KiB | %.1f %% | %d ms | %s |", sh.name, int(every/time.Second), len(r), float64(len(raw))/(1<<20), len(raw)/n, len(data)/1024, 100*float64(len(data))/float64(len(raw)), took.Milliseconds(), skipped)
		}
	}
}

// sumFoldAll folds an hour whatever its interval and gives the reason the recorder would skip it for ("" when it would not).
func sumFoldAll(t testing.TB, raw []byte, hour time.Time, h *summaryHeader) (r Rollup, samples []MinuteBin, n int, skipped string) {
	t.Helper()
	folder := newRollupFolder(nil)
	var spacing sampleSpacing
	for line := range bytes.Lines(raw) {
		var s Sample
		if err := json.Unmarshal(line, &s); err != nil {
			t.Fatal(err)
		}
		folder.add(&s)
		spacing.add(s.T)
		n++
		h.Tail = &rollupSeed{T: s.T, Run: s.Run, NetIn: s.NetIn, NetOut: s.NetOut}
		minute := s.T.Truncate(time.Minute)
		if k := len(samples); k > 0 && samples[k-1].T.Equal(minute) {
			samples[k-1].Count++
		} else {
			samples = append(samples, MinuteBin{T: minute, Count: 1})
		}
	}
	h.Samples, h.Procs = n, folder.busy.top()
	if spacing.isSlow() {
		skipped = SummarySlow
	}
	return folder.rollup, samples, n, skipped
}
