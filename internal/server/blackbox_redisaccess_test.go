package server

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/keeper"
)

const (
	redisCredPath  = "/api/blackbox/this-pc/redis/credential" //nolint:gosec // a URL path, not a credential
	redisClearPath = "/api/blackbox/this-pc/redis/credential/clear"
	plantedSecret  = "PLANTED-SECRET-pw-12345"
	plantedUser    = "planted-user"
	redisHandoffID = "0123456789abcdef0123456789abcdef"
	redisPipe      = `\\.\pipe\UnravisKeeper`
)

var plantedBody = `{"user":"` + plantedUser + `","password":"` + plantedSecret + `"}`

// fakeSecretKeeper records what it was handed and the ids it was asked to forget.
type fakeSecretKeeper struct {
	redisAddress []string
	mu           sync.Mutex
	handed       [][3]string // kind, user, password
	revoked      []string
	revokeLive   []bool // the context of each revoke was not cancelled
	err          error
	mongo        []fakeMongoHandover
}

type fakeMongoHandover struct {
	address  string
	settings keeper.MongoHandoverSettings
}

func (k *fakeSecretKeeper) HandoverSecret(_ context.Context, kind, user, password string) (keeper.SecretHandover, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.handover(kind, user, password)
}

func (k *fakeSecretKeeper) HandoverRedisSecret(_ context.Context, address, user, password string) (keeper.SecretHandover, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.redisAddress = append(k.redisAddress, address)
	return k.handover("redis", user, password)
}

func (k *fakeSecretKeeper) handover(kind, user, password string) (keeper.SecretHandover, error) {
	k.handed = append(k.handed, [3]string{kind, user, password})
	if k.err != nil {
		return keeper.SecretHandover{}, k.err
	}
	return keeper.SecretHandover{ID: redisHandoffID, Pipe: redisPipe}, nil
}

func (k *fakeSecretKeeper) HandoverMongoSecret(_ context.Context, address, user, password string, settings keeper.MongoHandoverSettings) (keeper.SecretHandover, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.mongo = append(k.mongo, fakeMongoHandover{address: address, settings: settings})
	return k.handover("mongo", user, password)
}

func (k *fakeSecretKeeper) RevokeSecretHandover(ctx context.Context, id string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.revoked = append(k.revoked, id)
	k.revokeLive = append(k.revokeLive, ctx.Err() == nil)
	return nil
}

func (k *fakeSecretKeeper) handoverCount() int {
	k.mu.Lock()
	defer k.mu.Unlock()
	return len(k.handed)
}

// recElev is the Elevator under the real ThisPC: it records every argv and answers with canned helper JSON. With block set it waits there
// (after announcing itself on entered) until released or its context ends.
type recElev struct {
	mu      sync.Mutex
	argv    [][]string
	answer  string
	block   chan struct{}
	entered chan struct{}
}

