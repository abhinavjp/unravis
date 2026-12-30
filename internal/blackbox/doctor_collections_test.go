package blackbox

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox/state"
)

type sampledDoctorEnv struct {
	*fakeDoctorEnv
	samples []Sample
	err     error
	reads   int
	partial bool
	failed  map[string]time.Time
}

func (e *sampledDoctorEnv) RecentSamples(string, time.Time, time.Time) (CollectionEvidence, error) {
	e.reads++
	return CollectionEvidence{Samples: e.samples, Incomplete: e.partial, Failed: e.failed}, e.err
}

func collectionsByGroup(rep DoctorReport) map[string]DoctorCollection {
	out := map[string]DoctorCollection{}
	for _, c := range rep.Collections {
		out[c.Group] = c
	}
	return out
}

// sampleOfGroup is a sample holding one group, by its JSON name (the group names are the sample's own field names).
func sampleOfGroup(t *testing.T, at time.Time, group, body string) Sample {
	t.Helper()
	var s Sample
	if err := json.Unmarshal([]byte(`{"`+group+`":`+body+`}`), &s); err != nil {
		t.Fatalf("%s: %v", group, err)
	}
	s.T = at
	return s
}

func TestCollectionClassesCoverTheCatalogueAndMatchExpectations(t *testing.T) {
	for _, col := range Catalogue() {
		if col.Group == "" {
			continue
		}
		if col.Class == "" {
			t.Errorf("group %q has no class", col.Group)
		}
		s := sampleOfGroup(t, time.Now(), col.Group, `{}`)
		if _, ok := sampleFields()[col.Group]; !ok {
			t.Errorf("Sample has no field for group %q", col.Group)
		}
		if f := collectionService(col); f != CheckRedis && f != CheckMongo && sampleHolds(&s, col.Group) != holdsFigures {
			t.Errorf("sampleHolds does not read group %q", col.Group)
		}
	}
	raw, err := os.ReadFile("../../docs/blackbox/collection-expectations.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Classes []struct {
			ID    string `json:"id"`
			Match struct {
				IDs []string `json:"ids"`
			} `json:"match"`
		} `json:"classes"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{}
	for _, c := range doc.Classes {
		for _, id := range c.Match.IDs {
			if g, ok := strings.CutPrefix(id, "group:"); ok {
				want[g] = c.ID
			}
		}
	}
	for _, col := range Catalogue() {
		if col.Group != "" && want[col.Group] != col.Class {
			t.Errorf("group %q is in class %q here and %q in the expectations file", col.Group, col.Class, want[col.Group])
		}
	}
}

func TestDoctorCollectionStates(t *testing.T) {
	now := time.Date(2026, 12, 17, 4, 0, 0, 0, time.UTC)
	recent := now.Add(-20 * time.Second)
	env := &sampledDoctorEnv{fakeDoctorEnv: healthyFakeDoctorEnv(now), samples: []Sample{
		sampleOfGroup(t, now.Add(-time.Hour), "tcp", `{}`),
		sampleOfGroup(t, recent, "diskCpu", `{}`),
		sampleOfGroup(t, recent, "iisLog", `{"sites":[{"name":"W3SVC1","flags":["unreadable"]}]}`),
		sampleOfGroup(t, now.Add(-time.Hour), "events", `{}`),
		{T: recent, Missing: []string{"events", "clr: busy", "iis"}},
	}, failed: map[string]time.Time{"iis": recent}}
	off := false
	env.settings.Config.Collectors = map[string]CollectorSetting{"host.vm": {On: &off}}

	rep := RunDoctor(env, now)
	if env.reads != 1 {
		t.Errorf("a full run reads the samples once, got %d", env.reads)
	}
	got := collectionsByGroup(rep)
	for group, reason := range map[string]string{
		"diskCpu": CollectionRecording, "tcp": CollectionStale, "iis": CollectionNotRead,
		// An empty read is named as missing too: no failure without the diagnostics log saying so.
		"events": CollectionNoData, "clr": CollectionNoData,
		"iisLog": CollectionPartial, "vm": CollectionOff, "http": CollectionNoData, "extraCounters": CollectionOff,
		"sql:blocking": CollectionOff,
	} {
		if got[group].Reason != reason {
			t.Errorf("%s: reason %q, want %q", group, got[group].Reason, reason)
		}
	}
	if got["diskCpu"].State != state.StateObserved || len(got["diskCpu"].Fix) != 0 {
		t.Errorf("a recorded collection has no recovery lines: %+v", got["diskCpu"])
	}
	if f := got["vm"].Fix; len(f) != 1 || !strings.HasSuffix(f[0], "config set host.vm on") {
		t.Errorf("vm recovery: %v", f)
	}
	// The twelve checks and the verdict are what they were before collections existed.
	plain := RunDoctor(env.fakeDoctorEnv, now)
	if plain.Verdict != rep.Verdict || len(plain.Checks) != len(rep.Checks) || len(plain.Collections) != 0 {
		t.Errorf("collections changed the report: %s/%d/%d vs %s/%d", plain.Verdict, len(plain.Checks), len(plain.Collections), rep.Verdict, len(rep.Checks))
	}
	env.reads = 0
	if only := RunDoctorOnly(env, now, []string{CheckSettings}); len(only.Collections) != 0 || env.reads != 0 {
		t.Errorf("a re-check of named checks must read no samples: %d reads", env.reads)
	}
}

func TestDoctorCollectionsRecorderDownReadsNothing(t *testing.T) {
	now := time.Date(2026, 12, 17, 4, 0, 0, 0, time.UTC)
	env := &sampledDoctorEnv{fakeDoctorEnv: healthyFakeDoctorEnv(now)}
	env.svcState[ServiceName] = SvcStopped
	rep := RunDoctor(env, now)
	c := collectionsByGroup(rep)["diskCpu"]
	if c.Reason != CollectionRecorderDown || c.Action != FixStartRecorder || env.reads != 0 {
		t.Fatalf("got %+v, %d reads", c, env.reads)
	}
}

func TestDoctorCollectionsIncompleteReadGivesNoVerdict(t *testing.T) {
	now := time.Date(2026, 12, 17, 4, 0, 0, 0, time.UTC)
	env := &sampledDoctorEnv{fakeDoctorEnv: healthyFakeDoctorEnv(now), partial: true,
		samples: []Sample{sampleOfGroup(t, now.Add(-time.Hour), "tcp", `{}`)}}
	got := collectionsByGroup(RunDoctor(env, now))
	for _, g := range []string{"tcp", "http"} {
		if got[g].Reason != CollectionNoSamples {
			t.Errorf("%s: %q", g, got[g].Reason)
		}
	}
}

func TestFailedGroupsKeepsOnlyUnrecoveredErrors(t *testing.T) {
	from := time.Date(2026, 12, 17, 2, 0, 0, 0, time.UTC)
	log := "2026-12-17T01:00:00Z round seq=1 groups=vm:1:error err=-\n" +
		"2026-12-17T03:00:00Z round seq=2 groups=iis:157:error,tcp:2:error,clr:0:empty(no-process) err=- paused=false\n" +
		"2026-12-17T03:01:00Z round seq=3 groups=tcp:2:ok,iis:0:skipped err=-\n" +
		"2026-12-17T03:02:00Z beat rounds=21 slow=x\n"
	got := failedGroups(log, from)
	if len(got) != 1 || got["iis"].IsZero() {
		t.Fatalf("got %v", got)
	}
}

func TestDoctorCollectionsBlockThatHoldsOnlyAFailureIsNotRecording(t *testing.T) {
	now := time.Date(2026, 12, 17, 4, 0, 0, 0, time.UTC)
	for _, tc := range []struct{ group, body, want string }{
		{"redis", `{"state":"down"}`, CollectionSourceFailed},
		{"redis", `{"state":"password-refused"}`, CollectionSourceFailed},
		{"redis", `{"state":"ok"}`, CollectionRecording},
		{"mongo", `{"state":"password-needed"}`, CollectionSourceFailed},
		{"mongo", `{"state":"denied"}`, CollectionSourceFailed},
		{"mongoOps", `{"state":"ok","denied":["currentOp"]}`, CollectionPartial},
		{"sqlLog", `{"unreadable":2}`, CollectionPartial},
		{"facts", `{"unread":["services"]}`, CollectionPartial},
		{"events", `{"unreadable":1}`, CollectionPartial},
		{"dumps", `{"unreadable":1}`, CollectionPartial},
	} {
		env := &sampledDoctorEnv{fakeDoctorEnv: healthyFakeDoctorEnv(now), samples: []Sample{sampleOfGroup(t, now.Add(-time.Second), tc.group, tc.body)}}
		env.redisStatus = RedisStatus{State: RedisOK, HasCredential: true, WrittenAt: now}
		env.mongoStatus = MongoStatus{State: MongoOK, HasCredential: true, WrittenAt: now}
		c := collectionsByGroup(RunDoctor(env, now))[tc.group]
		if c.Reason != tc.want || (tc.want != CollectionRecording && c.State == state.StateObserved) {
			t.Errorf("%s %s: %q %q, want %q", tc.group, tc.body, c.Reason, c.State, tc.want)
		}
	}
}

func TestDoctorCollectionsRecorderCasesAndAbsentServers(t *testing.T) {
	now := time.Date(2026, 12, 17, 4, 0, 0, 0, time.UTC)
	run := func(change func(*fakeDoctorEnv)) map[string]DoctorCollection {
		env := &sampledDoctorEnv{fakeDoctorEnv: healthyFakeDoctorEnv(now)}
		change(env.fakeDoctorEnv)
		return collectionsByGroup(RunDoctor(env, now))
	}
	gone := run(func(e *fakeDoctorEnv) { e.svcState[ServiceName] = SvcNotInstalled })["diskCpu"]
	if gone.Reason != CollectionNotInstalled || gone.Action == FixStartRecorder {
		t.Errorf("not installed: %+v", gone)
	}
	folder := run(func(e *fakeDoctorEnv) { e.recording = DoctorRecordingFacts{} })["diskCpu"]
	if folder.Reason != CollectionNotWriting || folder.Action != "" {
		t.Errorf("running service, no folder: %+v", folder)
	}
	none := run(func(e *fakeDoctorEnv) {
		e.redisStatus = RedisStatus{State: RedisWordNotInstalled}
		on := true
		e.settings.Config.Collectors = map[string]CollectorSetting{"redis.info": {On: &on}}
		e.mongoStatus = MongoStatus{State: MongoWordUnknown}
	})
	if c := none["redis"]; c.Reason != CollectionAbsent || c.State == state.StateDisabled || len(c.Fix) != 0 {
		t.Errorf("no Redis: %+v", c)
	}
	if c := none["mongo"]; c.Reason != CollectionNotSetUp || c.State == state.StateDisabled {
		t.Errorf("Mongo never seen: %+v", c)
	}
}

func TestDoctorCollectionGuidanceIsClosed(t *testing.T) {
	reasons := []string{CollectionRecording, CollectionOff, CollectionRecorderDown, CollectionNotRead, CollectionStale, CollectionNoData, CollectionPartial, CollectionUnreadable, CollectionNoSamples, CollectionNotInstalled, CollectionNotWriting}
	for _, col := range Catalogue() {
		group := col.Group
		if group == "" {
			continue
		}
		for _, r := range reasons {
			c, ok := RebuildCollection(group, r)
			if !ok || c.Say == "" || (r != CollectionRecording && len(c.Fix) == 0) || slices.ContainsFunc(c.Fix, func(l string) bool { return strings.Contains(l, "sql.extras") }) || !slices.Contains(state.All, c.State) {
				t.Errorf("%s/%s: %+v %v", group, r, c, ok)
			}
		}
	}
	for _, bad := range [][2]string{{"nope", CollectionOff}, {"vm", "nope"}, {"sql:qtext", CollectionOff}, {"sql:blocking", CollectionStale}, {"vm", CollectionAbsent}, {"vm", CollectionSourceFailed}} {
		if _, ok := RebuildCollection(bad[0], bad[1]); ok {
			t.Errorf("%v was accepted", bad)
		}
	}
}

// BL-1173: a group the recorder lists as absent answers service_unavailable, as coverage does, until a newer reading holds it.
func TestDoctorCollectionsNotApplicableOnThisServer(t *testing.T) {
	now := time.Date(2026, 12, 29, 4, 0, 0, 0, time.UTC)
	gone := Sample{T: now.Add(-20 * time.Second), Absent: []string{"iisLog"}}
	for _, tc := range []struct {
		samples []Sample
		want    string
	}{
		{[]Sample{gone}, CollectionNotHere},
		{[]Sample{sampleOfGroup(t, now.Add(-time.Hour), "iisLog", `{}`), gone}, CollectionNotHere},
		{[]Sample{gone, sampleOfGroup(t, now.Add(-10*time.Second), "iisLog", `{}`)}, CollectionRecording},
	} {
		env := &sampledDoctorEnv{fakeDoctorEnv: healthyFakeDoctorEnv(now), samples: tc.samples}
		on := true
		env.settings.Config.Collectors = map[string]CollectorSetting{"web.iislog": {On: &on}}
		c := collectionsByGroup(RunDoctor(env, now))["iisLog"]
		if c.Reason != tc.want || (tc.want == CollectionNotHere && (c.State != state.StateServiceUnavailable || len(c.Fix) != 0)) {
			t.Errorf("%+v, want %s", c, tc.want)
		}
	}
}

// BL-1174: a class whose recovery stage says yes has lines to copy for every one of its collections that stopped arriving.
func TestExpectationsRecoveryYesHasDoctorLines(t *testing.T) {
	raw, err := os.ReadFile("../../docs/blackbox/collection-expectations.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Classes []struct {
			ID     string `json:"id"`
			Stages map[string]struct {
				State string `json:"state"`
			} `json:"stages"`
		} `json:"classes"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	has := map[string]bool{}
	for _, col := range Catalogue() {
		if c, ok := RebuildCollection(col.Group, CollectionStale); ok && len(c.Fix) > 0 {
			has[c.Class] = true
		}
	}
	if c, ok := RebuildCollection(iisRoutesEntry, CollectionStale); ok && len(c.Fix) > 0 {
		has[c.Class] = true
	}
	// The SQL service's own kinds are not catalogue groups; its stopped or refused states carry fix lines on the sql-* checks.
	if c, ok := RebuildCollection(sqlExtraPrefix+offeredSQLExtras()[0], CollectionOff); ok && len(c.Fix) > 0 {
		has[c.Class] = true
	}
	for _, c := range doc.Classes {
		if c.Stages["recovery"].State == "yes" && !has[c.ID] {
			t.Errorf("class %s says recovery yes, but the doctor gives no line for it", c.ID)
		}
	}
}

