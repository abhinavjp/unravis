package blackbox

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

type stubGroup struct {
	name  string
	calls int
}

func (g *stubGroup) Name() string   { return g.name }
func (g *stubGroup) Optional() bool { return true }
func (g *stubGroup) Collect(time.Time, float64) (any, error) {
	g.calls++
	return &VMGroup{}, nil
}

func boolp(b bool) *bool { return &b }

// testConfig is a valid configuration on any OS: the folder is a real absolute path of the test machine.
func testConfig(t *testing.T) Config {
	t.Helper()
	c := Default()
	c.Name = "bb"
	c.Folder = filepath.Join(t.TempDir(), "UnravisBlackbox")
	c.LogPaths = []string{t.TempDir()}
	return c
}

var collectorIDRe = regexp.MustCompile(`^[a-z]+\.[a-z0-9]+$`)

// Every registered group is in the catalogue exactly once and the catalogue names no group that is not registered, so
// a new group cannot ship without an id (and settings cannot name something that does not exist).
func TestCatalogueMatchesRegistry(t *testing.T) {
	registryMu.Lock()
	regs := map[string]registration{}
	for k, v := range registry {
		regs[k] = v
	}
	registryMu.Unlock()
	seenID := map[string]bool{}
	seenGroup := map[string]bool{}
	for _, c := range Catalogue() {
		if !collectorIDRe.MatchString(c.ID) {
			t.Errorf("id %q is not <area>.<name> in lower case", c.ID)
		}
		if seenID[c.ID] {
			t.Errorf("id %q appears twice", c.ID)
		}
		seenID[c.ID] = true
		switch c.Kind {
		case KindCounter, KindDMV, KindCommand, KindFile, KindPath:
		default:
			t.Errorf("%s: unknown kind %q", c.ID, c.Kind)
		}
		if c.Title == "" || (c.Load != LoadLight && c.Load != LoadHeavy) {
			t.Errorf("%s: needs a title and a load tag", c.ID)
		}
		if c.Group == "" {
			continue
		}
		if seenGroup[c.Group] {
			t.Errorf("group %q has two ids", c.Group)
		}
		seenGroup[c.Group] = true
		reg, ok := regs[c.Group]
		if !ok {
			t.Errorf("%s names group %q, which is not registered", c.ID, c.Group)
			continue
		}
		if c.Always == reg.optional {
			t.Errorf("%s: always=%v but the group's optional=%v; the two must agree", c.ID, c.Always, reg.optional)
		}
	}
	for name := range regs {
		if !seenGroup[name] {
			t.Errorf("group %q has no catalogue id", name)
		}
	}
}

func TestCatalogueIsSortedAndACopy(t *testing.T) {
	a := Catalogue()
	for i := 1; i < len(a); i++ {
		if a[i-1].ID >= a[i].ID {
			t.Fatalf("not sorted at %s", a[i].ID)
		}
	}
	a[0].Title = "changed"
	if Catalogue()[0].Title == "changed" {
		t.Fatal("Catalogue returned the live slice")
	}
}

