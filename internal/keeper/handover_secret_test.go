package keeper

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"api-audit-explorer/internal/sqlconn"
)

const (
	redisUser   = "cache-reader"
	redisSecret = "Zx9!redis-typed-SECRET" //nolint:gosec // test value, not a real credential
)

const (
	typedMongoUser   = "audit-reader@corp"
	typedMongoSecret = "Qm7!mongo-typed-SECRET" //nolint:gosec // test value, not a real credential
)

type secretDocGot struct {
	*MongoHandoverSettings
	V                    int
	Kind, User, Password string
	Address              string
}

func secretTakeAs(c *Client, id string) (secretDocGot, error) {
	var raw json.RawMessage
	err := c.Call(context.Background(), OpSecretHandoverTake, HandoverArgs{ID: id}, &raw)
	var d secretDocGot
	if err == nil {
		err = json.Unmarshal(raw, &d)
	}
	return d, err
}

func mintSecret(t *testing.T, c *Client) SecretHandover {
	t.Helper()
	ho, err := c.HandoverSecret(context.Background(), "redis", redisUser, redisSecret)
	if err != nil || len(ho.ID) != 32 {
		t.Fatalf("mint: %+v %v", ho, err)
	}
	return ho
}

func (h *harness) noRedisSecret() {
	h.t.Helper()
	for _, s := range []string{redisSecret, redisUser} {
		if strings.Contains(h.log.String(), s) {
			h.t.Fatal("the audit log holds a typed secret value")
		}
	}
}

func TestSecretHandoverIsOneUse(t *testing.T) {
	h := newHarness(t, nil)
	ho := mintSecret(t, h.client)
	helper := h.helperClient("S-1-5-21-1000-1000-1000-500", 1)
	d, err := secretTakeAs(helper, ho.ID)
	if err != nil || d.V != 1 || d.Kind != "redis" || d.User != redisUser || d.Password != redisSecret {
		t.Fatalf("the helper did not get the secret: %v", err)
	}
	if _, err := secretTakeAs(helper, ho.ID); !isRefused(err) {
		t.Fatalf("a second take must be refused: %v", err)
	}
	if _, err := secretTakeAs(h.client, ho.ID); !isRefused(err) {
		t.Fatalf("a take by the person must be refused: %v", err)
	}
	if got := h.backend.secretHandovers().held(); got != 0 {
		t.Fatalf("the keeper still holds %d", got)
	}
}

func TestSecretHandoverExpires(t *testing.T) {
	h := newHarness(t, nil)
	var mu sync.Mutex
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	h.backend.secretHand = newHandoverStore(HandoverLife, func() time.Time { mu.Lock(); defer mu.Unlock(); return now })
	ho := mintSecret(t, h.client)
	mu.Lock()
	now = now.Add(HandoverLife + time.Second)
	mu.Unlock()
	if _, err := secretTakeAs(h.helperClient(testSID, 1), ho.ID); !isRefused(err) {
		t.Fatalf("an expired secret must be refused: %v", err)
	}
	if got := h.backend.secretHandovers().held(); got != 0 {
		t.Fatalf("an expired secret is still held: %d", got)
	}
}

func TestSecretHandoverWrongSessionRefusedAndNotConsumed(t *testing.T) {
	h := newHarness(t, nil)
	ho := mintSecret(t, h.client)
	other := h.helperClient(testSID, 2)
	_, errOther := secretTakeAs(other, ho.ID)
	_, errUnknown := secretTakeAs(other, "00000000000000000000000000000000")
	if !isRefused(errOther) || !isRefused(errUnknown) || errOther.Error() != errUnknown.Error() {
		t.Fatalf("another session: %v / %v", errOther, errUnknown)
	}
	if d, err := secretTakeAs(h.helperClient(testSID, 1), ho.ID); err != nil || d.Password != redisSecret {
		t.Fatalf("the real take failed after a wrong guess: %v", err)
	}
}

