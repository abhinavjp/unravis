package coverage

import (
	"slices"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/blackbox/state"
)

func on(b bool) blackbox.CollectorSetting { return blackbox.CollectorSetting{On: &b} }

// BL-1177: one table for every data type that is not SQL. The types come from DetailTypes, so a type added later is tested or fails here.
func TestBL1177CollectionStatePerTypeAndCause(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	fresh, old := now.Add(-20*time.Second), now.Add(-2*time.Hour)
	three, none := 3, 0
	base := CollectionInput{Rows: &none, Status: NotRecorded, LastSample: &fresh, WindowEnd: now, Now: now, Config: &blackbox.Config{Counters: &blackbox.CounterSettings{Extra: []string{`\A\B`}}}}
	check := func(name, typ string, in CollectionInput, st state.State, reason string) CollectionStateOut {
		t.Helper()
		in.Type = typ
		got := CollectionState(in)
		if got.State != st || got.StateReason != reason || got.Say == "" {
			t.Errorf("%s %s: %+v, want %s/%s", name, typ, got, st, reason)
		}
		validateKindState(t, SQLKindState{Kind: typ, State: string(got.State), StateReason: got.StateReason})
		if (got.Setting != "") != (st == state.StateDisabled) || (got.Missing != "") != (st == state.StateInsufficientPermissions) {
			t.Errorf("%s %s: setting %q missing %q", name, typ, got.Setting, got.Missing)
		}
		return got
	}
	for _, typ := range DetailTypes() {
		if typ == TypeSQL {
			continue
		}
		read := base
		read.Recorded, read.Rows, read.Newest, read.Status = true, &three, &fresh, Recording
		check("recorded", typ, read, state.StateObserved, "")
		stopped := read
		stopped.Newest, stopped.Status = &old, Stopped
		check("recorder stopped", typ, stopped, state.StateStaleOrFailed, "stale")
		stopped.WindowEnd = now.Add(-90 * time.Minute)
		check("past window", typ, stopped, state.StateObserved, "")
		check("empty", typ, base, state.StateNoData, "")
		cut := base
		cut.Truncated = true
		check("cut", typ, cut, state.StateStaleOrFailed, "partial")
		down := base
		down.LastSample = &old
		check("nothing since the recorder stopped", typ, down, state.StateStaleOrFailed, "stale")
		quiet := base
		quiet.Rows = &three
		check("read and empty", typ, quiet, state.StateNoIncident, "")

		if typ == TypeHost || typ == TypeProcesses {
			continue // always read: no setting switches them off
		}
		rg, _ := recordGroup(typ)
		col, ok := blackbox.CollectorOfGroup(rg)
		if !ok || TypeOfGroup(col.Group) != typ {
			t.Fatalf("%s: its record group %q is no collector of the type", typ, rg)
		}
		off := base
		off.Config = &blackbox.Config{Collectors: map[string]blackbox.CollectorSetting{col.ID: on(false)}}
		if got := check("off", typ, off, state.StateDisabled, ""); got.Setting != col.ID || !strings.Contains(got.Say, col.ID) {
			t.Errorf("%s: the setting %s is not named: %+v", typ, col.ID, got)
		}
		off.Config = nil
		check("settings not seen", typ, off, state.StateNoData, "")
		absent := base
		absent.NotHere = true
		check("not here", typ, absent, state.StateServiceUnavailable, "not_installed")
	}
	for _, typ := range []string{TypeRedis, TypeMongo} {
		for word, want := range map[string]struct {
			st     state.State
			reason string
		}{
			"down": {state.StateServiceUnavailable, "cannot_connect"}, "not-trusted": {state.StateServiceUnavailable, "cannot_connect"},
			"not-installed": {state.StateServiceUnavailable, "not_installed"}, FailureUnknown: {state.StateServiceUnavailable, "unknown"},
			"denied": {state.StateInsufficientPermissions, ""},
		} {
			in := base
			in.Failure, in.FailedAt = word, fresh
			got := check(word, typ, in, want.st, want.reason)
			if want.st == state.StateInsufficientPermissions && !strings.Contains(got.Say, typ+"-status") {
				t.Errorf("%s %s: no next step: %q", typ, word, got.Say)
			}
			// Read before it failed: for a live window the failure is the answer, for a past one the readings are.
			in.Recorded, in.Rows, in.Newest, in.Status = true, &three, &old, Quiet
			check(word+" after good readings", typ, in, want.st, want.reason)
			in.WindowEnd = now.Add(-time.Hour)
			check(word+" after a past window", typ, in, state.StateObserved, "")
		}
	}
	for typ, word := range map[string]string{TypeRedis: blackbox.RedisPasswordNeeded, TypeMongo: blackbox.MongoCredentialNeeded} {
		in := base
		in.Failure = word
		check(word, typ, in, state.StateInsufficientPermissions, "")
	}
	for _, typ := range DetailTypes() {
		if FedByWebService(typ) {
			in := base
			in.Failure, in.FailedAt = FailureServiceStopped, fresh
			check("web service stopped", typ, in, state.StateServiceUnavailable, "stopped")
		}
	}
	// Extra counters are off until one is added.
	in := base
	in.Config = &blackbox.Config{}
	check("none added", TypeExtraCounters, in, state.StateDisabled, "")
}

func TestSampleEvidenceOfAFailedCollection(t *testing.T) {
	s := &blackbox.Sample{
		Redis: &blackbox.RedisGroup{State: blackbox.RedisDenied}, MongoOps: &blackbox.MongoOpsGroup{State: blackbox.MongoDown},
		Services: &blackbox.ServicesGroup{Items: []blackbox.ServiceRow{{Name: "w3svc", State: blackbox.ServiceStopped}}},
	}
	if SampleFailure(TypeRedis, s) != "denied" || SampleFailure(TypeMongo, s) != "down" || SampleFailure(TypeEvents, s) != "" {
		t.Error("the failure words of the blocks are not read")
	}
	if stopped, known := WebServiceState(s); !stopped || !known {
		t.Error("a stopped web service is not seen")
	}
	if _, known := WebServiceState(&blackbox.Sample{}); known {
		t.Error("no services reading says nothing about the web service")
	}
	if !slices.Contains(SampleKinds(s), TypeServices) {
		t.Error("a sample with the services block is a record of services")
	}
	if !NotHere(TypeIISLog, []string{"iisLog"}) || NotHere(TypeQueue, []string{"iisSites"}) || NotHere(TypeHost, []string{"vm"}) || NotHere(TypeRedis, nil) {
		t.Error("a type is not here only when every group of it is absent")
	}
}

// The server facts and the files list are read once an hour: 40 minutes is on time, 90 is behind.
func TestRowVerdictHourlyTypes(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	for _, typ := range []string{TypeHostConfig, TypePaths} {
		for min, want := range map[int]Status{40: Recording, 90: Behind} {
			last := now.Add(-time.Duration(min) * time.Minute)
			if v := RowVerdict(Input{Type: typ, Last: &last, Heartbeat: &now, Now: now}); v.Status != want {
				t.Errorf("%s %d minutes: %s, want %s", typ, min, v.Status, want)
			}
		}
	}
}
