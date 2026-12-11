package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/bbmongo"
	"api-audit-explorer/internal/keeper"
)

func addMongoFields(body, fields string) string {
	return strings.TrimSuffix(body, "}") + "," + fields + "}"
}

func acceptMongoWarning(body, token string) string {
	return addMongoFields(body, fmt.Sprintf(`"acceptRemote":true,"acceptToken":%q`, token))
}

func mongoWarningToken(t *testing.T, res *httptest.ResponseRecorder) string {
	t.Helper()
	var warning bbFailure
	if err := json.Unmarshal(res.Body.Bytes(), &warning); err != nil || res.Code != http.StatusBadRequest || warning.AcceptToken == "" {
		t.Fatalf("expected a warning with a token: %d %s (%v)", res.Code, res.Body, err)
	}
	return warning.AcceptToken
}

// BL-1040: a first POST with the accept flag still gets the warning and cannot reach the helper.
func TestBL1040MongoAcceptanceNeedsWarningToken(t *testing.T) {
	r := newRedisEnv(t, mongoOKAnswer)
	body := strings.TrimSuffix(mongoBodyFor("203.0.113.9:27017", "", false), "}") + `,"tlsMode":"system","acceptRemote":true}`
	res := r.post(mongoCredPath, body)
	if res.Code != http.StatusBadRequest || !strings.Contains(res.Body.String(), "mongo-remote-warning") ||
		!strings.Contains(res.Body.String(), "acceptToken") || len(r.elev.calls()) != 0 || r.keeper.handoverCount() != 0 {
		t.Fatalf("first POST reached the keeper or helper, or omitted the challenge: %d %s", res.Code, res.Body)
	}
}

// BL-1040: the warning token binds the normalized endpoint and mode, expires, and dies with the process key.
func TestBL1040MongoWarningTokenBindingAndExpiry(t *testing.T) {
	const address = "db.example.test:27017"
	oldKey, oldThisPC := mongoAcceptKey, mongoThisPC
	t.Cleanup(func() { mongoAcceptKey, mongoThisPC = oldKey, oldThisPC })
	mongoThisPC = func(string) bool { return false }
	r := newRedisEnv(t, mongoOKAnswer)
	bodyFor := func(endpoint, mode string) string {
		return addMongoFields(mongoBodyFor(endpoint, "", false), fmt.Sprintf(`"tlsMode":%q`, mode))
	}
	body := bodyFor("mongodb://Db.Example.Test", "system")
	token := mongoWarningToken(t, r.post(mongoTestPath, body))
	expired := mongoAcceptKey.issue(mongoWarningScope{address: address, mode: "system", testOnly: true}, time.Now().Add(-mongoAcceptLife-time.Second))
	for _, tc := range []struct{ name, body, token string }{
		{"wrong host", bodyFor("other.example.test:27017", "system"), token},
		{"wrong port", bodyFor("db.example.test:27018", "system"), token},
		{"wrong mode", bodyFor(address, "insecure"), token},
		{"expired", body, expired},
		{"tampered", body, token + "A"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mongoWarningToken(t, r.post(mongoTestPath, acceptMongoWarning(tc.body, tc.token)))
		})
	}
	mongoAcceptKey = newMongoAcceptKey() // equivalent to restarting the process
	fresh := mongoWarningToken(t, r.post(mongoTestPath, acceptMongoWarning(body, token)))
	if len(r.elev.calls()) != 0 || r.keeper.handoverCount() != 0 {
		t.Fatal("a refused token reached the keeper or the helper")
	}
	res := r.post(mongoTestPath, acceptMongoWarning(bodyFor(address, "system"), fresh))
	if res.Code != http.StatusOK || len(r.elev.calls()) != 1 || r.keeper.handoverCount() != 1 {
		t.Fatalf("fresh token did not authorize the normalized endpoint: %d %s", res.Code, res.Body)
	}
}

// BL-1040: a token for one saved ID cannot approve a second saved ID at the same endpoint.
func TestBL1040MongoTokenBindsSavedID(t *testing.T) {
	store := &fakeMongoSaved{rec: savedMongoRec("mongodb://203.0.113.9:27017/?tls=true")}
	b, k := savedMongoEnv(t, store)
	token := mongoWarningToken(t, b.post(mongoTestPath, `{"savedId":"m1"}`))
	store.rec.ID = "m2"
	const second = `{"savedId":"m2"}`
	fresh := mongoWarningToken(t, b.post(mongoTestPath, acceptMongoWarning(second, token)))
	if store.resolved != 0 || k.handoverCount() != 0 {
		t.Fatal("the wrong saved ID reached credential resolution")
	}
	if res := b.post(mongoTestPath, acceptMongoWarning(second, fresh)); res.Code != http.StatusOK || k.handoverCount() != 1 {
		t.Fatalf("token for the selected saved ID failed: %d %s", res.Code, res.Body)
	}
}

