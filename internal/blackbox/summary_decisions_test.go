package blackbox

import (
	"errors"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// Tests of the owner's answers of 23 December 2026 to the BL-1009 decisions (.forge/bl-1009-fast-paths/decisions.md).

// folderDisk is a drive whose free space follows what the folder holds: other is what else is on it.
type folderDisk struct {
	dir          string
	total, other int64
}

func (d folderDisk) Free(string) (DiskInfo, error) {
	var used int64
	ents, _ := os.ReadDir(d.dir)
	for _, e := range ents {
		if info, err := e.Info(); err == nil && (ValidFileName(e.Name()) || ValidSummaryName(e.Name())) {
			used += info.Size()
		}
	}
	return DiskInfo{Free: uint64(max(d.total-d.other-used, 0)), Total: uint64(d.total)}, nil //nolint:gosec // test sizes
}

// recordingsOf lists the recording files a folder holds.
func recordingsOf(t *testing.T, dir string) []string {
	t.Helper()
	names := listRecordingFiles(dir)
	slices.Sort(names)
	return names
}

// TestBL1009RollupsGoBeforeRaw (decision D-1b): when the folder is full the summaries go first, oldest hour first, and a
// recording goes only when no summary is left. So at any size limit and at any free-space shortfall, a folder with
// summaries keeps exactly the recordings the same folder keeps without them: summaries never cost an hour of raw readings.
func TestBL1009RollupsGoBeforeRaw(t *testing.T) {
	const hours = 30
	with, without := newSumRig(t, hours), newSumRig(t, hours)
	if res := with.pass(1000); res.Built < hours-3 {
		t.Fatalf("pass = %+v", res)
	}
	sums := with.summaries()
	recBytes, sumBytes := with.s.Manifest().TotalBytes(), with.s.SummaryBytes()
	if recBytes != without.s.Manifest().TotalBytes() || sumBytes == 0 || len(without.summaries()) != 0 {
		t.Fatalf("the two folders do not hold the same recordings: %d and %d bytes", recBytes, without.s.Manifest().TotalBytes())
	}
	hk := func(g *sumRig, l Limits, d DiskSpace) Housekeeping {
		t.Helper()
		res, err := g.s.Housekeep(l, d, g.clk.t)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	same := func(step string) {
		t.Helper()
		a, b := recordingsOf(t, with.dir), recordingsOf(t, without.dir)
		if !slices.Equal(a, b) {
			t.Fatalf("%s: with summaries %d recordings are kept, without %d", step, len(a), len(b))
		}
	}
	// 1. A size limit the summaries alone put the folder over: only summaries go, the oldest first.
	lim := Limits{KeepDays: 365, MaxBytes: recBytes + sumBytes/2}
	res := hk(with, lim, nil)
	left := with.summaries()
	if len(res.Removed) != 0 || res.Summaries == 0 || len(left) != len(sums)-res.Summaries || !slices.Equal(left, sums[res.Summaries:]) {
		t.Fatalf("size rule: %+v, %d of %d summaries left, want the newest", res, len(left), len(sums))
	}
	hk(without, lim, nil)
	same("a limit over the recordings")
	// 2. Limits that cut into the recordings, step by step: every summary is gone before the first recording, and the
	// recordings kept are the same in both folders at each step.
	for _, share := range []int64{100, 90, 60, 25} {
		lim := Limits{KeepDays: 365, MaxBytes: recBytes * share / 100}
		res := hk(with, lim, nil)
		hk(without, lim, nil)
		same(fmt.Sprintf("size limit at %d%% of the recordings", share))
		if len(res.Removed) > 0 && len(with.summaries()) != 0 {
			t.Fatalf("at %d%% a recording went while %d summaries were left", share, len(with.summaries()))
		}
		// A pass after it builds nothing: the folder has no room, and nothing is built to be removed again.
		if p := with.s.SummarizePass(with.clk.t, SummaryOptions{NoRest: true, MaxBuild: 1000, MaxBytes: lim.MaxBytes}); p.Built != 0 || p.Held == 0 {
			t.Fatalf("at %d%% the pass built into a full folder: %+v", share, p)
		}
		if again := hk(with, lim, nil); len(again.Removed) != 0 || again.Summaries != 0 {
			t.Fatalf("at %d%% housekeeping and the summary pass work against each other: %+v", share, again)
		}
	}

	// 3. The free-space rule: the same drive, short by the same amount of other files.
	with, without = newSumRig(t, hours), newSumRig(t, hours)
	with.pass(1000)
	sumBytes = with.s.SummaryBytes()
	total := recBytes * 20
	for _, short := range []int64{recBytes / 20, recBytes / 3} {
		// other leaves the drive `short` bytes under 10 % free once every summary is gone.
		other := total - total/10 - recBytes + short
		lim := Limits{KeepDays: 365, MinFreePercent: 10}
		res := hk(with, lim, folderDisk{dir: with.dir, total: total, other: other})
		hk(without, lim, folderDisk{dir: without.dir, total: total, other: other})
		same(fmt.Sprintf("free-space rule, %d bytes short", short))
		if len(res.Removed) > 0 && len(with.summaries()) != 0 {
			t.Fatalf("free-space rule: a recording went while %d summaries were left", len(with.summaries()))
		}
		if len(recordingsOf(t, with.dir)) == hours-1 { // hour 2 of the rig has no file
			t.Fatalf("free-space rule, %d bytes short: nothing was removed, so the step proves nothing", short)
		}
	}
	// A drive short by less than the summaries take: only summaries go.
	with = newSumRig(t, hours)
	with.pass(1000)
	sumBytes = with.s.SummaryBytes()
	other := total - total/10 - recBytes - sumBytes/2
	res = hk(with, Limits{KeepDays: 365, MinFreePercent: 10}, folderDisk{dir: with.dir, total: total, other: other})
	if len(res.Removed) != 0 || res.Summaries == 0 || res.DiskLow {
		t.Fatalf("a shortfall the summaries cover: %+v", res)
	}
	// 4. A summary a reader holds open is left for the next pass and named by nothing as a recording.
	with = newSumRig(t, 6)
	with.pass(100)
	with.s.removeSummaryFile = func(string) error { return errors.New("in use") }
	res = hk(with, Limits{KeepDays: 365, MaxBytes: with.s.Manifest().TotalBytes() + 1}, nil)
	if res.Summaries != 0 || len(res.Skipped) != 0 {
		t.Fatalf("held summaries: %+v", res)
	}
}

// TestBL1009BackfillSkipsWhenOverSize (REQ-031): no summary is built when the folder has no room for it and one more
// hour of recording, or when the drive is short; the hours are held, not failed, and are built once there is room.
func TestBL1009BackfillSkipsWhenOverSize(t *testing.T) {
	g := newSumRig(t, 8)
	rec := g.s.Manifest().TotalBytes()
	opts := func(maxBytes int64, short bool) SummaryOptions {
		return SummaryOptions{NoRest: true, MaxBuild: 100, MaxBytes: maxBytes, SpaceShort: short}
	}
	if res := g.s.SummarizePass(g.clk.t, opts(rec, false)); res.Built != 0 || res.Held != 6 || res.Failed != 0 || len(g.summaries()) != 0 {
		t.Fatalf("a full folder: %+v", res)
	}
	if res := g.s.SummarizePass(g.clk.t, opts(0, true)); res.Built != 0 || res.Held != 6 || len(g.summaries()) != 0 {
		t.Fatalf("a short drive: %+v", res)
	}
	// Room for some: those are built, the rest held, and the folder stays under the limit with an hour to spare.
	var hour int64
	for _, f := range g.s.Manifest().Files {
		hour = max(hour, f.Bytes)
	}
	limit := rec + hour + 2*summaryEstimate(hour) + 1
	res := g.s.SummarizePass(g.clk.t, opts(limit, false))
	if res.Built == 0 || res.Built > 2 || res.Held != 6-res.Built {
		t.Fatalf("room for two: %+v", res)
	}
	if got := rec + g.s.SummaryBytes(); got+hour > limit {
		t.Fatalf("the folder holds %d bytes, the limit %d leaves no hour (%d) to spare", got, limit, hour)
	}
	if res := g.s.SummarizePass(g.clk.t, opts(0, false)); res.Built != 6-res.Rebuilt-len(g.summaries())+res.Built || res.Held != 0 || len(g.summaries()) != 6 {
		t.Fatalf("no limit: %+v, %d summaries", res, len(g.summaries()))
	}
}

// TestBL1009BusiestProcesses (decision D-6): no per-minute process lines; each hourly summary keeps the 8 programs with
// the highest CPU reading and the 5 with the most memory, by image name, with numbers only. The list read from stored
// summaries equals the one folded from the raw readings.
func TestBL1009BusiestProcesses(t *testing.T) {
	g := &sumRig{t: t, dir: t.TempDir(), clk: &clock{t: t0}, start: t0}
	g.s = openT(t, g.dir, "store", g.clk)
	rng := rand.New(rand.NewSource(5)) //nolint:gosec // synthetic
	for i := range 2 * 240 {           // two hours at 15 s
		at := t0.Add(time.Duration(i) * 15 * time.Second)
		s := sumSample(rng, at, "r", uint64(i+1), uint64(i), uint64(i)) //nolint:gosec // test counter
		s.Procs = nil
		for p := range 20 { // 20 programs; cpu rises with p, memory falls with p
			s.Procs = append(s.Procs, ProcRow{PID: uint32(100 + p), Name: fmt.Sprintf("svc%02d.exe", p), CPUPct: sumF(float64(p) + rng.Float64()), //nolint:gosec // test id
				WS: sumU(uint64(40-p) << 20), Private: sumU(uint64(40-p) << 19)}) //nolint:gosec // test size
		}
		// Two processes of one program count together; in the second hour the pool has a spike.
		cpu := 1.5
		if i == 300 {
			cpu = 45
		}
		s.Procs = append(s.Procs, ProcRow{PID: 901, Name: "w3wp.exe", CPUPct: sumF(cpu), WS: sumU(3 << 30)}, ProcRow{PID: 902, Name: "w3wp.exe", CPUPct: sumF(cpu), WS: sumU(2 << 30)},
			ProcRow{PID: 903, Name: `C:\secret\path.exe`, CPUPct: sumF(99), WS: sumU(64 << 30)}, ProcRow{PID: 904, Name: "", CPUPct: sumF(99)})
		g.clk.t = at
		if err := g.s.Append(s, ""); err != nil {
			t.Fatal(err)
		}
	}
	g.end = t0.Add(4 * time.Hour)
	g.clk.t = g.end
	_ = g.s.Append(sumSample(rng, g.clk.t, "r", 9999, 1, 1), "")
	_, fromRaw := g.minute(t0, t0.Add(2*time.Hour))
	if fromRaw.SummaryHours != 0 || len(fromRaw.Busy) != BusyByCPU+BusyByMemory-1 { // the pool is in both lists and counts once
		t.Fatalf("from raw: %d summary hours, %d programs", fromRaw.SummaryHours, len(fromRaw.Busy))
	}
	if res := g.pass(10); res.Built != 2 {
		t.Fatalf("pass = %+v", res)
	}
	_, stored := g.minute(t0, t0.Add(2*time.Hour))
	if stored.SummaryHours != 2 || len(stored.Busy) != len(fromRaw.Busy) {
		t.Fatalf("stored: %d summary hours, %d programs", stored.SummaryHours, len(stored.Busy))
	}
	for i, p := range stored.Busy {
		q := fromRaw.Busy[i]
		if p.Name != q.Name || *p.PeakCPUPct != *q.PeakCPUPct || *p.PeakWorkingSet != *q.PeakWorkingSet || p.Readings != q.Readings || !p.PeakCPUHour.Equal(*q.PeakCPUHour) {
			t.Fatalf("program %d: stored %+v, from raw %+v", i, p, q)
		}
	}
	// The first by CPU: the pool, both processes added (2 x 45), in the second hour; its memory is 5 GiB.
	top := stored.Busy[0]
	if top.Name != "w3wp.exe" || *top.PeakCPUPct != 90 || *top.PeakWorkingSet != 5<<30 || top.Readings != 480 || !top.PeakCPUHour.Equal(t0.Add(time.Hour)) {
		t.Fatalf("top = %+v", top)
	}
	names := map[string]bool{}
	for _, p := range stored.Busy {
		names[p.Name] = true
		if !busyNameOK(p.Name) {
			t.Fatalf("the list holds %q", p.Name)
		}
	}
	// By CPU: the pool and svc19 down to svc13. By memory: the pool (in already) and svc00 to svc03.
	for _, want := range []string{"svc19.exe", "svc13.exe", "svc00.exe", "svc03.exe"} {
		if !names[want] {
			t.Fatalf("%s is not in the list %v", want, names)
		}
	}
	if names["svc12.exe"] || names["svc04.exe"] {
		t.Fatalf("the list holds a program outside the top 8 by CPU and top 5 by memory: %v", names)
	}
	// One hour's stored list is bounded, and a summary whose list is longer is refused whole.
	data, err := os.ReadFile(filepath.Join(g.dir, SummaryNameFor(t0)))
	if err != nil {
		t.Fatal(err)
	}
	h, err := readSummaryHeader(data)
	if err != nil || len(h.Procs) != BusyByCPU+BusyByMemory || h.Procs[0].PeakCPUHour != nil { // in the first hour the pool is only in the memory list
		t.Fatalf("header: %d programs, %v", len(h.Procs), err)
	}
	h.Procs = append(h.Procs, h.Procs...)
	long, _ := encodeSummary(h, nil, nil)
	if _, err := readSummaryHeader(long); err == nil {
		t.Fatal("a summary with an over-long process list was accepted")
	}
}

// TestBL1009ResolutionParse and the refusal sentence (decision D-2 C, REQ-010, REQ-035): raw is the default, auto picks by
// the length of the window, a whole number of minutes 1 to 60 is accepted, minute is 1; everything else is refused with
// the one sentence every door uses.
func TestBL1009ResolutionParse(t *testing.T) {
	for in, want := range map[string]Resolution{
		"": {Mode: ResolutionRaw}, "raw": {Mode: ResolutionRaw}, " RAW ": {Mode: ResolutionRaw}, "auto": {Mode: ResolutionAuto}, "Auto": {Mode: ResolutionAuto},
		"minute": {Mode: ResolutionMinute, Minutes: 1}, "1": {Mode: ResolutionMinute, Minutes: 1}, "5": {Mode: ResolutionMinute, Minutes: 5},
		"60": {Mode: ResolutionMinute, Minutes: 60}, "05": {Mode: ResolutionMinute, Minutes: 5},
	} {
		if got, err := ParseResolution(in); err != nil || got != want {
			t.Errorf("ParseResolution(%q) = %+v, %v; want %+v", in, got, err, want)
		}
	}
	for _, in := range []string{"0", "61", "5m", "1.5", "-1", "+5", "minutes", "hour", "1e1", "0x5", "100", "5 5", "٥"} {
		if got, err := ParseResolution(in); !errors.Is(err, ErrResolution) || got != (Resolution{}) {
			t.Errorf("ParseResolution(%q) = %+v, %v; want the refusal", in, got, err)
		}
	}
	if ErrResolution.Error() != "resolution: raw, auto, or 1 to 60 minutes" || ResolutionRefusal != ErrResolution.Error() {
		t.Fatalf("the refusal sentence is %q", ErrResolution.Error())
	}
	auto := Resolution{Mode: ResolutionAuto}
	if got := auto.For(2 * time.Hour); got.Mode != ResolutionRaw {
		t.Errorf("auto over 2 hours = %+v, want raw", got)
	}
	if got := auto.For(2*time.Hour + time.Second); got != (Resolution{Mode: ResolutionMinute, Minutes: 1}) {
		t.Errorf("auto over more than 2 hours = %+v, want the summaries", got)
	}
	if got := (Resolution{Mode: ResolutionRaw}).For(30 * 24 * time.Hour); got.Mode != ResolutionRaw {
		t.Errorf("raw over 30 days = %+v", got)
	}
	if got := (Resolution{Mode: ResolutionMinute, Minutes: 15}).For(time.Minute); got.Minutes != 15 || got.String() != "15" {
		t.Errorf("15 minutes = %+v", got)
	}
	if auto.String() != "auto" || (Resolution{Mode: ResolutionRaw}).String() != "raw" {
		t.Error("String does not give the word back")
	}
}
