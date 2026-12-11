package server

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"api-audit-explorer/internal/blackbox"
)

func bl1040RedisBody(extra string) string {
	return `{"user":"` + plantedUser + `","password":"` + plantedSecret + `"` + extra + `}`
}

func TestBL1040RedisRouteHandsTheEncryptionFlagsToTheHelper(t *testing.T) {
	const ca = `C:\\certs\\ca.pem` // as it is written in JSON
	base := []string{"set-redis-password", "--json", "--secret-handover", redisHandoffID, "--keeper-pipe", redisPipe}
	cases := map[string]struct {
		extra string
		flags []string
	}{
		"nothing given: no flag at all": {``, nil},
		"off":                           {`,"tlsMode":"off"`, []string{"--redis-tls", "off"}},
		"system":                        {`,"tlsMode":"system","serverName":"redis.example.test"`, []string{"--redis-tls", "system", "--redis-server-name", "redis.example.test"}},
		"insecure":                      {`,"tlsMode":"insecure"`, []string{"--redis-tls", "insecure"}},
		"custom":                        {`,"tlsMode":"custom","caCertificatePath":"` + ca + `","serverName":"10.1.2.3"`, []string{"--redis-tls", "custom", "--redis-ca-file", `C:\certs\ca.pem`, "--redis-server-name", "10.1.2.3"}},
	}
	for name, c := range cases {
		r := newRedisEnv(t, `{"ok":true}`)
		res := r.post(redisCredPath, bl1040RedisBody(c.extra))
		if res.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", name, res.Code, res.Body)
		}
		want := fmt.Sprint(append(append([]string(nil), base...), c.flags...))
		if got := r.elev.calls(); len(got) != 1 || fmt.Sprint(got[0]) != want {
			t.Errorf("%s: argv %v, want %s", name, got, want)
		}
		if strings.Contains(fmt.Sprint(r.elev.calls()), plantedSecret) || strings.Contains(r.log.String(), plantedSecret) {
			t.Errorf("%s: the password is in the argv or the log", name)
		}
		if c.extra != "" && !strings.Contains(r.log.String(), "tlsMode=") {
			t.Errorf("%s: the audit line does not say the mode: %s", name, r.log)
		}
	}
}

func TestBL1040RedisRouteRefusesAnInvalidEncryptionSettingBeforeAnythingIsHandedOver(t *testing.T) {
	cases := map[string]struct{ extra, reason string }{
		"unknown mode":                {`,"tlsMode":"strict","serverName":"a.test"`, "redis-tls-mode"},
		"on is not a mode":            {`,"tlsMode":"on","serverName":"a.test"`, "redis-tls-mode"},
		"system without a name":       {`,"tlsMode":"system"`, "redis-tls-mode"},
		"system with host:port":       {`,"tlsMode":"system","serverName":"localhost:6379"`, "redis-tls-mode"},
		"system with a path":          {`,"tlsMode":"system","serverName":"a.test","caCertificatePath":"C:\\ca.pem"`, "redis-tls-mode"},
		"insecure with a path":        {`,"tlsMode":"insecure","caCertificatePath":"C:\\ca.pem"`, "redis-tls-mode"},
		"insecure with a bad name":    {`,"tlsMode":"insecure","serverName":"a b"`, "redis-tls-mode"},
		"off with a name":             {`,"tlsMode":"off","serverName":"a.test"`, "redis-tls-mode"},
		"a name with no mode":         {`,"serverName":"a.test"`, "redis-tls-mode"},
		"a path with no mode":         {`,"caCertificatePath":"C:\\ca.pem"`, "redis-tls-mode"},
		"custom without a path":       {`,"tlsMode":"custom","serverName":"a.test"`, "redis-ca-file"},
		"custom with a relative path": {`,"tlsMode":"custom","caCertificatePath":"ca.pem","serverName":"a.test"`, "redis-ca-file"},
		"custom with a long path":     {`,"tlsMode":"custom","caCertificatePath":"C:\\` + strings.Repeat("a", 300) + `","serverName":"a.test"`, "redis-ca-file"},
		"custom with a control char":  {`,"tlsMode":"custom","caCertificatePath":"C:\\a\nb.pem","serverName":"a.test"`, "redis-ca-file"},
		"custom without a name":       {`,"tlsMode":"custom","caCertificatePath":"C:\\ca.pem"`, "redis-tls-mode"},
	}
	for name, c := range cases {
		r := newRedisEnv(t, `{"ok":true}`)
		res := r.post(redisCredPath, bl1040RedisBody(c.extra))
		if res.Code != http.StatusBadRequest || !strings.Contains(res.Body.String(), `"reason":"`+c.reason+`"`) {
			t.Errorf("%s: %d %s", name, res.Code, res.Body)
		}
		if r.keeper.handoverCount() != 0 || len(r.elev.calls()) != 0 {
			t.Errorf("%s: the keeper or the helper was reached", name)
		}
		if strings.Contains(res.Body.String(), plantedSecret) || strings.Contains(res.Body.String(), "C:") {
			t.Errorf("%s: the answer echoes a value: %s", name, res.Body)
		}
	}
}

