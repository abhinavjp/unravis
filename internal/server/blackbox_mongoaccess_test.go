package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"api-audit-explorer/internal/audit"
	"api-audit-explorer/internal/bbmongo"
	"api-audit-explorer/internal/history"
	"api-audit-explorer/internal/keeper"
)

const (
	mongoCredPath  = "/api/blackbox/this-pc/mongo/credential" //nolint:gosec // a URL path, not a credential
	mongoTestPath  = "/api/blackbox/this-pc/mongo/test"
	mongoClearPath = "/api/blackbox/this-pc/mongo/credential/clear"
	mongoAddr      = "localhost:27017"
	mongoOKAnswer  = `{"ok":true,"databases":3}`
)

var (
	mongoPlantedAddr = "mongodb://" + plantedUser + ":" + plantedSecret + "@localhost:27017"
	mongoBody        = mongoBodyFor(mongoAddr, "", false)
)

func mongoBodyFor(addr, authDB string, wide bool) string {
	return fmt.Sprintf(`{"address":%q,"user":%q,"password":%q,"authDb":%q,"acceptWide":%v}`, addr, plantedUser, plantedSecret, authDB, wide)
}

var mongoHelperReasons = []string{"mongo-credential-invalid", "mongo-user-invalid", "mongo-address-invalid", "mongo-address-not-local", "mongo-unreachable",
	"mongo-auth-refused", "mongo-role-too-wide", "mongo-cannot-read", "mongo-not-trusted", "mongo-no-auth-needed", "mongo-credential-save", "login-handover"}

// BL-1040: both actions validate and pass acceptance to the helper. Test only has no save or acceptance audit.
func TestBL1040MongoTestOnlyAndStartRecordingShareRemoteRule(t *testing.T) {
	const host = "203.0.113.9"
	const endpoint = host + ":27019"
	for _, path := range []string{mongoTestPath, mongoCredPath} {
		t.Run(path, func(t *testing.T) {
			answer := mongoOKAnswer
			if path == mongoCredPath {
				answer = `{"ok":true,"databases":3,"remotePinSaved":true}`
			}
			r := newRedisEnv(t, answer)
			body := addMongoFields(mongoBodyFor(endpoint, "ops", false), `"tlsMode":"off"`)
			res := r.post(path, body)
			if res.Code != http.StatusBadRequest || !strings.Contains(res.Body.String(), `"reason":"mongo-remote-warning"`) ||
				!strings.Contains(res.Body.String(), bbmongo.RemoteWarning) || !strings.Contains(res.Body.String(), bbmongo.RemotePlainWarning) {
				t.Fatalf("before acceptance: %d %s", res.Code, res.Body)
			}
			if len(r.elev.calls()) != 0 || r.keeper.handoverCount() != 0 {
				t.Fatal("a refusal reached the keeper or helper")
			}
			res = r.post(path, acceptMongoWarning(body, mongoWarningToken(t, res)))
			argv := fmt.Sprint(r.elev.calls())
			if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), bbmongo.RemotePlainWarning) ||
				!strings.Contains(argv, "--accept-remote") || !strings.Contains(argv, endpoint) ||
				strings.Contains(argv, "--test-only") != (path == mongoTestPath) {
				t.Fatalf("after acceptance: %d %s, argv %s", res.Code, res.Body, argv)
			}
			log := r.log.String()
			var events []string
			for _, line := range strings.Split(log, "\n") {
				if strings.Contains(line, "other-server warning accepted") {
					events = append(events, line)
				}
			}
			if path == mongoTestPath {
				if len(events) != 0 || strings.Contains(log, "blackbox_mongo_credential_saved") {
					t.Fatal("Test only was logged as a save")
				}
			} else if len(events) != 1 || !strings.Contains(events[0], "source=mongo") ||
				!strings.Contains(events[0], "host="+host+" ") || !strings.Contains(events[0], "encryption=off") ||
				strings.Contains(events[0], endpoint) {
				t.Errorf("wrong fallback audit entries: %v", events)
			}
			assertNoSecret(t, map[string]string{"body": res.Body.String(), "argv": argv, "log": log})
		})
	}
}

