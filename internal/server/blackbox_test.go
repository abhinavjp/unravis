package server

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"api-audit-explorer/internal/audit"
	"api-audit-explorer/internal/bbsaved"
	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/casestore"
	"api-audit-explorer/internal/casestore/storetest"
	"api-audit-explorer/internal/correlate"
	"api-audit-explorer/internal/discover"
	"api-audit-explorer/internal/discover/fake"
	"api-audit-explorer/internal/importer"
	"api-audit-explorer/internal/investigate"
	"api-audit-explorer/internal/remote/registry"
)

// Tests of the Blackbox pages: the add flow, the states, the this-PC actions, the
// host reading with the gap rule (A35) and the promise that no read key leaves the
// sealed list. Every place is the in-memory world of blackbox_demo.go, so no share,
// service, port or registry is touched.

const (
	bbKeyA = "ubk-SENTINEL-read-key-aaaa-1111"
	bbKeyB = "ubk-SENTINEL-read-key-bbbb-2222"
)

// bbEnv is a server with the Blackbox pages over a real sealed list and a fake world.
type bbEnv struct {
	t     *testing.T
	e     *caseEnv
	bbs   *bbsaved.Store
	path  string
	world *simWorld
	pc    *simPC

	mu   sync.Mutex
	nowT time.Time
}

func (b *bbEnv) now() time.Time {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.nowT
}

func (b *bbEnv) setNow(t time.Time) {
	b.mu.Lock()
	b.nowT = t
	b.mu.Unlock()
}

func jb(v any) string {
	raw, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(raw)
}

// newBBEnv builds the server. mod can change the deps (drop the helper, say).
func newBBEnv(t *testing.T, mod func(*BlackboxDeps)) *bbEnv { return newBBEnvWith(t, mod) }

// newBBEnvWith is newBBEnv with more server options (a saved-SQL list, for example).
func newBBEnvWith(t *testing.T, mod func(*BlackboxDeps), opts ...Option) *bbEnv {
	t.Helper()
	b := &bbEnv{t: t, nowT: invT0.Add(3*time.Hour + 10*time.Second), world: newSimWorld()}
	b.path = filepath.Join(t.TempDir(), "cfg", "blackboxes.dat")
	store, err := bbsaved.New(b.path, storetest.RandomProtector())
	if err != nil {
		t.Fatal(err)
	}
	store.SetClock(b.now)
	b.bbs = store
	b.pc = newSimPC(b.world, b.now())
	deps := BlackboxDeps{
		Store: store, ThisPC: b.pc, Scan: b.pc.Scan, Program: bytesProgram("MZ test recorder program"),
		Open: b.world.Open, Now: b.now,
	}
	if mod != nil {
		mod(&deps)
	}
	repo := &fakeRepository{requestPages: []audit.Page{okPage(invRows())}}
	b.e = tagEnv(t, casestore.NewMemory(), repo, append([]Option{WithBlackbox(deps)}, opts...)...)
	return b
}

// busyCPU is 95 percent from 10:20 to 11:00 and 25 otherwise.
func busyCPU(t time.Time) float64 {
	if !t.Before(invT0.Add(80*time.Minute)) && t.Before(invT0.Add(120*time.Minute)) {
		return 95
	}
	return 25
}

// bbRec builds a recording from 08:30 to 12:00 on the test day.
func bbRec(name string, mod func(*simRec)) *simBB {
	r := simRec{
		Name: name, Start: invT0.Add(-30 * time.Minute), End: invT0.Add(3 * time.Hour),
		Now: invT0.Add(3*time.Hour + 10*time.Second), CPU: busyCPU, Busy: "w3wp",
	}
	if mod != nil {
		mod(&r)
	}
	return r.build()
}

func (b *bbEnv) post(path, body string) *httptest.ResponseRecorder {
	return b.e.json(http.MethodPost, path, b.localFolders(path, body))
}

// localFolders puts a local temp folder and log folder at the front of a settings body off Windows, where
// the default Windows drive paths are not full paths; a "folder" or "logPaths" the test sends comes later and wins.
func (b *bbEnv) localFolders(path, body string) string {
	switch path {
	case "/api/blackbox/this-pc/install", "/api/blackbox/pack", "/api/blackbox/this-pc/apply", "/api/blackbox/validate":
	default:
		return body
	}
	trimmed := strings.TrimSpace(body)
	if runtime.GOOS == "windows" || !strings.HasPrefix(trimmed, "{") {
		return body
	}
	dir := b.t.TempDir()
	front := strings.TrimSuffix(jb(map[string]any{"folder": filepath.Join(dir, "bb"), "logPaths": []string{filepath.Join(dir, "logs")}}), "}")
	if rest := strings.TrimSpace(trimmed[1:]); rest != "}" {
		front += ","
	}
	return front + trimmed[1:]
}

func (b *bbEnv) list() bbListAnswer {
	b.t.Helper()
	res := b.e.get("/api/blackbox")
	if res.Code != http.StatusOK {
		b.t.Fatalf("list = %d %s", res.Code, res.Body)
	}
	var out bbListAnswer
	decodeBody(b.t, res, &out)
	return out
}

func (b *bbEnv) add(location, key string) *httptest.ResponseRecorder {
	return b.post("/api/blackbox", jb(map[string]string{"location": location, "key": key}))
}

func (b *bbEnv) mustAdd(location, key string) bbItem {
	b.t.Helper()
	res := b.add(location, key)
	if res.Code != http.StatusCreated {
		b.t.Fatalf("add %s = %d %s", location, res.Code, res.Body)
	}
	var it bbItem
	decodeBody(b.t, res, &it)
	return it
}

func bbFail(t *testing.T, res *httptest.ResponseRecorder, code int, reason string) bbFailure {
	t.Helper()
	var f bbFailure
	decodeBody(t, res, &f)
	if res.Code != code || f.Reason != reason {
		t.Fatalf("got %d reason %q (%s), want %d %q", res.Code, f.Reason, res.Body, code, reason)
	}
	return f
}

const share = `\\web-b\UnravisBlackbox`

func (b *bbEnv) hostReading(id, incStart, incEnd string) *httptest.ResponseRecorder {
	return b.post("/api/blackbox/"+id+"/host-reading", `{"incident":{"start":"`+incStart+`","end":"`+incEnd+`"},"reference":{"start":"2026-10-20T09:00:00Z","end":"2026-10-20T10:00:00Z"}}`)
}

func (b *bbEnv) hostAnswer(id, incStart, incEnd string) bbHostAnswer {
	b.t.Helper()
	res := b.hostReading(id, incStart, incEnd)
	if res.Code != http.StatusOK {
		b.t.Fatalf("host-reading = %d %s", res.Code, res.Body)
	}
	var a bbHostAnswer
	decodeBody(b.t, res, &a)
	return a
}

/* ------------------------------------------------------------ the list */

func TestBlackboxListAddAndCheck(t *testing.T) {
	b := newBBEnv(t, nil)
	if l := b.list(); len(l.Items) != 0 || !l.CanPack || !l.ThisPC.Available || l.ThisPC.Installed {
		t.Fatalf("empty list = %+v", l)
	}
	b.world.put(share, bbRec("web-b", nil))
	it := b.mustAdd(share, "")
	if it.Name != "web-b" || it.Kind != blackbox.LocShare || it.HasKey || !strings.HasPrefix(it.ID, "bb-") {
		t.Fatalf("added = %+v", it.Entry)
	}
	if it.State.State != blackbox.SRunning || it.State.Label != "Running" || it.Facts == nil || it.Facts.Samples == 0 || it.Facts.Host != "WEB-B" {
		t.Fatalf("state = %+v facts = %+v", it.State, it.Facts)
	}
	l := b.list()
	if len(l.Items) != 1 || l.Items[0].ID != it.ID || l.Items[0].State.State != blackbox.SRunning {
		t.Fatalf("list = %+v", l.Items)
	}
	// Check re-reads one entry.
	res := b.post("/api/blackbox/"+it.ID+"/check", "")
	if res.Code != http.StatusOK {
		t.Fatalf("check = %d %s", res.Code, res.Body)
	}
	bbFail(t, b.post("/api/blackbox/bb-000000000000000000000099/check", ""), http.StatusNotFound, "not-listed")
	// Trying without saving.
	res = b.post("/api/blackbox/test", jb(map[string]string{"location": share}))
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"ok":true`) {
		t.Fatalf("test = %d %s", res.Code, res.Body)
	}
	if got := len(b.list().Items); got != 1 {
		t.Fatalf("a test saved an entry: %d", got)
	}
}

func TestBlackboxAddByURLKeepsTheKeySealed(t *testing.T) {
	b := newBBEnv(t, nil)
	b.world.put("http://web-c:7788", bbRec("web-c", func(r *simRec) { r.Key = bbKeyA }))
	res := b.add("web-c:7788", bbKeyA)
	if res.Code != http.StatusCreated {
		t.Fatalf("add = %d %s", res.Code, res.Body)
	}
	var it bbItem
	decodeBody(t, res, &it)
	if !it.HasKey || it.Location != "http://web-c:7788" || it.Kind != blackbox.LocURL {
		t.Fatalf("added = %+v", it.Entry)
	}
	// The answer, the list and the sealed file never carry the key; the store does.
	for what, body := range map[string]string{"add": res.Body.String(), "list": b.e.get("/api/blackbox").Body.String(), "check": b.post("/api/blackbox/"+it.ID+"/check", "").Body.String()} {
		if strings.Contains(body, "SENTINEL") {
			t.Fatalf("%s answer carries the key: %s", what, body)
		}
	}
	raw, err := os.ReadFile(b.path)
	if err != nil || bytes.Contains(raw, []byte(bbKeyA)) || bytes.Contains(raw, []byte("SENTINEL")) {
		t.Fatalf("the sealed file holds the key in the clear (%v)", err)
	}
	if k, err := b.bbs.Key(it.ID); err != nil || k != bbKeyA {
		t.Fatalf("key = %q %v", k, err)
	}
	// An address that is not in the list yet needs a key.
	b.world.put("http://web-d:7788", bbRec("web-d", func(r *simRec) { r.Key = bbKeyA }))
	bbFail(t, b.add("web-d:7788", ""), http.StatusUnprocessableEntity, "key")
}

func TestBlackboxBadLocations(t *testing.T) {
	b := newBBEnv(t, nil)
	for _, loc := range []string{"", "ftp://web-b/x", "   ", "http://user:pw@web-b:7788"} {
		res := b.add(loc, bbKeyA)
		if res.Code != http.StatusUnprocessableEntity {
			t.Fatalf("%q = %d %s", loc, res.Code, res.Body)
		}
	}
	if got := len(b.list().Items); got != 0 {
		t.Fatalf("a bad place was saved: %d", got)
	}
	// A place that is not there: nothing saved, the reason is Not found.
	f := bbFail(t, b.add(`D:\Nowhere`, ""), http.StatusUnprocessableEntity, "not-found")
	if f.Next == "" || f.State == nil || f.State.State != blackbox.SNotFound {
		t.Fatalf("failure = %+v", f)
	}
	// An address that does not answer.
	f = bbFail(t, b.add("web-z:7788", bbKeyA), http.StatusUnprocessableEntity, "timeout")
	if f.Next == "" || f.State == nil || f.State.State != blackbox.SUnreachable {
		t.Fatalf("failure = %+v", f)
	}
	if got := len(b.list().Items); got != 0 {
		t.Fatalf("a failed add saved an entry: %d", got)
	}
}

// Clumsy-user case 1: the same Blackbox added twice, written two ways.
func TestBlackboxTheSameOneAddedTwiceIsOneEntry(t *testing.T) {
	b := newBBEnv(t, nil)
	b.world.put(share, bbRec("web-b", nil))
	first := b.mustAdd(share, "")
	for _, again := range []string{share, `//WEB-B/unravisblackbox/`} {
		f := bbFail(t, b.add(again, ""), http.StatusConflict, "duplicate")
		if f.Existing == nil || f.Existing.ID != first.ID {
			t.Fatalf("existing = %+v", f.Existing)
		}
	}
	// The same recorder reached by its address is the same Blackbox.
	b.world.put("http://web-b:7788", bbRec("web-b", func(r *simRec) { r.Key = bbKeyA }))
	f := bbFail(t, b.add("web-b:7788", bbKeyA), http.StatusConflict, "duplicate")
	if f.Existing == nil || f.Existing.ID != first.ID {
		t.Fatalf("existing = %+v", f.Existing)
	}
	if k, _ := b.bbs.Key(first.ID); k != "" {
		t.Fatal("a refused duplicate left its key behind")
	}
	if got := len(b.list().Items); got != 1 {
		t.Fatalf("%d entries", got)
	}
}

