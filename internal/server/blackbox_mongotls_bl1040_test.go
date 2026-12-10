package server

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func mongoTLSBody(mode, caPath string) string {
	return fmt.Sprintf(`{"address":%q,"user":%q,"password":%q,"authDb":"","acceptWide":false,"tlsMode":%q,"caCertificatePath":%q}`,
		mongoAddr, plantedUser, plantedSecret, mode, caPath)
}

func TestBL1040MongoRoutePassesTheTLSFlagsToTheHelper(t *testing.T) {
	const ca = `C:\ProgramData\Mongo\ca.pem`
	base := []string{"set-mongo-credentials", "--json", "--secret-handover", redisHandoffID, "--keeper-pipe", redisPipe, "--mongo-address", mongoAddr, "--auth-db", ""}
	for name, tc := range map[string]struct {
		mode, path string
		extra      []string
	}{
		"no tls fields":  {"", "", nil},
		"off":            {"off", "", []string{"--mongo-tls", "off"}},
		"system":         {"system", "", []string{"--mongo-tls", "system"}},
		"insecure":       {"insecure", "", []string{"--mongo-tls", "insecure"}},
		"custom":         {"custom", ca, []string{"--mongo-tls", "custom", "--mongo-ca-file", ca}},
		"custom, a UNC":  {"custom", `\\files\share\ca.pem`, []string{"--mongo-tls", "custom", "--mongo-ca-file", `\\files\share\ca.pem`}},
		"custom, rooted": {"custom", "/etc/ssl/ca.pem", []string{"--mongo-tls", "custom", "--mongo-ca-file", "/etc/ssl/ca.pem"}},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRedisEnv(t, mongoOKAnswer)
			res := r.post(mongoCredPath, mongoTLSBody(tc.mode, tc.path))
			if res.Code != http.StatusOK {
				t.Fatalf("%d %s", res.Code, res.Body)
			}
			want := fmt.Sprint(append(append([]string{}, base...), tc.extra...))
			if got := r.elev.calls(); len(got) != 1 || fmt.Sprint(got[0]) != want {
				t.Errorf("argv %v, want %s", got, want)
			}
			assertNoSecret(t, map[string]string{"body": res.Body.String(), "log": r.log.String()})
			if !strings.Contains(r.log.String(), "blackbox_mongo_credential_saved") {
				t.Errorf("log %s", r.log)
			}
		})
	}
}

func TestBL1040MongoRouteRefusesBadTLSBeforeKeeperOrHelper(t *testing.T) {
	long := `C:\` + strings.Repeat("a", 258) // 261 characters
	for name, tc := range map[string]struct{ mode, path, reason string }{
		"unknown mode":          {"strict", "", "mongo-tls-mode"},
		"upper case mode":       {"SYSTEM", "", "mongo-tls-mode"},
		"path with system":      {"system", `C:\ca.pem`, "mongo-tls-mode"},
		"path with no mode":     {"", `C:\ca.pem`, "mongo-tls-mode"},
		"path with off":         {"off", `C:\ca.pem`, "mongo-tls-mode"},
		"path with insecure":    {"insecure", `C:\ca.pem`, "mongo-tls-mode"},
		"custom without a path": {"custom", "", "mongo-ca-file"},
		"relative path":         {"custom", `certs\ca.pem`, "mongo-ca-file"},
		"dot path":              {"custom", `.\ca.pem`, "mongo-ca-file"},
		"drive without a slash": {"custom", `C:ca.pem`, "mongo-ca-file"},
		"too long":              {"custom", long, "mongo-ca-file"},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRedisEnv(t, mongoOKAnswer)
			res := r.post(mongoCredPath, mongoTLSBody(tc.mode, tc.path))
			if res.Code != http.StatusBadRequest || !strings.Contains(res.Body.String(), `"reason":"`+tc.reason+`"`) {
				t.Fatalf("%d %s", res.Code, res.Body)
			}
			if r.keeper.handoverCount() != 0 || len(r.elev.calls()) != 0 {
				t.Error("the keeper or the helper was reached")
			}
			assertNoSecret(t, map[string]string{"body": res.Body.String()})
		})
	}
	if len(long) <= 260 {
		t.Fatal("the long path is not long")
	}
}

func TestBL1040MongoRouteTLSWordsAreTheFixedSentences(t *testing.T) {
	for _, reason := range []string{"mongo-tls-needed", "mongo-tls-name", "mongo-tls-untrusted", "mongo-tls-invalid", "mongo-tls-refused", "mongo-ca-file", "mongo-tls-mode"} {
		r := newRedisEnv(t, helperFailure(reason))
		res := r.post(mongoCredPath, mongoTLSBody("system", ""))
		body := res.Body.String()
		if res.Code != http.StatusUnprocessableEntity || !strings.Contains(body, `"reason":"`+reason+`"`) || strings.Contains(body, `"reason":"other"`) {
			t.Errorf("%s: %d %s", reason, res.Code, body)
		}
		if strings.Contains(body, "mongo-unreachable") || (reason != "mongo-tls-invalid" && !strings.Contains(body, "Nothing was saved.")) {
			t.Errorf("%s: %s", reason, body)
		}
	}
}

func TestBL1040SavedConnectionTLSIsMappedAndNeverAsksForCertificateText(t *testing.T) {
	for _, tc := range []struct {
		mode, uri, want, reason string
	}{
		{"off", "mongodb://localhost", "off", ""},
		{"system", "mongodb://localhost", "system", ""},
		{"insecure", "mongodb://localhost", "insecure", ""},
		{"", "mongodb://localhost", "system", ""},
		{"uri", "mongodb://localhost", "system", ""},
		{"uri", "mongodb://localhost/?tls=false", "off", ""},
		{"", "mongodb://localhost/?authSource=x&ssl=FALSE", "off", ""},
		{"uri", "mongodb://localhost/?tls=true", "system", ""},
		{"uri", "mongodb://localhost/?tlsInsecure=true", "system", ""}, // follows tls only; never loosens
		{"custom", "mongodb://localhost", "", "mongo-ca-file"},
		{"weird", "mongodb://localhost", "", "mongo-tls-mode"},
	} {
		got, reason := mongoSavedTLS(tc.mode, tc.uri)
		if got.Mode != tc.want || reason != tc.reason || got.CAFile != "" {
			t.Errorf("%q %q: %+v %q, want %q %q", tc.mode, tc.uri, got, reason, tc.want, tc.reason)
		}
	}
	// a saved connection that holds a CA is refused before anything is handed over
	rec := savedMongoRec("mongodb://localhost")
	rec.TLSMode = "custom"
	store := &fakeMongoSaved{rec: rec}
	b, k := savedMongoEnv(t, store)
	res := b.post(mongoCredPath, `{"savedId":"m1"}`)
	if res.Code != http.StatusBadRequest || !strings.Contains(res.Body.String(), `"reason":"mongo-ca-file"`) {
		t.Fatalf("%d %s", res.Code, res.Body)
	}
	if store.resolved != 0 || k.handoverCount() != 0 || len(b.pc.callLog()) != 0 {
		t.Error("something was reached")
	}
	// a saved id never rides with typed TLS values
	for _, body := range []string{`{"savedId":"m1","tlsMode":"system"}`, `{"savedId":"m1","caCertificatePath":"C:\\ca.pem"}`} {
		b, k = savedMongoEnv(t, &fakeMongoSaved{rec: savedMongoRec("mongodb://localhost")})
		if res := b.post(mongoCredPath, body); res.Code != http.StatusBadRequest || k.handoverCount() != 0 {
			t.Errorf("%s: %d", body, res.Code)
		}
	}
}
