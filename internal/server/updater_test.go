package server

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"api-audit-explorer/internal/audit"
	"api-audit-explorer/internal/update"
	"api-audit-explorer/internal/version"
)

type fakeFeed struct {
	srv  *httptest.Server
	hits atomic.Int32
	body map[string][]byte
	code int
}

func newFakeFeed(t *testing.T) *fakeFeed {
	t.Helper()
	f := &fakeFeed{body: map[string][]byte{}}
	f.srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.hits.Add(1)
		if f.code != 0 {
			w.WriteHeader(f.code)
			return
		}
		b, ok := f.body[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write(b)
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeFeed) publish(t *testing.T, channel, ver string, seq uint64, key update.Key, priv ed25519.PrivateKey) {
	t.Helper()
	now := time.Now().UTC().Truncate(time.Second)
	h := func(c string) string { return strings.Repeat(c, 64) }
	m := update.Manifest{
		Schema: 1, Product: "unravis", Version: ver, Channel: channel, Published: now.Add(-time.Hour), Expires: now.Add(30 * 24 * time.Hour),
		Seq: seq, Commit: strings.Repeat("e", 40), BlackboxExeSHA256: h("d"),
		Assets: map[string]update.Asset{
			"setup":    {Name: "unravis-setup-v" + ver + "-windows-x64.exe", SHA256: h("a"), Size: 10},
			"app":      {Name: "unravis-v" + ver + "-windows-x64.zip", SHA256: h("b"), Size: 10},
			"blackbox": {Name: "unravis-blackbox-v" + ver + "-windows-x64.zip", SHA256: h("c"), Size: 10},
		},
	}
	b, _ := json.Marshal(m)
	f.body["/"+channel+".json"] = b
	f.body["/"+channel+".json.sig"] = []byte(update.FormatSignature(key.Pub, ed25519.Sign(priv, b)))
}

func setVersion(t *testing.T, v string) {
	t.Helper()
	old := version.Version
	t.Cleanup(func() { version.Version = old })
	version.Version = v
}

func testUpdater(t *testing.T, f *fakeFeed, key update.Key) *Updater {
	t.Helper()
	u := NewUpdater(t.TempDir(), []update.Key{key})
	u.fetcher.Base, u.fetcher.HTTP = f.srv.URL, f.srv.Client()
	u.fetcher.AllowHost = func(string) bool { return true }
	u.fetcher.RetryWait = time.Millisecond
	return u
}

func rcKey(t *testing.T) (update.Key, ed25519.PrivateKey) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return update.Key{Role: update.ChannelRC, Pub: pub}, priv
}

func updHandler(u *Updater, opts ...Option) http.Handler {
	return New(audit.NewDemo(time.Now()), nil, testToken, true, append([]Option{WithUpdater(u)}, opts...)...)
}