// Clumsy-user case 3: an address with the wrong read key.
func TestBlackboxWrongKeyIsRefusedAndNothingIsSaved(t *testing.T) {
	b := newBBEnv(t, nil)
	b.world.put("http://web-c:7788", bbRec("web-c", func(r *simRec) { r.Key = bbKeyA }))
	f := bbFail(t, b.add("web-c:7788", bbKeyB), http.StatusUnprocessableEntity, "key")
	if !strings.Contains(f.Next, "read key") || strings.Contains(f.Error+f.Next, "SENTINEL") {
		t.Fatalf("failure = %+v", f)
	}
	if got := len(b.list().Items); got != 0 {
		t.Fatalf("%d entries", got)
	}
	// Changing the key of a saved entry: a wrong one never replaces a good one.
	it := b.mustAdd("web-c:7788", bbKeyA)
	b.world.get("http://web-c:7788").key = bbKeyB // the server's key was changed
	if got := b.list().Items[0].State; got.State != blackbox.SUnreachable || got.Reason != "key" {
		t.Fatalf("state = %+v", got)
	}
	bbFail(t, b.e.json(http.MethodPut, "/api/blackbox/"+it.ID+"/key", jb(map[string]string{"key": "ubk-wrong"})), http.StatusUnprocessableEntity, "key")
	if k, _ := b.bbs.Key(it.ID); k != bbKeyA {
		t.Fatalf("a wrong key replaced the old one: %q", k)
	}
	res := b.e.json(http.MethodPut, "/api/blackbox/"+it.ID+"/key", jb(map[string]string{"key": bbKeyB}))
	if res.Code != http.StatusOK || strings.Contains(res.Body.String(), "SENTINEL") {
		t.Fatalf("put key = %d %s", res.Code, res.Body)
	}
	if k, _ := b.bbs.Key(it.ID); k != bbKeyB {
		t.Fatalf("key = %q", k)
	}
	if got := b.list().Items[0].State.State; got != blackbox.SRunning {
		t.Fatalf("state = %s", got)
	}
	// A share has no key to set.
	b.world.put(share, bbRec("web-b", nil))
	sh := b.mustAdd(share, "")
	bbFail(t, b.e.json(http.MethodPut, "/api/blackbox/"+sh.ID+"/key", jb(map[string]string{"key": "x"})), http.StatusUnprocessableEntity, "invalid")
}

func TestBlackboxRemoveFromTheListLeavesTheBlackbox(t *testing.T) {
	b := newBBEnv(t, nil)
	b.world.put(share, bbRec("web-b", nil))
	it := b.mustAdd(share, "")
	res := b.e.json(http.MethodDelete, "/api/blackbox/"+it.ID, "")
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), "not touched") {
		t.Fatalf("delete = %d %s", res.Code, res.Body)
	}
	if b.world.get(share) == nil {
		t.Fatal("the Blackbox itself was touched")
	}
	bbFail(t, b.e.json(http.MethodDelete, "/api/blackbox/"+it.ID, ""), http.StatusNotFound, "not-listed")
	if res := b.e.json(http.MethodDelete, "/api/blackbox/not-an-id", ""); res.Code != http.StatusNotFound {
		t.Fatalf("a bad id = %d", res.Code)
	}
}

/* -------------------------------------------------------------- states */

func TestSavedPulledBlackboxUsesSnapshotState(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("blackbox.ParseLocation only accepts Windows folder paths")
	}
	dir := t.TempDir()
	root := filepath.Join(dir, "pulled")
	reg, err := registry.New(filepath.Join(dir, "servers.dat"), storetest.RandomProtector())
	if err != nil {
		t.Fatal(err)
	}
	b := newBBEnvWith(t, nil, WithServers(ServersDeps{Reg: reg, Svc: &fakeSrvSvc{}, StagingRoot: root, AuditPath: filepath.Join(dir, "servers-audit.jsonl")}))
	b.setNow(invT0.Add(8 * time.Hour))
	for _, tc := range []struct {
		name, directory string
		state           blackbox.PageState
		label           string
	}{
		{"web-1 / app (pulled 28 Nov 15:20)", filepath.Join(dir, "PULLED", "web-1", "job-1"), blackbox.SStopped, "Pulled copy"},
		{"nearby", filepath.Join(dir, "pulled-other", "job-1"), blackbox.SRunningLate, "Running late"},
		{"missing", filepath.Join(root, "job-missing"), blackbox.SNotFound, "Not found"},
		{"incomplete", filepath.Join(root, "job-incomplete"), blackbox.SIncomplete, "Incomplete"},
	} {
		loc, err := blackbox.ParseLocation(tc.directory)
		if err != nil {
			t.Fatal(err)
		}
		if tc.state != blackbox.SNotFound {
			b.world.put(tc.directory, bbRec(tc.name, func(r *simRec) {
				if tc.state == blackbox.SIncomplete {
					r.DropBefore = 5 * time.Minute
				}
			}))
		}
		entry, err := b.bbs.Add(bbsaved.AddInput{Name: tc.name, Location: loc})
		if err != nil {
			t.Fatal(err)
		}
		res := b.post("/api/blackbox/"+entry.ID+"/check", "")
		var it bbItem
		decodeBody(t, res, &it)
		if it.Name != tc.name || it.State.State != tc.state || it.State.Label != tc.label {
			t.Errorf("%s: %+v", tc.name, it)
		}
		if tc.state == blackbox.SStopped {
			if !strings.Contains(it.State.Detail, "Pulled copy, last sample ") {
				t.Errorf("snapshot detail: %q", it.State.Detail)
			}
			a := b.hostAnswer(entry.ID, "2026-10-20T10:00:00Z", "2026-10-20T11:30:00Z")
			if a.State != it.State {
				t.Errorf("host reading state = %+v, want %+v", a.State, it.State)
			}
		}
	}
}

func TestBlackboxEveryStateAppearsOnTheDemoList(t *testing.T) {
	now := time.Date(2026, 10, 20, 9, 0, 0, 0, time.UTC)
	h := New(&fakeRepository{}, testAssets(), testToken, false, WithBlackboxDemo(now))
	res := request(h, http.MethodGet, "/api/blackbox", "", true)
	if res.Code != http.StatusOK {
		t.Fatalf("list = %d %s", res.Code, res.Body)
	}
	var l bbListAnswer
	decodeBody(t, res, &l)
	got := map[string]string{}
	for _, it := range l.Items {
		got[it.Name] = string(it.State.State)
	}
	want := map[string]string{
		"web-a": "running", "web-b": "running-late", "web-old": "stopped", "web-c": "disk-low", "web-d": "clock-differs",
		"web-e": "unreachable", "web-f": "incomplete", "old-box": "not-found", "web-g": "not-placed",
	}
	for n, s := range want {
		if got[n] != s {
			t.Errorf("%s = %q, want %q (all: %v)", n, got[n], s, got)
		}
	}
	if !l.ThisPC.Installed || !l.ThisPC.Listed {
		t.Fatalf("this PC = %+v", l.ThisPC)
	}
	// Not placed: the this-PC Blackbox is removed from the service but still listed.
	h2 := New(&fakeRepository{}, testAssets(), testToken, false, WithBlackboxDemo(now))
	if r := request(h2, http.MethodPost, "/api/blackbox/this-pc/remove", `{}`, true); r.Code != http.StatusOK {
		t.Fatalf("remove = %d %s", r.Code, r.Body)
	}
	var after bbListAnswer
	decodeBody(t, request(h2, http.MethodGet, "/api/blackbox", "", true), &after)
	if after.ThisPC.Installed {
		t.Fatalf("this PC = %+v", after.ThisPC)
	}
	for _, it := range after.Items {
		if it.Name == "web-a" {
			t.Fatalf("the removed Blackbox is still listed: %+v", it)
		}
	}
}

// Clumsy-user case 2: a share that drops part way through a read.
func TestBlackboxAShareThatDropsMidReadIsIncompleteAndKeepsWhatWasRead(t *testing.T) {
	b := newBBEnv(t, nil)
	b.setNow(invT0.Add(3*time.Hour + 20*time.Minute + 10*time.Second))
	b.world.put(`\\web-f\Blackbox`, bbRec("web-f", func(r *simRec) {
		r.End = invT0.Add(3*time.Hour + 20*time.Minute)
		r.DropBefore = 5 * time.Minute
	}))
	it := b.mustAdd(`\\web-f\Blackbox`, "")
	if it.State.State != blackbox.SIncomplete {
		t.Fatalf("state = %+v", it.State)
	}
	a := b.hostAnswer(it.ID, "2026-10-20T11:30:00Z", "2026-10-20T12:20:00Z")
	if len(a.Read.Dropped) != 1 || a.Read.Samples == 0 {
		t.Fatalf("read = %+v", a.Read)
	}
	if a.State.State != blackbox.SIncomplete {
		t.Fatalf("state = %+v", a.State)
	}
	// The tail the share did not give is a long gap: it cannot be tested.
	var tail *investigate.Span
	for i := range a.Gaps {
		if a.Gaps[i].Window == "incident" && a.Gaps[i].Kind == "long" {
			tail = &a.Gaps[i]
		}
	}
	if tail == nil || tail.Minutes < 4 || len(a.Step.UntestedSpans) == 0 {
		t.Fatalf("gaps = %+v untested = %+v", a.Gaps, a.Step.UntestedSpans)
	}
	if a.Step.Readiness == investigate.Ready {
		t.Fatalf("a read that dropped is Ready: %+v", a.Step)
	}
	// A share that is gone altogether while the page is open reads Unreachable-free
	// failure: the list says Not found, nothing is invented.
	b.world.drop(`\\web-f\Blackbox`)
	if got := b.list().Items[0].State.State; got != blackbox.SNotFound {
		t.Fatalf("after the share went away: %s", got)
	}
	bbFail(t, b.hostReading(it.ID, "2026-10-20T11:30:00Z", "2026-10-20T12:20:00Z"), http.StatusUnprocessableEntity, "not-found")
}

/* ---------------------------------------------------------- gap rule */

// Clumsy-user case 4: a 3-minute gap cannot be tested (A35); a short one warns.
func TestBlackboxAThreeMinuteGapCannotBeTested(t *testing.T) {
	b := newBBEnv(t, nil)
	skip := [][2]time.Time{{invT0.Add(100 * time.Minute), invT0.Add(103 * time.Minute)}}
	b.world.put(share, bbRec("web-b", func(r *simRec) { r.Skip = skip }))
	it := b.mustAdd(share, "")
	a := b.hostAnswer(it.ID, "2026-10-20T10:00:00Z", "2026-10-20T11:30:00Z")
	if len(a.Gaps) != 1 || a.Gaps[0].Kind != "long" || a.Gaps[0].Window != "incident" || a.Gaps[0].Minutes < 3 {
		t.Fatalf("gaps = %+v", a.Gaps)
	}
	if len(a.Step.UntestedSpans) != 1 || a.Step.UntestedSpans[0].Kind != "long" {
		t.Fatalf("untested = %+v", a.Step.UntestedSpans)
	}
	if a.Step.Readiness == investigate.Ready || !strings.Contains(strings.Join(a.Step.Reasons, " "), "long gap") {
		t.Fatalf("step = %+v", a.Step)
	}
	// The busy stretch is still found from the minutes that exist, and the missing
	// minutes are not counted as zero.
	if a.Onset == nil || a.TopProcess != "w3wp" {
		t.Fatalf("onset %v top %q note %q", a.Onset, a.TopProcess, a.Note)
	}
}