// BL-1040: acceptance still has to be supplied when the address comes from a saved connection.
func TestBL1040MongoSavedConnectionNeedsExplicitAcceptance(t *testing.T) {
	for _, path := range []string{mongoTestPath, mongoCredPath} {
		store := &fakeMongoSaved{rec: savedMongoRec("mongodb://203.0.113.9:27017/?tls=true")}
		b, k := savedMongoEnv(t, store)
		const body = `{"savedId":"m1"}`
		res := b.post(path, body)
		if res.Code != http.StatusBadRequest || !strings.Contains(res.Body.String(), "mongo-remote-warning") || store.resolved != 0 || k.handoverCount() != 0 {
			t.Fatalf("%s resolved a secret before acceptance: %d %s", path, res.Code, res.Body)
		}
		res = b.post(path, acceptMongoWarning(body, mongoWarningToken(t, res)))
		if res.Code != http.StatusOK || k.handoverCount() != 1 {
			t.Fatalf("%s did not proceed with an explicit acceptance: %d %s", path, res.Code, res.Body)
		}
	}
}

// BL-1040: a keeper-held login is handed over only for the exact accepted endpoint.
func TestBL1040MongoHeldConnectionPassesAcceptedEndpoint(t *testing.T) {
	const address = "203.0.113.9:27018"
	store := &fakeMongoSaved{rec: savedMongoRec("mongodb://" + address + "/?tls=true"), held: true}
	b, k := savedMongoEnv(t, fakeMongoSavedHolder{store})
	const body = `{"savedId":"m1"}`
	warning := b.post(mongoCredPath, body)
	res := b.post(mongoCredPath, acceptMongoWarning(body, mongoWarningToken(t, warning)))
	if res.Code != http.StatusOK || k.handoverCount() != 0 || len(store.handed) != 1 || store.handed[0] != "m1" || store.acceptedAddress != address {
		t.Fatalf("keeper handover did not receive the acceptance: %d %s", res.Code, res.Body)
	}
}

// BL-1040: a helper that recorded the acceptance in the administrator history needs no app log fallback.
func TestBL1040MongoAcceptanceAuditIsNotDuplicated(t *testing.T) {
	r := newRedisEnv(t, `{"ok":true,"databases":3,"remotePinSaved":true,"remoteAuditRecorded":true}`)
	body := addMongoFields(mongoBodyFor("203.0.113.9:27019", "", false), `"tlsMode":"system"`)
	warning := r.post(mongoCredPath, body)
	res := r.post(mongoCredPath, acceptMongoWarning(body, mongoWarningToken(t, warning)))
	if res.Code != http.StatusOK || strings.Contains(r.log.String(), "other-server warning accepted") || strings.Contains(res.Body.String(), "auditWarning") ||
		!strings.Contains(fmt.Sprint(r.elev.calls()), "--mongo-tls system") {
		t.Fatalf("helper audit was duplicated or Encryption was dropped: %d %s", res.Code, res.Body)
	}
}

// assertNoSecret fails for every place that holds the planted user, password or helper text.
func assertNoSecret(t *testing.T, where map[string]string) {
	t.Helper()
	for place, text := range where {
		for _, secret := range []string{plantedSecret, plantedUser, "LEAK-ME"} {
			if strings.Contains(text, secret) {
				t.Errorf("a planted value is in the %s: %s", place, text)
			}
		}
	}
}

