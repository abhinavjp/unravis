package blackbox

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestScheduledDetailRoundTripAndRefusal(t *testing.T) {
	for _, mark := range []scheduledMark{
		{"facts", 3600}, {"paths", 3600}, {"sqlLog", 60}, {"a", 1}, {"G9", scheduledMaxSeconds},
		{strings.Repeat("x", 32), 5},
	} {
		got, ok := parseScheduledDetail(mark.detail())
		if !ok || got != mark {
			t.Errorf("round trip of %+v = %+v, %t", mark, got, ok)
		}
	}
	for name, detail := range map[string]string{
		"empty":           "",
		"no colon":        "facts",
		"empty group":     ":60",
		"33 char group":   strings.Repeat("x", 33) + ":60",
		"dash in group":   "sql-log:60",
		"space in group":  "sql log:60",
		"dot in group":    "sql.Log:60",
		"empty seconds":   "facts:",
		"zero":            "facts:0",
		"negative":        "facts:-5",
		"plus sign":       "facts:+5",
		"one over a day":  "facts:86401",
		"six digits":      "facts:100000",
		"leading zero":    "facts:060",
		"non numeric":     "facts:abc",
		"decimal":         "facts:1.5",
		"trailing space":  "facts:60 ",
		"second colon":    "facts:60:30",
		"throttle detail": "own-cpu:facts",
		"free text":       "facts:60 because the server is busy",
		"free text group": "the facts group:60",
		"unicode digit":   "facts:٣٠",
		"newline":         "facts:60\n",
		"huge":            "facts:99999999999999999999",
	} {
		if got, ok := parseScheduledDetail(detail); ok {
			t.Errorf("%s: accepted %q as %+v", name, detail, got)
		}
	}
	// The throttle parser still refuses the same group names (shared rule).
	if _, ok := parseThrottleDetail("failing:" + strings.Repeat("x", 33)); ok {
		t.Error("throttle detail accepted a 33 character group")
	}
}

func schedMarks(ms ...scheduledMark) []scheduledMark { return ms }

func scheduledEvents(s *Store) []Event { return eventsOfKinds(s.Manifest(), EventScheduled) }

func TestRecordScheduledLimiter(t *testing.T) {
	facts, paths := scheduledMark{"facts", 3600}, scheduledMark{"paths", 3600}
	hour := scheduledMarkEvery
	type step struct {
		name  string
		at    time.Duration // from t0
		marks []scheduledMark
		want  int // scheduled events in the manifest after the step
	}
	for _, tc := range []struct {
		name  string
		steps []step
	}{
		{"first offer writes, same offer within the hour does not", []step{
			{"first", 0, schedMarks(facts), 1},
			{"15s later", 15 * time.Second, schedMarks(facts), 1},
			{"59 min later", hour - time.Minute, schedMarks(facts), 1},
		}},
		{"an hour later writes again", []step{
			{"first", 0, schedMarks(facts), 1},
			{"exactly an hour", hour, schedMarks(facts), 2},
			{"next round", hour + 15*time.Second, schedMarks(facts), 2},
			{"two hours", 2 * hour, schedMarks(facts), 3},
		}},
		{"changed seconds writes again at once", []step{
			{"first", 0, schedMarks(facts), 1},
			{"changed", time.Minute, schedMarks(scheduledMark{"facts", 900}), 2},
			{"same changed value", 2 * time.Minute, schedMarks(scheduledMark{"facts", 900}), 2},
		}},
		{"two groups share one hour each", []step{
			{"both", 0, schedMarks(facts, paths), 2},
			{"again", time.Minute, schedMarks(facts, paths), 2},
			{"an hour", hour, schedMarks(facts, paths), 4},
		}},
		{"a group offered later is written then", []step{
			{"facts only", 0, schedMarks(facts), 1},
			{"paths joins", 30 * time.Minute, schedMarks(facts, paths), 2},
		}},
		{"nothing offered writes nothing", []step{
			{"empty", 0, nil, 0},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clk := &clock{t: t0}
			s := openT(t, t.TempDir(), "run", clk)
			for _, st := range tc.steps {
				clk.t = t0.Add(st.at)
				s.recordScheduled(clk.t, st.marks)
				if got := len(scheduledEvents(s)); got != st.want {
					t.Fatalf("%s: %d scheduled events, want %d: %+v", st.name, got, st.want, scheduledEvents(s))
				}
			}
		})
	}
}