func TestBlackboxAShortGapOnlyWarns(t *testing.T) {
	b := newBBEnv(t, nil)
	skip := [][2]time.Time{{invT0.Add(110 * time.Minute), invT0.Add(111 * time.Minute)}}
	b.world.put(share, bbRec("web-b", func(r *simRec) { r.Skip = skip }))
	it := b.mustAdd(share, "")
	a := b.hostAnswer(it.ID, "2026-10-20T10:00:00Z", "2026-10-20T11:30:00Z")
	if len(a.Gaps) != 1 || a.Gaps[0].Kind != "short" {
		t.Fatalf("gaps = %+v", a.Gaps)
	}
	if len(a.Step.UntestedSpans) != 0 {
		t.Fatalf("a short gap made minutes untestable: %+v", a.Step.UntestedSpans)
	}
	if a.Step.Readiness == investigate.Ready || !strings.Contains(strings.Join(a.Step.Reasons, " "), "short gap") {
		t.Fatalf("step = %+v", a.Step)
	}
}

func TestBlackboxANoGapReadsWholeAndTheBusyStretchIsFound(t *testing.T) {
	b := newBBEnv(t, nil)
	b.world.put(share, bbRec("web-b", nil))
	it := b.mustAdd(share, "")
	a := b.hostAnswer(it.ID, "2026-10-20T10:00:00Z", "2026-10-20T11:30:00Z")
	if len(a.Gaps) != 0 || len(a.Step.UntestedSpans) != 0 {
		t.Fatalf("gaps = %+v", a.Gaps)
	}
	if a.H1 != investigate.Yes || a.TopProcess != "w3wp" || a.Onset == nil || a.Covered < 80 {
		t.Fatalf("answer = %+v", a)
	}
	if got := a.Onset.UTC(); got.Before(invT0.Add(80*time.Minute)) || got.After(invT0.Add(86*time.Minute)) {
		t.Fatalf("onset = %v", got)
	}
	// Bad windows.
	for _, body := range []string{
		`{"incident":{"start":"2026-10-20T11:30:00Z","end":"2026-10-20T10:00:00Z"},"reference":{"start":"2026-10-20T09:00:00Z","end":"2026-10-20T10:00:00Z"}}`,
		`{"incident":{"start":"2026-10-01T00:00:00Z","end":"2026-10-20T10:00:00Z"},"reference":{"start":"2026-10-20T09:00:00Z","end":"2026-10-20T10:00:00Z"}}`,
		`{}`,
	} {
		if res := b.post("/api/blackbox/"+it.ID+"/host-reading", body); res.Code != http.StatusBadRequest {
			t.Fatalf("%s = %d", body, res.Code)
		}
	}
}

/* ---------------------------------------------------- the case hook */

func (b *bbEnv) caseWith(labels ...string) string {
	b.t.Helper()
	id := b.e.newCase("host")
	for _, l := range labels {
		res := b.post("/api/cases/"+id+"/sources", jb(map[string]string{"kind": "blackbox", "label": l}))
		if res.Code != http.StatusCreated {
			b.t.Fatalf("tag %s = %d %s", l, res.Code, res.Body)
		}
	}
	return id
}

func (b *bbEnv) investigate(id string) investigationAnswer {
	b.t.Helper()
	res := b.post("/api/cases/"+id+"/investigation", invPost(`,"releasesEntered":true`))
	if res.Code != http.StatusOK {
		b.t.Fatalf("investigation = %d %s", res.Code, res.Body)
	}
	var out investigationAnswer
	decodeBody(b.t, res, &out)
	return out
}

func warned(a investigationAnswer, part string) bool {
	for _, w := range a.Read.Warnings {
		if strings.Contains(w, part) {
			return true
		}
	}
	return false
}

func TestBlackboxCaseUsesTheListedBlackboxForStep9(t *testing.T) {
	b := newBBEnv(t, nil)
	skip := [][2]time.Time{{invT0.Add(100 * time.Minute), invT0.Add(103 * time.Minute)}}
	b.world.put(share, bbRec("web-b", func(r *simRec) { r.Skip = skip }))
	b.mustAdd(share, "")
	id := b.caseWith("web-b")
	a := b.investigate(id)
	if len(a.Result.Steps) != investigate.StepCount {
		t.Fatalf("steps = %d", len(a.Result.Steps))
	}
	st := a.Result.Steps[9]
	if len(st.UntestedSpans) != 1 || st.Readiness == investigate.Ready {
		t.Fatalf("Step 9 = %+v", st)
	}
	if len(a.Read.Warnings) != 0 {
		t.Fatalf("warnings = %v", a.Read.Warnings)
	}
	// A case with no Blackbox leaves Step 9 as it was: no spans, nothing read.
	plain := b.investigate(b.e.newCase("plain"))
	if len(plain.Result.Steps[9].UntestedSpans) != 0 || len(plain.Read.Warnings) != 0 {
		t.Fatalf("plain Step 9 = %+v %v", plain.Result.Steps[9], plain.Read.Warnings)
	}
}

func TestBlackboxCaseWarnings(t *testing.T) {
	b := newBBEnv(t, nil)
	b.world.put(share, bbRec("web-b", nil))
	b.world.put(`\\web-g\Bb`, bbRec("web-g", nil))
	b.mustAdd(share, "")
	b.mustAdd(`\\web-g\Bb`, "")

	// Two Blackboxes: the first is read and the page says so.
	if a := b.investigate(b.caseWith("web-b", "web-g")); !warned(a, "2 Blackboxes") {
		t.Fatalf("warnings = %v", a.Read.Warnings)
	}
	// A Blackbox that is not in the list.
	if a := b.investigate(b.caseWith("nowhere")); !warned(a, "no longer in the Blackbox list") || a.Result.Steps[9].Readiness == investigate.Ready {
		t.Fatalf("warnings = %v step = %+v", a.Read.Warnings, a.Result.Steps[9])
	}
	// A Blackbox in the list that cannot be read now.
	b.world.drop(share)
	if a := b.investigate(b.caseWith("web-b")); !warned(a, "could not be read") || len(a.Result.Steps[9].UntestedSpans) != 0 {
		t.Fatalf("warnings = %v step = %+v", a.Read.Warnings, a.Result.Steps[9])
	}
	// A tag that looks like a credential is refused before it can be saved.
	id := b.e.newCase("cred")
	if res := b.post("/api/cases/"+id+"/sources", `{"kind":"blackbox","label":"http://a:b@web-b:7788 password=x"}`); res.Code == http.StatusCreated {
		t.Fatalf("a credential-like label was saved: %s", res.Body)
	}
}

// Clumsy-user case 5: removed from this PC while a case reads it.
func TestBlackboxRemovedFromThisPCWhileACaseReadsIt(t *testing.T) {
	b := newBBEnv(t, nil)
	res := b.post("/api/blackbox/this-pc/install", `{"name":"web-a"}`)
	if res.Code != http.StatusCreated {
		t.Fatalf("install = %d %s", res.Code, res.Body)
	}
	id := b.caseWith("web-a")
	if a := b.investigate(id); len(a.Read.Warnings) != 0 {
		t.Fatalf("before: %v", a.Read.Warnings)
	}
	// The service goes away behind the list's back: the entry stays and says so.
	if _, err := b.pc.Remove(context.Background(), "web-a", false, ""); err != nil {
		t.Fatal(err)
	}
	l := b.list()
	if len(l.Items) != 1 || l.Items[0].State.State != blackbox.SNotPlaced || l.ThisPC.Installed {
		t.Fatalf("list = %+v this PC = %+v", l.Items, l.ThisPC)
	}
	a := b.investigate(id)
	if !warned(a, "could not be read") || a.Result.Steps[9].Readiness == investigate.Ready {
		t.Fatalf("warnings = %v step = %+v", a.Read.Warnings, a.Result.Steps[9])
	}
	// Now remove the entry too: the case says the Blackbox is no longer in the list.
	if res := b.e.json(http.MethodDelete, "/api/blackbox/"+l.Items[0].ID, ""); res.Code != http.StatusOK {
		t.Fatalf("delete = %d", res.Code)
	}
	if a := b.investigate(id); !warned(a, "no longer in the Blackbox list") {
		t.Fatalf("warnings = %v", a.Read.Warnings)
	}
	// The case itself is intact.
	if res := b.e.get("/api/cases/" + id); res.Code != http.StatusOK {
		t.Fatalf("case = %d", res.Code)
	}
}

/* ------------------------------------------------------------ this PC */

func TestBlackboxInstallSealsTheKeyAndNeverReturnsIt(t *testing.T) {
	b := newBBEnv(t, nil)
	res := b.post("/api/blackbox/this-pc/install", `{"name":"web-a","port":7790}`)
	if res.Code != http.StatusCreated {
		t.Fatalf("install = %d %s", res.Code, res.Body)
	}
	if strings.Contains(res.Body.String(), "ubk-") {
		t.Fatalf("the install answer carries the key: %s", res.Body)
	}
	var out struct {
		Installed bool   `json:"installed"`
		Name      string `json:"name"`
		Port      int    `json:"port"`
		Entry     bbItem `json:"entry"`
	}
	decodeBody(t, res, &out)
	if !out.Installed || out.Name != "web-a" || out.Port != 7790 || !out.Entry.ThisPC || !out.Entry.HasKey || out.Entry.Location != "http://127.0.0.1:7790" {
		t.Fatalf("install = %+v", out)
	}
	k, err := b.bbs.Key(out.Entry.ID)
	if err != nil || !strings.HasPrefix(k, "ubk-demo-") {
		t.Fatalf("sealed key = %q %v", k, err)
	}
	if raw, _ := os.ReadFile(b.path); bytes.Contains(raw, []byte(k)) {
		t.Fatal("the sealed file holds the key in the clear")
	}
	// The list reads it with the sealed key.
	l := b.list()
	if len(l.Items) != 1 || l.Items[0].State.State != blackbox.SRunning || !l.ThisPC.Installed || !l.ThisPC.Listed || l.ThisPC.ListID != out.Entry.ID {
		t.Fatalf("list = %+v %+v", l.Items, l.ThisPC)
	}
	if strings.Contains(b.e.get("/api/blackbox").Body.String(), "ubk-") {
		t.Fatal("the list carries a key")
	}
	// A second install while one is there is refused with the reason.
	f := bbFail(t, b.post("/api/blackbox/this-pc/install", `{"name":"web-a"}`), http.StatusUnprocessableEntity, string(blackbox.ReasonExists))
	if f.What == "" || f.Next == "" {
		t.Fatalf("failure = %+v", f)
	}
	// An install over an entry added by hand keeps that entry and gives it the key.
	if got := len(b.list().Items); got != 1 {
		t.Fatalf("%d entries", got)
	}
}

func TestBlackboxInstallOverAnEntryAddedByHand(t *testing.T) {
	b := newBBEnv(t, nil)
	b.world.put("http://127.0.0.1:7788", bbRec("web-a", func(r *simRec) { r.Key = "ubk-old-hand-added" }))
	hand := b.mustAdd("http://127.0.0.1:7788", "ubk-old-hand-added")
	if hand.ThisPC {
		t.Fatal("a hand-added entry started as this PC")
	}
	if res := b.post("/api/blackbox/this-pc/install", `{"name":"web-a"}`); res.Code != http.StatusCreated {
		t.Fatalf("install = %d %s", res.Code, res.Body)
	}
	l := b.list()
	if len(l.Items) != 1 || l.Items[0].ID != hand.ID || !l.Items[0].ThisPC {
		t.Fatalf("list = %+v", l.Items)
	}
	if k, _ := b.bbs.Key(hand.ID); !strings.HasPrefix(k, "ubk-demo-") {
		t.Fatalf("the entry kept the old key: %q", k)
	}
}