func TestMongoCredentialRouteNeverEchoesSecret(t *testing.T) {
	type tc struct {
		name, answer, body string
		keeperErr          error
		wantCode           int
	}
	cases := []tc{{name: "success", answer: mongoOKAnswer, body: mongoBody, wantCode: http.StatusOK}}
	for _, reason := range mongoHelperReasons {
		cases = append(cases, tc{name: reason, answer: helperFailure(reason), body: mongoBody, wantCode: http.StatusUnprocessableEntity})
	}
	cases = append(cases,
		tc{name: "keeper stopped", answer: mongoOKAnswer, body: mongoBody, keeperErr: keeper.ErrNotRunning, wantCode: http.StatusServiceUnavailable},
		tc{name: "keeper plain error", answer: mongoOKAnswer, body: mongoBody, keeperErr: errors.New("boom " + plantedSecret + " " + plantedUser), wantCode: http.StatusBadGateway},
		tc{name: "address with userinfo", body: mongoBodyFor(mongoPlantedAddr, "", false), wantCode: http.StatusBadRequest},
		tc{name: "address with userinfo and scheme", body: mongoBodyFor(strings.TrimPrefix(mongoPlantedAddr, "mongodb://"), "", false), wantCode: http.StatusBadRequest},
		tc{name: "host not on this PC", body: mongoBodyFor("db.example.test:27017", "", false), wantCode: http.StatusBadRequest},
		tc{name: "remote ip", body: mongoBodyFor("10.1.2.3:27017", "", false), wantCode: http.StatusBadRequest},
		tc{name: "loopback ip and upper case localhost", body: mongoBodyFor("LOCALHOST:27017", "", false), answer: mongoOKAnswer, wantCode: http.StatusOK},
		tc{name: "invalid user", body: strings.Replace(mongoBody, plantedUser, plantedUser+" x", 1), wantCode: http.StatusBadRequest},
		tc{name: "invalid password", body: strings.Replace(mongoBody, plantedSecret, plantedSecret+`\n`, 1), wantCode: http.StatusBadRequest},
		tc{name: "invalid auth db", body: mongoBodyFor(mongoAddr, "a.b"+plantedSecret, false), wantCode: http.StatusBadRequest},
		tc{name: "unknown field", body: strings.Replace(mongoBody, `"acceptWide"`, `"x":1,"acceptWide"`, 1), wantCode: http.StatusBadRequest},
	)
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newRedisEnv(t, c.answer)
			r.keeper.err = c.keeperErr
			res := r.post(mongoCredPath, c.body)
			if res.Code != c.wantCode {
				t.Fatalf("code %d, want %d: %s", res.Code, c.wantCode, res.Body)
			}
			assertNoSecret(t, map[string]string{
				"body": res.Body.String(), "headers": fmt.Sprint(res.Header()), "argv": fmt.Sprint(r.elev.calls()), "log": r.log.String(),
			})
			if c.wantCode == http.StatusOK {
				if strings.TrimSpace(res.Body.String()) != `{"databases":3,"ok":true}` {
					t.Errorf("success answer %s", res.Body)
				}
				if !strings.Contains(r.log.String(), "blackbox_mongo_credential_saved") || !strings.Contains(r.log.String(), "hasUser=true") {
					t.Errorf("log %s", r.log)
				}
			}
			for _, h := range r.keeper.handed {
				if h != [3]string{"mongo", plantedUser, plantedSecret} {
					t.Errorf("the keeper was handed %q", h)
				}
			}
		})
	}
}

func TestBL1040MongoRouteWordsKeeperTicketMismatch(t *testing.T) {
	const reason = "mongo-handover-mismatch"
	const sentence = "The Blackbox and Unravis disagree about this connection's settings or versions. Update both to the same version, then try again. Nothing was saved."
	r := newRedisEnv(t, helperFailure(reason))
	res := r.post(mongoCredPath, mongoBody)
	var failure bbFailure
	decodeBody(t, res, &failure)
	if res.Code != http.StatusUnprocessableEntity || failure.Reason != reason || failure.What != sentence || failure.Error != sentence {
		t.Fatalf("wrong mismatch response: %d %s", res.Code, res.Body)
	}
	assertNoSecret(t, map[string]string{"body": res.Body.String()})
}

func TestMongoCredentialRefusesAHostThatIsNotThisPCBeforeAnythingIsSent(t *testing.T) {
	for addr, reason := range map[string]string{
		"db.example.test:27017": "mongo-remote-encryption-needed",
		"10.1.2.3:27017":        "mongo-remote-encryption-needed",
		"[2001:db8::1]:27017":   "mongo-address-not-local",
		"[::1]:27017":           "mongo-address-not-local",
		"mongodb://[::1]:27017": "mongo-address-not-local",
		"169.254.169.254:27017": "mongo-address-not-local",
	} {
		r := newRedisEnv(t, mongoOKAnswer)
		res := r.post(mongoCredPath, mongoBodyFor(addr, "", false))
		if res.Code != http.StatusBadRequest || !strings.Contains(res.Body.String(), `"reason":"`+reason+`"`) {
			t.Errorf("%s: code %d, body %s", addr, res.Code, res.Body)
		}
		if len(r.keeper.handed) != 0 || len(r.elev.calls()) != 0 {
			t.Errorf("%s: the login went on (keeper %d, prompts %d)", addr, len(r.keeper.handed), len(r.elev.calls()))
		}
	}
}