func TestRecordScheduledWritesOneManifestRewritePerCall(t *testing.T) {
	dir := t.TempDir()
	clk := &clock{t: t0}
	s := openT(t, dir, "run", clk)
	s.recordScheduled(clk.t, schedMarks(scheduledMark{"facts", 3600}, scheduledMark{"paths", 3600}, scheduledMark{"sqlLog", 60}))
	disk, err := ReadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	// All three markers reached the disk together: one call, one rewrite.
	if got := eventsOfKinds(disk, EventScheduled); len(got) != 3 {
		t.Fatalf("on-disk scheduled events = %+v, want 3", got)
	}
	for _, e := range eventsOfKinds(disk, EventScheduled) {
		if _, ok := parseScheduledDetail(e.Detail); !ok {
			t.Errorf("event detail %q does not parse", e.Detail)
		}
	}
}

func TestRecordScheduledRestartIsSeededFromTheManifest(t *testing.T) {
	facts := scheduledMark{"facts", 3600}
	dir := t.TempDir()
	clk := &clock{t: t0}
	s := openT(t, dir, "first", clk)
	s.recordScheduled(clk.t, schedMarks(facts))
	if err := s.Close("stopped"); err != nil {
		t.Fatal(err)
	}

	clk.t = t0.Add(20 * time.Minute)
	s = openT(t, dir, "second", clk)
	s.recordScheduled(clk.t, schedMarks(facts))
	if got := len(scheduledEvents(s)); got != 1 {
		t.Fatalf("restart within the hour rewrote: %+v", scheduledEvents(s))
	}
	// A different cadence after the restart is a change, so it is written.
	s.recordScheduled(clk.t, schedMarks(scheduledMark{"facts", 900}))
	if got := len(scheduledEvents(s)); got != 2 {
		t.Fatalf("changed seconds after restart: %d events, want 2", got)
	}
	clk.t = t0.Add(time.Hour + 20*time.Minute)
	s.recordScheduled(clk.t, schedMarks(scheduledMark{"facts", 900}))
	if got := len(scheduledEvents(s)); got != 3 {
		t.Fatalf("an hour after the last marker: %d events, want 3", got)
	}
}

func TestRecordScheduledClockBackAndFutureSeedAreDue(t *testing.T) {
	facts := scheduledMark{"facts", 3600}
	t.Run("clock steps back in the same run", func(t *testing.T) {
		clk := &clock{t: t0.Add(2 * time.Hour)}
		s := openT(t, t.TempDir(), "run", clk)
		s.recordScheduled(clk.t, schedMarks(facts))
		clk.t = t0 // two hours back
		s.recordScheduled(clk.t, schedMarks(facts))
		if got := len(scheduledEvents(s)); got != 2 {
			t.Fatalf("clock back: %d events, want 2", got)
		}
		s.recordScheduled(clk.t.Add(time.Minute), schedMarks(facts))
		if got := len(scheduledEvents(s)); got != 2 {
			t.Fatalf("a minute after the step back: %d events, want 2", got)
		}
	})
	t.Run("restart seeded from a future-dated marker", func(t *testing.T) {
		dir := t.TempDir()
		clk := &clock{t: t0.Add(5 * time.Hour)}
		s := openT(t, dir, "first", clk)
		s.recordScheduled(clk.t, schedMarks(facts))
		if err := s.Close("stopped"); err != nil {
			t.Fatal(err)
		}
		clk.t = t0 // the new run sees a clock five hours earlier than the seed
		s = openT(t, dir, "second", clk)
		s.recordScheduled(clk.t, schedMarks(facts))
		if got := len(scheduledEvents(s)); got != 2 {
			t.Fatalf("future-dated seed: %d events, want 2", got)
		}
	})
}