func TestBlackboxThisPCActions(t *testing.T) {
	b := newBBEnv(t, nil)
	b.post("/api/blackbox/this-pc/install", `{"name":"web-a"}`)
	items := b.list().Items
	if len(items) == 0 {
		t.Fatal("the install left no entry in the list")
	}
	it := items[0]

	if res := b.post("/api/blackbox/this-pc/stop", ""); res.Code != http.StatusOK {
		t.Fatalf("stop = %d %s", res.Code, res.Body)
	}
	if got := b.list().Items[0].State; got.State != blackbox.SStopped || got.Readiness != "Partly ready" {
		t.Fatalf("state after stop = %+v", got)
	}
	if res := b.post("/api/blackbox/this-pc/start", ""); res.Code != http.StatusOK {
		t.Fatalf("start = %d %s", res.Code, res.Body)
	}
	if got := b.list().Items[0].State.State; got != blackbox.SRunning {
		t.Fatalf("state after start = %s", got)
	}
	res := b.post("/api/blackbox/this-pc/apply", `{"name":"web-a","intervalSeconds":30}`)
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"restarted":true`) {
		t.Fatalf("apply = %d %s", res.Code, res.Body)
	}
	bbFail(t, b.post("/api/blackbox/this-pc/apply", `{"name":"web-a","intervalSeconds":7}`), http.StatusUnprocessableEntity, blackbox.ReasonInvalid)
	res = b.post("/api/blackbox/this-pc/snapshot", "")
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"recordings":4`) {
		t.Fatalf("snapshot = %d %s", res.Code, res.Body)
	}
	// BL-AUD-086: the support bundle says where the zip is, how big it is and how many files it holds, nothing from inside it.
	res = b.post("/api/blackbox/this-pc/doctor/bundle", "")
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"path":"D:\\UnravisBlackbox\\snapshots\\WEB-A-bundle-2026-10-20-0900.zip"`) || !strings.Contains(res.Body.String(), `"files":6`) {
		t.Fatalf("bundle = %d %s", res.Code, res.Body)
	}
	// Deleting the recordings needs the name typed.
	f := bbFail(t, b.post("/api/blackbox/this-pc/remove", `{"deleteRecordings":true,"confirmName":"nope"}`), http.StatusUnprocessableEntity, blackbox.ReasonConfirm)
	if f.Next == "" {
		t.Fatalf("failure = %+v", f)
	}
	if !b.pc.installed || len(b.list().Items) != 1 {
		t.Fatal("a refused remove changed something")
	}
	res = b.post("/api/blackbox/this-pc/remove", `{"deleteRecordings":true,"confirmName":"web-a"}`)
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"recordingsDeleted":true`) {
		t.Fatalf("remove = %d %s", res.Code, res.Body)
	}
	if b.pc.installed || len(b.list().Items) != 0 {
		t.Fatal("the Blackbox is still there")
	}
	if _, err := b.bbs.Key(it.ID); !errors.Is(err, bbsaved.ErrNotFound) {
		t.Fatalf("the key outlived the entry: %v", err)
	}
	// Nothing is installed now.
	bbFail(t, b.post("/api/blackbox/this-pc/stop", ""), http.StatusUnprocessableEntity, blackbox.ReasonNotInstall)
	bbFail(t, b.post("/api/blackbox/this-pc/remove", `{}`), http.StatusUnprocessableEntity, blackbox.ReasonNotInstall)
	// Remove keeping the recordings is the default.
	b.post("/api/blackbox/this-pc/install", `{"name":"web-a"}`)
	res = b.post("/api/blackbox/this-pc/remove", `{}`)
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"recordingsDeleted":false`) {
		t.Fatalf("remove = %d %s", res.Code, res.Body)
	}
}

func TestBlackboxThisPCFailureWords(t *testing.T) {
	b := newBBEnv(t, nil)
	cases := []struct {
		err    error
		code   int
		reason string
	}{
		{&blackbox.ThisPCError{Reason: blackbox.ReasonDeclined, Message: "Windows asked for permission and it was declined."}, http.StatusUnprocessableEntity, blackbox.ReasonDeclined},
		{&blackbox.ThisPCError{Reason: string(blackbox.ReasonNoAdmin), Message: "This account is not an administrator."}, http.StatusUnprocessableEntity, string(blackbox.ReasonNoAdmin)},
		{&blackbox.ThisPCError{Reason: string(blackbox.ReasonPortBusy), Message: "Port 7788 is in use."}, http.StatusUnprocessableEntity, string(blackbox.ReasonPortBusy)},
		{errors.New(`C:\secret\path exploded`), http.StatusInternalServerError, "other"},
	}
	for _, c := range cases {
		b.pc.failNext = c.err
		f := bbFail(t, b.post("/api/blackbox/this-pc/install", `{"name":"web-a"}`), c.code, c.reason)
		if f.What == "" || f.Next == "" {
			t.Fatalf("%s: no words: %+v", c.reason, f)
		}
		if strings.Contains(f.Error+f.What+f.Next, "secret") {
			t.Fatalf("an unknown error leaked its text: %+v", f)
		}
		if b.pc.installed || len(b.list().Items) != 0 {
			t.Fatalf("%s: a failed install left something", c.reason)
		}
	}
}

func TestBlackboxThisPCUnmappedReasonSaysItsCause(t *testing.T) {
	b := newBBEnv(t, nil)
	b.pc.failNext = &blackbox.ThisPCError{Reason: "other", Message: "Windows could not start the Blackbox program: file not found."}
	f := bbFail(t, b.post("/api/blackbox/this-pc/install", `{"name":"web-a"}`), http.StatusUnprocessableEntity, "other")
	if f.What != "Windows could not start the Blackbox program: file not found." || f.Next == "" {
		t.Fatalf("the real cause was hidden: %+v", f)
	}
}

func TestBlackboxOnePCChangeAtATime(t *testing.T) {
	b := newBBEnv(t, nil)
	b.post("/api/blackbox/this-pc/install", `{"name":"web-a"}`)
	b.pc.entered = make(chan struct{}, 1)
	b.pc.hold = make(chan struct{})
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() { done <- b.post("/api/blackbox/this-pc/stop", "") }()
	select {
	case <-b.pc.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the first change never started")
	}
	f := bbFail(t, b.post("/api/blackbox/this-pc/start", ""), http.StatusConflict, "busy-here")
	if f.Next == "" {
		t.Fatalf("failure = %+v", f)
	}
	close(b.pc.hold)
	select {
	case res := <-done:
		if res.Code != http.StatusOK {
			t.Fatalf("stop = %d %s", res.Code, res.Body)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the first change never finished")
	}
	for _, c := range b.pc.callLog() {
		if c == "start" {
			t.Fatal("the refused press still reached the helper")
		}
	}
}

func TestBlackboxWithoutAHelperOrWithoutTheHub(t *testing.T) {
	b := newBBEnv(t, func(d *BlackboxDeps) { d.ThisPC = nil; d.Program = nil })
	for _, p := range []string{"install", "start", "stop", "apply", "remove", "snapshot", "update"} {
		bbFail(t, b.post("/api/blackbox/this-pc/"+p, `{"name":"web-a"}`), http.StatusServiceUnavailable, "no-helper")
	}
	if l := b.list(); l.ThisPC.Available || l.CanPack {
		t.Fatalf("list = %+v", l)
	}
	bbFail(t, b.post("/api/blackbox/pack", `{"name":"web-b"}`), http.StatusUnprocessableEntity, blackbox.ReasonNoProgram)

	bare := tagEnv(t, casestore.NewMemory(), &fakeRepository{})
	bbFail(t, bare.get("/api/blackbox"), http.StatusServiceUnavailable, "unavailable")
	bbFail(t, bare.json(http.MethodPost, "/api/blackbox", `{"location":"x"}`), http.StatusServiceUnavailable, "unavailable")
}

func TestBlackboxRoutesRefuseTheWrongMethod(t *testing.T) {
	b := newBBEnv(t, nil)
	for _, c := range [][2]string{
		{http.MethodGet, "/api/blackbox/this-pc/install"}, {http.MethodPut, "/api/blackbox"},
		{http.MethodGet, "/api/blackbox/pack"}, {http.MethodPost, "/api/blackbox/this-pc"},
	} {
		if res := b.e.json(c[0], c[1], ""); res.Code != http.StatusMethodNotAllowed && res.Code != http.StatusNotFound {
			t.Fatalf("%s %s = %d", c[0], c[1], res.Code)
		}
	}
	// No token, no answer.
	if res := request(b.e.h, http.MethodGet, "/api/blackbox", "", false); res.Code == http.StatusOK {
		t.Fatalf("an unauthenticated list answered: %d", res.Code)
	}
}

/* ------------------------------------------------------------- the pack */

func TestBlackboxPackHasNoReadKey(t *testing.T) {
	b := newBBEnv(t, nil)
	res := b.post("/api/blackbox/pack", `{"name":"web-b","port":7791}`)
	if res.Code != http.StatusOK {
		t.Fatalf("pack = %d %s", res.Code, res.Body)
	}
	if ct := res.Header().Get("Content-Type"); ct != "application/zip" {
		t.Fatalf("content type %q", ct)
	}
	if cd := res.Header().Get("Content-Disposition"); !strings.Contains(cd, "unravis-blackbox-web-b.zip") {
		t.Fatalf("disposition %q", cd)
	}
	zr, err := zip.NewReader(bytes.NewReader(res.Body.Bytes()), int64(res.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	var cfg string
	hasProgram := false
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(rc)
		rc.Close()
		if bytes.Contains(data, []byte("ubk-")) || bytes.Contains(bytes.ToLower(data), []byte("readkey\":\"")) {
			t.Fatalf("%s carries a read key", f.Name)
		}
		if strings.HasSuffix(f.Name, "blackbox.json") {
			cfg = string(data)
		}
		if bytes.Contains(data, []byte("MZ test recorder program")) {
			hasProgram = true
		}
	}
	if !hasProgram || !strings.Contains(cfg, `"name": "web-b"`) && !strings.Contains(cfg, `"name":"web-b"`) {
		t.Fatalf("pack contents: program %v config %q", hasProgram, cfg)
	}
	if !strings.Contains(cfg, "7791") {
		t.Fatalf("the settings were not used: %s", cfg)
	}
	// Settings the recorder would refuse are refused here.
	bbFail(t, b.post("/api/blackbox/pack", `{"name":"web-b","intervalSeconds":7}`), http.StatusUnprocessableEntity, blackbox.ReasonInvalid)
	bbFail(t, b.post("/api/blackbox/pack", `{"name":"web b!"}`), http.StatusUnprocessableEntity, blackbox.ReasonInvalid)
	bbFail(t, b.post("/api/blackbox/validate", `{"name":"web-b","keepDays":0}`), http.StatusUnprocessableEntity, blackbox.ReasonInvalid)
	if res := b.post("/api/blackbox/validate", `{"name":"web-b"}`); res.Code != http.StatusOK {
		t.Fatalf("validate = %d %s", res.Code, res.Body)
	} else if strings.Contains(res.Body.String(), "loadWarning") {
		t.Fatalf("plain settings carry a load warning: %s", res.Body)
	}
	// BL-1195: unsaved Heaviest queries outside Deep answers with the warning; inside Deep it does not.
	for profile, want := range map[string]bool{"standard": true, "deep": false} {
		res := b.post("/api/blackbox/validate?only=sqlLoad", `{"sql":{"profile":"`+profile+`","checks":["qhash"]}}`)
		if res.Code != http.StatusOK || strings.Contains(res.Body.String(), "loadWarning") != want {
			t.Fatalf("%s validate = %d %s, warning wanted %v", profile, res.Code, res.Body, want)
		}
	}
}

/* ------------------------------------------ the key never leaves the list */

// A read key must not be in any case file or export: the case carries only the
// Blackbox name as a label.
func TestBlackboxReadKeyIsInNoCaseFileOrExport(t *testing.T) {
	pc := newCFSPC(t, cfsPassA, true)
	world := newSimWorld()
	now := invT0.Add(3*time.Hour + 10*time.Second)
	world.put("http://web-c:7788", bbRec("web-c", func(r *simRec) { r.Key = bbKeyA }))
	bbs, err := bbsaved.New(filepath.Join(t.TempDir(), "blackboxes.dat"), storetest.RandomProtector())
	if err != nil {
		t.Fatal(err)
	}
	sim := newSimPC(world, now)
	pc.h = New(&fakeRepository{requestPages: []audit.Page{okPage(invRows())}}, testAssets(), testToken, false,
		WithCases(pc.store, mustHosts(t, hostsDoc), importer.NewRegistry(toyImporter{name: "toy", score: 90})),
		WithMasterKey(pc.sess),
		WithBlackbox(BlackboxDeps{Store: bbs, ThisPC: sim, Scan: sim.Scan, Open: world.Open, Now: func() time.Time { return now }}),
	)

	res := pc.do(http.MethodPost, "/api/blackbox", jb(map[string]string{"location": "web-c:7788", "key": bbKeyA}))
	if res.Code != http.StatusCreated {
		t.Fatalf("add = %d %s", res.Code, res.Body)
	}
	id := pc.seed("Blackbox case", 6)
	if res := pc.do(http.MethodPost, "/api/cases/"+id+"/sources", `{"kind":"blackbox","label":"web-c"}`); res.Code != http.StatusCreated {
		t.Fatalf("tag = %d %s", res.Code, res.Body)
	}
	inv := pc.do(http.MethodPost, "/api/cases/"+id+"/investigation", invPost(`,"releasesEntered":true`))
	if inv.Code != http.StatusOK {
		t.Fatalf("investigation = %d %s", inv.Code, inv.Body)
	}
	if a := (investigationAnswer{}); true {
		decodeBody(t, inv, &a)
		if len(a.Result.Steps[9].Findings) == 0 && a.Result.Steps[9].Readiness == "" {
			t.Fatalf("Step 9 did not run: %+v", a.Result.Steps[9])
		}
	}

	outputs := map[string]string{
		"investigation": inv.Body.String(),
		"case":          pc.do(http.MethodGet, "/api/cases/"+id, "").Body.String(),
		"sources":       pc.do(http.MethodGet, "/api/cases/"+id+"/sources", "").Body.String(),
		"list":          pc.do(http.MethodGet, "/api/blackbox", "").Body.String(),
		"preview":       pc.do(http.MethodPost, "/api/export/preview", `{"caseId":`+q(id)+`}`).Body.String(),
		"logs":          pc.logs.String(),
	}
	// The tag the store holds is a label and nothing else.
	c, err := pc.store.Open(context.Background(), casestore.CaseID(id))
	if err != nil {
		t.Fatal(err)
	}
	tags, err := c.(casestore.Tagger).Sources(context.Background())
	c.Close()
	if err != nil || len(tags) != 1 || tags[0].Kind != "blackbox" || tags[0].Label != "web-c" {
		t.Fatalf("tags = %+v %v", tags, err)
	}
	outputs["tags"] = jb(tags)

	// The export, and every file in the case folder.
	out := t0Dir(t)
	ex := pc.export(id, out, cfsPassA)
	if ex.Code != http.StatusOK {
		t.Fatalf("export = %d %s", ex.Code, ex.Body)
	}
	outputs["export reply"] = ex.Body.String()
	for _, root := range []string{out, pc.root, pc.dir} {
		_ = filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
			if err != nil || info.IsDir() || info.Size() > 64<<20 {
				return nil
			}
			if data, rerr := os.ReadFile(p); rerr == nil {
				outputs[p] = string(data)
			}
			return nil
		})
	}
	for what, body := range outputs {
		if strings.Contains(body, bbKeyA) || strings.Contains(body, "SENTINEL-read-key") {
			t.Errorf("the read key is in %s", what)
		}
	}
	if k, err := bbs.Key(firstID(t, bbs)); err != nil || k != bbKeyA {
		t.Fatalf("the key is not where it belongs: %q %v", k, err)
	}
}

func firstID(t *testing.T, s BlackboxStore) string {
	t.Helper()
	es, err := s.List()
	if err != nil || len(es) == 0 {
		t.Fatalf("list = %v %v", es, err)
	}
	return es[0].ID
}

func TestBlackboxFailureAnswersNeverCarryTheKeyText(t *testing.T) {
	b := newBBEnv(t, nil)
	b.world.put("http://web-c:7788", bbRec("web-c", func(r *simRec) { r.Key = bbKeyA }))
	for _, key := range []string{bbKeyB, bbKeyA + "x"} {
		res := b.add("web-c:7788", key)
		if strings.Contains(res.Body.String(), "SENTINEL") {
			t.Fatalf("a refusal echoed the key: %s", res.Body)
		}
	}
}

// Clumsy-user extras: a double click on Forget, a key typed for a folder, a key made only of spaces.
func TestBlackboxClumsyRepeatsAreAnswered(t *testing.T) {
	b := newBBEnv(t, nil)
	b.world.put(share, bbRec("web-b", nil))
	it := b.mustAdd(share, "")
	if res := b.e.json(http.MethodDelete, "/api/blackbox/"+it.ID, ""); res.Code != http.StatusOK {
		t.Fatalf("first delete = %d %s", res.Code, res.Body)
	}
	bbFail(t, b.e.json(http.MethodDelete, "/api/blackbox/"+it.ID, ""), http.StatusNotFound, "not-listed")
	// A key for a share is refused and nothing is stored.
	it = b.mustAdd(share, "")
	res := b.e.json(http.MethodPut, "/api/blackbox/"+it.ID+"/key", `{"key":"ubk-not-a-real-key"}`)
	bbFail(t, res, http.StatusUnprocessableEntity, "invalid")
	if strings.Contains(res.Body.String(), "ubk-not-a-real-key") {
		t.Fatalf("the typed key was echoed: %s", res.Body)
	}
	bbFail(t, b.e.json(http.MethodPut, "/api/blackbox/"+it.ID+"/key", `{"key":"   "}`), http.StatusUnprocessableEntity, "invalid")
	// Adding an empty place or only spaces is refused.
	if res := b.add("   ", ""); res.Code < 400 || res.Code >= 500 {
		t.Fatalf("empty place = %d %s", res.Code, res.Body)
	}
}

// F3: the read key of the Blackbox installed on this PC is shown only on a press of
// Show or Copy (A33, wireframe 65). It is never in the list, a check, a failure or the
// sealed file, and a typed-URL entry never gives its key back.
func TestBlackboxRevealKeyOnlyForThisPC(t *testing.T) {
	b := newBBEnv(t, nil)
	res := b.post("/api/blackbox/this-pc/install", `{"name":"web-a"}`)
	if res.Code != http.StatusCreated {
		t.Fatalf("install = %d %s", res.Code, res.Body)
	}
	it := b.list().Items[0]
	sealed, err := b.bbs.Key(it.ID)
	if err != nil || sealed == "" {
		t.Fatalf("sealed key = %q %v", sealed, err)
	}

	got := b.post("/api/blackbox/"+it.ID+"/reveal-key", "")
	if got.Code != http.StatusOK {
		t.Fatalf("reveal = %d %s", got.Code, got.Body)
	}
	var out bbRevealKeyAnswer
	decodeBody(t, got, &out)
	if out.Key != sealed {
		t.Fatalf("revealed %q, want the sealed key", out.Key)
	}
	if cc := got.Header().Get("Cache-Control"); !strings.Contains(cc, "no-store") {
		t.Fatalf("Cache-Control = %q", cc)
	}

	// The key is in no other answer.
	for _, p := range []string{"/api/blackbox", "/api/blackbox/this-pc"} {
		if body := b.e.get(p).Body.String(); strings.Contains(body, sealed) {
			t.Fatalf("%s carries the key", p)
		}
	}
	if raw, _ := os.ReadFile(b.path); bytes.Contains(raw, []byte(sealed)) {
		t.Fatal("the sealed file holds the key in the clear")
	}
	// A second install refusal and a repeat reveal do not leak it into a failure.
	if f := b.post("/api/blackbox/this-pc/install", `{"name":"web-a"}`); strings.Contains(f.Body.String(), sealed) {
		t.Fatalf("a refusal carried the key: %s", f.Body)
	}
}

func TestBlackboxRevealKeyRefusedForTypedEntryAndUnknownId(t *testing.T) {
	b := newBBEnv(t, nil)
	b.world.put("http://web-c:7788", bbRec("web-c", func(r *simRec) { r.Key = bbKeyA }))
	it := b.mustAdd("web-c:7788", bbKeyA)

	res := b.post("/api/blackbox/"+it.ID+"/reveal-key", "")
	bbFail(t, res, http.StatusForbidden, "not-this-pc")
	if strings.Contains(res.Body.String(), "SENTINEL") {
		t.Fatalf("a refusal carried the key: %s", res.Body)
	}
	bbFail(t, b.post("/api/blackbox/bb-nope/reveal-key", ""), http.StatusNotFound, "not-listed")
	// GET is not allowed: the key is never reachable by a link.
	if got := b.e.get("/api/blackbox/" + it.ID + "/reveal-key"); got.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET reveal = %d", got.Code)
	}
}

/* ------------------------------------------------- P9 fix round */

// A garbage Listens on address and a system folder are refused in plain words on
// every route that checks the settings, with no file or field name in the sentence.
func TestBlackboxBadSettingsAreRefusedInPlainWords(t *testing.T) {
	b := newBBEnv(t, nil)
	bodies := map[string]string{
		"bind":   `{"name":"web-b","bind":"not an address !!"}`,
		"folder": `{"name":"web-b","folder":"C:\\Windows\\System32"}`,
	}
	for _, route := range []string{"/api/blackbox/validate", "/api/blackbox/pack", "/api/blackbox/this-pc/apply", "/api/blackbox/this-pc/install"} {
		for label, body := range bodies {
			t.Run(route+" "+label, func(t *testing.T) {
				if label == "folder" && runtime.GOOS != "windows" {
					t.Skip(`C:\Windows\System32 is a Windows path; other systems do not take it as a full path, so it is refused for another reason`)
				}
				f := bbFail(t, b.post(route, body), http.StatusUnprocessableEntity, blackbox.ReasonInvalid)
				if f.What == "" || strings.Contains(f.What, "blackbox.json") || strings.Contains(f.What, `"`) {
					t.Errorf("what = %q", f.What)
				}
			})
		}
	}
	if len(b.list().Items) != 0 {
		t.Fatal("a refused install left an entry")
	}
}