func TestMongoCredentialRouteRevokesOnFailure(t *testing.T) {
	check := func(t *testing.T, r *redisEnv) {
		t.Helper()
		r.keeper.mu.Lock()
		defer r.keeper.mu.Unlock()
		if len(r.keeper.revoked) != 1 || r.keeper.revoked[0] != redisHandoffID || !r.keeper.revokeLive[0] {
			t.Errorf("revoked %v (live %v)", r.keeper.revoked, r.keeper.revokeLive)
		}
	}
	for name, answer := range map[string]string{"helper failure": helperFailure("mongo-auth-refused"), "success": mongoOKAnswer} {
		t.Run(name, func(t *testing.T) {
			r := newRedisEnv(t, answer)
			r.post(mongoCredPath, mongoBody)
			check(t, r)
		})
	}
	t.Run("nothing to revoke when the keeper refuses", func(t *testing.T) {
		r := newRedisEnv(t, mongoOKAnswer)
		r.keeper.err = errors.New("no")
		r.post(mongoCredPath, mongoBody)
		if len(r.keeper.revoked) != 0 || len(r.elev.calls()) != 0 {
			t.Errorf("revoked %v, helper calls %v", r.keeper.revoked, r.elev.calls())
		}
	})
}

func TestMongoCredentialRouteWideNeedsAccept(t *testing.T) {
	// rc.90: a login with more than read rights is saved without any flag; the answer carries the warning.
	const wideAnswer = `{"ok":true,"databases":2,"wideWarned":true,"warnings":[{"code":"wide-rights","text":"This MongoDB user can do more than read server figures. Extra capabilities include writing database documents. Unravis still only reads."}]}`
	r := newRedisEnv(t, wideAnswer)
	res := r.post(mongoCredPath, mongoBody)
	body := res.Body.String()
	if res.Code != http.StatusOK || !strings.Contains(body, `"ok":true`) || !strings.Contains(body, `"wideWarned":true`) ||
		!strings.Contains(body, `"code":"wide-rights"`) || !strings.Contains(body, "Unravis still only reads") {
		t.Fatalf("%d %s", res.Code, res.Body)
	}
	if got := fmt.Sprint(r.elev.calls()); strings.Contains(got, "--accept-wide") {
		t.Errorf("the helper was told to accept wide rights unasked: %s", got)
	}
	// An answer with no warning carries none.
	r = newRedisEnv(t, mongoOKAnswer)
	if res := r.post(mongoCredPath, mongoBody); res.Code != http.StatusOK || strings.Contains(res.Body.String(), "wide-rights") {
		t.Fatalf("%d %s", res.Code, res.Body)
	}
	// The old field is still accepted and still passes the old flag along, harmlessly.
	r = newRedisEnv(t, mongoOKAnswer)
	if res := r.post(mongoCredPath, mongoBodyFor(mongoAddr, "ops", true)); res.Code != http.StatusOK {
		t.Fatalf("%d %s", res.Code, res.Body)
	}
	want := fmt.Sprint([]string{"set-mongo-credentials", "--json", "--secret-handover", redisHandoffID, "--keeper-pipe", redisPipe,
		"--mongo-address", mongoAddr, "--auth-db", "ops", "--accept-wide"})
	if got := r.elev.calls(); len(got) != 1 || fmt.Sprint(got[0]) != want {
		t.Errorf("argv %v, want %s", got, want)
	}
}