func TestBL1040MongoTokenBindsCAAuthDBAndRoute(t *testing.T) {
	const address = "203.0.113.9:27017"
	bodyFor := func(ca, authDB string) string {
		return addMongoFields(mongoBodyFor(address, authDB, false), fmt.Sprintf(`"tlsMode":"custom","caCertificatePath":%q`, ca))
	}
	const ca = `C:\mongo\ca.pem`
	body := bodyFor(ca, "ops")
	for _, tc := range []struct{ name, route, body string }{
		{"changed CA", mongoTestPath, bodyFor(`C:\mongo\other.pem`, "ops")},
		{"changed auth DB", mongoTestPath, bodyFor(ca, "other")},
		{"start with a test token", mongoCredPath, body},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newRedisEnv(t, mongoOKAnswer)
			token := mongoWarningToken(t, r.post(mongoTestPath, body))
			fresh := mongoWarningToken(t, r.post(tc.route, acceptMongoWarning(tc.body, token)))
			if r.keeper.handoverCount() != 0 || len(r.elev.calls()) != 0 {
				t.Fatal("token replay reached the keeper or helper")
			}
			res := r.post(tc.route, acceptMongoWarning(tc.body, fresh))
			if res.Code != http.StatusOK || r.keeper.handoverCount() != 1 || len(r.elev.calls()) != 1 {
				t.Fatalf("fresh token was refused: %d %s", res.Code, res.Body)
			}
		})
	}
}

func TestBL1040MongoHandoverMatchesHelperAddress(t *testing.T) {
	const canonical = "db.example.test:27017"
	oldThisPC := mongoThisPC
	mongoThisPC = func(string) bool { return false }
	t.Cleanup(func() { mongoThisPC = oldThisPC })
	for _, address := range []string{"Db.Example.Test:27017", "mongodb://Db.Example.Test"} {
		t.Run(address, func(t *testing.T) {
			uri := address
			if !strings.HasPrefix(uri, "mongodb://") {
				uri = "mongodb://" + uri
			}
			const ca = `C:\mongo\ca.pem`
			rec := savedMongoRec(uri)
			rec.AuthSource, rec.TLSMode = "ops", "system"
			for _, source := range []string{"typed", "saved", "keeper-held saved"} {
				t.Run(source, func(t *testing.T) {
					store := &fakeMongoSaved{rec: rec, held: source == "keeper-held saved"}
					r := newRedisEnv(t, mongoOKAnswer, func(h *handler) { h.mongoSaved = fakeMongoSavedHolder{store} })
					body := addMongoFields(mongoBodyFor(address, "ops", false), fmt.Sprintf(`"tlsMode":"custom","caCertificatePath":%q`, ca))
					wantSettings := keeper.MongoHandoverSettings{TLSMode: "custom", CAFile: ca, AuthSource: "ops"}
					if source != "typed" {
						body = `{"savedId":"m1"}`
						wantSettings = keeper.MongoHandoverSettings{TLSMode: "system", AuthSource: "ops"}
					}
					token := mongoWarningToken(t, r.post(mongoTestPath, body))
					res := r.post(mongoTestPath, acceptMongoWarning(body, token))
					calls := r.elev.calls()
					if res.Code != http.StatusOK || len(calls) != 1 {
						t.Fatalf("expected one helper call: %d %s", res.Code, res.Body)
					}
					i := slices.Index(calls[0], "--mongo-address")
					if i < 0 || i+1 >= len(calls[0]) || calls[0][i+1] != canonical {
						t.Fatalf("helper did not receive the canonical address: %v", calls[0])
					}
					if store.held {
						if len(store.handed) != 1 || store.acceptedAddress != calls[0][i+1] || r.keeper.handoverCount() != 0 {
							t.Fatal("saved handover did not match the helper address")
						}
					} else if len(r.keeper.mongo) != 1 || r.keeper.mongo[0] != (fakeMongoHandover{address: calls[0][i+1], settings: wantSettings}) {
						t.Fatalf("typed handover did not match the helper address or settings: %+v", r.keeper.mongo)
					}
				})
			}
		})
	}
}