// Clumsy-user finding 11: the same URL again with a wrong key is a duplicate, not a
// refused key, and the saved key stays.
func TestBlackboxDuplicateIsAnsweredBeforeTheKeyIsChecked(t *testing.T) {
	b := newBBEnv(t, nil)
	b.world.put("http://web-c:7788", bbRec("web-c", func(r *simRec) { r.Key = bbKeyA }))
	first := b.mustAdd("web-c:7788", bbKeyA)
	f := bbFail(t, b.add("web-c:7788", bbKeyB), http.StatusConflict, "duplicate")
	if f.Existing == nil || f.Existing.ID != first.ID {
		t.Fatalf("existing = %+v", f.Existing)
	}
	if k, _ := b.bbs.Key(first.ID); k != bbKeyA {
		t.Fatalf("saved key changed: %q", k)
	}
	// Trying without saving still checks the key.
	bbFail(t, b.post("/api/blackbox/test", jb(map[string]string{"location": "web-c:7788", "key": bbKeyB})), http.StatusUnprocessableEntity, "key")
}

// Finding 6: a Blackbox that is Incomplete says how many files were not read, so the
// facts do not read as "no gaps".
func TestBlackboxIncompleteFactsCountTheUnreadFiles(t *testing.T) {
	b := newBBEnv(t, nil)
	b.setNow(invT0.Add(3*time.Hour + 20*time.Minute + 10*time.Second))
	b.world.put(`\\web-f\Blackbox`, bbRec("web-f", func(r *simRec) {
		r.End = invT0.Add(3*time.Hour + 20*time.Minute)
		r.DropBefore = 5 * time.Minute
	}))
	it := b.mustAdd(`\\web-f\Blackbox`, "")
	if it.State.State != blackbox.SIncomplete {
		t.Fatalf("state = %+v", it.State)
	}
	if it.Facts == nil || it.Facts.Unread < 1 {
		t.Fatalf("facts = %+v", it.Facts)
	}
	b.world.put(share, bbRec("web-b", nil))
	if whole := b.mustAdd(share, ""); whole.Facts == nil || whole.Facts.Unread != 0 {
		t.Fatalf("a whole read has unread files: %+v", whole.Facts)
	}
}