func TestRecordScheduledKeepsOtherEventsWhenManyMarkersAreWritten(t *testing.T) {
	clk := &clock{t: t0}
	s := openT(t, t.TempDir(), "run", clk)
	s.Event(EventClockJump, "kept")
	// Fill the window with other events so the 200-event trim is in play.
	for i := 0; i < maxEvents-maxScheduledEvents-1; i++ {
		s.Event(EventResumed, "filler")
	}
	for i := 0; i < 3*maxScheduledEvents; i++ {
		clk.t = t0.Add(time.Duration(i+1) * scheduledMarkEvery)
		s.recordScheduled(clk.t, schedMarks(scheduledMark{"facts", 3600}))
	}
	if got := len(scheduledEvents(s)); got != maxScheduledEvents {
		t.Fatalf("scheduled events = %d, want the cap %d", got, maxScheduledEvents)
	}
	if got := eventsOfKinds(s.Manifest(), EventClockJump); len(got) != 1 {
		t.Fatalf("a rare event was crowded out by scheduled markers: %+v", s.Manifest().Events)
	}
	last := scheduledEvents(s)
	if want := t0.Add(time.Duration(3*maxScheduledEvents) * scheduledMarkEvery); !last[len(last)-1].T.Equal(want) {
		t.Fatalf("newest marker %v, want %v: the oldest must be the one dropped", last[len(last)-1].T, want)
	}
}

func TestRecordScheduledSteadyStateDoesNotAllocate(t *testing.T) {
	clk := &clock{t: t0}
	s := openT(t, t.TempDir(), "run", clk)
	marks := schedMarks(scheduledMark{"facts", 3600}, scheduledMark{"paths", 3600}, scheduledMark{"sqlLog", 60})
	s.recordScheduled(clk.t, marks)
	now := clk.t.Add(15 * time.Second)
	if allocs := testing.AllocsPerRun(200, func() { s.recordScheduled(now, marks) }); allocs != 0 {
		t.Fatalf("a held-back round allocated %.2f times, want 0", allocs)
	}
}

// cadenceFake is a fakeGroup that declares a cadence.
type cadenceFake struct {
	*fakeGroup
	cadence time.Duration
	active  bool
}

func (g *cadenceFake) declaredCadence() time.Duration { return g.cadence }
func (g *cadenceFake) cadenceActive() bool            { return g.active }

func TestDeclaredCadenceOfRealGroups(t *testing.T) {
	inner := &fakeGroup{name: "facts", optional: true, result: &FactsGroup{}}
	if got := cadenceOf(inner); got != 0 {
		t.Errorf("a plain group declares %v, want none", got)
	}
	every := &everyGroup{inner: inner, every: time.Hour, slack: 7500 * time.Millisecond}
	if got := cadenceOf(every); got != time.Hour {
		t.Errorf("everyGroup declares %v, want 1h", got)
	}
	// The wrappers BuildGroups adds pass the question on.
	tracked := &trackedGroup{name: "facts", inner: every}
	if got := cadenceOf(tracked); got != time.Hour {
		t.Errorf("trackedGroup(everyGroup) declares %v, want 1h", got)
	}
	lazy := &lazyGroup{name: "facts", optional: true}
	if got := cadenceOf(lazy); got != 0 {
		t.Errorf("an unbuilt lazyGroup declares %v, want none", got)
	}
	lazy.real = &sqlLogGroup{}
	if got := cadenceOf(&trackedGroup{name: "sqlLog", inner: lazy}); got != sqlLogPollEvery {
		t.Errorf("trackedGroup(lazyGroup(sqlLog)) declares %v, want %v", got, sqlLogPollEvery)
	}
	if got := cadenceOf(&sqlLogGroup{}); got != time.Minute {
		t.Errorf("sqlLog declares %v, want 1m", got)
	}
}

func TestSQLLogIsActiveOnlyWhenAnInstanceIsFound(t *testing.T) {
	path := filepath.Join(logTempDir(t), "ERRORLOG")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	g := newTestLogGroup(path, true, false)
	if g.cadenceActive() {
		t.Fatal("active before the first look")
	}
	if _, err := g.Collect(t0, 0); err != errQuiet {
		t.Fatalf("an empty ERRORLOG: err = %v, want quiet", err)
	}
	if !g.cadenceActive() {
		t.Fatal("an instance was found and read, but the group is not active")
	}
	none := &sqlLogGroup{errlog: true, discover: func() []sqlLogInstance { return nil }, loc: utc}
	if _, err := none.Collect(t0, 0); err != errNotApplicable || none.cadenceActive() {
		t.Fatalf("no SQL Server: err=%v active=%t, want quiet and inactive", err, none.cadenceActive())
	}
}

