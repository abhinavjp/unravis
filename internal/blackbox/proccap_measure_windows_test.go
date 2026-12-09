//go:build windows

package blackbox

import (
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/sampler"
)

// Process-list cap measurement (docs/blackbox/PROC-CAP-MEASUREMENT.md). It runs the REAL topProcesses over the REAL process list of
// the PC it runs on, with the caps the collector fields capCPU/capMem set (10/5 is today's TopCPU/TopMem), and with the "all" scope.
// Nothing here changes what the recorder does: the fields stay zero (the defaults) for every real recorder.
//
//	UNRAVIS_PROCCAP=1 go test ./internal/blackbox -run TestProcCapReport -v -count=1
//	UNRAVIS_PROCCAP=1 UNRAVIS_PROCCAP_LIVE=120 go test ./internal/blackbox -run TestProcCapLive -v -count=1
//	go test ./internal/blackbox -run XXX -bench BenchmarkProcCap -benchmem -count=1

const procCapSamplesPerDay = 86400 / DefaultIntervalSecond // 5760 at the default 15 s

type capCase struct {
	name     string
	cpu, mem int
	all      bool
}

var procCapCases = []capCase{
	{"top 10/5 (today)", 10, 5, false},
	{"top 20/10", 20, 10, false},
	{"top 30/15", 30, 15, false},
	{"all (cap 600)", 0, 0, true},
}

// realTwoReads reads the real process list twice, a moment apart, so the second has a CPU change for every process.
func realTwoReads(tb testing.TB, gap time.Duration) (a, b []sampler.ProcSample, secs float64, cores int) {
	tb.Helper()
	src, err := sampler.OSSource()
	if err != nil {
		tb.Skipf("no Windows process source: %v", err)
	}
	a, err = src.Processes(nil)
	if err != nil {
		tb.Skip(err)
	}
	t0 := time.Now()
	time.Sleep(gap)
	b, err = src.Processes(nil)
	if err != nil {
		tb.Skip(err)
	}
	return a, b, time.Since(t0).Seconds(), src.Cores()
}

// capCollector is a HostCollector over those two reads, as if prev was the last tick and cur is this tick.
func capCollector(c capCase, prev, cur []sampler.ProcSample, cores int) *HostCollector {
	h := &HostCollector{cores: cores, prevProc: map[procID]float64{}, capCPU: c.cpu, capMem: c.mem, allProcs: c.all}
	h.procs = append([]sampler.ProcSample(nil), prev...)
	h.remember()
	h.procs = append(h.procs[:0], cur...)
	h.havePrev = true
	return h
}

func sampleWith(rows []ProcRow, more int) Sample {
	cpu, avail, commit := 12.5, uint64(8<<30), uint64(12<<30)
	return Sample{V: FormatVersion, Run: "20261209T000000Z-abcd", Seq: 4242, T: time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC),
		CPU: &cpu, MemAvail: &avail, MemCommit: &commit, Procs: rows, ProcsMore: more}
}

// encodedBytes is the size of the line the store writes for a sample (json.Marshal plus the newline, as Store.Append does).
func encodedBytes(tb testing.TB, s Sample) int {
	tb.Helper()
	line, err := json.Marshal(s)
	if err != nil {
		tb.Fatal(err)
	}
	return len(line) + 1
}