func (e *recElev) Run(ctx context.Context, _ string, args []string, _ bool) ([]byte, error) {
	e.mu.Lock()
	e.argv = append(e.argv, append([]string(nil), args...))
	e.mu.Unlock()
	if e.entered != nil {
		select {
		case e.entered <- struct{}{}:
		default:
		}
	}
	if e.block != nil {
		select {
		case <-e.block:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return []byte(e.answer), nil
}

func (e *recElev) calls() [][]string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([][]string(nil), e.argv...)
}

type redisEnv struct {
	*bbEnv
	keeper *fakeSecretKeeper
	elev   *recElev
	log    *bytes.Buffer
}

func newRedisEnv(t *testing.T, answer string, opts ...Option) *redisEnv {
	t.Helper()
	r := &redisEnv{keeper: &fakeSecretKeeper{}, elev: &recElev{answer: answer}, log: &bytes.Buffer{}}
	pc := &blackbox.ThisPC{Elev: r.elev, Program: filepath.Join(os.TempDir(), "unravis-blackbox.exe")}
	withKeeper := func(h *handler) { h.redisKeeper = r.keeper }
	opts = append([]Option{WithLogger(bufLogger(r.log)), withKeeper}, opts...)
	r.bbEnv = newBBEnvWith(t, func(d *BlackboxDeps) { d.ThisPC = pc }, opts...)
	return r
}

func helperFailure(reason string) string {
	return fmt.Sprintf(`{"ok":false,"reason":%q,"message":"LEAK-ME"}`, reason)
}

var redisHelperReasons = []string{"redis-password-invalid", "redis-unreachable", "redis-password-refused", "redis-password-save", "redis-no-password",
	"redis-not-trusted", "redis-user-invalid", "redis-no-acl", "redis-user-cannot-read"}

func TestRedisCredentialRouteNeverEchoesSecret(t *testing.T) {
	type tc struct {
		name, answer, body string
		keeperErr          error
		wantCode           int
	}
	cases := []tc{{name: "success", answer: `{"ok":true}`, body: plantedBody, wantCode: http.StatusOK}}
	for _, reason := range redisHelperReasons {
		cases = append(cases, tc{name: reason, answer: helperFailure(reason), body: plantedBody, wantCode: http.StatusUnprocessableEntity})
	}
	cases = append(cases,
		tc{name: "login-handover", answer: helperFailure("login-handover"), body: plantedBody, wantCode: http.StatusUnprocessableEntity},
		tc{name: "keeper stopped", answer: `{"ok":true}`, body: plantedBody, keeperErr: keeper.ErrNotRunning, wantCode: http.StatusServiceUnavailable},
		tc{name: "keeper plain error", answer: `{"ok":true}`, body: plantedBody, keeperErr: errors.New("boom " + plantedSecret + " " + plantedUser), wantCode: http.StatusBadGateway},
		tc{name: "invalid user", body: `{"user":"` + plantedUser + ` x","password":"` + plantedSecret + `"}`, wantCode: http.StatusBadRequest},
		tc{name: "invalid password", body: `{"user":"` + plantedUser + `","password":"` + plantedSecret + `\n"}`, wantCode: http.StatusBadRequest},
		tc{name: "unknown field", body: `{"user":"` + plantedUser + `","password":"` + plantedSecret + `","x":1}`, wantCode: http.StatusBadRequest},
	)
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newRedisEnv(t, c.answer)
			r.keeper.err = c.keeperErr
			res := r.post(redisCredPath, c.body)
			if res.Code != c.wantCode {
				t.Fatalf("code %d, want %d: %s", res.Code, c.wantCode, res.Body)
			}
			where := map[string]string{
				"body":    res.Body.String(),
				"headers": fmt.Sprint(res.Header()),
				"argv":    fmt.Sprint(r.elev.calls()),
				"log":     r.log.String(),
			}
			for place, text := range where {
				for _, secret := range []string{plantedSecret, plantedUser, "LEAK-ME"} {
					if strings.Contains(text, secret) {
						t.Errorf("%q is in the %s: %s", secret, place, text)
					}
				}
			}
			if c.wantCode == http.StatusOK {
				if strings.TrimSpace(res.Body.String()) != `{"ok":true}` {
					t.Errorf("success answer %s", res.Body)
				}
				if !strings.Contains(r.log.String(), "blackbox_redis_credential_saved") || !strings.Contains(r.log.String(), "hasUser=true") {
					t.Errorf("log %s", r.log)
				}
			}
			for _, h := range r.keeper.handed {
				if h != [3]string{"redis", plantedUser, plantedSecret} {
					t.Errorf("the keeper was handed %q", h)
				}
			}
		})
	}
}

func TestRedisCredentialRouteOversizeBodyGetsItsOwnRefusal(t *testing.T) {
	r := newRedisEnv(t, `{"ok":true}`)
	big := `{"user":"","password":"` + strings.Repeat("x", 3<<10) + `"}`
	chunked := httptest.NewRequest(http.MethodPost, redisCredPath, strings.NewReader(big))
	chunked.ContentLength = -1 // no Content-Length: only the read cap can catch it
	chunked.Header.Set("X-Audit-Token", testToken)
	chunked.Header.Set("Content-Type", "application/json")
	for name, res := range map[string]*httptest.ResponseRecorder{"with length": r.post(redisCredPath, big), "chunked": r.e.serve(chunked)} {
		if res.Code != http.StatusRequestEntityTooLarge {
			t.Fatalf("%s: code %d: %s", name, res.Code, res.Body)
		}
		if strings.Contains(res.Body.String(), "1 MiB") || strings.Contains(res.Body.String(), "xxxx") {
			t.Errorf("%s: wrong or echoing words: %s", name, res.Body)
		}
	}
	if r.keeper.handoverCount() != 0 {
		t.Error("the keeper was handed an oversize body")
	}
}