func decodeStatus(t *testing.T, code int, body string) UpdateStatus {
	t.Helper()
	if code != http.StatusOK {
		t.Fatalf("status %d: %s", code, body)
	}
	var s UpdateStatus
	if err := json.Unmarshal([]byte(body), &s); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestUpdaterEndpointsAvailable(t *testing.T) {
	setVersion(t, "0.1.0-rc.47")
	k, priv := rcKey(t)
	feed := newFakeFeed(t)
	feed.publish(t, "rc", "0.1.0-rc.48", 4801, k, priv)
	h := updHandler(testUpdater(t, feed, k))

	// Before any check there is nothing to show, and no call is made.
	res := request(h, http.MethodGet, "/api/update/status", "", true)
	if s := decodeStatus(t, res.Code, res.Body.String()); s.Status != "none" || !s.Auto || s.IntervalMinutes != 30 || s.Channel != "rc" || feed.hits.Load() != 0 {
		t.Fatalf("%+v hits=%d", s, feed.hits.Load())
	}
	res = request(h, http.MethodPost, "/api/update-check", "", true)
	s := decodeStatus(t, res.Code, res.Body.String())
	if s.Status != "available" || s.Latest != "0.1.0-rc.48" || s.URL != "https://github.com/abhinavjp/unravis/releases/tag/v0.1.0-rc.48" || s.CheckedAt == "" {
		t.Fatalf("%+v", s)
	}
	// The status endpoint now remembers it without another call.
	hits := feed.hits.Load()
	res = request(h, http.MethodGet, "/api/update/status", "", true)
	if s2 := decodeStatus(t, res.Code, res.Body.String()); s2.Status != "available" || feed.hits.Load() != hits {
		t.Fatalf("%+v", s2)
	}
}

func TestUpdaterStatesAndRefusals(t *testing.T) {
	setVersion(t, "0.1.0-rc.47")
	k, priv := rcKey(t)
	other, _ := rcKey(t)
	feed := newFakeFeed(t)

	// 404 feed: unreachable (the feed does not exist yet)
	h := updHandler(testUpdater(t, feed, k))
	res := request(h, http.MethodPost, "/api/update-check", "", true)
	if s := decodeStatus(t, res.Code, res.Body.String()); s.Status != "unreachable" {
		t.Errorf("404: %+v", s)
	}
	// signed by a key we do not trust: unverified
	feed.publish(t, "rc", "0.1.0-rc.48", 4801, k, priv)
	h = updHandler(testUpdater(t, feed, other))
	res = request(h, http.MethodPost, "/api/update-check", "", true)
	if s := decodeStatus(t, res.Code, res.Body.String()); s.Status != "unverified" || s.Latest != "" || s.URL != "" {
		t.Errorf("wrong key: %+v", s)
	}
	// up to date
	setVersion(t, "0.1.0-rc.48")
	h = updHandler(testUpdater(t, feed, k))
	res = request(h, http.MethodPost, "/api/update-check", "", true)
	if s := decodeStatus(t, res.Code, res.Body.String()); s.Status != "latest" {
		t.Errorf("latest: %+v", s)
	}
	// development build: no call at all
	setVersion(t, "dev")
	before := feed.hits.Load()
	h = updHandler(testUpdater(t, feed, k))
	res = request(h, http.MethodPost, "/api/update-check", "", true)
	if s := decodeStatus(t, res.Code, res.Body.String()); s.Status != "dev" || feed.hits.Load() != before {
		t.Errorf("dev: %+v", s)
	}
	// method and token rules
	if res := request(h, http.MethodGet, "/api/update-check", "", true); res.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET update-check = %d", res.Code)
	}
	if res := request(h, http.MethodPost, "/api/update-check", "", false); res.Code != http.StatusUnauthorized && res.Code != http.StatusForbidden {
		t.Errorf("no token = %d", res.Code)
	}
	if res := request(h, http.MethodPost, "/api/update/status", "", true); res.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST status = %d", res.Code)
	}
}

