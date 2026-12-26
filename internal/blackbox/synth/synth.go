// Package synth writes one synthetic whole-stack Blackbox recording folder for tests: every recorder group and every SQL sample kind,
// with controlled workloads at known times, so the chart and investigation journeys can check exact values. It is test support, not
// shipped behaviour: nothing in the product imports it.
//
// The host samples go through the recorder's own store (blackbox.OpenStore, Store.Append, Store.Event, Store.Close), so the hourly
// files, the manifest, the gaps and the restart mark are the ones a real recorder leaves. The SQL service has no exported writer
// (bbsql.Runner.appendSample is private), so its files are written as the same line it writes: one bbsql.SampleDoc per line, at
// bbsql.SamplePath, with the row structs the samplers decode into.
//
// Nothing here is a reading of any server. The run is deterministic: a fixed start, a fixed seed and no wall clock.
package synth

import (
	"math/rand"
	"reflect"
	"strings"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// Epoch is the start of a recording when Options.Start is zero.
var Epoch = time.Date(2026, 11, 3, 6, 0, 0, 0, time.UTC)

// Cycle is how often the workloads come back in a recording longer than one cycle. The restart, the gap and the crash dump happen
// once, in the first cycle.
const Cycle = 4 * time.Hour

// Window is a stretch of time, From included and To not.
type Window struct{ From, To time.Time }

// Has reports whether t is inside w.
func (w Window) Has(t time.Time) bool { return !t.Before(w.From) && t.Before(w.To) }

// Options says what to write. The zero value is the four-hour journey recording.
type Options struct {
	Start           time.Time     // Epoch when zero
	Duration        time.Duration // Cycle when zero
	IntervalSeconds int           // blackbox.DefaultIntervalSecond when zero
	// Plain leaves out the one-off recorder faults (the restart, the gap, the stretch with Redis unread), for a recording that
	// only measures read cost.
	Plain bool
}

// The figures of the controlled workloads. A journey asserts against these names, never against a copied number.
const (
	Host = "SYNTH-WEB01"
	Name = "synth"

	CPUQuiet, CPUSpike         = 22.0, 96.0
	SQLProcQuiet, SQLProcSpike = 6.0, 82.0
	SQLSharePctQuiet           = 12
	SQLSharePctSpike           = 88
	QueueQuiet, QueueBuilt     = 0.0, 180.0
	QueueAgeBuiltMs            = 9000.0
	Rejected503                = 55
	RedisOpsQuiet              = 1200.0
	RedisOpsStall              = 40.0
	RedisSlowUsec              = 850_000
	RedisBlockedStall          = 30
	MongoLongSecs              = 14
	MongoSlowCount             = 7
	BlockedTasks               = 6
	BlockBaseWaitMs            = 6000
	HeadSession                = 55
	LongestRunUs               = 42_000_000
	SpikeQueryCPUUs            = 240_000_000
	QuietQueryCPUUs            = 3_000_000
	DiskFreePct                = 61.0
	VolumeFreePct              = 61.0
	DumpName                   = "w3wp.exe.4120.dmp"
	DumpBytes                  = 512 << 20
	MarkerDetail               = "synthetic note"
	Pool, QuietPool            = "ShopPool", "ApiPool"
	Site, SiteFolder           = "shop.example", "W3SVC1"
	SQLInstance                = "MSSQLSERVER"
	NetProgram                 = "Shop.Api"
	ExtraCounterPath           = `\System\Processor Queue Length`
	WatchedPath                = `C:\inetpub\wwwroot\shop\web.config`
	FactsOS                    = "Windows Server 2022 Standard 10.0.20348"
)

// The query fingerprints of the workloads: the head blocker's query, the query whose plan changed and then ran long, and the query
// that used the processor in the spike. The two plan fingerprints are the plan before and after the change.
const (
	HeadQuery  = "0x00AABBCCDDEEFF11"
	PlanQuery  = "0x1122334455667788"
	SpikeQuery = "0x9988776655443322"
	PlanBefore = "0xAAAA000000000001"
	PlanAfter  = "0xBBBB000000000002"
)

// StatementSentinel is inside the only statement text the recording holds (the qtext line, in its own file). No reader may show it.
var StatementSentinel = "Synth" + "PlantedStatement"

// Recording is what Write wrote and where the workloads are.
type Recording struct {
	Dir             string
	Start, End      time.Time
	IntervalSeconds int
	Samples         int

	// The workloads of the first cycle.
	Blocking, LongQuery, CPUSpike, RedisStall, MongoSlow, IISQueue Window
	// RestartHole is from the clean stop of the first run to the start of the second; Gap is a stretch one run did not sample;
	// RedisUnread is a stretch where the Redis reading was off while everything else was read.
	RestartHole, Gap, RedisUnread  Window
	PlanChangeAt, DumpAt, MarkerAt time.Time
	// DeadlockAt is the deadlock the hourly deadlock read reports; LongWaitAt the long wait of the legacy health kind.
	DeadlockAt, LongWaitAt time.Time

	// Groups counts the samples that carry each recorder group, by the group's name in the sample; SQLKinds the lines of each SQL
	// kind, the withheld text kind included. A registered group or kind missing here has no synthetic data.
	Groups   map[string]int
	SQLKinds map[string]int
}

type builder struct {
	rec   *Recording
	opt   Options
	rng   *rand.Rand
	netIn uint64
}

func at(start time.Time, fromMin, toMin int) Window {
	return Window{From: start.Add(time.Duration(fromMin) * time.Minute), To: start.Add(time.Duration(toMin) * time.Minute)}
}

// inCycle reports whether t falls in w or in the same stretch of a later cycle.
func (b *builder) inCycle(w Window, t time.Time) bool {
	off := t.Sub(b.rec.Start) % Cycle
	return w.Has(b.rec.Start.Add(off))
}

// Write writes the recording into dir, which must be empty or not there yet.
func Write(dir string, opt Options) (*Recording, error) {
	if opt.Start.IsZero() {
		opt.Start = Epoch
	}
	if opt.Duration <= 0 {
		opt.Duration = Cycle
	}
	if opt.IntervalSeconds <= 0 {
		opt.IntervalSeconds = blackbox.DefaultIntervalSecond
	}
	s := opt.Start.UTC().Truncate(time.Hour)
	rec := &Recording{
		Dir: dir, Start: s, End: s.Add(opt.Duration), IntervalSeconds: opt.IntervalSeconds,
		Blocking: at(s, 30, 40), LongQuery: at(s, 60, 75), CPUSpike: at(s, 90, 105), RedisStall: at(s, 120, 130),
		MongoSlow: at(s, 140, 150), IISQueue: at(s, 160, 170),
		PlanChangeAt: s.Add(60 * time.Minute), DumpAt: s.Add(172 * time.Minute), MarkerAt: s.Add(15 * time.Minute),
		DeadlockAt: s.Add(34 * time.Minute), LongWaitAt: s.Add(36 * time.Minute),
		Groups: map[string]int{}, SQLKinds: map[string]int{},
	}
	if !opt.Plain {
		rec.RestartHole, rec.Gap, rec.RedisUnread = at(s, 180, 186), at(s, 200, 205), at(s, 215, 225)
	}
	b := &builder{rec: rec, opt: opt, rng: rand.New(rand.NewSource(20261103))} //nolint:gosec // a fixed seed for repeatable test data
	if err := b.writeHost(); err != nil {
		return nil, err
	}
	if err := b.writeSQL(); err != nil {
		return nil, err
	}
	return rec, nil
}

func (b *builder) writeHost() error {
	rec := b.rec
	now := rec.Start
	open := func(run string) (*blackbox.Store, error) {
		return blackbox.OpenStore(rec.Dir, blackbox.StoreOptions{
			Name: Name, Version: "synth", Host: Host, IntervalSeconds: rec.IntervalSeconds, RunID: run, Now: func() time.Time { return now },
		})
	}
	run := "run-1"
	st, err := open(run)
	if err != nil {
		return err
	}
	step := time.Duration(rec.IntervalSeconds) * time.Second
	seq, first, noted := uint64(0), true, false
	for t := rec.Start; t.Before(rec.End); t = t.Add(step) {
		if rec.RestartHole.Has(t) || rec.Gap.Has(t) {
			if run == "run-1" && rec.RestartHole.Has(t) {
				now = rec.RestartHole.From
				if err := st.Close("stopped"); err != nil {
					return err
				}
				now, run, seq, first = rec.RestartHole.To, "run-2", 0, true
				if st, err = open(run); err != nil {
					return err
				}
			}
			continue
		}
		now = t
		if !noted && !t.Before(rec.MarkerAt) {
			st.Event(blackbox.EventHousekeeping, MarkerDetail)
			noted = true
		}
		seq++
		smp := b.sample(t, run, seq, first)
		first = false
		for _, name := range groupsOf(&smp) {
			rec.Groups[name]++
		}
		if err := st.Append(smp, ""); err != nil {
			return err
		}
		rec.Samples++
	}
	now = rec.End
	return st.Close("stopped")
}

// groupsOf lists the group blocks a sample carries, by their name in the sample (the same name the group is registered under).
func groupsOf(s *blackbox.Sample) []string {
	var out []string
	v := reflect.ValueOf(s).Elem()
	for i := 0; i < v.NumField(); i++ {
		f := v.Field(i)
		if f.Kind() != reflect.Pointer || f.IsNil() || f.Type().Elem().Kind() != reflect.Struct {
			continue
		}
		name, _, _ := strings.Cut(v.Type().Field(i).Tag.Get("json"), ",")
		out = append(out, name)
	}
	return out
}