func TestHostSamplesDisk(t *testing.T) {
	t0 := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	f := 7.5
	got := correlate.HostSamples([]blackbox.Sample{{T: t0, DiskMs: &f}, {T: t0.Add(time.Minute)}})
	if len(got) != 2 {
		t.Fatalf("len = %d", len(got))
	}
	if got[0].DiskMs == nil || *got[0].DiskMs != 7.5 {
		t.Fatalf("first DiskMs = %v, want 7.5", got[0].DiskMs)
	}
	if got[0].DiskMs == &f {
		t.Fatal("DiskMs must be a copy, not the same pointer")
	}
	if got[1].DiskMs != nil {
		t.Fatal("second DiskMs must be nil")
	}
}

// W-04 / RV-BB-1: a round whose host read was slow has no host reading, so the host lane must see a hole there, not a quiet host.
func TestHostSamplesLeaveOutRoundsWhoseHostReadWasSlow(t *testing.T) {
	t0 := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	cpu := 4.0
	var in []blackbox.Sample
	for i := 0; i < 40; i++ { // 30 s cadence, 20 minutes; minutes 5..14 have no host reading
		s := blackbox.Sample{T: t0.Add(time.Duration(i) * 30 * time.Second), CPU: &cpu}
		if i >= 10 && i < 30 {
			s = blackbox.Sample{T: s.T, Missing: []string{blackbox.MissingHostSlow}}
		}
		in = append(in, s)
	}
	got := correlate.HostSamples(in)
	if len(got) != 20 {
		t.Fatalf("hostSamples kept %d samples, want the 20 that read the host", len(got))
	}
	w := investigate.Window{Start: t0, End: t0.Add(20 * time.Minute)}
	gaps := investigate.HostGaps(investigate.HostInput{IntervalSeconds: 30, Samples: got}, w, "incident", 5)
	if len(gaps) != 1 || gaps[0].Minutes < 9 {
		t.Fatalf("the slow stretch must read as one gap of about 10 minutes, got %+v", gaps)
	}
}

// W-04 / RV-BB-1: the status of a Blackbox reads its newest samples, and when more than half of the newest 20 lost their host
// read the state is a warning inside Running. A recorder whose host read is fine stays plain Ready.
func TestStatusWarnsWhenMostNewSamplesLostTheirHostRead(t *testing.T) {
	start := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	record := func(skip func(i int) bool) bbLook {
		t.Helper()
		last := start
		st, err := blackbox.OpenStore(t.TempDir(), blackbox.StoreOptions{Name: "pc", IntervalSeconds: 15, RunID: "r1", Now: func() time.Time { return last }})
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = st.Close("test-end") }()
		cpu := 5.0
		for i := 0; i < 24; i++ {
			last = start.Add(time.Duration(i) * 15 * time.Second)
			smp := blackbox.Sample{V: 1, Run: "r1", Seq: uint64(i + 1), T: last, CPU: &cpu}
			if skip(i) {
				smp = blackbox.Sample{V: 1, Run: "r1", Seq: uint64(i + 1), T: last, Missing: []string{blackbox.MissingHostSlow}}
			}
			if err := st.Append(smp, ""); err != nil {
				t.Fatal(err)
			}
		}
		loc, err := blackbox.ParseLocation(st.Dir())
		if err != nil && runtime.GOOS != "windows" {
			// ParseLocation takes only Windows drive paths and shares. This test is about the status words, not the parsing,
			// so off Windows the temp folder is named the way ParseLocation names a drive folder on Windows.
			loc, err = blackbox.Location{Kind: blackbox.LocFolder, Path: st.Dir()}, nil
		}
		if err != nil {
			t.Fatal(err)
		}
		hub := newBlackboxHub(BlackboxDeps{Now: func() time.Time { return last.Add(5 * time.Second) }})
		return hub.lookAt(t.Context(), blackbox.NewFolderSource(loc), true)
	}
	slow := record(func(i int) bool { return i >= 8 }) // the newest 16 of 24 lost the host read
	if slow.State.State != blackbox.SRunning || slow.State.Tone != blackbox.ToneWarn || !strings.Contains(slow.State.Detail, blackbox.HostSlowSentence) {
		t.Fatalf("a PC whose host read keeps being skipped must warn: %+v", slow.State)
	}
	fine := record(func(i int) bool { return i == 23 }) // one slow round only
	if fine.State.Tone != blackbox.ToneGood || strings.Contains(fine.State.Detail, blackbox.HostSlowSentence) {
		t.Fatalf("one slow round must not warn: %+v", fine.State)
	}
}

/* ---------------------------------------- wizard targets (BBX-1-10) */

// The route table guard (TestRouteTableCoversEveryRoute) wants a row for every
// route. The targets route belongs to the Blackbox pages, so its row is kept
// here with them.
func init() {
	routeCases = append(routeCases, routeCase{"/api/blackbox/this-pc/targets", "/api/blackbox/this-pc/targets", "GET"})
}

// bbTargetsFake wires a fake detection into the deps, so no real IIS config or
// service list is touched. detected=true claims both sources were read;
// detected=false claims neither was (the per-source codes the real detection
// distinguishes are exercised in TestDetectTargetsIndependentSources).
func bbTargetsFake(pools, services []TargetName, detected bool) func(*BlackboxDeps) {
	return func(d *BlackboxDeps) {
		d.DetectTargets = func() bbTargetsDetection {
			appPools := make([]AppPoolTarget, 0, len(pools))
			for _, p := range pools {
				appPools = append(appPools, AppPoolTarget{Name: p.Name, Running: p.Running, State: p.State})
			}
			det := bbTargetsDetection{AppPools: appPools, Services: services}
			if detected {
				det.AppPoolsState, det.ServicesState = bbSourceDetected, bbSourceDetected
			} else {
				det.AppPoolsState, det.ServicesState = bbSourceUnavailable, bbSourceUnavailable
			}
			return det
		}
	}
}

// bbKnown is a running state that was actually read, for fake targets.
func bbKnown(v bool) *bool { return &v }

func TestBBTargetsShape(t *testing.T) {
	b := newBBEnv(t, bbTargetsFake(
		[]TargetName{{Name: "zeta-pool", State: bbTargetUnknown}, {Name: "alpha-pool", Running: bbKnown(true), State: bbTargetRunning}},
		[]TargetName{{Name: "svc-z", Running: bbKnown(true), State: bbTargetRunning}, {Name: "svc-a", Running: bbKnown(true), State: bbTargetRunning}}, true))
	res := b.e.get("/api/blackbox/this-pc/targets")
	if res.Code != http.StatusOK {
		t.Fatalf("targets = %d %s", res.Code, res.Body)
	}
	var out bbTargetsAnswer
	decodeBody(t, res, &out)
	if !out.Detected || len(out.AppPools) != 2 || len(out.Services) != 2 {
		t.Fatalf("targets = %+v", out)
	}
	if out.AppPools[0].Name != "alpha-pool" || out.AppPools[1].Name != "zeta-pool" ||
		out.Services[0].Name != "svc-a" || out.Services[1].Name != "svc-z" {
		t.Fatalf("names are not sorted: %+v", out)
	}
	// A known running state survives; an unknown one carries no running claim.
	if out.AppPools[1].Running != nil || out.AppPools[1].State != bbTargetUnknown {
		t.Fatalf("unknown pool = %+v", out.AppPools[1])
	}
	if out.AppPools[0].Running == nil || !*out.AppPools[0].Running ||
		out.Services[0].Running == nil || !*out.Services[0].Running {
		t.Fatalf("running state lost: %+v", out)
	}
	// Every entry carries name, the optional running bool and the optional
	// fixed state code (plus sites and sitesMore on appPools), and nothing else.
	var raw struct {
		AppPools []map[string]any `json:"appPools"`
		Services []map[string]any `json:"services"`
	}
	decodeBody(t, res, &raw)
	for i, list := range [][]map[string]any{raw.AppPools, raw.Services} {
		isPool := i == 0
		for _, entry := range list {
			if entry["name"] == nil {
				t.Fatalf("entry without a name: %v", entry)
			}
			for k, v := range entry {
				switch k {
				case "name":
				case "running":
					if _, ok := v.(bool); !ok {
						t.Fatalf("running is not a bool: %v", entry)
					}
				case "state":
					if v != bbTargetRunning && v != bbTargetStopped && v != bbTargetUnknown {
						t.Fatalf("state is not a fixed code: %v", entry)
					}
				case "sites":
					if !isPool {
						t.Fatalf("unexpected entry key %q on service: %v", k, entry)
					}
					if _, ok := v.([]any); !ok {
						t.Fatalf("sites is not a list: %v", entry)
					}
				case "sitesMore":
					if !isPool {
						t.Fatalf("unexpected entry key %q on service: %v", k, entry)
					}
					if _, ok := v.(float64); !ok {
						t.Fatalf("sitesMore is not a number: %v", entry)
					}
				default:
					t.Fatalf("unexpected entry key %q: %v", k, entry)
				}
			}
		}
	}
}

func TestBBTargetsNotDetected(t *testing.T) {
	// Even names handed back with detected=false answer as empty lists: an
	// undetected PC claims nothing.
	b := newBBEnv(t, bbTargetsFake([]TargetName{{Name: "pool"}}, []TargetName{{Name: "svc"}}, false))
	res := b.e.get("/api/blackbox/this-pc/targets")
	if res.Code != http.StatusOK {
		t.Fatalf("undetected targets = %d %s", res.Code, res.Body)
	}
	var out bbTargetsAnswer
	decodeBody(t, res, &out)
	if out.Detected || len(out.AppPools) != 0 || len(out.Services) != 0 {
		t.Fatalf("undetected = %+v", out)
	}
	if out.AppPoolsState != bbSourceUnavailable || out.ServicesState != bbSourceUnavailable {
		t.Fatalf("undetected per-source state = %+v", out)
	}
	if !strings.Contains(res.Body.String(), `"appPools":[]`) || !strings.Contains(res.Body.String(), `"services":[]`) {
		t.Fatalf("empty lists are not []: %s", res.Body)
	}
	// The plain undetected answer (non-Windows, nothing readable) is the same shape.
	b2 := newBBEnv(t, bbTargetsFake(nil, nil, false))
	res2 := b2.e.get("/api/blackbox/this-pc/targets")
	if res2.Code != http.StatusOK || !strings.Contains(res2.Body.String(), `"detected":false`) {
		t.Fatalf("undetected = %d %s", res2.Code, res2.Body)
	}
}