func TestSecretHandoverNotElevatedRefusedAndNotConsumed(t *testing.T) {
	h := newHarness(t, nil)
	ho := mintSecret(t, h.client)
	_, errUnknown := secretTakeAs(h.helperClient(testSID, 1), "00000000000000000000000000000000")
	plain := []*Client{
		h.client,
		h.clientAs(Caller{SID: "S-1-5-21-1000-1000-1000-2002", Name: `PC\guest`, PID: 6002, Session: 1}),
	}
	for i, c := range plain {
		d, err := secretTakeAs(c, ho.ID)
		if !isRefused(err) || d.Password != "" || err.Error() != errUnknown.Error() {
			t.Fatalf("caller %d: %v", i, err)
		}
	}
	if got := h.backend.secretHandovers().held(); got != 1 {
		t.Fatalf("a refused take used it up: held %d", got)
	}
	if d, err := secretTakeAs(h.helperClient("S-1-5-21-1000-1000-1000-500", 1), ho.ID); err != nil || d.Password != redisSecret {
		t.Fatalf("the elevated helper did not get it: %v", err)
	}
}

func TestSecretHandoverNotInLogs(t *testing.T) {
	h := newHarness(t, nil)
	var errs []string
	note := func(err error) {
		if err != nil {
			errs = append(errs, err.Error())
		}
	}
	// Failing mints that carry the secret, a good mint, failing takes and a good take.
	_, err := h.client.HandoverSecret(context.Background(), "memcached", redisUser, redisSecret)
	note(err)
	_, err = h.client.HandoverSecret(context.Background(), "redis", redisUser+" x", redisSecret)
	note(err)
	_, err = h.helperClient(testSID, 0).HandoverSecret(context.Background(), "redis", redisUser, redisSecret)
	note(err)
	ho := mintSecret(t, h.client)
	_, err = secretTakeAs(h.client, ho.ID)
	note(err)
	if _, err := secretTakeAs(h.helperClient(testSID, 1), ho.ID); err != nil {
		t.Fatal(err)
	}
	_, err = secretTakeAs(h.helperClient(testSID, 1), ho.ID)
	note(err)
	// A request that does not decode (an unknown field next to the secret).
	var out json.RawMessage
	note(h.client.Call(context.Background(), OpSecretHandover, map[string]string{"kind": "redis", "password": redisSecret, "x": "y"}, &out))
	if len(errs) != 6 {
		t.Fatalf("expected 6 failures, got %d: %v", len(errs), errs)
	}
	all := strings.Join(errs, "\n") + h.log.String()
	for _, s := range []string{redisSecret, redisUser, ho.ID} {
		if strings.Contains(all, s) {
			t.Fatal("an error text or the audit log holds a typed secret value or the id")
		}
	}
	if !strings.Contains(h.log.String(), OpSecretHandover) || !strings.Contains(h.log.String(), "redis") {
		t.Fatalf("the hand-over is not audited by kind:\n%s", h.log.String())
	}
}

func TestSecretHandoverIsSeparateFromSQL(t *testing.T) {
	h := newHarness(t, nil)
	rec := h.saveSQL(sqlconn.AuthSQL)
	sqlHo, err := NewSQLStore(h.client).HandoverSaved(context.Background(), SQLRef{ID: rec.ID})
	if err != nil {
		t.Fatal(err)
	}
	secHo := mintSecret(t, h.client) // must not evict the SQL one
	if h.backend.handovers().held() != 1 || h.backend.secretHandovers().held() != 1 {
		t.Fatal("the two stores are not independent")
	}
	helper := h.helperClient(testSID, 1)
	if _, err := secretTakeAs(helper, sqlHo.ID); !isRefused(err) {
		t.Fatalf("an SQL id was taken by the secret op: %v", err)
	}
	if _, err := takeAs(helper, secHo.ID); !isRefused(err) {
		t.Fatalf("a secret id was taken by the SQL op: %v", err)
	}
	if d, err := takeAs(helper, sqlHo.ID); err != nil || d.Password != sqlSecret {
		t.Fatalf("the SQL hand-over was lost: %v", err)
	}
	if d, err := secretTakeAs(helper, secHo.ID); err != nil || d.Password != redisSecret {
		t.Fatalf("the secret hand-over was lost: %v", err)
	}
}

