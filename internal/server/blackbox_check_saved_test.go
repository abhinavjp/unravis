package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"api-audit-explorer/internal/casestore/storetest"
	"api-audit-explorer/internal/dbcheck"
	"api-audit-explorer/internal/keeper"
	"api-audit-explorer/internal/redisconn"
)

// BBCK-8: the check of a saved connection, for the command line, the AI tools and Code Mode. It takes no host, user or password.

const bbCheckSavedPath = "/api/blackbox/check-saved"

const savedRedisSecret = "saved-redis-pw-77" //nolint:gosec // planted secret for the leak test, not a real credential

func savedCheckCall(t *testing.T, h http.Handler, body string) (int, dbcheck.Result, string) {
	t.Helper()
	res := request(h, http.MethodPost, bbCheckSavedPath, body, true)
	var out dbcheck.Result
	_ = json.Unmarshal(res.Body.Bytes(), &out)
	return res.Code, out, res.Body.String()
}

func TestCheckSavedNeedsTheTokenAndTakesNoPassword(t *testing.T) {
	h := New(&fakeRepository{}, nil, testToken, false)
	if res := request(h, http.MethodPost, bbCheckSavedPath, `{"kind":"sql"}`, false); res.Code != http.StatusUnauthorized {
		t.Fatalf("no token = %d", res.Code)
	}
	if res := request(h, http.MethodGet, bbCheckSavedPath, "", true); res.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET = %d", res.Code)
	}
	// A typed host, user or password is not a field of this route: the body is refused, so a secret cannot ride along.
	for _, body := range []string{
		`{"kind":"redis","savedId":"x","password":"` + savedRedisSecret + `"}`,
		`{"kind":"redis","host":"127.0.0.1","port":6379}`,
		`{"kind":"redis","username":"u"}`,
		`{"kind":"oracle"}`,
	} {
		res := request(h, http.MethodPost, bbCheckSavedPath, body, true)
		if res.Code != http.StatusBadRequest {
			t.Fatalf("%s = %d %s", body, res.Code, res.Body)
		}
		if strings.Contains(res.Body.String(), savedRedisSecret) {
			t.Fatalf("the refusal echoes the password: %s", res.Body)
		}
	}
}

// savedRedisEnv is a real sealed Redis store with one saved connection that points at wire.
func savedRedisEnv(t *testing.T, wire *wireRedis, saved string, opts ...Option) (http.Handler, string) {
	t.Helper()
	svc, err := redisconn.New(filepath.Join(t.TempDir(), "redisconnections.dat"), storetest.RandomProtector())
	if err != nil {
		t.Fatal(err)
	}
	rec, err := svc.Save(redisconn.Input{Label: "Cache", Host: "127.0.0.1", Port: wire.port(), Password: saved, RememberPassword: true})
	if err != nil {
		t.Fatal(err)
	}
	return New(&fakeRepository{}, nil, testToken, false, append([]Option{WithRedisConnections(svc)}, opts...)...), rec.ID
}

func TestCheckSavedRedisUsesTheSealedPasswordAndNeverReturnsIt(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	wire := newWireRedis(t, savedRedisSecret)
	h, id := savedRedisEnv(t, wire, savedRedisSecret, WithLogger(logger))
	code, res, raw := savedCheckCall(t, h, `{"kind":"redis","savedId":"`+id+`"}`)
	if code != http.StatusOK || !res.OK || res.ReasonCode != dbcheck.ReasonOK {
		t.Fatalf("saved check = %d %s", code, raw)
	}
	for _, out := range []string{raw, logs.String()} {
		for _, leak := range []string{savedRedisSecret, "127.0.0.1", "Cache"} {
			if strings.Contains(out, leak) {
				t.Fatalf("output leaks %q: %s", leak, out)
			}
		}
	}
	wire.assertReadOnly(t)
}

func TestCheckSavedRedisWrongSavedPasswordIsRefusedNotLeaked(t *testing.T) {
	wire := newWireRedis(t, "the-real-one-12")
	h, id := savedRedisEnv(t, wire, savedRedisSecret)
	_, res, raw := savedCheckCall(t, h, `{"kind":"redis","savedId":"`+id+`"}`)
	if res.ReasonCode != dbcheck.ReasonLoginRefused {
		t.Fatalf("wrong saved password = %s", raw)
	}
	if strings.Contains(raw, savedRedisSecret) || strings.Contains(raw, "the-real-one-12") {
		t.Fatalf("answer leaks a password: %s", raw)
	}
	wire.assertReadOnly(t)
}

func TestCheckSavedRedisNotFoundAndKeeperDown(t *testing.T) {
	wire := newWireRedis(t, "")
	h, _ := savedRedisEnv(t, wire, "")
	if _, res, raw := savedCheckCall(t, h, `{"kind":"redis","savedId":"nope"}`); res.ReasonCode != dbcheck.ReasonNotSetUp {
		t.Fatalf("unknown id = %s", raw)
	}
	if _, res, raw := savedCheckCall(t, h, `{"kind":"redis"}`); res.ReasonCode != dbcheck.ReasonNotSetUp {
		t.Fatalf("no id and no host = %s", raw)
	}
	for _, c := range []struct {
		err  error
		want string
	}{{keeper.ErrNotRunning, dbcheck.ReasonKeeperDown}, {keeper.ErrImpostor, dbcheck.ReasonKeeperDown}, {errors.New("disk on fire"), dbcheck.ReasonUnavailable}} {
		h := New(&fakeRepository{}, nil, testToken, false, WithRedisConnections(failingRedis{err: c.err}))
		_, res, raw := savedCheckCall(t, h, `{"kind":"redis","savedId":"any"}`)
		if res.ReasonCode != c.want {
			t.Fatalf("%v = %s, want %s", c.err, raw, c.want)
		}
		if strings.Contains(raw, "disk on fire") {
			t.Fatalf("answer carries a raw error text: %s", raw)
		}
	}
}

// failingRedis is a saved Redis store whose password cannot be opened.
type failingRedis struct {
	savedRedis
	err error
}

func (f failingRedis) Resolve(string) (redisconn.Input, error) { return redisconn.Input{}, f.err }

func TestCheckSavedMongoAndSQLUseTheSavedEntryOnly(t *testing.T) {
	h, _, _ := mongoCheckEnv(nil)
	code, res, raw := savedCheckCall(t, h, `{"kind":"mongo","savedId":"saved-1"}`)
	if code != http.StatusOK || !res.OK {
		t.Fatalf("saved mongo = %d %s", code, raw)
	}
	for _, leak := range []string{"mongo-pw-31", "reader_secret", "db01.corp.example"} {
		if strings.Contains(raw, leak) {
			t.Fatalf("answer leaks %q: %s", leak, raw)
		}
	}
	if _, res, raw := savedCheckCall(t, h, `{"kind":"mongo","savedId":"missing"}`); res.ReasonCode != dbcheck.ReasonNotSetUp {
		t.Fatalf("unknown saved mongo = %s", raw)
	}
}

func TestCheckSavedAndTypedChecksShareOneRateWindow(t *testing.T) {
	h := New(&fakeRepository{}, nil, testToken, false)
	limited := false
	for i := 0; i < 40 && !limited; i++ {
		code, _, _ := savedCheckCall(t, h, `{"kind":"redis"}`)
		limited = code == http.StatusTooManyRequests
	}
	if !limited {
		t.Fatal("the saved check is not rate limited")
	}
	if res := request(h, http.MethodPost, bbCheckPath, `{"kind":"redis"}`, true); res.Code != http.StatusTooManyRequests {
		t.Fatalf("the typed check has its own window: %d", res.Code)
	}
}
