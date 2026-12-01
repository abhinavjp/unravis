package bbsource

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/evidence"
	"api-audit-explorer/internal/importer"
)

func redisStates(states ...string) string {
	var b strings.Builder
	t0 := time.Date(2001, 9, 9, 1, 47, 0, 0, time.UTC)
	for i, s := range states {
		b.WriteString(redisSample(i+1, t0.Add(time.Duration(i)*15*time.Second).Format(time.RFC3339), `{"state":"`+s+`"}`))
	}
	return b.String()
}

func mongoStates(states ...string) string {
	var b strings.Builder
	t0 := time.Date(2001, 9, 9, 1, 47, 0, 0, time.UTC)
	for i, s := range states {
		b.WriteString(mongoSample(i+1, t0.Add(time.Duration(i)*15*time.Second).Format(time.RFC3339), `"mongo":{"state":"`+s+`"}`))
	}
	return b.String()
}

func stateEvents(t *testing.T, data string) []evidence.Event {
	t.Helper()
	evs, _, err := parse(t, data, importer.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return ofKind(evs, KindServiceState)
}

func TestRedisStateChangesWriteOneEventEach(t *testing.T) {
	got := stateEvents(t, redisStates("ok", "password-refused", "password-refused", "ok"))
	if len(got) != 2 {
		t.Fatalf("%d events, want 2: %+v", len(got), got)
	}
	for i, want := range []string{"password-refused", "ok"} {
		if a := got[i].Attrs; a["service"] != "redis" || a["state"] != want || len(a) != 2 {
			t.Errorf("event %d attrs %v", i, a)
		}
	}
}

func TestAFirstSampleThatIsNotOkWritesOne(t *testing.T) {
	got := stateEvents(t, mongoStates("not-trusted", "not-trusted"))
	if len(got) != 1 || got[0].Attrs["service"] != "mongo" || got[0].Attrs["state"] != "not-trusted" {
		t.Fatalf("%+v", got)
	}
}

func TestNoEventWhenTheStateNeverChanges(t *testing.T) {
	if got := stateEvents(t, redisStates("ok", "ok", "ok")+mongoStates("ok", "ok")); len(got) != 0 {
		t.Errorf("%+v", got)
	}
	if got := stateEvents(t, redisStates("down", "down", "down")); len(got) != 1 {
		t.Errorf("a steady non-ok state is one event: %+v", got)
	}
}

func TestAnUnknownStateWordBecomesUnknown(t *testing.T) {
	got := stateEvents(t, redisStates("hunter2-SECRET", "ok"))
	if len(got) != 2 || got[0].Attrs["state"] != "unknown" || got[1].Attrs["state"] != "ok" {
		t.Fatalf("%+v", got)
	}
	got = stateEvents(t, mongoStates("hunter2-SECRET"))
	if len(got) != 1 || got[0].Attrs["state"] != "unknown" {
		t.Fatalf("%+v", got)
	}
}

func TestThePlantedSecretIsInNoServiceStateEvent(t *testing.T) {
	const secret = "PLANTED-hunter2-pw"
	data := redisSample(1, "2001-09-09T01:47:00Z", `{"state":"`+secret+`","words":{"role":"`+secret+`"},"slow":[{"id":1,"t":1000000000,"usec":5,"cmd":"AUTH `+secret+`"}]}`) +
		mongoSample(1, "2001-09-09T01:47:00Z", `"mongo":{"state":"`+secret+`","status":{"noAccess":true}},"mongoOps":{"state":"`+secret+`"}`)
	evs, _, err := parse(t, data, importer.Options{})
	if err != nil {
		t.Fatal(err)
	}
	got := ofKind(evs, KindServiceState)
	if len(got) != 2 {
		t.Fatalf("%d service-state events, want 2", len(got))
	}
	for _, e := range got {
		if s := fmt.Sprintf("%+v", e); strings.Contains(s, secret) {
			t.Errorf("secret in %s", s)
		}
	}
}

// The allow-lists are the recorder's own words: a new word there that is not listed here would read as "unknown".
func TestTheStateWordListsHoldTheRecordersWords(t *testing.T) {
	for _, w := range []string{blackbox.RedisOK, blackbox.RedisPasswordNeeded, blackbox.RedisPasswordRefused, blackbox.RedisDown, blackbox.RedisNotTrusted, blackbox.RedisDenied} {
		if !redisStateWords[w] {
			t.Errorf("redis word %q not allowed", w)
		}
	}
	if len(redisStateWords) != 6 {
		t.Errorf("redis list has %d words", len(redisStateWords))
	}
	for _, w := range []string{blackbox.MongoOK, blackbox.MongoPasswordNeeded, blackbox.MongoPasswordRefused, blackbox.MongoCredentialNeeded, blackbox.MongoAuthRefused,
		blackbox.MongoWide, blackbox.MongoDown, blackbox.MongoNotTrusted, blackbox.MongoDenied} {
		if !mongoStateWords[w] {
			t.Errorf("mongo word %q not allowed", w)
		}
	}
	if len(mongoStateWords) != 9 {
		t.Errorf("mongo list has %d words", len(mongoStateWords))
	}
}

// Real blackbox.Sample values, written as the recorder writes them, give the events through the whole reader.
func TestServiceStateEventsComeThroughTheRealPath(t *testing.T) {
	t0 := time.Date(2001, 9, 9, 1, 47, 0, 0, time.UTC)
	steps := []struct{ redis, mongo string }{
		{blackbox.RedisOK, blackbox.MongoNotTrusted}, {blackbox.RedisPasswordRefused, blackbox.MongoNotTrusted},
		{blackbox.RedisPasswordRefused, blackbox.MongoOK}, {blackbox.RedisOK, blackbox.MongoOK},
	}
	var b strings.Builder
	for i, s := range steps {
		raw, err := json.Marshal(blackbox.Sample{V: blackbox.FormatVersion, Run: "run-1", Seq: uint64(i + 1), T: t0.Add(time.Duration(i) * 15 * time.Second),
			Redis: &blackbox.RedisGroup{State: s.redis}, Mongo: &blackbox.MongoGroup{State: s.mongo}})
		if err != nil {
			t.Fatal(err)
		}
		b.Write(raw)
		b.WriteString("\n")
	}
	evs, rep, err := parse(t, b.String(), importer.Options{})
	if err != nil || rep.Rejected != 0 {
		t.Fatalf("err %v rejected %d", err, rep.Rejected)
	}
	var got []string
	ids := map[string]bool{}
	for _, e := range ofKind(evs, KindServiceState) {
		got = append(got, e.Attrs["service"]+":"+e.Attrs["state"])
		if ids[e.EvidenceID] {
			t.Errorf("id %s twice", e.EvidenceID)
		}
		ids[e.EvidenceID] = true
	}
	want := "mongo:not-trusted redis:password-refused mongo:ok redis:ok"
	if strings.Join(got, " ") != want {
		t.Errorf("got %v, want %s", got, want)
	}
}

// An older recording has no state word: that is not a change and says nothing on the timeline.
func TestServiceStateEmptyWordIsNotAChange(t *testing.T) {
	var tr serviceStateTracker
	if s, changed := tr.change("", redisStateWords); changed || s != "" {
		t.Fatalf("empty word gave %q %v", s, changed)
	}
}