func TestCollectorsValidation(t *testing.T) {
	good := func() Config { return testConfig(t) }
	cases := []struct {
		name string
		set  map[string]CollectorSetting
		want string // "" = valid
	}{
		{"none", nil, ""},
		{"off and slower", map[string]CollectorSetting{"host.tcp": {On: boolp(false)}, "host.dumps": {EverySec: 60}}, ""},
		{"unknown id", map[string]CollectorSetting{"redis.slowlog": {On: boolp(true)}}, "not a known collector"},
		{"always on cannot go off", map[string]CollectorSetting{"host.diskcpu": {On: boolp(false)}}, "cannot be switched off"},
		{"always on cannot be slowed", map[string]CollectorSetting{"host.diskcpu": {EverySec: 30}}, "cannot be slowed down"},
		{"odd every", map[string]CollectorSetting{"host.tcp": {EverySec: 7}}, "must be 5, 15, 30"},
		{"faster than the sample", map[string]CollectorSetting{"host.tcp": {EverySec: 5}}, "whole multiple"},
		{"not a multiple", map[string]CollectorSetting{"host.tcp": {EverySec: 900 + 0}}, ""},
	}
	for _, tc := range cases {
		c := good()
		c.Collectors = tc.set
		err := c.Validate()
		switch {
		case tc.want == "" && err != nil:
			t.Errorf("%s: unexpected error %v", tc.name, err)
		case tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)):
			t.Errorf("%s: want error containing %q, got %v", tc.name, tc.want, err)
		case tc.want != "" && !errors.Is(err, ErrInvalidConfig):
			t.Errorf("%s: error is not ErrInvalidConfig", tc.name)
		}
	}
	c := good()
	c.Collectors = map[string]CollectorSetting{}
	for i := 0; i <= maxCollectorSettings; i++ {
		c.Collectors[string(rune('a'+i%26))+strings.Repeat("x", i)] = CollectorSetting{}
	}
	if err := c.Validate(); err == nil {
		t.Error("too many entries were accepted")
	}
}

func TestCollectorsRoundTripAndUnknownFieldRefused(t *testing.T) {
	c := testConfig(t)
	c.Collectors = map[string]CollectorSetting{"host.tcp": {On: boolp(false)}, "web.iis": {EverySec: 60}}
	data, err := c.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	back, err := ParseConfig(data)
	if err != nil {
		t.Fatal(err)
	}
	if back.CollectorOn("host.tcp") || !back.CollectorOn("web.iis") || back.CollectorEvery("web.iis") != time.Minute {
		t.Errorf("round trip lost the settings: %+v", back.Collectors)
	}
	if _, err := ParseConfig([]byte(`{"name":"bb","folder":` + jsonString(c.Folder) + `,"collectors":{"host.tcp":{"on":true,"command":"calc"}}}`)); err == nil {
		t.Error("an unknown field inside a collector setting was accepted: settings must never carry commands")
	}
	// Default config has no collectors key at all, so old files and new files read the same.
	d := testConfig(t)
	out, _ := d.Marshal()
	if strings.Contains(string(out), "collectors") {
		t.Error("a default config writes a collectors key")
	}
}

func TestCollectorStatesCoverCatalogue(t *testing.T) {
	c := Default()
	c.Name = "bb"
	c.Collectors = map[string]CollectorSetting{"host.tcp": {On: boolp(false)}, "web.iis": {EverySec: 60}}
	st := c.CollectorStates()
	if len(st) != len(Catalogue()) {
		t.Fatalf("states %d, catalogue %d", len(st), len(Catalogue()))
	}
	for _, s := range st {
		switch s.ID {
		case "host.tcp":
			if s.On {
				t.Error("host.tcp should be off")
			}
		case "web.iis":
			if !s.On || s.EverySec != 60 {
				t.Errorf("web.iis: %+v", s)
			}
		case "paths.files", "host.facts":
			if !s.On || s.EverySec != 3600 {
				t.Errorf("%s should be on every 3600 s by default, got %+v", s.ID, s)
			}
		case "proc.netcore", dynamicPortsID:
			if s.On || s.EverySec != 15 {
				t.Errorf("a collector that is off by default should be off until switched on, got %+v", s)
			}
		default:
			if !s.On || s.EverySec != 15 {
				t.Errorf("%s should be on every 15 s, got %+v", s.ID, s)
			}
		}
	}
}