func TestUpdaterSettings(t *testing.T) {
	setVersion(t, "0.1.0-rc.47")
	k, _ := rcKey(t)
	feed := newFakeFeed(t)
	dir := t.TempDir()
	mk := func() *Updater {
		u := NewUpdater(dir, []update.Key{k})
		u.fetcher.Base, u.fetcher.HTTP = feed.srv.URL, feed.srv.Client()
		return u
	}
	h := updHandler(mk())
	put := func(body string) (int, string) {
		rec := request(h, http.MethodPut, "/api/update/settings", body, true)
		return rec.Code, rec.Body.String()
	}
	if code, body := put(`{"auto":false,"intervalMinutes":360}`); code != 200 {
		t.Fatalf("%d %s", code, body)
	} else if s := decodeStatus(t, code, body); s.Auto || s.IntervalMinutes != 360 {
		t.Fatalf("%+v", s)
	}
	// a new process reads it back
	if s := mk().Status(); s.Auto || s.IntervalMinutes != 360 {
		t.Fatalf("not kept: %+v", s)
	}
	for _, bad := range []string{`{"auto":true,"intervalMinutes":1}`, `{"auto":true,"intervalMinutes":99999999}`, `{"auto":true,"intervalMinutes":-5}`, `{"auto":true,"x":1}`, `nope`} {
		if code, _ := put(bad); code == http.StatusOK {
			t.Errorf("accepted %s", bad)
		}
	}
	if s := mk().Status(); s.IntervalMinutes != 360 {
		t.Errorf("a refused change was kept: %+v", s)
	}
	// no token, wrong method
	rec := request(h, http.MethodPut, "/api/update/settings", `{"auto":true,"intervalMinutes":30}`, false)
	if rec.Code == http.StatusOK {
		t.Error("PUT without the token worked")
	}
	if res := request(h, http.MethodPost, "/api/update/settings", "", true); res.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST settings = %d", res.Code)
	}
	// a damaged settings file falls back to the defaults
	if err := writeFileForTest(filepath.Join(dir, "settings.json"), `{"auto":true,"intervalMinutes":1`); err != nil {
		t.Fatal(err)
	}
	if s := mk().Status(); !s.Auto || s.IntervalMinutes != 30 {
		t.Errorf("damaged file: %+v", s)
	}
}

func TestUpdaterBackgroundLoop(t *testing.T) {
	setVersion(t, "0.1.0-rc.47")
	old := updateFirstDelay
	updateFirstDelay = 20 * time.Millisecond
	t.Cleanup(func() { updateFirstDelay = old })
	k, priv := rcKey(t)
	feed := newFakeFeed(t)
	feed.publish(t, "rc", "0.1.0-rc.48", 4801, k, priv)

	// on: the first check happens by itself
	u := testUpdater(t, feed, k)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { u.Run(ctx); close(done) }()
	deadline := time.Now().Add(3 * time.Second)
	for u.Status().Status != "available" && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if s := u.Status(); s.Status != "available" {
		t.Fatalf("the background check never ran: %+v", s)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("the loop did not stop with its context")
	}

	// off: nothing is ever checked
	feed2 := newFakeFeed(t)
	feed2.publish(t, "rc", "0.1.0-rc.48", 4801, k, priv)
	u2 := testUpdater(t, feed2, k)
	if _, err := u2.SetSettings(UpdaterSettings{Auto: false, IntervalMinutes: 30}); err != nil {
		t.Fatal(err)
	}
	ctx2, cancel2 := context.WithCancel(t.Context())
	done2 := make(chan struct{})
	go func() { u2.Run(ctx2); close(done2) }()
	time.Sleep(300 * time.Millisecond)
	if feed2.hits.Load() != 0 {
		t.Errorf("a check ran while updates were switched off (%d calls)", feed2.hits.Load())
	}
	// switching it on wakes the loop and the check follows
	if _, err := u2.SetSettings(UpdaterSettings{Auto: true, IntervalMinutes: 30}); err != nil {
		t.Fatal(err)
	}
	deadline = time.Now().Add(3 * time.Second)
	for u2.Status().Status != "available" && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if s := u2.Status(); s.Status != "available" {
		t.Errorf("switching on did not start the checks: %+v", s)
	}
	cancel2()
	<-done2

	// a development build never starts a loop
	setVersion(t, "dev")
	devFeed := newFakeFeed(t)
	u3 := testUpdater(t, devFeed, k)
	ctx3, cancel3 := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel3()
	u3.Run(ctx3) // returns at once
	if devFeed.hits.Load() != 0 {
		t.Error("a development build called out")
	}
}

