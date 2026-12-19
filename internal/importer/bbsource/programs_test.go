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
		"another prefix":   func(kind, v string) string { return "payroll-1a2b3c4d" },
		"another kind":     func(kind, v string) string { return "pool-1a2b3c4d" },
		"prefixed kind":    func(kind, v string) string { return "x" + kind + "-1a2b3c4d" },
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
	raw, err := os.ReadFile(filepath.Join("..", "..", "evidence", "caseexport_enums.go"))
	if err != nil {
		t.Fatal(err)
	}
	src := strings.ReplaceAll(string(raw), "\r\n", "\n") // a Windows checkout has CRLF line ends
	t0 := time.Date(2001, 9, 9, 1, 47, 0, 0, time.UTC)
	evs, _, err := parse(t, programLines(t, programSample(1, t0)), importer.Options{Pseudonymize: keyed})
	if err != nil {
		t.Fatal(err)
	}
	pe := ofPrograms(evs)
	if len(pe) == 0 {
		t.Fatal("no program events")
	}
	// Each name must be in its own list: an object in counterObjects, a counter in counterNames (a name anywhere else in the
	// file, or in the other list, is still dropped from the export).
	list := func(start, end string) string {
		i := strings.Index(src, start)
		j := strings.Index(src[i+1:], end)
		if i < 0 || j < 0 {
			t.Fatalf("no %s list in caseexport_enums.go", start)
		}
		return src[i : i+1+j]
	}
	objects := list("counterObjects = fold(", "counterNames = fold(")
	names := list("counterNames = fold(", "\n)\n")
	for _, e := range pe {
		if !strings.Contains(objects, strconv.Quote(e.Attrs["object"])) {
			t.Errorf("object %q is not in counterObjects", e.Attrs["object"])
		}
		if !strings.Contains(names, strconv.Quote(e.Attrs["counter"])) {
			t.Errorf("counter %q is not in counterNames", e.Attrs["counter"])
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

// BL-700 review MUST 3: one sample line can hold the Redis and MongoDB state changes and every per-program group at once.
// Each event of that line needs its own id; the program slots once started at the service-state base and the first two
// program figures took the ids of the two state events.
func TestOneLineWithServiceStatesAndEveryProgramGroupHasDistinctIDs(t *testing.T) {
	t0 := time.Date(2001, 9, 9, 1, 47, 0, 0, time.UTC)
	s := programSample(1, t0)
	s.Redis = &blackbox.RedisGroup{State: blackbox.RedisPasswordRefused}
	s.Mongo = &blackbox.MongoGroup{State: blackbox.MongoNotTrusted}
	evs, rep, err := parse(t, programLines(t, s), importer.Options{Pseudonymize: keyed})
	if err != nil || rep.Rejected != 0 {
		t.Fatalf("err %v rejected %d", err, rep.Rejected)
	}
	if n := len(ofKind(evs, KindServiceState)); n != 2 {
		t.Fatalf("%d service-state events, want Redis and MongoDB", n)
	}
	objects := map[string]bool{}
	for _, e := range ofPrograms(evs) {
		objects[e.Attrs["object"]] = true
	}
	if !objects[ObjectPrograms] || !objects[ObjectProgramsNET] {
		t.Fatalf("program objects %v, want proc10, procIO and clr figures", objects)
	}
	ids := map[string]string{}
	for _, e := range evs {
		what := e.Kind + " " + e.Attrs["object"] + " " + e.Attrs["counter"] + " " + e.Attrs["service"]
		if other, ok := ids[e.EvidenceID]; ok {
			t.Fatalf("two events share the id %s: %q and %q", e.EvidenceID, other, what)
		}
		ids[e.EvidenceID] = what
	}
}

// The index ranges of one line do not overlap, whatever the inputs: the program block ends before the next base.
func TestProgramIndexRangeIsItsOwn(t *testing.T) {
	end := idxPrograms + len(programGroups)*maxPrograms*programSlots
	for _, base := range []int{idxServiceState, idxServiceState + 1, idxMongoStatus, idxMongoOpList, idxProcs, idxRunStart, idxGap, idxDumps} {
		if base >= idxPrograms && base < end {
			t.Errorf("index base %d lies inside the program range [%d, %d)", base, idxPrograms, end)
		}
	}
}

// BL-700 review MUST 4: two targets that come out under one label (the same program twice in a sample, or two keys the
// pseudonymizer maps to one label) give no figures for that label at all; keeping the first would guess which is right.
func TestALabelSeenTwiceKeepsNeitherTarget(t *testing.T) {
	t0 := time.Date(2001, 9, 9, 1, 47, 0, 0, time.UTC)
	s := programSample(1, t0)
	s.ProcIO, s.CLR = nil, nil
	s.Proc10.Targets = append(s.Proc10.Targets, blackbox.Proc10Target{Target: "pool:" + sentinel + "Payroll", CPUPct: fp(99)})
	evs, rep, err := parse(t, programLines(t, s), importer.Options{Pseudonymize: keyed, Limits: importer.Limits{MaxRejectFraction: 1}})
	if err != nil {
		t.Fatal(err)
	}
	dup := "pool-" + strings.TrimPrefix(keyed(pseudoKindProgram, "pool:"+sentinel+"Payroll"), pseudoKindProgram+"-")
	var services int
	for _, e := range ofPrograms(evs) {
		if e.Attrs["instance"] == dup {
			t.Fatalf("a figure of the label seen twice was kept: %s %s", e.Attrs["counter"], e.Attrs["value"])
		}
		if strings.HasPrefix(e.Attrs["instance"], "service-") {
			services++
		}
	}
	if services == 0 {
		t.Fatal("the service, seen once, was lost too")
	}
	if !contains(rep.KnownGaps, GapGroupDamaged) {
		t.Errorf("known gaps %v", rep.KnownGaps)
	}
}