func TestRedisCredentialRouteHelperGetsOnlyTheIdAndPipe(t *testing.T) {
	r := newRedisEnv(t, `{"ok":true}`)
	if res := r.post(redisCredPath, plantedBody); res.Code != http.StatusOK {
		t.Fatalf("%d %s", res.Code, res.Body)
	}
	want := fmt.Sprint([]string{"set-redis-password", "--json", "--secret-handover", redisHandoffID, "--keeper-pipe", redisPipe})
	if got := r.elev.calls(); len(got) != 1 || fmt.Sprint(got[0]) != want {
		t.Errorf("argv %v, want %s", got, want)
	}
}

func TestRedisCredentialRouteRevokesOnFailure(t *testing.T) {
	check := func(t *testing.T, r *redisEnv) {
		t.Helper()
		r.keeper.mu.Lock()
		defer r.keeper.mu.Unlock()
		if len(r.keeper.revoked) != 1 || r.keeper.revoked[0] != redisHandoffID || !r.keeper.revokeLive[0] {
			t.Errorf("revoked %v (live %v)", r.keeper.revoked, r.keeper.revokeLive)
		}
	}
	t.Run("helper failure", func(t *testing.T) {
		r := newRedisEnv(t, helperFailure("redis-password-refused"))
		r.post(redisCredPath, plantedBody)
		check(t, r)
	})
	t.Run("success", func(t *testing.T) {
		r := newRedisEnv(t, `{"ok":true}`)
		r.post(redisCredPath, plantedBody)
		check(t, r)
	})
	t.Run("cancelled request", func(t *testing.T) {
		r := newRedisEnv(t, `{"ok":true}`)
		r.elev.block = make(chan struct{})
		r.elev.entered = make(chan struct{}, 1)
		ctx, cancel := context.WithCancel(context.Background())
		req := httptest.NewRequest(http.MethodPost, redisCredPath, strings.NewReader(plantedBody)).WithContext(ctx)
		req.Header.Set("X-Audit-Token", testToken)
		req.Header.Set("Content-Type", "application/json")
		done := make(chan struct{})
		go func() { r.e.serve(req); close(done) }()
		select {
		case <-r.elev.entered:
		case <-time.After(10 * time.Second):
			t.Fatal("the helper was never started")
		}
		cancel()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Fatal("the request did not end after cancel")
		}
		check(t, r)
	})
}

func TestRedisCredentialRouteValidatesBeforeKeeper(t *testing.T) {
	long := `{"password":"` + strings.Repeat("a", 3000) + `"}`
	for name, c := range map[string]struct{ body, ctype string }{
		"bad user":        {`{"user":"a b","password":"pw"}`, "application/json"},
		"long user":       {`{"user":"` + strings.Repeat("u", 65) + `","password":"pw"}`, "application/json"},
		"bad password":    {`{"password":"p\nw"}`, "application/json"},
		"no password":     {`{"user":"u"}`, "application/json"},
		"long password":   {`{"password":"` + strings.Repeat("a", 257) + `"}`, "application/json"},
		"too long body":   {long, "application/json"},
		"content type":    {`{"password":"pw"}`, "text/plain"},
		"unknown field":   {`{"password":"pw","extra":true}`, "application/json"},
		"two values":      {`{"password":"pw"}{"password":"pw"}`, "application/json"},
		"not json":        {`password=pw`, "application/json"},
		"chunked too big": {long, "application/json"},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRedisEnv(t, `{"ok":true}`)
			req := httptest.NewRequest(http.MethodPost, redisCredPath, strings.NewReader(c.body))
			if name == "chunked too big" {
				req.ContentLength = -1
			}
			req.Header.Set("X-Audit-Token", testToken)
			req.Header.Set("Content-Type", c.ctype)
			res := r.e.serve(req)
			if res.Code < 400 || res.Code >= 500 {
				t.Errorf("code %d: %s", res.Code, res.Body)
			}
			if r.keeper.handoverCount() != 0 || len(r.elev.calls()) != 0 {
				t.Error("the keeper or the helper was reached")
			}
		})
	}
	r := newRedisEnv(t, `{"ok":true}`)
	res := r.post(redisCredPath, `{"user":"a b","password":"pw"}`)
	if res.Code != http.StatusBadRequest || !strings.Contains(res.Body.String(), `"reason":"redis-user-invalid"`) {
		t.Errorf("%d %s", res.Code, res.Body)
	}
	res = r.post(redisCredPath, `{"password":"p\nw"}`)
	if res.Code != http.StatusBadRequest || !strings.Contains(res.Body.String(), `"reason":"redis-password-invalid"`) {
		t.Errorf("%d %s", res.Code, res.Body)
	}
}