func TestUpdateDemoPreviewsAndNoUpdater(t *testing.T) {
	demo := New(audit.NewDemo(time.Now()), nil, testToken, true, WithUpdateCheckDemo())
	for preview, want := range map[string]string{"latest": "latest", "available": "available", "offline": "unreachable", "unverified": "unverified"} {
		res := request(demo, http.MethodPost, "/api/update-check?preview="+preview, "", true)
		if s := decodeStatus(t, res.Code, res.Body.String()); s.Status != want {
			t.Errorf("%s: %+v", preview, s)
		}
	}
	plain := New(audit.NewDemo(time.Now()), nil, testToken, true)
	res := request(plain, http.MethodPost, "/api/update-check?preview=available", "", true)
	if s := decodeStatus(t, res.Code, res.Body.String()); s.Status != "dev" {
		t.Errorf("preview worked without the demo switch: %+v", s)
	}
	rec := request(plain, http.MethodPut, "/api/update/settings", `{"auto":true,"intervalMinutes":30}`, true)
	if rec.Code != http.StatusConflict {
		t.Errorf("settings without an updater = %d", rec.Code)
	}
}

func writeFileForTest(path, body string) error { return os.WriteFile(path, []byte(body), 0o600) }

// "Off" must survive a restart: the saved file says off, nothing wakes the loop, and no check runs.
func TestUpdaterOffStaysOffAfterRestart(t *testing.T) {
	setVersion(t, "0.1.0-rc.47")
	old := updateFirstDelay
	updateFirstDelay = 20 * time.Millisecond
	t.Cleanup(func() { updateFirstDelay = old })
	k, priv := rcKey(t)
	feed := newFakeFeed(t)
	feed.publish(t, "rc", "0.1.0-rc.48", 4801, k, priv)
	dir := t.TempDir()
	if err := writeFileForTest(filepath.Join(dir, "settings.json"), `{"auto":false,"intervalMinutes":30}`); err != nil {
		t.Fatal(err)
	}
	u := NewUpdater(dir, []update.Key{k})
	u.fetcher.Base, u.fetcher.HTTP = feed.srv.URL, feed.srv.Client()
	u.fetcher.AllowHost = func(string) bool { return true }
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { u.Run(ctx); close(done) }()
	time.Sleep(300 * time.Millisecond)
	cancel()
	<-done
	if feed.hits.Load() != 0 {
		t.Errorf("checked although the saved choice was off (%d calls)", feed.hits.Load())
	}
}

// A body or file that leaves out a field keeps the default for it; it must not switch checking off.
func TestUpdaterPartialSettingsKeepDefaults(t *testing.T) {
	setVersion(t, "0.1.0-rc.47")
	k, _ := rcKey(t)
	dir := t.TempDir()
	if err := writeFileForTest(filepath.Join(dir, "settings.json"), `{"intervalMinutes":60}`); err != nil {
		t.Fatal(err)
	}
	if s := NewUpdater(dir, []update.Key{k}).Status(); !s.Auto || s.IntervalMinutes != 60 {
		t.Errorf("file without auto: %+v", s)
	}
	// valid JSON, interval out of range: refused on load, defaults used
	if err := writeFileForTest(filepath.Join(dir, "settings.json"), `{"auto":false,"intervalMinutes":1}`); err != nil {
		t.Fatal(err)
	}
	if s := NewUpdater(dir, []update.Key{k}).Status(); s.Auto || s.IntervalMinutes != 30 {
		t.Errorf("out of range on load: %+v", s)
	}
	h := updHandler(NewUpdater(t.TempDir(), []update.Key{k}))
	rec := request(h, http.MethodPut, "/api/update/settings", `{}`, true)
	if s := decodeStatus(t, rec.Code, rec.Body.String()); !s.Auto || s.IntervalMinutes != 30 {
		t.Errorf("empty PUT changed the settings: %+v", s)
	}
	// off stays off when a later body names only the interval
	request(h, http.MethodPut, "/api/update/settings", `{"auto":false,"intervalMinutes":30}`, true)
	rec = request(h, http.MethodPut, "/api/update/settings", `{"intervalMinutes":60}`, true)
	if s := decodeStatus(t, rec.Code, rec.Body.String()); s.Auto || s.IntervalMinutes != 60 {
		t.Errorf("a partial PUT turned checks on: %+v", s)
	}
}