func TestBBTargetsCapsAndDedup(t *testing.T) {
	var pools, services []TargetName
	for i := 0; i < 300; i++ {
		pools = append(pools, TargetName{Name: fmt.Sprintf("pool-%03d", i%260), State: bbTargetUnknown})
		services = append(services, TargetName{Name: fmt.Sprintf("svc-%03d", i%270), Running: bbKnown(true), State: bbTargetRunning})
	}
	b := newBBEnv(t, bbTargetsFake(pools, services, true))
	res := b.e.get("/api/blackbox/this-pc/targets")
	if res.Code != http.StatusOK {
		t.Fatalf("targets = %d %s", res.Code, res.Body)
	}
	var out bbTargetsAnswer
	decodeBody(t, res, &out)
	if len(out.AppPools) != 256 || len(out.Services) != 256 {
		t.Fatalf("caps: pools %d services %d, want 256 each", len(out.AppPools), len(out.Services))
	}
	for _, list := range [][]string{bbPoolNames(out.AppPools), bbNames(out.Services)} {
		seen := map[string]bool{}
		for i, name := range list {
			if seen[name] {
				t.Fatalf("duplicate name %q", name)
			}
			seen[name] = true
			if i > 0 && list[i-1] >= name {
				t.Fatalf("not sorted at %d: %q then %q", i, list[i-1], name)
			}
		}
	}
	if out.AppPools[0].Name != "pool-000" || out.AppPools[255].Name != "pool-255" {
		t.Fatalf("cap kept the wrong end: %s .. %s", out.AppPools[0].Name, out.AppPools[255].Name)
	}
}

func TestBBTargetsAuth(t *testing.T) {
	b := newBBEnv(t, func(d *BlackboxDeps) {
		d.DetectTargets = func() bbTargetsDetection {
			t.Error("detection ran for an unauthenticated request")
			return bbTargetsDetection{AppPoolsState: bbSourceUnavailable, ServicesState: bbSourceUnavailable}
		}
	})
	for _, token := range []string{"", "wrong-token"} {
		req := httptest.NewRequest(http.MethodGet, "/api/blackbox/this-pc/targets", nil)
		req.Host = "127.0.0.1:8765"
		if token != "" {
			req.Header.Set("X-Audit-Token", token)
		}
		res := httptest.NewRecorder()
		b.e.h.ServeHTTP(res, req)
		if res.Code != http.StatusUnauthorized {
			t.Fatalf("token %q = %d, want 401", token, res.Code)
		}
	}
	// GET only: a POST is refused even with the token.
	if res := b.e.json(http.MethodPost, "/api/blackbox/this-pc/targets", ""); res.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST targets = %d, want 405", res.Code)
	}
}

func TestBBTargetsNoText(t *testing.T) {
	b := newBBEnv(t, bbTargetsFake(
		[]TargetName{{Name: "PayrollAPI", State: bbTargetUnknown}},
		[]TargetName{{Name: "W3SVC", Running: bbKnown(true), State: bbTargetRunning}}, true))
	res := b.e.get("/api/blackbox/this-pc/targets")
	if res.Code != http.StatusOK {
		t.Fatalf("targets = %d %s", res.Code, res.Body)
	}
	var doc map[string]any
	decodeBody(t, res, &doc)
	for k, v := range doc {
		switch k {
		case "appPools", "services", "detected":
		case "appPoolsState", "servicesState":
			// The per-source state is a fixed code, never an error text or path.
			if v != bbSourceDetected && v != bbSourceUnavailable && v != bbSourceNotFound {
				t.Fatalf("per-source state %q is not a fixed code: %v", k, v)
			}
		default:
			t.Fatalf("unexpected top-level key %q", k)
		}
	}
	// No key anywhere in the answer may be a path, command line or account field.
	var walk func(v any)
	walk = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			for k, val := range x {
				lk := strings.ToLower(k)
				for _, banned := range []string{"path", "command", "account"} {
					if strings.Contains(lk, banned) {
						t.Fatalf("forbidden key %q in %s", k, res.Body)
					}
				}
				walk(val)
			}
		case []any:
			for _, item := range x {
				walk(item)
			}
		}
	}
	walk(doc)
}

// TestBBTargetsDetectionReusesEntryPoints drives the real detection helpers with
// a fake discover.Env: pools come from applicationHost.config through
// configparse.ParseAppHost, services from Services.List, running only.
func TestBBTargetsDetectionReusesEntryPoints(t *testing.T) {
	t.Setenv("windir", `C:\TestWindows`)
	f := fake.New()
	cfg := `C:\TestWindows\System32\inetsrv\config\applicationHost.config`
	xml := `<configuration><system.applicationHost><applicationPools>` +
		`<add name="PayrollAPI" managedRuntimeVersion="v4.0"><processModel identityType="SpecificUser" userName="SECRET-user" password="SECRET-pw" /></add>` +
		`<add name="DefaultAppPool" />` +
		`</applicationPools></system.applicationHost></configuration>`
	f.FS.AddFile(cfg, int64(len(xml)), time.Now(), []byte(xml))
	f.Services.Items = []discover.Service{
		{Name: "W3SVC", State: "running", BinaryDir: `C:\secret`, Image: "svchost.exe"},
		{Name: "StoppedSvc", State: "stopped"},
		{Name: "OtherSvc", State: "other"},
	}
	env := f.Env(nil)
	pools, state := bbAppPools(env)
	if state != bbSourceDetected || len(pools) != 2 || pools[0].Name != "PayrollAPI" || pools[1].Name != "DefaultAppPool" {
		t.Fatalf("pools = %+v state=%q", pools, state)
	}
	services, state := bbRunningServices(env)
	if state != bbSourceDetected || len(services) != 1 || services[0].Name != "W3SVC" ||
		services[0].Running == nil || !*services[0].Running || services[0].State != bbTargetRunning {
		t.Fatalf("services = %+v state=%q", services, state)
	}
	// A missing config is "no IIS here"; a denied one is "could not read IIS";
	// a denied service list is "unavailable". None is ever a 500 or a guess.
	f2 := fake.New()
	if _, state := bbAppPools(f2.Env(nil)); state != bbSourceNotFound {
		t.Fatalf("missing applicationHost.config state = %q, want %q", state, bbSourceNotFound)
	}
	f2.FS.AddFile(cfg, int64(len(xml)), time.Now(), []byte(xml))
	f2.FS.Deny(cfg)
	if _, state := bbAppPools(f2.Env(nil)); state != bbSourceUnavailable {
		t.Fatalf("denied applicationHost.config state = %q, want %q", state, bbSourceUnavailable)
	}
	f2.Services.Err = discover.ErrAccessDenied
	if _, state := bbRunningServices(f2.Env(nil)); state != bbSourceUnavailable {
		t.Fatalf("denied service list state = %q, want %q", state, bbSourceUnavailable)
	}
	// Off Windows the whole detection says not detected with empty lists.
	if runtime.GOOS != "windows" {
		d := detectTargets()
		if d.detected() || len(d.AppPools) != 0 || len(d.Services) != 0 {
			t.Fatalf("non-Windows detectTargets = %+v", d)
		}
	}
}

// bbTestPoolXML is a config with two pools. Whether their workers run is not in
// the file: configuration presence is not operational state (W2-07).
const bbTestPoolXML = `<configuration><system.applicationHost><applicationPools>` +
	`<add name="PayrollAPI" managedRuntimeVersion="v4.0" />` +
	`<add name="StoppedPool" managedRuntimeVersion="v4.0" />` +
	`</applicationPools></system.applicationHost></configuration>`

const bbTestCfgPath = `C:\TestWindows\System32\inetsrv\config\applicationHost.config`

// bbAddTestConfig puts the two-pool config on the fake host.
func bbAddTestConfig(f *fake.Env) {
	f.FS.AddFile(bbTestCfgPath, int64(len(bbTestPoolXML)), time.Now(), []byte(bbTestPoolXML))
}

// bbAddTestServices gives the fake host one running and one stopped service.
func bbAddTestServices(f *fake.Env) {
	f.Services.Items = []discover.Service{
		{Name: "W3SVC", State: "running"},
		{Name: "StoppedSvc", State: "stopped"},
	}
}

// TestDetectTargetsIndependentSources (W2-06) drives the orchestrating function
// with a fake host: each source is attempted whatever the other does, what one
// read is kept when the other fails, and the per-source state tells "no IIS on
// this box" from "could not read IIS". No pool is ever claimed running (W2-07).
func TestDetectTargetsIndependentSources(t *testing.T) {
	t.Setenv("windir", `C:\TestWindows`)
	cases := []struct {
		name          string
		setup         func(*fake.Env)
		poolsState    string
		servicesState string
		poolNames     []string
		serviceNames  []string
		detected      bool
	}{
		{
			name: "services readable, IIS config denied",
			setup: func(f *fake.Env) {
				bbAddTestServices(f)
				bbAddTestConfig(f)
				f.FS.Deny(bbTestCfgPath)
			},
			poolsState: bbSourceUnavailable, servicesState: bbSourceDetected,
			serviceNames: []string{"W3SVC"}, detected: true,
		},
		{
			name:       "services readable, no IIS on this box",
			setup:      func(f *fake.Env) { bbAddTestServices(f) },
			poolsState: bbSourceNotFound, servicesState: bbSourceDetected,
			serviceNames: []string{"W3SVC"}, detected: true,
		},
		{
			name: "IIS readable, services denied",
			setup: func(f *fake.Env) {
				bbAddTestConfig(f)
				f.Services.Err = discover.ErrAccessDenied
			},
			poolsState: bbSourceDetected, servicesState: bbSourceUnavailable,
			poolNames: []string{"PayrollAPI", "StoppedPool"}, detected: true,
		},
		{
			name: "both unreadable",
			setup: func(f *fake.Env) {
				bbAddTestConfig(f)
				bbAddTestServices(f)
				f.DenyAll()
			},
			poolsState: bbSourceUnavailable, servicesState: bbSourceUnavailable, detected: false,
		},
		{
			name: "both readable",
			setup: func(f *fake.Env) {
				bbAddTestConfig(f)
				bbAddTestServices(f)
			},
			poolsState: bbSourceDetected, servicesState: bbSourceDetected,
			poolNames: []string{"PayrollAPI", "StoppedPool"}, serviceNames: []string{"W3SVC"}, detected: true,
		},
		{
			name: "IIS config unparsable, services readable",
			setup: func(f *fake.Env) {
				bbAddTestServices(f)
				f.FS.AddFile(bbTestCfgPath, 9, time.Now(), []byte(`<not-xml`))
			},
			poolsState: bbSourceUnavailable, servicesState: bbSourceDetected,
			serviceNames: []string{"W3SVC"}, detected: true,
		},
		{
			name: "IIS config oversized, services readable",
			setup: func(f *fake.Env) {
				bbAddTestServices(f)
				f.FS.AddFile(bbTestCfgPath, discover.MaxConfigBytes+1, time.Now(), []byte(bbTestPoolXML))
			},
			poolsState: bbSourceUnavailable, servicesState: bbSourceDetected,
			serviceNames: []string{"W3SVC"}, detected: true,
		},
		{
			name: "IIS config is a reparse point, services readable",
			setup: func(f *fake.Env) {
				bbAddTestServices(f)
				f.FS.AddReparse(bbTestCfgPath)
			},
			poolsState: bbSourceUnavailable, servicesState: bbSourceDetected,
			serviceNames: []string{"W3SVC"}, detected: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := fake.New()
			tc.setup(f)
			d := detectTargetsEnv(f.Env(nil))
			if d.AppPoolsState != tc.poolsState || d.ServicesState != tc.servicesState || d.detected() != tc.detected {
				t.Fatalf("states = %q/%q detected=%v, want %q/%q %v", d.AppPoolsState, d.ServicesState, d.detected(), tc.poolsState, tc.servicesState, tc.detected)
			}
			if got := bbPoolNames(d.AppPools); !bbSameNames(got, tc.poolNames) {
				t.Fatalf("pools = %v, want %v", got, tc.poolNames)
			}
			if got := bbNames(d.Services); !bbSameNames(got, tc.serviceNames) {
				t.Fatalf("services = %v, want %v", got, tc.serviceNames)
			}
			// W2-07: a configured pool never carries a running claim; a listed
			// service carries the state the service control manager gave.
			for _, p := range d.AppPools {
				if p.Running != nil || p.State != bbTargetUnknown {
					t.Fatalf("configured pool claimed a state: %+v", p)
				}
			}
			for _, s := range d.Services {
				if s.Running == nil || !*s.Running || s.State != bbTargetRunning {
					t.Fatalf("running service lost its state: %+v", s)
				}
			}
		})
	}
}