func TestCoreGroupsNeverDeclareACadence(t *testing.T) {
	for _, info := range Catalogue() {
		if info.Group != "" && coreTier(info.Group) && info.DefaultEverySec != 0 {
			t.Errorf("core group %q (%s) has a default cadence of %d s", info.Group, info.ID, info.DefaultEverySec)
		}
	}
	cfg := testConfig(t)
	groups := BuildGroups(GroupDeps{Config: cfg, Cores: 4})
	seen := 0
	for _, g := range groups {
		if coreTier(g.Name()) {
			seen++
			if got := cadenceOf(g); got != 0 {
				t.Errorf("core group %q declares a cadence of %v", g.Name(), got)
			}
		}
	}
	if seen == 0 {
		t.Fatal("no core group was built, so nothing was checked")
	}
	// Even a core group the owner slowed through settings never offers a marker.
	slowed := &everyGroup{inner: &fakeGroup{name: "redis", optional: true, result: &RedisGroup{}}, every: time.Hour}
	c := NewGroupCollector(&stubCollector{}, []Group{slowed}, NewBudget(15)).(*groupCollector)
	if _, err := c.Collect(t0); err != nil {
		t.Fatal(err)
	}
	if got := c.ScheduledMarks(); len(got) != 0 {
		t.Fatalf("core group offered %v", got)
	}
}

func newCadenceCollector(groups ...Group) *groupCollector {
	return NewGroupCollector(&stubCollector{}, groups, NewBudget(15)).(*groupCollector)
}

func TestScheduledOffersFollowRealSamples(t *testing.T) {
	factsPayload := &FactsGroup{}
	for _, tc := range []struct {
		name  string
		group Group
		want  []scheduledMark
	}{
		{"produced a sample", &cadenceFake{fakeGroup: &fakeGroup{name: "facts", optional: true, result: factsPayload}, cadence: time.Hour},
			schedMarks(scheduledMark{"facts", 3600})},
		{"never produced a sample", &cadenceFake{fakeGroup: &fakeGroup{name: "sqlLog", optional: true, err: errNotApplicable}, cadence: time.Minute}, nil},
		{"failed every time", &cadenceFake{fakeGroup: &fakeGroup{name: "facts", optional: true, err: errGroupUnavailable}, cadence: time.Hour}, nil},
		{"empty payload", &cadenceFake{fakeGroup: &fakeGroup{name: "facts", optional: true}, cadence: time.Hour}, nil},
		{"quiet but active", &cadenceFake{fakeGroup: &fakeGroup{name: "sqlLog", optional: true, err: errQuiet}, cadence: time.Minute, active: true},
			schedMarks(scheduledMark{"sqlLog", 60})},
		{"cadence equals the snapshot interval", &cadenceFake{fakeGroup: &fakeGroup{name: "facts", optional: true, result: factsPayload}, cadence: 15 * time.Second}, nil},
		{"cadence under the snapshot interval", &cadenceFake{fakeGroup: &fakeGroup{name: "facts", optional: true, result: factsPayload}, cadence: 5 * time.Second}, nil},
		{"no declared cadence", &fakeGroup{name: "facts", optional: true, result: factsPayload}, nil},
		{"cadence over a day", &cadenceFake{fakeGroup: &fakeGroup{name: "facts", optional: true, result: factsPayload}, cadence: 25 * time.Hour}, nil},
		{"core group", &cadenceFake{fakeGroup: &fakeGroup{name: "iis", optional: true, result: &IISGroup{}}, cadence: time.Hour}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newCadenceCollector(tc.group)
			for i := 0; i < 3; i++ {
				if _, err := c.Collect(t0.Add(time.Duration(i) * 15 * time.Second)); err != nil {
					t.Fatal(err)
				}
				if got := c.ScheduledMarks(); !equalScheduled(got, tc.want) {
					t.Fatalf("round %d: offers = %v, want %v", i, got, tc.want)
				}
			}
		})
	}
}

func equalScheduled(a, b []scheduledMark) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestScheduledOfferStaysAfterTheGroupGoesQuiet(t *testing.T) {
	// facts-style: one real sample, then not-applicable rounds. The offer stays, so the limiter keeps its hourly beat.
	inner := &fakeGroup{name: "facts", optional: true, result: &FactsGroup{}}
	g := &everyGroup{inner: inner, every: time.Hour, slack: 7500 * time.Millisecond}
	c := newCadenceCollector(g)
	for i := 0; i < 10; i++ {
		if _, err := c.Collect(t0.Add(time.Duration(i) * 15 * time.Second)); err != nil {
			t.Fatal(err)
		}
		if got := c.ScheduledMarks(); !equalScheduled(got, schedMarks(scheduledMark{"facts", 3600})) {
			t.Fatalf("round %d: offers = %v", i, got)
		}
	}
	if inner.calls != 1 {
		t.Fatalf("the inner group was read %d times in 10 rounds, want 1", inner.calls)
	}
}

