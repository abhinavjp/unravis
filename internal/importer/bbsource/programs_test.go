package bbsource

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/evidence"
	"api-audit-explorer/internal/importer"
)

// sentinel is planted in every name a per-program group carries (the app pool and the service), so any copy of it, or of
// a piece of it, into an event is caught.
const sentinel = "ZZSENTINELqx7"

// keyed stands in for the case's keyed pseudonym (casestore: kind + "-" + 8 hex of an HMAC): stable per value, no name.
func keyed(kind, v string) string {
	h := uint32(2166136261)
	for i := 0; i < len(v); i++ {
		h = (h ^ uint32(v[i])) * 16777619
	}
	const hex = "0123456789abcdef"
	b := make([]byte, 8)
	for i := 7; i >= 0; i-- {
		b[i], h = hex[h&15], h>>4
	}
	return kind + "-" + string(b)
}

func programSample(seq uint64, at time.Time) blackbox.Sample {
	pool, svc := "pool:"+sentinel+"Payroll", "svc:"+sentinel+"Billing"
	return blackbox.Sample{
		V: blackbox.FormatVersion, Run: "run-1", Seq: seq, T: at, CPU: fp(10),
		Proc10: &blackbox.Proc10Group{Targets: []blackbox.Proc10Target{
			{Target: pool, CPUPct: fp(180), WorkingSet: up(1 << 30), PrivateBytes: up(1 << 29)},
			{Target: svc, CPUPct: fp(3)},
		}},
		ProcIO: &blackbox.ProcIOGroup{Targets: []blackbox.ProcIOTarget{
			{Target: pool, IOReadBytesPerSec: fp(4096), IOWriteBytesPerSec: fp(512), PageFileBytes: up(1 << 28), VirtualBytes: up(1 << 34), ElapsedSec: fp(3600)},
		}},
		CLR: &blackbox.CLRGroup{Targets: []blackbox.CLRTarget{
			{Target: pool, Gen0Bytes: up(100), Gen1Bytes: up(200), Gen2Bytes: up(300), LOHBytes: up(400), PctTimeInGC: fp(12.5),
				AllocBytesPerSec: fp(1e6), ContentionPerSec: fp(2), Threads: fp(41), ExceptionsPerSec: fp(0)},
		}},
	}
}

func programLines(t *testing.T, samples ...blackbox.Sample) string {
	t.Helper()
	var b strings.Builder
	for _, s := range samples {
		raw, err := json.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}
		b.Write(raw)
		b.WriteByte('\n')
	}
	return b.String()
}

func ofPrograms(evs []evidence.Event) []evidence.Event {
	var out []evidence.Event
	for _, e := range evs {
		if e.Kind == KindCounter && strings.HasPrefix(e.Attrs["object"], ObjectPrograms) {
			out = append(out, e)
		}
	}
	return out
}

// noSentinel fails when any text of an event holds the planted name or a piece of it (8 characters or more).
func noSentinel(t *testing.T, evs []evidence.Event) {
	t.Helper()
	pieces := []string{sentinel, "Payroll", "Billing"}
	for i := 0; i+8 <= len(sentinel); i++ {
		pieces = append(pieces, sentinel[i:i+8])
	}
	for _, e := range evs {
		raw, err := json.Marshal(e)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range pieces {
			if strings.Contains(strings.ToLower(string(raw)), strings.ToLower(p)) {
				t.Fatalf("a program name (%q) reached an event: %s", p, raw)
			}
		}
	}
}

