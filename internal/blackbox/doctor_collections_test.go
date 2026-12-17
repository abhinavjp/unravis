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
}

func (e *sampledDoctorEnv) RecentSamples(string, time.Time, time.Time) ([]Sample, error) {
	e.reads++
	return e.samples, e.err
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
		if classOfGroup[col.Group] == "" {
			t.Errorf("group %q has no class", col.Group)
		}
		s := sampleOfGroup(t, time.Now(), col.Group, `{}`)
		if present, _ := sampleHolds(&s, col.Group); !present {
			t.Errorf("sampleHolds does not know group %q", col.Group)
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
	for g, class := range classOfGroup {
		if want[g] != class {
			t.Errorf("group %q is in class %q here and %q in the expectations file", g, class, want[g])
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
		{T: recent, Missing: []string{"events", "clr: busy"}},
	}}
	off := false
	env.settings.Config.Collectors = map[string]CollectorSetting{"host.vm": {On: &off}}

	rep := RunDoctor(env, now)
	if env.reads != 1 {
		t.Errorf("a full run reads the samples once, got %d", env.reads)
	}
	got := collectionsByGroup(rep)
	for group, reason := range map[string]string{
		"diskCpu": CollectionRecording, "tcp": CollectionStale, "events": CollectionNotRead, "clr": CollectionNotRead,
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

func TestDoctorCollectionGuidanceIsClosed(t *testing.T) {
	reasons := []string{CollectionRecording, CollectionOff, CollectionRecorderDown, CollectionNotRead, CollectionStale, CollectionNoData, CollectionPartial, CollectionUnreadable}
	for group := range classOfGroup {
		for _, r := range reasons {
			c, ok := RebuildCollection(group, r)
			if !ok || c.Say == "" || (r != CollectionRecording && len(c.Fix) == 0) || !slices.Contains(state.All, c.State) {
				t.Errorf("%s/%s: %+v %v", group, r, c, ok)
			}
		}
	}
	for _, bad := range [][2]string{{"nope", CollectionOff}, {"vm", "nope"}, {"sql:qtext", CollectionOff}, {"sql:blocking", CollectionStale}} {
		if _, ok := RebuildCollection(bad[0], bad[1]); ok {
			t.Errorf("%v was accepted", bad)
		}
	}
}