// BL-1174, BL-1177: the route split has its own entry while it is on, and says recorded only when a fresh sample holds routes.
func TestBL1174DoctorIISRoutesEntry(t *testing.T) {
	now := time.Date(2026, 12, 17, 4, 0, 0, 0, time.UTC)
	on, off := true, false
	for _, tc := range []struct {
		name, data, want string
		iisLog, routes   *bool
	}{
		{name: "switched off", data: `{"sites":[{"name":"W3SVC1"}]}`},
		{name: "recorded", data: `{"sites":[{"name":"W3SVC1","routes":{}}]}`, routes: &on, want: CollectionRecording},
		{name: "no routes", data: `{"sites":[{"name":"W3SVC1"}]}`, routes: &on, want: CollectionNoData},
		{name: "log off", data: `{}`, routes: &on, iisLog: &off, want: CollectionOff},
	} {
		cfg := Config{Collectors: map[string]CollectorSetting{IISRoutesCollector: {On: tc.routes}, "web.iislog": {On: tc.iisLog}}}
		got := ""
		for _, c := range evalCollections(collectionInput{cfg: cfg, cfgOK: true, samplesOK: true, now: now,
			evidence: CollectionEvidence{Samples: []Sample{sampleOfGroup(t, now.Add(-20*time.Second), "iisLog", tc.data)}}}) {
			if c.Class == ClassIISRoutes {
				got = c.Reason
				if rebuilt, ok := RebuildCollection(c.Group, c.Reason); !ok || rebuilt.Say != c.Say {
					t.Errorf("%s: a door cannot rebuild %+v", tc.name, c)
				}
			}
		}
		if got != tc.want {
			t.Errorf("%s: reason %q, want %q", tc.name, got, tc.want)
		}
	}
}