func TestBuildGroupsSkipsSwitchedOffCollectors(t *testing.T) {
	swapRegistry(t)
	for _, n := range []string{"tcp", "vm", "diskCpu"} {
		name, optional := n, n != "diskCpu"
		RegisterGroup(name, optional, func(GroupDeps) (Group, error) { return &stubGroup{name: name}, nil })
	}
	cfg := Default()
	cfg.Name = "bb"
	// Not validated on purpose: the always-on guard in BuildGroups must hold even for a config that skipped Validate.
	cfg.Collectors = map[string]CollectorSetting{"host.tcp": {On: boolp(false)}, "host.diskcpu": {On: boolp(false)}}
	var got []string
	for _, g := range BuildGroups(GroupDeps{Config: cfg}) {
		got = append(got, g.Name())
	}
	if strings.Join(got, ",") != "diskCpu,vm" {
		t.Errorf("built %v, want diskCpu and vm only", got)
	}
}

func TestEveryGroupRunsOncePerPeriodAndLeavesNoTrace(t *testing.T) {
	inner := &stubGroup{name: "tcp"}
	g := &everyGroup{inner: inner, every: time.Minute, slack: 7500 * time.Millisecond}
	t0 := time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)
	ran := 0
	for i := 0; i < 8; i++ { // eight 15 s ticks = two minutes
		_, err := g.Collect(t0.Add(time.Duration(i)*15*time.Second), 15)
		if err == nil {
			ran++
		} else if !errors.Is(err, errNotApplicable) {
			t.Fatalf("tick %d: %v", i, err)
		}
	}
	if ran != 2 || inner.calls != 2 {
		t.Errorf("ran %d times (inner %d), want 2", ran, inner.calls)
	}
	// A tick a little early still counts as the next period.
	g2 := &everyGroup{inner: &stubGroup{name: "tcp"}, every: time.Minute, slack: 7500 * time.Millisecond}
	_, _ = g2.Collect(t0, 15)
	if _, err := g2.Collect(t0.Add(58*time.Second), 15); err != nil {
		t.Errorf("a tick 2 s early skipped a whole period: %v", err)
	}
}

// A paced group (facts, paths) between its periods must not be written into the sample as something this PC does not have.
func TestPacedGroupNotDueIsNeitherMissingNorAbsent(t *testing.T) {
	g := &everyGroup{inner: &stubGroup{name: "facts"}, every: time.Hour}
	t0 := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	if _, err := g.Collect(t0, 15); err != nil {
		t.Fatal(err)
	}
	v, err := g.Collect(t0.Add(15*time.Second), 15)
	var s Sample
	c := &groupCollector{}
	c.applyOutcome(g, &workerSlot{ready: true, out: groupOutcome{v: v, err: err}}, t0.Add(15*time.Second), &s)
	if len(s.Missing) != 0 || len(s.Absent) != 0 {
		t.Errorf("Missing = %v, Absent = %v, want neither", s.Missing, s.Absent)
	}
}

// A quiet read (no new Windows events, no new SQL log lines) is not a missing group, not absent, and does not mark the group dormant.
func TestQuietReadIsNeitherMissingNorAbsentNorDormant(t *testing.T) {
	var s Sample
	c := &groupCollector{}
	c.applyOutcome(&stubGroup{name: "events"}, &workerSlot{ready: true, out: groupOutcome{}}, time.Unix(1000, 0), &s)
	c.applyOutcome(&stubGroup{name: "sqlLog"}, &workerSlot{ready: true, out: groupOutcome{err: errQuiet}}, time.Unix(1000, 0), &s)
	if len(s.Missing) != 0 || len(s.Absent) != 0 {
		t.Errorf("Missing = %v, Absent = %v, want neither", s.Missing, s.Absent)
	}
	if dormantAnswer(errQuiet) || !dormantAnswer(errNotApplicable) {
		t.Error("a quiet read must not mark a group dormant, and a not-applicable one must")
	}
}