func TestBL1040RedisRouteASavedConnectionComesAloneAndCarriesNoSetting(t *testing.T) {
	r := newRedisEnv(t, `{"ok":true}`)
	res := r.post(redisCredPath, `{"savedId":"abc","tlsMode":"system","serverName":"a.test"}`)
	if res.Code != http.StatusBadRequest || !strings.Contains(res.Body.String(), `"reason":"redis-tls-mode"`) {
		t.Errorf("%d %s", res.Code, res.Body)
	}
	if r.keeper.handoverCount() != 0 || len(r.elev.calls()) != 0 {
		t.Error("the keeper or the helper was reached")
	}
	// A saved Redis record has no encryption field, so what is handed over for it is the empty setting: no flag, and a saved setting stays.
	tl := (&bbRedisCredentialReq{SavedID: "abc"}).tls()
	if tl != (blackbox.RedisTLS{}) {
		t.Errorf("a saved connection carries %+v", tl)
	}
}

func TestBL1040RedisRouteTLSReasonsKeepTheirOwnFixedSentences(t *testing.T) {
	for _, reason := range []string{"redis-tls-needed", "redis-tls-name", "redis-tls-untrusted", "redis-tls-invalid", "redis-tls-refused",
		"redis-ca-file", "redis-ca-key", "redis-tls-mode", "redis-tls-save"} {
		sentence, ok := blackbox.RedisReasonWords(reason)
		if !ok {
			t.Fatalf("%s is not in the word table", reason)
		}
		r := newRedisEnv(t, helperFailure(reason))
		res := r.post(redisCredPath, bl1040RedisBody(`,"tlsMode":"insecure"`))
		if res.Code != http.StatusUnprocessableEntity || !strings.Contains(res.Body.String(), `"reason":"`+reason+`"`) || !strings.Contains(res.Body.String(), strings.ReplaceAll(sentence, "'", "\\u0027")) && !strings.Contains(res.Body.String(), sentence) {
			t.Errorf("%s: %d %s", reason, res.Code, res.Body)
		}
		if strings.Contains(res.Body.String(), "LEAK-ME") || strings.Contains(res.Body.String(), plantedSecret) {
			t.Errorf("%s: the helper's own text or the password is in the answer", reason)
		}
	}
}

func TestBL1040HelperArgsCarryTheRedisFlagsOnBothPaths(t *testing.T) {
	tl := blackbox.RedisTLS{Mode: "system", ServerName: "redis.example.test"}
	pipe := blackbox.HelperArgs(blackbox.HelperRequest{Op: blackbox.OpSetRedisPassword, AppPipe: "pipe-1", AppNonce: "nonce-1", RedisTLS: tl}, "")
	keep := blackbox.HelperArgs(blackbox.HelperRequest{Op: blackbox.OpSetRedisPassword, RedisHandoverID: "id-1", RedisHandoverPipe: "pipe-2", RedisTLS: tl}, "")
	none := blackbox.HelperArgs(blackbox.HelperRequest{Op: blackbox.OpSetRedisPassword, AppPipe: "pipe-1", AppNonce: "nonce-1"}, "")
	tail := " --redis-tls system --redis-server-name redis.example.test"
	if got := strings.Join(pipe, " "); got != "set-redis-password --json --app-pipe pipe-1 --handover-nonce nonce-1"+tail {
		t.Errorf("private pipe: %s", got)
	}
	if got := strings.Join(keep, " "); got != "set-redis-password --json --secret-handover id-1 --keeper-pipe pipe-2"+tail {
		t.Errorf("key keeper: %s", got)
	}
	if got := strings.Join(none, " "); got != "set-redis-password --json --app-pipe pipe-1 --handover-nonce nonce-1" {
		t.Errorf("no setting: %s", got)
	}
}

func TestBL1040RedisTLSValidRuleMatchesTheHelper(t *testing.T) {
	good := []blackbox.RedisTLS{{}, {Mode: "off"}, {Mode: "insecure"}, {Mode: "insecure", ServerName: "a.test"},
		{Mode: "system", ServerName: "a.test"}, {Mode: "custom", CAFile: `C:\ca.pem`, ServerName: "10.0.0.1"}}
	bad := []blackbox.RedisTLS{{Mode: "custom", CAFile: "/etc/ca.pem", ServerName: "a.test"}, {Mode: "custom", CAFile: `\srvshareca.pem`, ServerName: "a.test"}, {Mode: "strict"}, {Mode: "off", ServerName: "a.test"}, {CAFile: `C:\ca.pem`}, {ServerName: "a.test"}, {Mode: "system"},
		{Mode: "system", CAFile: `C:\ca.pem`, ServerName: "a.test"}, {Mode: "custom", ServerName: "a.test"}, {Mode: "custom", CAFile: "ca.pem", ServerName: "a.test"},
		{Mode: "custom", CAFile: `C:\ca.pem`}, {Mode: "insecure", CAFile: `C:\ca.pem`}}
	for _, tl := range good {
		if !blackbox.RedisTLSValid(tl) {
			t.Errorf("%+v was refused", tl)
		}
	}
	for _, tl := range bad {
		if blackbox.RedisTLSValid(tl) {
			t.Errorf("%+v was accepted", tl)
		}
	}
}