func TestMongoCredentialRouteWithoutKeeperUsesThePrivatePipe(t *testing.T) {
	// A PC set up only for one person has no key keeper: the typed login goes to the helper over the app's one-time pipe instead.
	b := newBBEnv(t, nil)
	res := b.post(mongoCredPath, mongoBody)
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"ok":true`) {
		t.Errorf("%d %s", res.Code, res.Body)
	}
	assertNoSecret(t, map[string]string{"body": res.Body.String()})
	if got := b.pc.callLog(); len(got) != 1 || got[0] != "set-mongo-credentials" {
		t.Errorf("the PC calls were %v", got)
	}
}

func TestMongoCredentialRouteValidatesBeforeKeeper(t *testing.T) {
	for name, body := range map[string]string{ //nolint:gosec // planted secrets for the leak test
		"no address":    `{"user":"u","password":"pw"}`,
		"no user":       `{"address":"localhost:27017","password":"pw"}`,
		"no password":   `{"address":"localhost:27017","user":"u"}`,
		"long user":     `{"address":"localhost:27017","user":"` + strings.Repeat("u", 129) + `","password":"pw"}`,
		"long password": `{"address":"localhost:27017","user":"u","password":"` + strings.Repeat("p", 257) + `"}`,
		"too long body": `{"address":"localhost:27017","user":"u","password":"` + strings.Repeat("p", 3000) + `"}`,
		"srv address":   `{"address":"mongodb+srv://localhost","user":"u","password":"pw"}`,
		"not json":      `password=pw`,
	} {
		t.Run(name, func(t *testing.T) {
			r := newRedisEnv(t, mongoOKAnswer)
			res := r.post(mongoCredPath, body)
			if res.Code < 400 || res.Code >= 500 {
				t.Errorf("code %d: %s", res.Code, res.Body)
			}
			if r.keeper.handoverCount() != 0 || len(r.elev.calls()) != 0 {
				t.Error("the keeper or the helper was reached")
			}
		})
	}
	r := newRedisEnv(t, mongoOKAnswer)
	big := httptest.NewRequest(http.MethodPost, mongoCredPath, strings.NewReader(`{"password":"`+strings.Repeat("x", 3<<10)+`"}`))
	big.ContentLength = -1
	big.Header.Set("X-Audit-Token", testToken)
	big.Header.Set("Content-Type", "application/json")
	if res := r.e.serve(big); res.Code != http.StatusRequestEntityTooLarge || strings.Contains(res.Body.String(), "xxxx") {
		t.Errorf("chunked: %d %s", res.Code, res.Body)
	}
}

func TestMongoClearRoute(t *testing.T) {
	r := newRedisEnv(t, `{"ok":true}`)
	res := r.post(mongoClearPath, "")
	if res.Code != http.StatusOK || strings.TrimSpace(res.Body.String()) != `{"ok":true}` {
		t.Fatalf("%d %s", res.Code, res.Body)
	}
	if got := r.elev.calls(); len(got) != 1 || fmt.Sprint(got[0]) != "[clear-mongo-credentials --json]" {
		t.Errorf("argv %v", got)
	}
	if r.keeper.handoverCount() != 0 || len(r.keeper.revoked) != 0 {
		t.Error("the keeper was called")
	}
	r = newRedisEnv(t, helperFailure("mongo-credential-save"))
	if res := r.post(mongoClearPath, ""); res.Code != http.StatusUnprocessableEntity || strings.Contains(res.Body.String(), "LEAK-ME") {
		t.Errorf("%d %s", res.Code, res.Body)
	}
}

func TestMongoCredentialSimKeepsNothing(t *testing.T) {
	b := newBBEnvWith(t, nil, func(h *handler) { h.redisKeeper = &fakeSecretKeeper{} })
	res := b.post(mongoCredPath, mongoBody)
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"databases":3`) {
		t.Fatalf("%d %s", res.Code, res.Body)
	}
	if dump := fmt.Sprintf("%+v", b.pc.calls) + fmt.Sprintf("%+v", b.pc.cfg); strings.Contains(dump, plantedSecret) || strings.Contains(dump, plantedUser) {
		t.Errorf("the pretend PC holds the credential: %s", dump)
	}
	if got := b.pc.callLog(); got[len(got)-1] != "set-mongo-credentials" {
		t.Errorf("calls %v", got)
	}
}

// TestBlackboxRouteWalkPlantedSecrets saves a planted Redis password and a planted Mongo login, then asks every Blackbox route and
// looks for the planted values in each answer, its headers and the log.
func TestBlackboxRouteWalkPlantedSecrets(t *testing.T) {
	r := newRedisEnv(t, `{"ok":true,"databases":3}`)
	for _, step := range []struct{ path, body string }{{redisCredPath, plantedBody}, {mongoCredPath, mongoBody}} {
		if res := r.post(step.path, step.body); res.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", step.path, res.Code, res.Body)
		}
	}
	checks := map[string]bool{"/api/blackbox/this-pc/redis/check": true, "/api/blackbox/this-pc/mongo/check": true,
		redisClearPath: true, mongoClearPath: true}
	walked := 0
	for _, c := range routeCases {
		isGet := c.allow == http.MethodGet && strings.HasPrefix(c.path, "/api/blackbox/")
		if !isGet && !checks[c.path] {
			continue
		}
		method := c.allow
		if checks[c.path] {
			method = http.MethodPost
		}
		res := r.e.json(method, c.path, "")
		walked++
		assertNoSecret(t, map[string]string{method + " " + c.path: res.Body.String() + fmt.Sprint(res.Header())})
	}
	assertNoSecret(t, map[string]string{"log": r.log.String(), "argv": fmt.Sprint(r.elev.calls())})
	if walked < 6 {
		t.Errorf("only %d routes walked", walked)
	}
}