// The timer and the button must never ask the feed at the same moment.
func TestUpdaterChecksDoNotOverlap(t *testing.T) {
	setVersion(t, "0.1.0-rc.47")
	k, priv := rcKey(t)
	var inflight, peak atomic.Int32
	feed := newFakeFeed(t)
	feed.publish(t, "rc", "0.1.0-rc.48", 4801, k, priv)
	inner := feed.srv.Config.Handler
	feed.srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := inflight.Add(1)
		for {
			p := peak.Load()
			if n <= p || peak.CompareAndSwap(p, n) {
				break
			}
		}
		time.Sleep(60 * time.Millisecond)
		inner.ServeHTTP(w, r)
		inflight.Add(-1)
	})
	u := testUpdater(t, feed, k)
	done := make(chan struct{}, 2)
	for i := 0; i < 2; i++ {
		go func() { u.checkOnce(t.Context()); done <- struct{}{} }()
	}
	<-done
	<-done
	if peak.Load() > 1 {
		t.Errorf("%d requests at once", peak.Load())
	}
}

// The feed asked us to wait (429 + Retry-After). Changing the interval, or off and on, must not skip that wait.
func TestUpdaterKeepsServerWaitAcrossSettings(t *testing.T) {
	setVersion(t, "0.1.0-rc.47")
	old := updateFirstDelay
	updateFirstDelay = 20 * time.Millisecond
	t.Cleanup(func() { updateFirstDelay = old })
	k, _ := rcKey(t)
	feed := newFakeFeed(t)
	feed.srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		feed.hits.Add(1)
		w.Header().Set("Retry-After", "21600")
		w.WriteHeader(http.StatusTooManyRequests)
	})
	u := testUpdater(t, feed, k)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { u.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()
	deadline := time.Now().Add(3 * time.Second)
	for feed.hits.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(100 * time.Millisecond)
	before := feed.hits.Load()
	if before == 0 {
		t.Fatal("no first check")
	}
	u.SetSettings(UpdaterSettings{Auto: true, IntervalMinutes: 5})
	u.SetSettings(UpdaterSettings{Auto: false, IntervalMinutes: 5})
	time.Sleep(50 * time.Millisecond)
	u.SetSettings(UpdaterSettings{Auto: true, IntervalMinutes: 5})
	time.Sleep(400 * time.Millisecond)
	if got := feed.hits.Load(); got != before {
		t.Errorf("a settings change skipped the server's wait (%d -> %d calls)", before, got)
	}
}

// Turning checks on waits the first delay; it does not check at once.
func TestUpdaterTurnOnWaitsFirstDelay(t *testing.T) {
	setVersion(t, "0.1.0-rc.47")
	old := updateFirstDelay
	updateFirstDelay = 2500 * time.Millisecond
	t.Cleanup(func() { updateFirstDelay = old })
	k, priv := rcKey(t)
	feed := newFakeFeed(t)
	feed.publish(t, "rc", "0.1.0-rc.48", 4801, k, priv)
	u := testUpdater(t, feed, k)
	u.SetSettings(UpdaterSettings{Auto: false, IntervalMinutes: 30})
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { u.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()
	time.Sleep(100 * time.Millisecond)
	u.SetSettings(UpdaterSettings{Auto: true, IntervalMinutes: 30})
	time.Sleep(1500 * time.Millisecond)
	if feed.hits.Load() != 0 {
		t.Error("checked before the first delay")
	}
}

func TestUpdaterSaveFailureIs500(t *testing.T) {
	setVersion(t, "0.1.0-rc.47")
	k, _ := rcKey(t)
	f := filepath.Join(t.TempDir(), "afile")
	if err := writeFileForTest(f, "x"); err != nil {
		t.Fatal(err)
	}
	u := NewUpdater(f, []update.Key{k}) // the "folder" is a file, so saving fails
	rec := request(updHandler(u), http.MethodPut, "/api/update/settings", `{"auto":true,"intervalMinutes":60}`, true)
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("code = %d, want 500", rec.Code)
	}
}

