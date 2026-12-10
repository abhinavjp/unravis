package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/blackbox/statuscards"
)

// BL-1049: a normal recorder restart never shows "Unreachable" or "Recording is stopped". These tests cover the marker (every restart path
// sets it before the action and clears it after, also on a failure and on a panic), its 5 minute hard expiry, and the status the marker gives.

// bl1049Probe is the this-PC helper with a look at the restart marker from inside every action: each change first asks the app's own
// status route what it says right then, which is what a person's open window would see while the helper runs.
type bl1049Probe struct {
	*simPC
	env *bbEnv

	folder, logs string // the install's own paths, so an apply body is valid on any OS

	mu     sync.Mutex
	seen   []string // the marker reason seen inside each action ("" when none was set)
	panics bool
	// inside, when set, runs once inside the next action, with the marker set.
	inside func()
}

// applyBody is a valid whole-settings body for the installed Blackbox, with the interval changed.
func (p *bl1049Probe) applyBody(interval int) string {
	raw, _ := json.Marshal(map[string]any{"name": "web-a", "folder": p.folder, "logPaths": []string{p.logs}, "intervalSeconds": interval})
	return string(raw)
}

func (p *bl1049Probe) probe() {
	p.mu.Lock()
	hook := p.inside
	p.inside = nil
	boom := p.panics
	p.mu.Unlock()
	if hook != nil {
		hook() // the marker is already set here: the app sets it before it calls the helper
	}
	reason, _ := bl1049Marker(p.env)
	p.mu.Lock()
	p.seen = append(p.seen, reason)
	p.mu.Unlock()
	if boom {
		panic("BL-1049 test panic inside the helper")
	}
}

func (p *bl1049Probe) Install(ctx context.Context, cfg blackbox.Config) (blackbox.InstallOutcome, error) {
	p.probe()
	return p.simPC.Install(ctx, cfg)
}
func (p *bl1049Probe) Start(ctx context.Context) error { p.probe(); return p.simPC.Start(ctx) }
func (p *bl1049Probe) Stop(ctx context.Context) error  { p.probe(); return p.simPC.Stop(ctx) }
func (p *bl1049Probe) Apply(ctx context.Context, cfg blackbox.Config) (blackbox.ApplyOutcome, error) {
	p.probe()
	return p.simPC.Apply(ctx, cfg)
}
func (p *bl1049Probe) Remove(ctx context.Context, name string, del bool, confirm string) (blackbox.RemoveOutcome, error) {
	p.probe()
	return p.simPC.Remove(ctx, name, del, confirm)
}
func (p *bl1049Probe) Update(ctx context.Context) (blackbox.UpdateOutcome, error) {
	p.probe()
	return p.simPC.Update(ctx)
}
func (p *bl1049Probe) SetupSQL(ctx context.Context, file, sha string, windows, enable bool) (blackbox.SQLSetupOutcome, error) {
	p.probe()
	return p.simPC.SetupSQL(ctx, file, sha, windows, enable)
}
func (p *bl1049Probe) SetupSQLHandover(ctx context.Context, id, pipe string, enable bool) (blackbox.SQLSetupOutcome, error) {
	p.probe()
	return p.simPC.SetupSQLHandover(ctx, id, pipe, enable)
}
func (p *bl1049Probe) SetRedisPassword(ctx context.Context, id, pipe string, tl blackbox.RedisTLS) error {
	p.probe()
	return p.simPC.SetRedisPassword(ctx, id, pipe, tl)
}
func (p *bl1049Probe) SetRedisPasswordPipe(ctx context.Context, user, password string, tl blackbox.RedisTLS) (bool, error) {
	p.probe()
	return p.simPC.SetRedisPasswordPipe(ctx, user, password, tl)
}
func (p *bl1049Probe) SetMongoCredentials(ctx context.Context, id, pipe, address, authDB string, wide bool, tl blackbox.MongoTLS) (int, error) {
	p.probe()
	return p.simPC.SetMongoCredentials(ctx, id, pipe, address, authDB, wide, tl)
}
func (p *bl1049Probe) SetMongoCredentialsPipe(ctx context.Context, user, password, address, authDB string, wide bool, tl blackbox.MongoTLS) (int, bool, error) {
	p.probe()
	return p.simPC.SetMongoCredentialsPipe(ctx, user, password, address, authDB, wide, tl)
}