// fakeMongoSaved is a saved Mongo list with one record. A password in it is the planted one; held makes it answer as the keeper does.
type fakeMongoSaved struct {
	rec             history.Recent
	held            bool
	resolved        int
	handed          []string
	acceptedAddress string
}

func (f *fakeMongoSaved) Describe(id string) (history.Recent, error) {
	if id != f.rec.ID {
		return history.Recent{}, errors.New("not found")
	}
	return f.rec, nil
}

func (f *fakeMongoSaved) Resolve(in audit.ConnectionInput) (audit.ConnectionInput, error) {
	f.resolved++
	if f.held {
		return audit.ConnectionInput{}, keeper.ErrKeeperHeld
	}
	in.Password = plantedSecret
	in.SavedConnectionID = ""
	return in, nil
}

type fakeMongoSavedHolder struct{ *fakeMongoSaved }

func (f fakeMongoSavedHolder) HandoverSaved(_ context.Context, id string) (keeper.SecretHandover, error) {
	f.handed = append(f.handed, id)
	return keeper.SecretHandover{ID: redisHandoffID, Pipe: redisPipe}, nil
}

func (f fakeMongoSavedHolder) HandoverSavedRemote(ctx context.Context, id, address string) (keeper.SecretHandover, error) {
	f.acceptedAddress = address
	return f.HandoverSaved(ctx, id)
}

func savedMongoRec(uri string) history.Recent {
	return history.Recent{ID: "m1", Label: "Local", URI: uri, Username: plantedUser, HasCredentials: true}
}

func savedMongoEnv(t *testing.T, store bbMongoSavedStore) (*bbEnv, *fakeSecretKeeper) {
	t.Helper()
	k := &fakeSecretKeeper{}
	b := newBBEnvWith(t, nil, func(h *handler) { h.redisKeeper = k; h.mongoSaved = store })
	return b, k
}

func TestMongoSavedIDRefusesBeforeAnyHandover(t *testing.T) {
	for name, uri := range map[string]string{ //nolint:gosec // fake connection strings the test checks never leak
		"remote host":        "mongodb://db.example.test:27017",
		"remote ip":          "mongodb://10.1.2.3:27017/?authSource=admin",
		"srv":                "mongodb+srv://localhost",
		"srv upper case":     "MONGODB+SRV://cluster.example.test",
		"two hosts":          "mongodb://localhost:27017,db2.example.test:27017",
		"two local hosts":    "mongodb://localhost:27017,localhost:27018",
		"remote second host": "mongodb://user@localhost:27017,10.1.2.3:27017/db",
		"remote first host":  "mongodb://db.example.test:27017,localhost:27017",
		"ipv6 loopback":      "mongodb://[::1]:27017",
		"remote with user":   "mongodb://x:y@db.example.test:27017",
		"empty host":         "mongodb://",
	} {
		t.Run(name, func(t *testing.T) {
			store := &fakeMongoSaved{rec: savedMongoRec(uri)}
			b, k := savedMongoEnv(t, store)
			res := b.post(mongoCredPath, `{"savedId":"m1"}`)
			if res.Code != http.StatusBadRequest {
				t.Fatalf("code %d: %s", res.Code, res.Body)
			}
			if store.resolved != 0 || k.handoverCount() != 0 || len(b.pc.callLog()) != 0 {
				t.Errorf("something was reached: resolved %d, keeper %d, pc %v", store.resolved, k.handoverCount(), b.pc.callLog())
			}
			assertNoSecret(t, map[string]string{"body": res.Body.String(), "headers": fmt.Sprint(res.Header())})
		})
	}
}