func BenchmarkProcCap(b *testing.B) {
	prev, cur, secs, cores := realTwoReads(b, 1500*time.Millisecond)
	for _, c := range procCapCases {
		b.Run(strings.ReplaceAll(c.name, " ", "_"), func(b *testing.B) {
			h := capCollector(c, prev, cur, cores)
			rows := h.topProcesses(secs)
			b.ReportMetric(float64(len(rows)), "rows")
			b.ReportMetric(float64(encodedBytes(b, sampleWith(rows, h.procsMore))), "bytes/sample")
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				rows = h.topProcesses(secs)
				if _, err := json.Marshal(sampleWith(rows, h.procsMore)); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// TestProcCapReport prints the numbers of the document for this PC.
func TestProcCapReport(t *testing.T) {
	if os.Getenv("UNRAVIS_PROCCAP") != "1" {
		t.Skip("set UNRAVIS_PROCCAP=1 to measure")
	}
	prev, cur, secs, cores := realTwoReads(t, 1500*time.Millisecond)
	nonIdle := 0
	for i := range cur {
		if cur[i].PID != 0 {
			nonIdle++
		}
	}
	base := encodedBytes(t, sampleWith(nil, 0))
	t.Logf("PC: %d logical cores, %d processes (%d without PID 0), GOMAXPROCS %d, empty sample line %d bytes, %d samples/day at %d s",
		cores, len(cur), nonIdle, runtime.GOMAXPROCS(0), base, procCapSamplesPerDay, DefaultIntervalSecond)
	t.Logf("| case | rows | procs bytes | line bytes | MB/day | ns/op rank+rows | ns/op +encode | allocs/op | B/op | heap after 300 (KiB) |")
	for _, c := range procCapCases {
		h := capCollector(c, prev, cur, cores)
		rows := h.topProcesses(secs)
		line := encodedBytes(t, sampleWith(rows, h.procsMore))
		rank := testing.Benchmark(func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				_ = h.topProcesses(secs)
			}
		})
		full := testing.Benchmark(func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				r := h.topProcesses(secs)
				if _, err := json.Marshal(sampleWith(r, h.procsMore)); err != nil {
					b.Fatal(err)
				}
			}
		})
		runtime.GC()
		var m0, m1 runtime.MemStats
		runtime.ReadMemStats(&m0)
		for i := 0; i < 300; i++ {
			r := h.topProcesses(secs)
			if _, err := json.Marshal(sampleWith(r, h.procsMore)); err != nil {
				t.Fatal(err)
			}
		}
		runtime.GC()
		runtime.ReadMemStats(&m1)
		t.Logf("| %s | %d (more %d) | %d | %d | %.1f | %d | %d | %d | %d | %d |", c.name, len(rows), h.procsMore, line-base, line,
			float64(line)*procCapSamplesPerDay/1e6, rank.NsPerOp(), full.NsPerOp(), full.AllocsPerOp(), full.AllocedBytesPerOp(),
			(int64(m1.HeapInuse)-int64(m0.HeapInuse))/1024)
	}
	// The real, uncapped list: every process with the row the sample keeps (for "every process of this PC").
	h := capCollector(capCase{name: "every", all: true}, prev, cur, cores)
	h.procs = append(h.procs[:0], cur...)
	rows := h.rowsOfAll(secs)
	line := encodedBytes(t, sampleWith(rows, 0))
	t.Logf("every process of this PC (no cap): %d rows, line %d bytes, procs part %d bytes, %.1f MB/day, %.1f MB per 7 days", len(rows), line, line-base,
		float64(line)*procCapSamplesPerDay/1e6, float64(line)*procCapSamplesPerDay*7/1e6)
}

// rowsOfAll builds a row for every non-idle process in listed order (test helper for the "every process" line).
func (h *HostCollector) rowsOfAll(wall float64) []ProcRow {
	var all []scored
	for i := range h.procs {
		if h.procs[i].PID == 0 {
			continue
		}
		sc := scored{i: i}
		if prev, ok := h.prevProc[idOf(&h.procs[i])]; ok && h.procs[i].CPUSeconds >= prev {
			sc.delta, sc.have = h.procs[i].CPUSeconds-prev, true
		}
		all = append(all, sc)
	}
	return h.rowsOf(all, wall)
}