func TestRedisCredentialRouteWithoutKeeperUsesThePrivatePipe(t *testing.T) {
	b := newBBEnv(t, nil)
	res := b.post(redisCredPath, plantedBody)
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"ok":true`) {
		t.Errorf("%d %s", res.Code, res.Body)
	}
	if strings.Contains(res.Body.String(), plantedSecret) {
		t.Error("the answer holds the password")
	}
	if got := b.pc.callLog(); len(got) != 1 || got[0] != "set-redis-password" {
		t.Errorf("the PC calls were %v", got)
	}
}

func TestRedisCredentialRouteRateLimited(t *testing.T) {
	r := newRedisEnv(t, `{"ok":true}`)
	for i := 0; i < connectionTestsPerWindow; i++ {
		if res := r.post(redisCredPath, plantedBody); res.Code != http.StatusOK {
			t.Fatalf("call %d: %d %s", i, res.Code, res.Body)
		}
	}
	res := r.post(redisCredPath, plantedBody)
	if res.Code != http.StatusTooManyRequests {
		t.Fatalf("%d %s", res.Code, res.Body)
	}
	if r.keeper.handoverCount() != connectionTestsPerWindow {
		t.Errorf("the keeper was handed %d secrets", r.keeper.handoverCount())
	}
}

func TestRedisCredentialRouteOneAtATime(t *testing.T) {
	r := newRedisEnv(t, `{"ok":true}`)
	r.elev.block = make(chan struct{})
	r.elev.entered = make(chan struct{}, 1)
	first := make(chan *httptest.ResponseRecorder, 1)
	go func() { first <- r.post(redisCredPath, plantedBody) }()
	select {
	case <-r.elev.entered:
	case <-time.After(10 * time.Second):
		t.Fatal("the first call never reached the helper")
	}
	res := r.post(redisCredPath, plantedBody)
	if res.Code != http.StatusConflict || !strings.Contains(res.Body.String(), `"reason":"busy-here"`) {
		t.Errorf("second call: %d %s", res.Code, res.Body)
	}
	if r.keeper.handoverCount() != 1 {
		t.Errorf("the keeper was handed %d secrets", r.keeper.handoverCount())
	}
	close(r.elev.block)
	if got := <-first; got.Code != http.StatusOK {
		t.Errorf("first call: %d %s", got.Code, got.Body)
	}
}

func TestRedisCredentialUnknownHelperReasonIsOther(t *testing.T) {
	for _, reason := range []string{"made-up-reason", "not-installed", "no-admin", ""} {
		r := newRedisEnv(t, helperFailure(reason))
		res := r.post(redisCredPath, plantedBody)
		if strings.Contains(res.Body.String(), "LEAK-ME") {
			t.Errorf("reason %q: the helper's own text is in the answer: %s", reason, res.Body)
		}
		if res.Code != http.StatusUnprocessableEntity {
			t.Errorf("reason %q: %d", reason, res.Code)
		}
	}
	r := newRedisEnv(t, helperFailure("made-up-reason"))
	if res := r.post(redisCredPath, plantedBody); !strings.Contains(res.Body.String(), `"reason":"other"`) {
		t.Errorf("%s", res.Body)
	}
}

func TestRedisClearRoute(t *testing.T) {
	r := newRedisEnv(t, `{"ok":true}`)
	if res := r.e.get(redisClearPath); res.Code == http.StatusOK || len(r.elev.calls()) != 0 {
		t.Errorf("GET: %d", res.Code)
	}
	res := r.post(redisClearPath, "")
	if res.Code != http.StatusOK || strings.TrimSpace(res.Body.String()) != `{"ok":true}` {
		t.Fatalf("%d %s", res.Code, res.Body)
	}
	if got := r.elev.calls(); len(got) != 1 || fmt.Sprint(got[0]) != "[clear-redis-password --json]" {
		t.Errorf("argv %v", got)
	}
	if r.keeper.handoverCount() != 0 || len(r.keeper.revoked) != 0 {
		t.Error("the keeper was called")
	}
	r = newRedisEnv(t, helperFailure("redis-password-save"))
	if res := r.post(redisClearPath, ""); res.Code != http.StatusUnprocessableEntity || strings.Contains(res.Body.String(), "LEAK-ME") {
		t.Errorf("%d %s", res.Code, res.Body)
	}
}

func TestRedisCredentialSimKeepsNothing(t *testing.T) {
	b := newBBEnvWith(t, nil, func(h *handler) { h.redisKeeper = &fakeSecretKeeper{} })
	if res := b.post(redisCredPath, plantedBody); res.Code != http.StatusOK {
		t.Fatalf("%d %s", res.Code, res.Body)
	}
	if dump := fmt.Sprintf("%+v", b.pc.calls) + fmt.Sprintf("%+v", b.pc.cfg); strings.Contains(dump, plantedSecret) || strings.Contains(dump, plantedUser) {
		t.Errorf("the pretend PC holds the credential: %s", dump)
	}
	if got := b.pc.callLog(); got[len(got)-1] != "set-redis-password" {
		t.Errorf("calls %v", got)
	}
}

func TestRouteWalkPlantedSecret(t *testing.T) {
	r := newRedisEnv(t, `{"ok":true}`)
	if res := r.post(redisCredPath, plantedBody); res.Code != http.StatusOK {
		t.Fatalf("%d %s", res.Code, res.Body)
	}
	walked := 0
	for _, c := range routeCases {
		isGet := c.allow == http.MethodGet && strings.HasPrefix(c.path, "/api/blackbox/")
		if !isGet && c.path != "/api/blackbox/this-pc/redis/check" {
			continue
		}
		res := r.e.json(c.allow, c.path, "")
		walked++
		text := res.Body.String() + fmt.Sprint(res.Header())
		if strings.Contains(text, plantedSecret) || strings.Contains(text, plantedUser) {
			t.Errorf("%s %s answers with the planted credential", c.allow, c.path)
		}
	}
	if walked < 5 {
		t.Errorf("only %d routes walked", walked)
	}
}

// BL-1196: a Redis on another server is allowed, after the warning is accepted and an encryption chosen. The password is
// handed over for that address only.
func TestRedisCredentialRouteForAnotherServer(t *testing.T) {
	body := `{"user":"","password":"` + plantedSecret + `","address":"Cache-01.Example:6380","tlsMode":"system","acceptRemote":true}`
	r := newRedisEnv(t, `{"ok":true}`)
	for _, bad := range []string{
		strings.Replace(body, `,"acceptRemote":true`, "", 1),
		strings.Replace(body, `,"tlsMode":"system"`, "", 1),
		strings.Replace(body, "Cache-01.Example:6380", "u:p@cache:6379", 1),
		strings.Replace(body, "Cache-01.Example:6380", "169.254.169.254:6379", 1),
		`{"savedId":"x","address":"cache:6379","acceptRemote":true,"tlsMode":"off"}`,
	} {
		res := r.post(redisCredPath, bad)
		if res.Code == http.StatusOK || strings.Contains(res.Body.String(), plantedSecret) {
			t.Fatalf("%d %s", res.Code, res.Body)
		}
	}
	if r.keeper.handoverCount() != 0 || len(r.elev.calls()) != 0 {
		t.Fatal("a refused request reached the keeper or the helper")
	}
	res := r.post(redisCredPath, body)
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), "another server") || strings.Contains(res.Body.String(), plantedSecret) {
		t.Fatalf("%d %s", res.Code, res.Body)
	}
	if len(r.keeper.redisAddress) != 1 || r.keeper.redisAddress[0] != "cache-01.example:6380" {
		t.Fatalf("handed over for %q", r.keeper.redisAddress)
	}
	argv := fmt.Sprint(r.elev.calls())
	for _, w := range []string{"--redis-address cache-01.example:6380", "--accept-remote", "--redis-server-name cache-01.example"} {
		if !strings.Contains(argv, w) {
			t.Errorf("argv lacks %q: %s", w, argv)
		}
	}
	if strings.Contains(argv+r.log.String(), plantedSecret) {
		t.Error("the password reached the command line or the log")
	}
}

// BL-1196: this machine's own name or address is this PC's Redis for the app, as it is for the helper: no address is
// handed over, whatever was accepted.
func TestRedisCredentialRouteOwnAddressIsThisPC(t *testing.T) {
	old := redisThisPC
	defer func() { redisThisPC = old }()
	redisThisPC = func(h string) bool { return h == "192.168.7.7" }
	for _, host := range []string{"192.168.7.7", "127.0.0.1", "localhost"} {
		req := bbRedisCredentialReq{Address: host + ":6379", TLSMode: "system", AcceptRemote: true}
		w := httptest.NewRecorder()
		if !req.remoteTarget(w) || req.Address != "" || req.AcceptRemote || req.savedPort != 6379 || req.ServerName != host {
			t.Fatalf("%s: %+v %s", host, req, w.Body)
		}
	}
}