func TestMongoSavedIDWithTypedValuesIsRefused(t *testing.T) {
	for name, body := range map[string]string{
		"password": `{"savedId":"m1","password":"` + plantedSecret + `"}`,
		"user":     `{"savedId":"m1","user":"` + plantedUser + `"}`,
		"both":     `{"savedId":"m1","user":"` + plantedUser + `","password":"` + plantedSecret + `"}`,
		"address":  `{"savedId":"m1","address":"localhost:27017"}`,
		"auth db":  `{"savedId":"m1","authDb":"ops"}`,
	} {
		t.Run(name, func(t *testing.T) {
			store := &fakeMongoSaved{rec: savedMongoRec("mongodb://localhost:27017")}
			b, k := savedMongoEnv(t, store)
			res := b.post(mongoCredPath, body)
			if res.Code != http.StatusBadRequest {
				t.Fatalf("code %d: %s", res.Code, res.Body)
			}
			if store.resolved != 0 || k.handoverCount() != 0 || len(b.pc.callLog()) != 0 {
				t.Error("something was reached")
			}
			assertNoSecret(t, map[string]string{"body": res.Body.String(), "headers": fmt.Sprint(res.Header())})
		})
	}
}

func TestMongoSavedIDLocalRecordIsUsed(t *testing.T) {
	t.Run("password readable here goes to the keeper", func(t *testing.T) {
		store := &fakeMongoSaved{rec: savedMongoRec("mongodb://localhost")}
		b, k := savedMongoEnv(t, store)
		res := b.post(mongoCredPath, `{"savedId":"m1"}`)
		if res.Code != http.StatusOK || strings.TrimSpace(res.Body.String()) != `{"databases":3,"ok":true}` {
			t.Fatalf("%d %s", res.Code, res.Body)
		}
		if k.handoverCount() != 1 {
			t.Errorf("keeper hand-overs %d", k.handoverCount())
		}
		assertNoSecret(t, map[string]string{"body": res.Body.String(), "headers": fmt.Sprint(res.Header())})
	})
	t.Run("password held by the keeper never reaches this process", func(t *testing.T) {
		store := &fakeMongoSaved{rec: savedMongoRec("mongodb://localhost:27018/?tls=false"), held: true}
		b, k := savedMongoEnv(t, fakeMongoSavedHolder{store})
		res := b.post(mongoCredPath, `{"savedId":"m1"}`)
		if res.Code != http.StatusOK {
			t.Fatalf("%d %s", res.Code, res.Body)
		}
		if k.handoverCount() != 0 || len(store.handed) != 1 || store.handed[0] != "m1" {
			t.Errorf("typed hand-overs %d, saved hand-overs %v", k.handoverCount(), store.handed)
		}
		assertNoSecret(t, map[string]string{"body": res.Body.String(), "headers": fmt.Sprint(res.Header())})
	})
	t.Run("held password with no way to hand it over fails closed", func(t *testing.T) {
		store := &fakeMongoSaved{rec: savedMongoRec("mongodb://localhost:27017"), held: true}
		b, k := savedMongoEnv(t, store)
		res := b.post(mongoCredPath, `{"savedId":"m1"}`)
		if res.Code < 400 || k.handoverCount() != 0 || len(b.pc.callLog()) != 0 {
			t.Errorf("%d %s", res.Code, res.Body)
		}
	})
}

func TestMongoSavedAddress(t *testing.T) {
	for uri, want := range map[string]string{
		"mongodb://localhost":                 "localhost:27017",
		"mongodb://localhost:27018/db?x=1":    "localhost:27018",
		"mongodb://u:p@127.0.0.1:27017":       "127.0.0.1:27017",
		"localhost:27017":                     "localhost:27017",
		"mongodb://db.example.test:27017":     "db.example.test:27017",
		"mongodb+srv://localhost":             "",
		"mongodb://localhost:27017,db2:27017": "",
	} {
		got, reason := mongoSavedAddress(uri)
		if got != want || (want == "") != (reason != "") {
			t.Errorf("%q: got %q (%q), want %q", uri, got, reason, want)
		}
	}
}

// BL-1040: this machine's own names pass directly and another server needs the warning.
func TestBL1040MongoAddressReason(t *testing.T) {
	old := mongoThisPC
	t.Cleanup(func() { mongoThisPC = old })
	mongoThisPC = func(host string) bool {
		return host == "127.0.0.1" || host == "localhost" || host == "uk-01-mongo.brainpayroll.co.uk"
	}
	for address, want := range map[string]string{
		"127.0.0.1:27017": "",
		"mongodb://uk-01-mongo.brainpayroll.co.uk:27017": "",
		"db.example.com:27017":                           "mongo-remote-warning",
		"a@b:1":                                          "mongo-address-invalid",
	} {
		if _, got := classifyMongoAddress(address); got != want {
			t.Errorf("%q: reason %q, want %q", address, got, want)
		}
	}
}