// BL-700: the per-program groups become counter events, each program told apart by the case's keyed label, never by its
// app pool or service name.
func TestEachWatchedProgramIsASeriesWithNoName(t *testing.T) {
	t0 := time.Date(2001, 9, 9, 1, 47, 0, 0, time.UTC)
	data := programLines(t, programSample(1, t0), programSample(2, t0.Add(15*time.Second)))
	evs, rep, err := parse(t, data, importer.Options{Pseudonymize: keyed})
	if err != nil {
		t.Fatal(err)
	}
	noSentinel(t, evs)
	got := map[string][]float64{}
	units := map[string]string{}
	for _, e := range ofPrograms(evs) {
		k := e.Attrs["object"] + "|" + e.Attrs["counter"] + "|" + e.Attrs["instance"]
		got[k] = append(got[k], *e.Value)
		units[k] = e.Unit
	}
	pool := "pool-" + strings.TrimPrefix(keyed("program", "pool:"+sentinel+"Payroll"), "program-")
	svc := "service-" + strings.TrimPrefix(keyed("program", "svc:"+sentinel+"Billing"), "program-")
	want := map[string]struct {
		v    float64
		unit string
	}{
		ObjectPrograms + "|% Processor Time|" + pool:                {180, "percent-one-core"},
		ObjectPrograms + "|Working Set|" + pool:                     {1 << 30, "bytes"},
		ObjectPrograms + "|Private Bytes|" + pool:                   {1 << 29, "bytes"},
		ObjectPrograms + "|% Processor Time|" + svc:                 {3, "percent-one-core"},
		ObjectPrograms + "|IO Read Bytes/sec|" + pool:               {4096, "per-sec"},
		ObjectPrograms + "|IO Write Bytes/sec|" + pool:              {512, "per-sec"},
		ObjectPrograms + "|Page File Bytes|" + pool:                 {1 << 28, "bytes"},
		ObjectPrograms + "|Virtual Bytes|" + pool:                   {1 << 34, "bytes"},
		ObjectPrograms + "|Elapsed Time|" + pool:                    {3600 * 1000, "ms"},
		ObjectProgramsNET + "|Gen 0 heap size|" + pool:              {100, "bytes"},
		ObjectProgramsNET + "|Gen 1 heap size|" + pool:              {200, "bytes"},
		ObjectProgramsNET + "|Gen 2 heap size|" + pool:              {300, "bytes"},
		ObjectProgramsNET + "|Large Object Heap size|" + pool:       {400, "bytes"},
		ObjectProgramsNET + "|% Time in GC|" + pool:                 {12.5, "percent"},
		ObjectProgramsNET + "|Allocated Bytes/sec|" + pool:          {1e6, "per-sec"},
		ObjectProgramsNET + "|Contention Rate / sec|" + pool:        {2, "per-sec"},
		ObjectProgramsNET + "|# of current logical Threads|" + pool: {41, "count"},
		ObjectProgramsNET + "|# of Exceps Thrown / sec|" + pool:     {0, "per-sec"},
	}
	for k, w := range want {
		if !reflect.DeepEqual(got[k], []float64{w.v, w.v}) || units[k] != w.unit {
			t.Errorf("%s: %v %q, want two samples of %v %q", k, got[k], units[k], w.v, w.unit)
		}
	}
	if len(got) != len(want) {
		keys := make([]string, 0, len(got))
		for k := range got {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		t.Errorf("%d series, want %d (a figure that was not read must not become one): %v", len(got), len(want), keys)
	}
	if !contains(rep.KnownGaps, GapPrograms) {
		t.Errorf("known gaps %v, want the program sentence", rep.KnownGaps)
	}
	ids := map[string]bool{}
	for _, e := range evs {
		if ids[e.EvidenceID] {
			t.Fatalf("two events share the id %s", e.EvidenceID)
		}
		ids[e.EvidenceID] = true
	}
}

// With no keyed label (no case key, or a pseudonymizer that fails closed) a program is left out, never shown under its
// name or under one shared "other" series that would mix two programs.
func TestAProgramWithNoKeyedLabelIsLeftOut(t *testing.T) {
	t0 := time.Date(2001, 9, 9, 1, 47, 0, 0, time.UTC)
	data := programLines(t, programSample(1, t0))
	for name, p := range map[string]func(string, string) string{
		"no pseudonymizer": nil,
		"fails closed":     func(string, string) string { return "" },
		"echoes the name":  func(kind, v string) string { return kind + "-" + v },
		"not hex":          func(kind, v string) string { return kind + "-payroll" },
	} {
		t.Run(name, func(t *testing.T) {
			evs, rep, err := parse(t, data, importer.Options{Pseudonymize: p})
			if err != nil {
				t.Fatal(err)
			}
			noSentinel(t, evs)
			if n := len(ofPrograms(evs)); n != 0 {
				t.Errorf("%d program events, want none", n)
			}
			if len(counters(evs, "% Processor Time")) == 0 {
				t.Errorf("the host figures of the sample were lost too")
			}
			if !contains(rep.KnownGaps, GapProgramsUnlabelled) {
				t.Errorf("known gaps %v", rep.KnownGaps)
			}
		})
	}
}

// A target that is neither an app pool nor a service, two targets that come out under one label, a damaged group and
// more programs than the cap: each costs only itself.
func TestProgramGroupsStayBounded(t *testing.T) {
	t0 := time.Date(2001, 9, 9, 1, 47, 0, 0, time.UTC)
	s := programSample(1, t0)
	s.ProcIO, s.CLR = nil, nil
	s.Proc10.Targets = append(s.Proc10.Targets,
		blackbox.Proc10Target{Target: "C:\\inetpub\\" + sentinel + "\\app.exe", CPUPct: fp(1)}, // winok: a target key string the reader must refuse, never opened as a file
		blackbox.Proc10Target{Target: "pool:" + sentinel + "Payroll", CPUPct: fp(99)})
	for i := 0; i < maxPrograms+5; i++ {
		s.Proc10.Targets = append(s.Proc10.Targets, blackbox.Proc10Target{Target: "pool:" + sentinel + itoa(int64(i)), CPUPct: fp(1)})
	}
	line := programLines(t, s)
	line = strings.Replace(line, `"v":1`, `"v":1,"clr":{"targets":"not a list"}`, 1)
	evs, rep, err := parse(t, line, importer.Options{Pseudonymize: keyed, Limits: importer.Limits{MaxRejectFraction: 1}})
	if err != nil {
		t.Fatal(err)
	}
	noSentinel(t, evs)
	labels := map[string]bool{}
	for _, e := range ofPrograms(evs) {
		if e.Attrs["counter"] == "% Processor Time" {
			if labels[e.Attrs["instance"]] {
				t.Fatalf("two programs share the series %s", e.Attrs["instance"])
			}
			labels[e.Attrs["instance"]] = true
		}
	}
	if len(labels) != maxPrograms {
		t.Errorf("%d programs, want the cap of %d", len(labels), maxPrograms)
	}
	for _, g := range []string{GapPrograms, GapGroupCut, GapGroupDamaged} {
		if !contains(rep.KnownGaps, g) {
			t.Errorf("known gaps %v, want %q", rep.KnownGaps, g)
		}
	}
}

// Every object and counter name the per-program groups write is listed in the case export's enums (evidence cannot import
// this package, so the lists are copies; a name missing there would be dropped from every export).
func TestProgramNamesAreKnownToTheCaseExport(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "..", "evidence", "caseexport_enums.go"))
	if err != nil {
		t.Fatal(err)
	}
	t0 := time.Date(2001, 9, 9, 1, 47, 0, 0, time.UTC)
	evs, _, err := parse(t, programLines(t, programSample(1, t0)), importer.Options{Pseudonymize: keyed})
	if err != nil {
		t.Fatal(err)
	}
	pe := ofPrograms(evs)
	if len(pe) == 0 {
		t.Fatal("no program events")
	}
	for _, e := range pe {
		for _, n := range []string{e.Attrs["object"], e.Attrs["counter"]} {
			if !strings.Contains(string(src), strconv.Quote(n)) {
				t.Errorf("%q is not in caseexport_enums.go", n)
			}
		}
	}
}

// The program sentences are fixed known-gap sentences like the others: none of them claims a cause.
func TestProgramGapSentencesClaimNoCause(t *testing.T) {
	for _, g := range []string{GapPrograms, GapProgramsUnlabelled, GapGroupsNotRead, GapGroupCut} {
		if err := evidence.LintCausal(g); err != nil {
			t.Errorf("%q: %v", g, err)
		}
	}
}