// BL-1040: implicit Off cannot be accepted for a typed or saved remote connection.
func TestBL1040MongoAPIRequiresExplicitOff(t *testing.T) {
	const endpoint = "203.0.113.9:27017"
	const words = "This is another server and the connection would not be encrypted. Choose an Encryption setting, or choose Off on purpose."
	for _, saved := range []bool{false, true} {
		store := &fakeMongoSaved{rec: savedMongoRec("mongodb://" + endpoint)}
		b, k := savedMongoEnv(t, store)
		body := mongoBodyFor(endpoint, "", false)
		if saved {
			body = `{"savedId":"m1"}`
		}
		res := b.post(mongoTestPath, body)
		implicit := mongoWarningToken(t, res)
		if !strings.Contains(res.Body.String(), `"reason":"mongo-remote-encryption-needed"`) || !strings.Contains(res.Body.String(), words) {
			t.Fatalf("missing Encryption choice: %d %s", res.Code, res.Body)
		}
		empty := addMongoFields(body, `"tlsMode":""`)
		res = b.post(mongoTestPath, acceptMongoWarning(empty, implicit))
		if res.Code != http.StatusBadRequest || !strings.Contains(res.Body.String(), "mongo-remote-encryption-needed") {
			t.Fatalf("implicit mode was accepted: %d %s", res.Code, res.Body)
		}
		explicit := addMongoFields(body, `"tlsMode":"off"`)
		res = b.post(mongoTestPath, acceptMongoWarning(explicit, implicit))
		fresh := mongoWarningToken(t, res)
		if !strings.Contains(res.Body.String(), `"reason":"mongo-remote-warning"`) || store.resolved != 0 || k.handoverCount() != 0 {
			t.Fatalf("the token for implicit Off authorized explicit Off: %d %s", res.Code, res.Body)
		}
		if res = b.post(mongoTestPath, acceptMongoWarning(explicit, fresh)); res.Code != http.StatusOK || k.handoverCount() != 1 ||
			!strings.Contains(res.Body.String(), bbmongo.RemotePlainWarning) {
			t.Fatalf("explicit Off with its own token was refused: %d %s", res.Code, res.Body)
		}
	}
}

// BL-1040: the warning tells the person what the Insecure connection actually verifies.
func TestBL1040MongoInsecureWarning(t *testing.T) {
	r := newRedisEnv(t, mongoOKAnswer)
	body := strings.TrimSuffix(mongoBodyFor("203.0.113.9:27017", "", false), "}") + `,"tlsMode":"insecure"}`
	res := r.post(mongoTestPath, body)
	const insecureWords = "The certificate is NOT checked, so Unravis cannot tell whether it reached the right server."
	if res.Code != http.StatusBadRequest || !strings.Contains(res.Body.String(), insecureWords) ||
		strings.Contains(res.Body.String(), "certificate is still checked") {
		t.Fatalf("wrong Insecure warning: %d %s", res.Code, res.Body)
	}
}

// BL-1040: the local saved-record path ignores the remote flag.
func TestBL1040MongoLocalSavedFlagUsesLocalHandover(t *testing.T) {
	store := &fakeMongoSaved{rec: savedMongoRec("mongodb://localhost:27017"), held: true}
	b, _ := savedMongoEnv(t, fakeMongoSavedHolder{store})
	res := b.post(mongoCredPath, `{"savedId":"m1","acceptRemote":true}`)
	if res.Code != http.StatusOK || len(store.handed) != 1 || store.acceptedAddress != "" {
		t.Fatalf("local record used a remote handover: %d %s", res.Code, res.Body)
	}
}

// BL-1040: only a saved pin with a failed audit puts the fixed warning in the dialog reply.
func TestBL1040MongoDialogReportsAuditFailureForSavedPin(t *testing.T) {
	for _, tc := range []struct {
		name, endpoint string
		pin            bool
	}{
		{"remote saved", "203.0.113.9:27017", true},
		{"resolved local at the helper", "203.0.113.9:27017", false},
		{"local", mongoAddr, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newRedisEnv(t, fmt.Sprintf(`{"ok":true,"remotePinSaved":%t,"remoteAuditRecorded":false}`, tc.pin))
			body := addMongoFields(mongoBodyFor(tc.endpoint, "", false), `"tlsMode":"system"`)
			accepted := addMongoFields(body, `"acceptRemote":true`)
			if tc.endpoint != mongoAddr {
				accepted = acceptMongoWarning(body, mongoWarningToken(t, r.post(mongoCredPath, body)))
			}
			res := r.post(mongoCredPath, accepted)
			const warning = `"auditWarning":"The Mongo login was saved. The administrator audit history could not be updated."`
			if res.Code != http.StatusOK || strings.Contains(res.Body.String(), warning) != tc.pin ||
				strings.Contains(res.Body.String(), `"remoteAuditRecorded":false`) != tc.pin ||
				strings.Contains(r.log.String(), "other-server warning accepted") != tc.pin {
				t.Fatalf("wrong audit outcome: %d %s", res.Code, res.Body)
			}
		})
	}
}