func TestScheduledOfferWaitsForAnIntervalSlowerThanTheCadence(t *testing.T) {
	g := &cadenceFake{fakeGroup: &fakeGroup{name: "sqlLog", optional: true, result: &SQLLogGroup{}}, cadence: time.Minute}
	c := NewGroupCollector(&stubCollector{}, []Group{g}, NewBudget(60)).(*groupCollector)
	if _, err := c.Collect(t0); err != nil {
		t.Fatal(err)
	}
	if got := c.ScheduledMarks(); len(got) != 0 {
		t.Fatalf("a one-minute cadence at a one-minute interval offered %v", got)
	}
}

func fourHourCollector() *groupCollector {
	facts := &everyGroup{inner: &fakeGroup{name: "facts", optional: true, result: &FactsGroup{}}, every: time.Hour, slack: 7500 * time.Millisecond}
	paths := &everyGroup{inner: &fakeGroup{name: "paths", optional: true, result: &PathsGroup{}}, every: time.Hour, slack: 7500 * time.Millisecond}
	sql := &cadenceFake{fakeGroup: &fakeGroup{name: "sqlLog", optional: true, err: errQuiet}, cadence: sqlLogPollEvery, active: true}
	return newCadenceCollector(facts, paths, sql)
}

func TestScheduledMarkersOverFourHoursOfRounds(t *testing.T) {
	c := fourHourCollector()
	clk := &clock{t: t0}
	s := openT(t, t.TempDir(), "run", clk)
	// Count manifest rewrites by the events they carry: one call writes at most once, so rewrites <= events.
	changes := 0
	prev := 0
	for i := 0; i <= 4*3600/15; i++ {
		clk.t = t0.Add(time.Duration(i) * 15 * time.Second)
		if _, err := c.Collect(clk.t); err != nil {
			t.Fatal(err)
		}
		s.recordScheduled(clk.t, c.ScheduledMarks())
		if n := len(scheduledEvents(s)); n != prev {
			changes++
			prev = n
		}
	}
	if got := len(scheduledEvents(s)); got > 15 || got < 12 {
		t.Fatalf("%d scheduled events over four hours, want 12 to 15: %+v", got, scheduledEvents(s))
	}
	if changes > 15 {
		t.Fatalf("%d manifest rewrites for scheduled markers, want at most 15", changes)
	}
	byGroup := map[string]int{}
	for _, e := range scheduledEvents(s) {
		mark, ok := parseScheduledDetail(e.Detail)
		if !ok {
			t.Fatalf("event detail %q does not parse", e.Detail)
		}
		byGroup[mark.group]++
	}
	if len(byGroup) != 3 {
		t.Fatalf("groups with markers = %v, want facts, paths and sqlLog", byGroup)
	}
}

func TestScheduledMarkersThroughTheRecorder(t *testing.T) {
	c := fourHourCollector()
	g := newRig(t, nil)
	g.r = NewRecorder(RecorderOptions{Config: g.r.o.Config, Store: g.s, Collector: c, Disk: g.disk, RunID: "run1",
		Now: g.clk.now, Mono: func() time.Duration { return g.mono }})
	g.r.Tick(g.clk.t)
	for i := 0; i < 90*60/15; i++ { // an hour and a half
		g.tick(15 * time.Second)
	}
	disk, err := ReadManifest(g.s.dir)
	if err != nil {
		t.Fatal(err)
	}
	got := eventsOfKinds(disk, EventScheduled)
	if len(got) != 6 { // three groups, at the start and an hour later
		t.Fatalf("on-disk scheduled events = %+v, want 6", got)
	}
	want := map[string]bool{"facts:3600": true, "paths:3600": true, "sqlLog:60": true}
	for _, e := range got {
		if !want[e.Detail] {
			t.Errorf("unexpected scheduled detail %q", e.Detail)
		}
	}
	if th := eventsOfKinds(disk, EventThrottled); len(th) != 0 {
		t.Errorf("a declared cadence was written as a throttle: %+v", th)
	}
}