// bl1049Marker is what the cheap restart view of the this-PC route says: the reason, and whether a marker is set at all.
func bl1049Marker(b *bbEnv) (string, bool) {
	b.t.Helper()
	res := b.e.get("/api/blackbox/this-pc?view=restart")
	if res.Code != http.StatusOK {
		b.t.Fatalf("restart view = %d %s", res.Code, res.Body)
	}
	var out struct {
		Restarting *statuscards.Restarting `json:"restarting"`
	}
	decodeBody(b.t, res, &out)
	if out.Restarting == nil {
		return "", false
	}
	return out.Restarting.Reason, true
}

// bl1049Env is an installed this-PC Blackbox behind the probe. withKeeper gives the app a key keeper (the other way is the private pipe).
func bl1049Env(t *testing.T, withKeeper bool) (*bbEnv, *bl1049Probe) {
	t.Helper()
	return bl1049Build(t, withKeeper, true)
}

// bl1049Build is bl1049Env; settled false leaves the install's own state alone, so the app has not read the recorder even once.
func bl1049Build(t *testing.T, withKeeper, settled bool) (*bbEnv, *bl1049Probe) {
	t.Helper()
	probe := &bl1049Probe{}
	opts := []Option{}
	if withKeeper {
		opts = append(opts, func(h *handler) { h.redisKeeper = &fakeSecretKeeper{} })
	}
	b := newBBEnvWith(t, func(d *BlackboxDeps) {
		probe.simPC = d.ThisPC.(*simPC)
		d.ThisPC = probe
	}, opts...)
	probe.env = b
	probe.folder, probe.logs = filepath.Join(t.TempDir(), "UnravisBlackbox"), t.TempDir()
	body, err := json.Marshal(map[string]any{"name": "web-a", "folder": probe.folder, "logPaths": []string{probe.logs}})
	if err != nil {
		t.Fatal(err)
	}
	if res := b.post("/api/blackbox/this-pc/install", string(body)); res.Code != http.StatusCreated {
		t.Fatalf("install = %d %s", res.Code, res.Body)
	}
	b.world.get(b.pc.loopback()).status.Capabilities = blackbox.RecorderCapabilities()
	// The install leaves "expect the first reading" behind: one good read takes it (with its one-line note) before the test starts.
	if settled {
		if s := bl1049Get(b); s.Restarting == nil && s.RestartNote == "" {
			t.Fatal("the install left no \"first reading\" follow-up")
		}
		if s := bl1049Get(b); s.Restarting != nil || s.RestartNote != "" {
			t.Fatalf("the first reading did not settle the install's restart state: %s", s.Raw)
		}
	}
	probe.mu.Lock()
	probe.seen = nil
	probe.mu.Unlock()
	return b, probe
}

func TestBL1049EveryRestartPathSetsThenClearsTheMarker(t *testing.T) {
	post := func(path, body string) func(b *bbEnv, p *bl1049Probe) *httptest.ResponseRecorder {
		return func(b *bbEnv, _ *bl1049Probe) *httptest.ResponseRecorder { return b.post(path, body) }
	}
	paths := []struct {
		name, reason string
		keeper       bool
		do           func(b *bbEnv, p *bl1049Probe) *httptest.ResponseRecorder
	}{
		{"apply", restartApply, false, func(b *bbEnv, p *bl1049Probe) *httptest.ResponseRecorder {
			return b.post("/api/blackbox/this-pc/apply", p.applyBody(30))
		}},
		{"level change", restartLevel, false, post(recordPath, `{"area":"recorder","processScope":"all"}`)},
		{"record save (apply and restart)", restartApply, false, post(recordPath, `{"area":"recorder","startingPoint":"light"}`)},
		{"update", restartUpdate, false, post("/api/blackbox/this-pc/update", "")},
		{"start", restartStart, false, post("/api/blackbox/this-pc/start", "")},
		{"stop", restartStop, false, post("/api/blackbox/this-pc/stop", "")},
		{"remove", restartStop, false, post("/api/blackbox/this-pc/remove", `{}`)},
		{"sql setup (service restart)", restartService, false, post(sqlSetupPath, `{"mode":"windows"}`)},
		{"redis credential, key keeper", restartHandover, true, post(redisCredPath, plantedBody)},
		{"redis credential, private pipe", restartHandover, false, post(redisCredPath, plantedBody)},
		{"mongo credential, key keeper", restartHandover, true, post(mongoCredPath, mongoBody)},
		{"mongo credential, private pipe", restartHandover, false, post(mongoCredPath, mongoBody)},
	}
	for _, p := range paths {
		for _, mode := range []string{"ok", "failure", "panic"} {
			t.Run(p.name+"/"+mode, func(t *testing.T) {
				b, probe := bl1049Env(t, p.keeper)
				switch mode {
				case "failure":
					b.pc.mu.Lock()
					b.pc.failNext = errors.New("BL-1049 test failure")
					b.pc.mu.Unlock()
				case "panic":
					probe.mu.Lock()
					probe.panics = true
					probe.mu.Unlock()
				}
				func() {
					defer func() { _ = recover() }() // a panic in the helper must leave nothing behind
					p.do(b, probe)
				}()
				probe.mu.Lock()
				seen := append([]string(nil), probe.seen...)
				probe.mu.Unlock()
				if len(seen) != 1 || seen[0] != p.reason {
					t.Fatalf("the marker seen inside the action = %q, want exactly one %q", seen, p.reason)
				}
				if reason, set := bl1049Marker(b); set {
					t.Fatalf("the marker %q is still set after the action ended (%s)", reason, mode)
				}
				// The lock is free again: a second change is not refused.
				if res := b.post("/api/blackbox/this-pc/snapshot", ""); res.Code == http.StatusConflict {
					t.Fatalf("the this-PC lock was not released: %s", res.Body)
				}
			})
		}
	}
}