// bbNames lists the names of a target list, for comparisons.
func bbNames(list []TargetName) []string {
	out := make([]string, 0, len(list))
	for _, t := range list {
		out = append(out, t.Name)
	}
	return out
}

// bbPoolNames lists the names of an app-pool target list, for comparisons.
func bbPoolNames(list []AppPoolTarget) []string {
	out := make([]string, 0, len(list))
	for _, t := range list {
		out = append(out, t.Name)
	}
	return out
}

// TestBL1088BBTargetsPoolSites checks that GET /api/blackbox/this-pc/targets attaches
// up to 3 IIS sites (in numeric site-id order) and sitesMore to each app pool, and
// emits an empty list and 0 when a pool has no sites.
func TestBL1088BBTargetsPoolSites(t *testing.T) {
	t.Setenv("windir", `C:\TestWindows`)
	f := fake.New()
	xml := `<configuration><system.applicationHost>` +
		`<applicationPools>` +
		`<add name="TwoSitesPool" />` +
		`<add name="FiveSitesPool" />` +
		`<add name="UnusedPool" />` +
		`</applicationPools>` +
		`<sites>` +
		`<site name="Shop" id="10"><application path="/" applicationPool="twoSitesPool" /></site>` +
		`<site name="API" id="2"><application path="/" applicationPool="TwoSitesPool" /><application path="/v2" applicationPool="TwoSitesPool" /></site>` +
		`<site name="S5" id="5"><application path="/" applicationPool="FiveSitesPool" /></site>` +
		`<site name="S1" id="1"><application path="/" applicationPool="FiveSitesPool" /></site>` +
		`<site name="S4" id="4"><application path="/" applicationPool="FiveSitesPool" /></site>` +
		`<site name="S3" id="3"><application path="/" applicationPool="FiveSitesPool" /></site>` +
		`<site name="S2" id="20"><application path="/" applicationPool="FiveSitesPool" /></site>` +
		`</sites>` +
		`</system.applicationHost></configuration>`
	f.FS.AddFile(bbTestCfgPath, int64(len(xml)), time.Now(), []byte(xml))
	bbAddTestServices(f)
	det := detectTargetsEnv(f.Env(nil))
	b := newBBEnv(t, func(deps *BlackboxDeps) {
		deps.DetectTargets = func() bbTargetsDetection { return det }
	})
	res := b.e.get("/api/blackbox/this-pc/targets")
	if res.Code != http.StatusOK {
		t.Fatalf("targets = %d %s", res.Code, res.Body)
	}
	var out bbTargetsAnswer
	decodeBody(t, res, &out)
	byName := make(map[string]AppPoolTarget, len(out.AppPools))
	for _, p := range out.AppPools {
		byName[p.Name] = p
	}
	if len(byName) != 3 {
		t.Fatalf("expected 3 app pools, got %+v", out.AppPools)
	}
	// Pool with two sites: numeric order (2 before 10), deduplicated across applications.
	two := byName["TwoSitesPool"]
	if two.SitesMore != 0 || len(two.Sites) != 2 ||
		two.Sites[0] != (blackbox.PoolSite{Name: "API", ID: "2"}) ||
		two.Sites[1] != (blackbox.PoolSite{Name: "Shop", ID: "10"}) {
		t.Fatalf("TwoSitesPool = %+v", two)
	}
	// Pool with five sites: capped at 3 in numeric id order (1, 3, 4), sitesMore=2.
	five := byName["FiveSitesPool"]
	if five.SitesMore != 2 || len(five.Sites) != 3 ||
		five.Sites[0] != (blackbox.PoolSite{Name: "S1", ID: "1"}) ||
		five.Sites[1] != (blackbox.PoolSite{Name: "S3", ID: "3"}) ||
		five.Sites[2] != (blackbox.PoolSite{Name: "S4", ID: "4"}) {
		t.Fatalf("FiveSitesPool = %+v", five)
	}
	// Pool with no sites: empty list [] and 0 in JSON.
	unused := byName["UnusedPool"]
	if unused.Sites == nil || len(unused.Sites) != 0 || unused.SitesMore != 0 {
		t.Fatalf("UnusedPool = %+v", unused)
	}
	if !strings.Contains(res.Body.String(), `"name":"UnusedPool","state":"unknown","sites":[],"sitesMore":0`) {
		t.Fatalf("UnusedPool JSON missing empty sites [] and sitesMore 0: %s", res.Body.String())
	}
}

// bbSameNames compares two name lists (nil and empty are the same).
func bbSameNames(a, b []string) bool {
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

// TestBBTargetsPartialSourcesReachThePicker (W2-06) is the endpoint half of the
// independence rule: the readable list reaches the wizard with detected=true,
// the failed source is named by its fixed code, and only when both fail does
// the answer claim nothing.
func TestBBTargetsPartialSourcesReachThePicker(t *testing.T) {
	t.Setenv("windir", `C:\TestWindows`)
	cases := []struct {
		name          string
		setup         func(*fake.Env)
		detected      bool
		pools         int
		services      int
		poolsState    string
		servicesState string
	}{
		{
			name: "services readable, IIS denied",
			setup: func(f *fake.Env) {
				bbAddTestServices(f)
				bbAddTestConfig(f)
				f.FS.Deny(bbTestCfgPath)
			},
			detected: true, pools: 0, services: 1,
			poolsState: bbSourceUnavailable, servicesState: bbSourceDetected,
		},
		{
			name: "IIS readable, services denied",
			setup: func(f *fake.Env) {
				bbAddTestConfig(f)
				f.Services.Err = discover.ErrAccessDenied
			},
			detected: true, pools: 2, services: 0,
			poolsState: bbSourceDetected, servicesState: bbSourceUnavailable,
		},
		{
			name: "both unreadable",
			setup: func(f *fake.Env) {
				bbAddTestConfig(f)
				f.DenyAll()
			},
			detected: false, pools: 0, services: 0,
			poolsState: bbSourceUnavailable, servicesState: bbSourceUnavailable,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := fake.New()
			tc.setup(f)
			d := detectTargetsEnv(f.Env(nil))
			b := newBBEnv(t, func(deps *BlackboxDeps) {
				deps.DetectTargets = func() bbTargetsDetection { return d }
			})
			res := b.e.get("/api/blackbox/this-pc/targets")
			if res.Code != http.StatusOK {
				t.Fatalf("targets = %d %s", res.Code, res.Body)
			}
			var out bbTargetsAnswer
			decodeBody(t, res, &out)
			if out.Detected != tc.detected || len(out.AppPools) != tc.pools || len(out.Services) != tc.services ||
				out.AppPoolsState != tc.poolsState || out.ServicesState != tc.servicesState {
				t.Fatalf("answer = %+v, want detected=%v pools=%d services=%d states %q/%q",
					out, tc.detected, tc.pools, tc.services, tc.poolsState, tc.servicesState)
			}
		})
	}
}

// TestBBTargetsConfiguredPoolIsNotClaimedRunning (W2-07) is the endpoint-to-picker
// contract: a pool that is only configured (its worker may be stopped) arrives
// with state "unknown" and no running claim, so the picker can never read it as
// running=true. A running service keeps its known running=true.
func TestBBTargetsConfiguredPoolIsNotClaimedRunning(t *testing.T) {
	t.Setenv("windir", `C:\TestWindows`)
	f := fake.New()
	bbAddTestConfig(f)
	bbAddTestServices(f)
	d := detectTargetsEnv(f.Env(nil))
	b := newBBEnv(t, func(deps *BlackboxDeps) {
		deps.DetectTargets = func() bbTargetsDetection { return d }
	})
	res := b.e.get("/api/blackbox/this-pc/targets")
	if res.Code != http.StatusOK {
		t.Fatalf("targets = %d %s", res.Code, res.Body)
	}
	var raw struct {
		AppPools []map[string]any `json:"appPools"`
		Services []map[string]any `json:"services"`
		Detected bool             `json:"detected"`
	}
	decodeBody(t, res, &raw)
	if !raw.Detected || len(raw.AppPools) != 2 || len(raw.Services) != 1 {
		t.Fatalf("answer = %s", res.Body)
	}
	for _, p := range raw.AppPools {
		if v, held := p["running"]; held {
			t.Fatalf("configured pool %v carries a running claim %v; a stopped pool must not read as running", p["name"], v)
		}
		if p["state"] != bbTargetUnknown {
			t.Fatalf("configured pool %v state = %v, want unknown", p["name"], p["state"])
		}
	}
	for _, s := range raw.Services {
		if s["running"] != true || s["state"] != bbTargetRunning {
			t.Fatalf("running service = %v, want running=true state=running", s)
		}
	}
}

// TestBBTargetsByteCap keeps the 256 KiB output cap: a list whose names alone
// overflow it is refused, never streamed past the limit.
func TestBBTargetsByteCap(t *testing.T) {
	long := strings.Repeat("n", 2000)
	var pools []TargetName
	for i := 0; i < 256; i++ {
		pools = append(pools, TargetName{Name: fmt.Sprintf("%s-%03d", long, i), State: bbTargetUnknown})
	}
	b := newBBEnv(t, bbTargetsFake(pools, nil, true))
	res := b.e.get("/api/blackbox/this-pc/targets")
	if res.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized targets = %d, want 413 (body %d bytes)", res.Code, res.Body.Len())
	}
}

// BBFLOW-8: the list carries the three read-access scripts for an administrator on another server, built from the recorder's own
// text, so the screen keeps no copy of them. None holds a password.
func TestBlackboxListCarriesTheHelpScripts(t *testing.T) {
	b := newBBEnv(t, nil)
	var got struct {
		HelpScripts struct {
			SQL, Redis, Mongo string
			SQLLogin          string `json:"sqlLogin"`
		} `json:"helpScripts"`
	}
	decodeBody(t, b.e.get("/api/blackbox"), &got)
	h := got.HelpScripts
	// FID-24: the grant for a recorder that signs in with a SQL login, with the placeholder the window fills in.
	if h.SQLLogin != blackbox.SQLLoginGrantTemplate || !strings.Contains(h.SQLLogin, blackbox.SQLLoginPlaceholder) {
		t.Fatalf("the SQL login grant template is missing: %q", h.SQLLogin)
	}
	if h.SQL != blackbox.SQLGrantScript || h.Redis != blackbox.RedisAclScript() || h.Mongo != blackbox.MongoAclScript() {
		t.Fatalf("scripts differ from the recorder's text: %+v", h)
	}
	if !strings.Contains(h.SQL, "CREATE LOGIN [NT SERVICE") || !strings.Contains(h.Redis, "ACL SETUSER") || !strings.Contains(h.Mongo, "db.createRole") {
		t.Fatalf("a script is missing its core line: %+v", h)
	}
	for name, s := range map[string]string{"sql": h.SQL, "redis": h.Redis, "mongo": h.Mongo} {
		if strings.Contains(strings.ToLower(s), "password=") {
			t.Fatalf("%s script holds a password: %q", name, s)
		}
	}
}