// A refused value is the person's input (400); a failed save is ours (500). Each answer is checked on its own, and a refused
// value must stay a 400 even when the settings folder cannot be written, because it is refused before any save is tried (BL-663).
func TestSettingsPutAnswers400ForARefusedValueAnd500ForAFailedSave(t *testing.T) {
	setVersion(t, "0.1.0-rc.47")
	k, _ := rcKey(t)
	good := NewUpdater(t.TempDir(), []update.Key{k})
	file := filepath.Join(t.TempDir(), "afile")
	if err := writeFileForTest(file, "x"); err != nil {
		t.Fatal(err)
	}
	broken := NewUpdater(file, []update.Key{k}) // the "folder" is a file, so a save fails
	put := func(u *Updater, body string) (int, string) {
		rec := request(updHandler(u), http.MethodPut, "/api/update/settings", body, true)
		return rec.Code, rec.Body.String()
	}
	for _, bad := range []string{`{"intervalMinutes":1}`, `{"intervalMinutes":99999999}`, `{"intervalMinutes":-5}`} {
		for name, u := range map[string]*Updater{"writable folder": good, "unwritable folder": broken} {
			code, body := put(u, bad)
			if code != http.StatusBadRequest || !strings.Contains(body, "check interval") {
				t.Errorf("%s, %s: %d %s, want 400 naming the check interval", name, bad, code, body)
			}
		}
	}
	for _, bad := range []string{`nope`, `{"auto":"yes"}`} {
		if code, body := put(good, bad); code != http.StatusBadRequest {
			t.Errorf("%s: %d %s, want 400", bad, code, body)
		}
	}
	if s := good.Settings(); s.IntervalMinutes != defaultUpdateMinutes(good.channel) {
		t.Errorf("a refused value was kept: %+v", s)
	}
	code, body := put(broken, `{"auto":true,"intervalMinutes":60}`)
	if code != http.StatusInternalServerError || !strings.Contains(body, "could not save") {
		t.Errorf("a failed save: %d %s, want 500 saying it could not save", code, body)
	}
	if code, body := put(good, `{"auto":true,"intervalMinutes":60}`); code != http.StatusOK {
		t.Errorf("a good value on a writable folder: %d %s, want 200", code, body)
	}
}

func TestDefaultIntervalFollowsTheChannel(t *testing.T) {
	k, _ := rcKey(t)
	setVersion(t, "0.1.0")
	if got := NewUpdater(t.TempDir(), []update.Key{k}).Settings().IntervalMinutes; got != 360 {
		t.Errorf("stable default = %d", got)
	}
	setVersion(t, "0.1.0-rc.55")
	if got := NewUpdater(t.TempDir(), []update.Key{k}).Settings().IntervalMinutes; got != 30 {
		t.Errorf("rc default = %d", got)
	}
}

func TestSavedIntervalWinsOverTheStableDefault(t *testing.T) {
	k, _ := rcKey(t)
	setVersion(t, "0.1.0")
	for body, want := range map[string]int{
		`{"auto":true,"intervalMinutes":30,"applyAuto":true}`: 30,
		`{"auto":true,"intervalMinutes":0,"applyAuto":true}`:  360,
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := NewUpdater(dir, []update.Key{k}).Settings().IntervalMinutes; got != want {
			t.Errorf("%s: %d, want %d", body, got, want)
		}
	}
}

func TestSetSettingsZeroUsesTheChannelDefault(t *testing.T) {
	k, _ := rcKey(t)
	setVersion(t, "0.1.0")
	u := NewUpdater(t.TempDir(), []update.Key{k})
	got, err := u.SetSettings(UpdaterSettings{Auto: true})
	if err != nil || got.IntervalMinutes != 360 {
		t.Fatalf("%+v %v", got, err)
	}
}