func TestSecretHandoverRejectsBadInput(t *testing.T) {
	h := newHarness(t, nil)
	cases := []struct{ name, kind, user, pass string }{
		{"bad kind", "memcached", redisUser, redisSecret},
		{"mongo 129 bytes", "mongo", strings.Repeat("u", 129), redisSecret},
		{"mongo space", "mongo", "bad user", redisSecret},
		{"mongo empty password", "mongo", typedMongoUser, ""},
		{"empty kind", "", redisUser, redisSecret},
		{"empty password", "redis", redisUser, ""},
		{"long password", "redis", redisUser, strings.Repeat("p", 4097)},
		{"space", "redis", "bad user", redisSecret},
		{"newline", "redis", "bad\nuser", redisSecret},
		{"DEL", "redis", "bad\x7fuser", redisSecret},
		{"NUL", "redis", "bad\x00user", redisSecret},
		{"65 bytes", "redis", strings.Repeat("u", 65), redisSecret},
	}
	for _, tc := range cases {
		_, err := h.client.HandoverSecret(context.Background(), tc.kind, tc.user, tc.pass)
		var we *WireError
		if !errors.As(err, &we) || we.Code != CodeInvalid {
			t.Fatalf("%s: not refused as invalid: %v", tc.name, err)
		}
		for _, v := range []string{tc.user, tc.pass, tc.kind} {
			if len(v) > 3 && strings.Contains(we.Message, v) {
				t.Fatalf("%s: the refusal echoes a value", tc.name)
			}
		}
	}
	// The edges are accepted: no user, 64-byte user, 4096-byte password.
	for _, u := range []string{"", strings.Repeat("u", 64)} {
		if _, err := h.client.HandoverSecret(context.Background(), "redis", u, strings.Repeat("p", 4096)); err != nil {
			t.Fatalf("user %d bytes: %v", len(u), err)
		}
	}
	h.noRedisSecret()
}

func TestSecretHandoverWritesNoFile(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMP", tmp)
	t.Setenv("TEMP", tmp)
	t.Setenv("TMPDIR", tmp) // winok: TMP and TEMP (what Windows reads) are set on the lines beside it
	h := newHarness(t, nil)
	before, _ := os.ReadDir(tmp)
	ho := mintSecret(t, h.client)
	if d, err := secretTakeAs(h.helperClient(testSID, 1), ho.ID); err != nil || d.Password != redisSecret {
		t.Fatalf("take: %v", err)
	}
	if err := h.client.RevokeSecretHandover(context.Background(), ho.ID); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadDir(tmp)
	if len(after) != len(before) {
		t.Fatalf("the hand-over left %d new entries in the temp folder", len(after)-len(before))
	}
}

func TestSecretHandoverAnswerHoldsNoSecret(t *testing.T) {
	h := newHarness(t, nil)
	var raw json.RawMessage
	err := h.client.Call(context.Background(), OpSecretHandover, SecretHandoverArgs{Kind: "redis", User: redisUser, Password: redisSecret}, &raw)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil || len(m) != 1 || m["id"] == nil {
		t.Fatalf("the answer is not just the id: %s", raw)
	}
	if strings.Contains(h.wire.String(), redisSecret) || strings.Contains(h.wire.String(), redisUser) {
		t.Fatal("a keeper answer carried the secret")
	}
	h.noSecrets()
	h.noRedisSecret()
}

var typedMongoSettings = MongoHandoverSettings{TLSMode: "custom", CAFile: `C:\mongo\Ca.pem`, AuthSource: "ops"}