// The elevated helper reports when it waits for the Windows prompt; the marker carries it and drops it again.
func TestBL1049WaitingForWindowsIsSetAndCleared(t *testing.T) {
	var s restartState
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	s.Begin(restartApply)
	if m, _ := s.snapshot(); m == nil || m.WaitingForWindows {
		t.Fatalf("marker = %+v", m)
	}
	s.windows(true)
	if m, _ := s.snapshot(); m == nil || !m.WaitingForWindows || m.Message() != statuscards.RestartWindows {
		t.Fatalf("marker = %+v", m)
	}
	s.windows(false)
	if m, _ := s.snapshot(); m == nil || m.WaitingForWindows || m.Message() != statuscards.RestartMessage {
		t.Fatalf("marker = %+v", m)
	}
	s.End()
	s.windows(true) // after End nothing is waiting: a late report must not bring the marker back
	if m, _ := s.snapshot(); m != nil {
		t.Fatalf("marker after End = %+v", m)
	}
}

func TestBL1049MarkerExpiresAfterFiveMinutes(t *testing.T) {
	var s restartState
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	s.Begin(restartUpdate)
	now = now.Add(5*time.Minute - time.Second)
	if m, _ := s.snapshot(); m == nil || m.ElapsedSeconds != 299 || m.Reason != restartUpdate {
		t.Fatalf("marker at 4:59 = %+v", m)
	}
	now = now.Add(time.Second)
	if m, _ := s.snapshot(); m != nil {
		t.Fatalf("marker at 5:00 = %+v, want cleared", m)
	}
	// A stuck marker is gone for good: it does not come back if the clock is read again.
	if m, _ := s.snapshot(); m != nil {
		t.Fatal("an expired marker came back")
	}
	// A new action starts a new marker.
	s.Begin(restartStart)
	if m, _ := s.snapshot(); m == nil || m.Reason != restartStart || m.ElapsedSeconds != 0 {
		t.Fatalf("new marker = %+v", m)
	}
}

// bl1049Status is the part of the this-PC answer the tests look at.
type bl1049Status struct {
	Restarting  *statuscards.Restarting `json:"restarting"`
	RestartNote string                  `json:"restartNote"`
	Headline    *statuscards.Headline   `json:"headline"`
	Cards       []statuscards.Card      `json:"cards"`
	Facts       json.RawMessage         `json:"facts"`
	Raw         string                  `json:"-"`
}

func bl1049Get(b *bbEnv) bl1049Status {
	b.t.Helper()
	res := b.e.get("/api/blackbox/this-pc")
	if res.Code != http.StatusOK {
		b.t.Fatalf("this-pc = %d %s", res.Code, res.Body)
	}
	var out bl1049Status
	decodeBody(b.t, res, &out)
	out.Raw = res.Body.String()
	return out
}

// bl1049NoRedCards fails when the answer shows any sign of the old false alarm.
func bl1049NoRedCards(t *testing.T, at string, s bl1049Status) {
	t.Helper()
	for _, bad := range []string{"Unreachable", "Recording is stopped", "Nothing answered", "Not read", "Stopped"} {
		if strings.Contains(s.Raw, bad) {
			t.Errorf("%s: the answer holds %q:\n%s", at, bad, s.Raw)
		}
	}
	if s.Headline == nil || s.Headline.Text != statuscards.RestartHeadline || s.Headline.Tone != statuscards.ToneIdle {
		t.Errorf("%s: headline = %+v", at, s.Headline)
	}
	if len(s.Cards) == 0 {
		t.Fatalf("%s: no cards", at)
	}
	for _, c := range s.Cards {
		if c.Tone == statuscards.ToneBad || c.Tone == statuscards.ToneWarn || c.NeedsYou {
			t.Errorf("%s: card %s is an error card: %+v", at, c.ID, c)
		}
	}
}