// TestProcCapLive samples the live process list once a second for UNRAVIS_PROCCAP_LIVE seconds, then replays it as the recorder would
// have seen it: windows of one interval (15 s), ranked by the real topProcesses with each cap. It counts, per window, the processes
// that used more than 5 percent of ONE core and what each cap kept or missed, and how many processes lived shorter than an interval.
func TestProcCapLive(t *testing.T) {
	secsEnv := os.Getenv("UNRAVIS_PROCCAP_LIVE")
	if os.Getenv("UNRAVIS_PROCCAP") != "1" || secsEnv == "" {
		t.Skip("set UNRAVIS_PROCCAP=1 and UNRAVIS_PROCCAP_LIVE=<seconds>")
	}
	total, _ := strconv.Atoi(secsEnv)
	src, err := sampler.OSSource()
	if err != nil {
		t.Skip(err)
	}
	cores := src.Cores()
	type snap struct {
		at   time.Time
		list []sampler.ProcSample
		host sampler.HostTimes
	}
	var snaps []snap
	for i := 0; i <= total; i++ {
		start := time.Now()
		l, err := src.Processes(nil)
		if err != nil {
			t.Fatal(err)
		}
		hs, _ := src.Host()
		snaps = append(snaps, snap{at: start, list: l, host: hs.Times})
		if d := time.Second - time.Since(start); d > 0 {
			time.Sleep(d)
		}
	}
	first, last := snaps[0], snaps[len(snaps)-1]
	dTotal := (last.host.Kernel - first.host.Kernel) + (last.host.User - first.host.User)
	dIdle := last.host.Idle - first.host.Idle
	t.Logf("live run: %d snapshots over %.0f s, %d cores, %d processes at start; host CPU busy over the run %.1f %% (of the whole machine)",
		len(snaps), last.at.Sub(first.at).Seconds(), cores, len(first.list), float64(dTotal-dIdle)/float64(dTotal)*100)

	// Lifetimes: processes seen in the run that started AND ended inside it (known start and end to a second).
	type life struct{ first, last time.Time }
	seen := map[procID]*life{}
	for _, s := range snaps {
		for i := range s.list {
			p := &s.list[i]
			if p.PID == 0 {
				continue
			}
			id := idOf(p)
			if l, ok := seen[id]; ok {
				l.last = s.at
			} else {
				seen[id] = &life{first: s.at, last: s.at}
			}
		}
	}
	var born, gone, shortLived int
	for id, l := range seen {
		startedInside := l.first.After(first.at)
		endedInside := l.last.Before(last.at.Add(-time.Second))
		if startedInside {
			born++
		}
		if startedInside && endedInside {
			gone++
			if l.last.Sub(l.first) < DefaultIntervalSecond*time.Second {
				shortLived++
			}
		}
		_ = id
	}
	t.Logf("processes: %d distinct seen, %d started during the run, %d started and ended during the run (all of them shorter than %d s: %d); a process that starts and ends between two samples has no row in ANY cap", len(seen), born, gone, DefaultIntervalSecond, shortLived)

	const windowSecs = DefaultIntervalSecond
	for _, thresholdOneCore := range []float64{5, 25} { // percent of ONE core
		type tally struct {
			windows, windowsWithSpikeOutside, spikesInWindow, spikesKept, spikesMissed, spikeRank11to30, spikeRankOver30 int
			maxRankMissed                                                                                                int
			missedNames                                                                                                  map[string]int
		}
		cases := []capCase{{"top 10/5 (today)", 10, 5, false}, {"top 20/10", 20, 10, false}, {"top 30/15", 30, 15, false}, {"all (cap 600)", 0, 0, true}}
		tallies := make([]tally, len(cases))
		for i := range tallies {
			tallies[i].missedNames = map[string]int{}
		}
		var rankHist [8]int // spike processes by rank bucket: 1-10, 11-20, 21-30, 31-50, 51-100, 101+
		spikeProcs := map[string]bool{}
		for end := windowSecs; end < len(snaps); end++ {
			a, b := snaps[end-windowSecs], snaps[end]
			wall := b.at.Sub(a.at).Seconds()
			// Ground truth: every process ranked by CPU change over the window.
			truth := capCollector(capCase{"truth", 0, 0, true}, a.list, b.list, cores)
			truth.allProcs = true
			truthRows := truth.topProcesses(wall)
			type rk struct {
				id   procID
				name string
				pct  float64
			}
			var ranked []rk
			for _, r := range truthRows {
				if r.CPUPct == nil {
					continue
				}
				ranked = append(ranked, rk{procID{r.PID, r.Start}, r.Name, *r.CPUPct * float64(cores)}) // percent of ONE core
			}
			sort.SliceStable(ranked, func(i, j int) bool { return ranked[i].pct > ranked[j].pct })
			rankOf := map[procID]int{}
			for i, r := range ranked {
				rankOf[r.id] = i + 1
			}
			spikes := map[procID]rk{}
			for _, r := range ranked {
				if r.pct > thresholdOneCore {
					spikes[r.id] = r
					spikeProcs[r.name] = true
				}
			}
			for _, r := range spikes {
				switch rk := rankOf[r.id]; {
				case rk <= 10:
					rankHist[0]++
				case rk <= 20:
					rankHist[1]++
				case rk <= 30:
					rankHist[2]++
				case rk <= 50:
					rankHist[3]++
				case rk <= 100:
					rankHist[4]++
				default:
					rankHist[5]++
				}
			}
			for ci, c := range cases {
				h := capCollector(c, a.list, b.list, cores)
				rows := h.topProcesses(wall)
				kept := map[procID]bool{}
				for _, r := range rows {
					kept[procID{r.PID, r.Start}] = true
				}
				tl := &tallies[ci]
				tl.windows++
				missedHere := false
				for id, r := range spikes {
					tl.spikesInWindow++
					if kept[id] {
						tl.spikesKept++
						continue
					}
					tl.spikesMissed++
					missedHere = true
					tl.missedNames[r.name]++
					if rk := rankOf[id]; rk > tl.maxRankMissed {
						tl.maxRankMissed = rk
					}
				}
				if missedHere {
					tl.windowsWithSpikeOutside++
				}
			}
		}
		t.Logf("windows replayed: %d (every 15 s window that ends on a snapshot second; they overlap, so they are not independent samples); spike = more than %.0f %% of one core in the window", tallies[0].windows, thresholdOneCore)
		t.Logf("spike processes by CPU rank in the window: 1-10: %d, 11-20: %d, 21-30: %d, 31-50: %d, 51-100: %d, 101+: %d; distinct names over the threshold: %d", rankHist[0], rankHist[1], rankHist[2], rankHist[3], rankHist[4], rankHist[5], len(spikeProcs))
		for ci, c := range cases {
			tl := tallies[ci]
			names := make([]string, 0, len(tl.missedNames))
			for n, k := range tl.missedNames {
				names = append(names, fmt.Sprintf("%s x%d", n, k))
			}
			sort.Strings(names)
			t.Logf("| %s | spike rows %d | kept %d | missed %d | windows with a miss %d of %d | worst missed rank %d | missed: %s |", c.name, tl.spikesInWindow, tl.spikesKept, tl.spikesMissed,
				tl.windowsWithSpikeOutside, tl.windows, tl.maxRankMissed, strings.Join(names, ", "))
		}
		// Interval versus cap: the same replay with a 1 s window, ranked by the 10/5 cap.
		oneSecMissed, oneSecSpikes := 0, 0
		for end := 1; end < len(snaps); end++ {
			a, b := snaps[end-1], snaps[end]
			wall := b.at.Sub(a.at).Seconds()
			truth := capCollector(capCase{"truth", 0, 0, true}, a.list, b.list, cores)
			all := truth.topProcesses(wall)
			top := capCollector(capCase{"t", 10, 5, false}, a.list, b.list, cores)
			kept := map[procID]bool{}
			for _, r := range top.topProcesses(wall) {
				kept[procID{r.PID, r.Start}] = true
			}
			for _, r := range all {
				if r.CPUPct != nil && *r.CPUPct*float64(cores) > thresholdOneCore {
					oneSecSpikes++
					if !kept[procID{r.PID, r.Start}] {
						oneSecMissed++
					}
				}
			}
		}
		t.Logf("same replay with a 1 s window and the 10/5 cap: %d process-seconds over %.0f %% of one core, %d of them outside the top 10/5", oneSecSpikes, thresholdOneCore, oneSecMissed)
	}

	// Interval: bursts a 15 s window dilutes. A (process, window) pair where the process used at least half a core for one second,
	// yet less than 5 percent of one core over the window; and processes that were running at the start of the window and gone by its end.
	cum := make([]map[procID]float64, len(snaps))
	for i, s := range snaps {
		cum[i] = map[procID]float64{}
		for j := range s.list {
			if s.list[j].PID != 0 && s.list[j].Have&sampler.HaveTimes != 0 {
				cum[i][idOf(&s.list[j])] = s.list[j].CPUSeconds
			}
		}
	}
	diluted, dilutedKeptTop, dilutedKeptAll, goneInWindow, goneBusy := 0, 0, 0, 0, 0
	for end := windowSecs; end < len(snaps); end++ {
		a, b := snaps[end-windowSecs], snaps[end]
		wall := b.at.Sub(a.at).Seconds()
		top := capCollector(procCapCases[0], a.list, b.list, cores)
		all := capCollector(procCapCases[3], a.list, b.list, cores)
		keptTop, keptAll := map[procID]bool{}, map[procID]bool{}
		for _, r := range top.topProcesses(wall) {
			keptTop[procID{r.PID, r.Start}] = true
		}
		for _, r := range all.topProcesses(wall) {
			keptAll[procID{r.PID, r.Start}] = true
		}
		for id, c0 := range cum[end-windowSecs] {
			c1, here := cum[end][id]
			if !here {
				// Present at the start of the window, gone at its end: no row in any scope. Busy when it used 5 percent of a core or more.
				goneInWindow++
				last := c0
				for k := end - windowSecs + 1; k < end; k++ {
					if v, ok := cum[k][id]; ok {
						last = v
					}
				}
				if (last-c0)/wall*100 >= 5 {
					goneBusy++
				}
				continue
			}
			peak := 0.0
			for k := end - windowSecs + 1; k <= end; k++ {
				p, ok1 := cum[k-1][id]
				q, ok2 := cum[k][id]
				if ok1 && ok2 && q-p > peak {
					peak = q - p
				}
			}
			if peak >= 0.5 && (c1-c0)/wall*100 < 5 {
				diluted++
				if keptTop[id] {
					dilutedKeptTop++
				}
				if keptAll[id] {
					dilutedKeptAll++
				}
			}
		}
	}
	t.Logf("interval: %d (process, 15 s window) pairs had a burst of half a core or more for one second but averaged under 5 %% of one core over the window; kept by 10/5: %d, kept by all: %d (the row exists but shows the diluted average)", diluted, dilutedKeptTop, dilutedKeptAll)
	t.Logf("interval: %d (process, window) pairs where the process was running at the start of the window and gone at its end (no row in ANY scope); %d of them used 5 %% of a core or more before they ended", goneInWindow, goneBusy)
}