func TestBuildGroupsSlowsACollector(t *testing.T) {
	swapRegistry(t)
	stub := &stubGroup{name: "tcp"}
	RegisterGroup("tcp", true, func(GroupDeps) (Group, error) { return stub, nil })
	cfg := Default()
	cfg.Name = "bb"
	cfg.Collectors = map[string]CollectorSetting{"host.tcp": {EverySec: 60}}
	gs := BuildGroups(GroupDeps{Config: cfg})
	if len(gs) != 1 {
		t.Fatalf("built %d groups", len(gs))
	}
	t0 := time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)
	for i := 0; i < 4; i++ {
		_, _ = gs[0].Collect(t0.Add(time.Duration(i)*15*time.Second), 15)
	}
	if stub.calls != 1 {
		t.Errorf("inner ran %d times in one minute, want 1", stub.calls)
	}
}

func jsonString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

type flakyGroup struct {
	fails int
	calls int
}

func (g *flakyGroup) Name() string   { return "tcp" }
func (g *flakyGroup) Optional() bool { return true }
func (g *flakyGroup) Collect(time.Time, float64) (any, error) {
	g.calls++
	if g.calls <= g.fails {
		return nil, errGroupUnavailable
	}
	return &VMGroup{}, nil
}

// A failed read does not use up the period: the next sample tries again.
func TestEveryGroupRetriesAfterAFailedRead(t *testing.T) {
	inner := &flakyGroup{fails: 2}
	g := &everyGroup{inner: inner, every: time.Hour, slack: 7500 * time.Millisecond}
	t0 := time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)
	for i, wantErr := range []bool{true, true, false, true} {
		_, err := g.Collect(t0.Add(time.Duration(i)*15*time.Second), 15)
		if (err != nil) != wantErr {
			t.Fatalf("tick %d: err=%v, wantErr=%v", i, err, wantErr)
		}
	}
	if inner.calls != 3 {
		t.Errorf("inner ran %d times, want 3 (two failures, one success, then quiet for the hour)", inner.calls)
	}
}

// Tick times jitter by what earlier groups took; a late tick followed by an early one must not skip a period.
func TestEveryGroupToleratesTickJitter(t *testing.T) {
	inner := &stubGroup{name: "tcp"}
	g := &everyGroup{inner: inner, every: time.Minute, slack: 7500 * time.Millisecond}
	t0 := time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)
	// First run late in its tick (+3 s), then ticks 60 s later but early in theirs (+0 s): 57 s apart.
	_, _ = g.Collect(t0.Add(3*time.Second), 15)
	for _, off := range []int{15, 30, 45} {
		_, _ = g.Collect(t0.Add(time.Duration(off)*time.Second), 15)
	}
	if _, err := g.Collect(t0.Add(60*time.Second), 15); err != nil {
		t.Errorf("a tick 57 s after the last run skipped the whole period: %v", err)
	}
	if inner.calls != 2 {
		t.Errorf("inner ran %d times, want 2", inner.calls)
	}
}

func TestEveryGroupRunsAfterAClockStepBack(t *testing.T) {
	inner := &stubGroup{name: "tcp"}
	g := &everyGroup{inner: inner, every: time.Hour, slack: 7500 * time.Millisecond}
	t0 := time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)
	_, _ = g.Collect(t0, 15)
	if _, err := g.Collect(t0.Add(-time.Hour), 15); err != nil {
		t.Errorf("the group stayed silent after the clock stepped back: %v", err)
	}
}

func TestBuildGroupsNeverSlowsAnAlwaysOnGroup(t *testing.T) {
	swapRegistry(t)
	RegisterGroup("diskCpu", false, func(GroupDeps) (Group, error) { return &stubGroup{name: "diskCpu"}, nil })
	cfg := testConfig(t)
	cfg.Collectors = map[string]CollectorSetting{"host.diskcpu": {EverySec: 3600}} // not validated on purpose
	gs := BuildGroups(GroupDeps{Config: cfg})
	if len(gs) != 1 {
		t.Fatalf("built %d groups", len(gs))
	}
	if _, wrapped := gs[0].(*everyGroup); wrapped {
		t.Error("an always-on group was slowed down")
	}
}