func TestBL1049RestartingStatusIsNeutralFor89SecondsThenTheRealCard(t *testing.T) {
	b, probe := bl1049Env(t, false)
	t0 := b.now()
	// One good reading first: it is the "last known" the cards keep showing.
	if first := bl1049Get(b); first.Restarting != nil || strings.Contains(first.Raw, `"restartNote"`) {
		t.Fatalf("before any change: %s", first.Raw)
	}
	b.list()
	recorder := b.world.get(b.pc.loopback())

	probe.mu.Lock()
	probe.inside = func() {
		b.world.drop(b.pc.loopback()) // the recorder is gone: every read is "Nothing answered"
		for _, sec := range []int{0, 1, 15, 60, 89} {
			b.setNow(t0.Add(time.Duration(sec) * time.Second))
			s := bl1049Get(b)
			if s.Restarting == nil || s.Restarting.Reason != restartApply || s.Restarting.ElapsedSeconds != sec || s.Restarting.GraceSeconds != 90 || s.Restarting.Since.IsZero() {
				t.Fatalf("at %d s: restarting = %+v", sec, s.Restarting)
			}
			bl1049NoRedCards(t, "this-pc", s)
			var recorderCard *statuscards.Card
			for i := range s.Cards {
				if s.Cards[i].ID == statuscards.AreaRecorder {
					recorderCard = &s.Cards[i]
				}
				if s.Cards[i].State == statuscards.RestartFirstReading {
					t.Errorf("at %d s: card %s says it waits for the first reading although a good reading was made", sec, s.Cards[i].ID)
				}
			}
			if recorderCard == nil || recorderCard.State != statuscards.RestartHeadline || recorderCard.Note != statuscards.RestartMessage {
				t.Errorf("at %d s: recorder card = %+v", sec, recorderCard)
			}
			if len(s.Facts) == 0 || string(s.Facts) == "null" {
				t.Errorf("at %d s: the last known facts were dropped", sec)
			}
			// The list answer says the same for this PC's entry.
			l := b.list()
			if l.ThisPC.Restarting == nil {
				t.Errorf("at %d s: the list has no restarting marker", sec)
			}
			for _, it := range l.Items {
				if it.ThisPC && (it.State.State != statuscards.StateRestarting || it.State.Tone != blackbox.ToneIdle || strings.Contains(it.State.Detail, "Nothing answered")) {
					t.Errorf("at %d s: list state = %+v", sec, it.State)
				}
			}
		}
		// 90 seconds with the marker still set and the recorder still silent: the real card appears, with what to check.
		b.setNow(t0.Add(90 * time.Second))
		s := bl1049Get(b)
		if s.Headline == nil || s.Headline.Tone != statuscards.ToneBad || s.Headline.Text != "Recorder Unreachable" || s.Headline.Sub != statuscards.RestartUnreachable {
			t.Errorf("at 90 s: headline = %+v", s.Headline)
		}
		if !strings.Contains(statuscards.RestartUnreachable, "It has not answered for 90 seconds after the restart. Check that the Blackbox service is running (Services, Unravis Blackbox), then press Check again.") {
			t.Errorf("the check text changed: %q", statuscards.RestartUnreachable)
		}
		if !strings.Contains(s.Raw, statuscards.RestartUnreachable) {
			t.Errorf("at 90 s: the answer lacks the check text:\n%s", s.Raw)
		}
		// The recorder answers again: End is not needed. A good read clears the neutral state at once and says so once.
		b.world.put(b.pc.loopback(), recorder)
		b.setNow(t0) // the pretend recorder's own clock is t0: a later time would only show a clock difference
		back := bl1049Get(b)
		if back.Restarting != nil || back.RestartNote != statuscards.RestartedMessage || back.Headline == nil || back.Headline.Sub != statuscards.RestartedMessage {
			t.Errorf("after a good read: restarting=%+v note=%q headline=%+v", back.Restarting, back.RestartNote, back.Headline)
		}
		if strings.Contains(back.Raw, "Unreachable") {
			t.Errorf("after a good read the answer still says Unreachable:\n%s", back.Raw)
		}
		again := bl1049Get(b)
		if again.Restarting != nil || again.RestartNote != "" || strings.Contains(again.Raw, statuscards.RestartedMessage) {
			t.Errorf("the one-line note stayed for a second answer: %s", again.Raw)
		}
	}
	probe.mu.Unlock()
	if res := b.post("/api/blackbox/this-pc/apply", probe.applyBody(30)); res.Code != http.StatusOK {
		t.Fatalf("apply = %d %s", res.Code, res.Body)
	}
}