func mintMongo(t *testing.T, c *Client) SecretHandover {
	t.Helper()
	ho, err := c.HandoverMongoSecret(context.Background(), "localhost:27017", typedMongoUser, typedMongoSecret, typedMongoSettings)
	if err != nil || len(ho.ID) != 32 {
		t.Fatalf("mint: %+v %v", ho, err)
	}
	return ho
}

func TestBL1040SecretHandoverMongoOneUse(t *testing.T) {
	h := newHarness(t, nil)
	ho := mintMongo(t, h.client)
	helper := h.helperClient("S-1-5-21-1000-1000-1000-500", 1)
	d, err := secretTakeAs(helper, ho.ID)
	if err != nil || d.V != 3 || d.Kind != "mongo" || d.User != typedMongoUser || d.Password != typedMongoSecret || d.Address != "localhost:27017" ||
		d.MongoHandoverSettings == nil || *d.MongoHandoverSettings != typedMongoSettings {
		t.Fatalf("the helper did not get the secret: %v", err)
	}
	if _, err := secretTakeAs(helper, ho.ID); !isRefused(err) {
		t.Fatalf("a second take must be refused: %v", err)
	}
	if got := h.backend.secretHandovers().held(); got != 0 {
		t.Fatalf("the keeper still holds %d", got)
	}
	// A 128-byte user is accepted for mongo; the Redis cap stays 64.
	if _, err := h.client.HandoverMongoSecret(context.Background(), "localhost:27017", strings.Repeat("u", 128), typedMongoSecret, typedMongoSettings); err != nil {
		t.Fatalf("128-byte mongo user: %v", err)
	}
	if _, err := h.client.HandoverSecret(context.Background(), "redis", strings.Repeat("u", 65), redisSecret); err == nil {
		t.Fatal("a 65-byte redis user must stay refused")
	}
}

func TestSecretHandoverMongoKindIsSeparateFromRedis(t *testing.T) {
	h := newHarness(t, nil)
	helper := h.helperClient("S-1-5-21-1000-1000-1000-500", 1)
	// The kind comes back in the document, so a helper that wants redis can see this id is not one.
	// (The store holds one secret per person, so each is taken before the next is minted.)
	mongoHo := mintMongo(t, h.client)
	d, err := secretTakeAs(helper, mongoHo.ID)
	if err != nil || d.Kind != "mongo" || d.Kind == "redis" || d.Password != typedMongoSecret {
		t.Fatalf("the mongo id did not carry the mongo kind: %+v %v", d, err)
	}
	redisHo := mintSecret(t, h.client)
	r, err := secretTakeAs(helper, redisHo.ID)
	if err != nil || r.Kind != "redis" || r.Password != redisSecret {
		t.Fatalf("the redis id was disturbed: %+v %v", r, err)
	}
	if _, err := secretTakeAs(helper, mongoHo.ID); !isRefused(err) {
		t.Fatalf("the used mongo id must not open anything now: %v", err)
	}
}

func TestSecretHandoverMongoNotInLogs(t *testing.T) {
	h := newHarness(t, nil)
	ho := mintMongo(t, h.client)
	if _, err := secretTakeAs(h.helperClient(testSID, 1), ho.ID); err != nil {
		t.Fatal(err)
	}
	_, errBad := h.client.HandoverMongoSecret(context.Background(), "localhost:27017", typedMongoUser+" x", typedMongoSecret, typedMongoSettings)
	if errBad == nil {
		t.Fatal("a bad user must be refused")
	}
	all := errBad.Error() + h.log.String()
	for _, s := range []string{typedMongoSecret, typedMongoUser, ho.ID} {
		if strings.Contains(all, s) {
			t.Fatal("an error text or the audit log holds a typed secret value or the id")
		}
	}
	if !strings.Contains(h.log.String(), OpSecretHandover) || !strings.Contains(h.log.String(), "mongo") {
		t.Fatalf("the hand-over is not audited by kind:\n%s", h.log.String())
	}
}