func TestBL1049WithoutAReadingTheCardsWaitForTheFirstReadingNeverNotRead(t *testing.T) {
	b, probe := bl1049Build(t, false, false)
	probe.mu.Lock()
	probe.inside = func() {
		b.world.drop(b.pc.loopback())
		b.setNow(b.now().Add(20 * time.Second))
		s := bl1049Get(b)
		if s.Restarting == nil {
			t.Fatalf("no marker: %s", s.Raw)
		}
		if strings.Contains(s.Raw, "Not read") || strings.Contains(s.Raw, "Unreachable") {
			t.Errorf("the answer shows the old false alarm:\n%s", s.Raw)
		}
		waiting := 0
		for _, c := range s.Cards {
			if c.State == statuscards.RestartFirstReading {
				waiting++
			}
			if c.Tone == statuscards.ToneBad || c.Tone == statuscards.ToneWarn {
				t.Errorf("card %s is an error card: %+v", c.ID, c)
			}
		}
		if waiting == 0 {
			t.Errorf("no card says %q:\n%s", statuscards.RestartFirstReading, s.Raw)
		}
	}
	probe.mu.Unlock()
	b.post("/api/blackbox/this-pc/apply", probe.applyBody(30))
}

// With no marker nothing changes: a recorder that does not answer is the red card it always was, and the answer has no new field.
func TestBL1049NoMarkerKeepsTheOldAnswer(t *testing.T) {
	b, _ := bl1049Env(t, false)
	good := bl1049Get(b)
	list := b.e.get("/api/blackbox").Body.String()
	for name, raw := range map[string]string{"this-pc": good.Raw, "list": list} {
		if strings.Contains(raw, `"restarting"`) || strings.Contains(raw, "restartNote") {
			t.Errorf("%s answer without a marker has a restart field:\n%s", name, raw)
		}
	}
	b.world.drop(b.pc.loopback())
	dead := b.e.get("/api/blackbox").Body.String()
	if !strings.Contains(dead, "Unreachable") || strings.Contains(dead, `"restarting"`) || strings.Contains(dead, statuscards.RestartHeadline) {
		t.Errorf("a silent recorder without a marker must be the old Unreachable answer:\n%s", dead)
	}
	if strings.Contains(dead, statuscards.RestartUnreachable) {
		t.Errorf("the new check text is only for a restart that ran 90 seconds:\n%s", dead)
	}
	if bl1049Get(b).Restarting != nil {
		t.Error("the this-pc answer has a marker nobody set")
	}
}

// A marker that nobody cleared (a bug elsewhere) still dies at 5 minutes in the status answer itself.
func TestBL1049StuckMarkerDoesNotShowAfterFiveMinutes(t *testing.T) {
	b, probe := bl1049Env(t, false)
	t0 := b.now()
	probe.mu.Lock()
	probe.inside = func() {
		b.world.drop(b.pc.loopback())
		b.setNow(t0.Add(5*time.Minute - time.Second))
		if s := bl1049Get(b); s.Restarting == nil {
			t.Errorf("at 4:59 the marker is already gone")
		}
		b.setNow(t0.Add(5 * time.Minute))
		s := bl1049Get(b)
		if s.Restarting != nil || strings.Contains(s.Raw, statuscards.RestartHeadline) {
			t.Errorf("at 5:00 the marker still shows: %s", s.Raw)
		}
	}
	probe.mu.Unlock()
	b.post("/api/blackbox/this-pc/start", "")
}

// A Blackbox on another server is none of the marker's business: the app only knows restarts it started itself.
func TestBL1049OtherServerIsUnaffected(t *testing.T) {
	b, probe := bl1049Env(t, false)
	b.world.put(share, bbRec("web-b", nil))
	other := b.mustAdd(share, "")
	probe.mu.Lock()
	probe.inside = func() {
		b.world.drop(share)
		for _, it := range b.list().Items {
			if it.ID == other.ID {
				if it.Restarting != nil || it.State.State == statuscards.StateRestarting {
					t.Errorf("another server shows the restart: %+v", it)
				}
			}
		}
		res := b.post("/api/blackbox/"+other.ID+"/check", "")
		if strings.Contains(res.Body.String(), `"restarting"`) || strings.Contains(res.Body.String(), statuscards.RestartHeadline) {
			t.Errorf("check of another server: %s", res.Body)
		}
	}
	probe.mu.Unlock()
	b.post("/api/blackbox/this-pc/apply", probe.applyBody(30))
}