// Mongo has the helper's own caps (256-byte password, a user is required); Redis keeps its looser rules.
func TestOkSecretArgsMongoCaps(t *testing.T) {
	cases := []struct {
		name string
		a    SecretHandoverArgs
		want bool
	}{
		{"mongo ok", SecretHandoverArgs{Kind: "mongo", User: "u", Password: "p", Address: "localhost:27017", MongoHandoverSettings: &typedMongoSettings}, true},
		{"mongo password at cap", SecretHandoverArgs{Kind: "mongo", User: "u", Password: strings.Repeat("a", 256), Address: "localhost:27017", MongoHandoverSettings: &typedMongoSettings}, true},
		{"mongo password over cap", SecretHandoverArgs{Kind: "mongo", User: "u", Password: strings.Repeat("a", 257), Address: "localhost:27017", MongoHandoverSettings: &typedMongoSettings}, false},
		{"mongo empty user", SecretHandoverArgs{Kind: "mongo", Password: "p", Address: "localhost:27017", MongoHandoverSettings: &typedMongoSettings}, false},
		{"mongo empty password", SecretHandoverArgs{Kind: "mongo", User: "u", Address: "localhost:27017", MongoHandoverSettings: &typedMongoSettings}, false},
		{"mongo no address", SecretHandoverArgs{Kind: "mongo", User: "u", Password: "p", MongoHandoverSettings: &typedMongoSettings}, false},
		{"mongo no settings", SecretHandoverArgs{Kind: "mongo", User: "u", Password: "p", Address: "localhost:27017"}, false},
		{"redis long password", SecretHandoverArgs{Kind: "redis", Password: strings.Repeat("a", 4096)}, true},
		{"redis empty user", SecretHandoverArgs{Kind: "redis", Password: "p"}, true},
		{"redis over cap", SecretHandoverArgs{Kind: "redis", Password: strings.Repeat("a", 4097)}, false},
		{"sql is not a kind", SecretHandoverArgs{Kind: "sql", User: "u", Password: "p"}, false},
	}
	for _, c := range cases {
		if got := okSecretArgs(c.a); got != c.want {
			t.Errorf("%s: okSecretArgs = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestBL1040OkSecretArgsValidatesMongoSettings(t *testing.T) {
	for _, tc := range []struct {
		name     string
		settings MongoHandoverSettings
		want     bool
	}{
		{"default", MongoHandoverSettings{}, true},
		{"system", MongoHandoverSettings{TLSMode: "system", AuthSource: "ops"}, true},
		{"unknown mode", MongoHandoverSettings{TLSMode: "strict"}, false},
		{"path with off", MongoHandoverSettings{TLSMode: "off", CAFile: `C:\mongo\ca.pem`}, false},
		{"custom missing path", MongoHandoverSettings{TLSMode: "custom"}, false},
		{"custom relative path", MongoHandoverSettings{TLSMode: "custom", CAFile: "ca.pem"}, false},
		{"custom share", MongoHandoverSettings{TLSMode: "custom", CAFile: `\\mongo\certs\ca.pem`}, false},
		{"custom path at cap", MongoHandoverSettings{TLSMode: "custom", CAFile: `C:\` + strings.Repeat("a", 257)}, true},
		{"custom path over cap", MongoHandoverSettings{TLSMode: "custom", CAFile: `C:\` + strings.Repeat("a", 258)}, false},
		{"invalid auth source", MongoHandoverSettings{AuthSource: "ops.db"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := SecretHandoverArgs{Kind: "mongo", User: typedMongoUser, Password: typedMongoSecret, Address: "localhost:27017",
				MongoHandoverSettings: &tc.settings}
			if got := okSecretArgs(a); got != tc.want {
				t.Errorf("okSecretArgs = %v, want %v", got, tc.want)
			}
		})
	}
}
