package server

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/blackbox"
)

// certAuditPC wraps a BlackboxPC and records the certificate-skip audit calls (the real *blackbox.Manager does the writing).
type certAuditPC struct {
	BlackboxPC
	mu    *sync.Mutex
	calls *[][3]string
	err   error
}

func (p certAuditPC) AuditLocalCertSkip(kind, address, mode string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	*p.calls = append(*p.calls, [3]string{kind, address, mode})
	return p.err
}

// newCertEnv is newRedisEnv with an auditor in front of the this-PC helper.
func newCertEnv(t *testing.T, answer string, auditErr error) (*redisEnv, *[][3]string) {
	t.Helper()
	var calls [][3]string
	r := &redisEnv{keeper: &fakeSecretKeeper{}, elev: &recElev{answer: answer}, log: &bytes.Buffer{}}
	helper := &blackbox.ThisPC{Elev: r.elev, Program: filepath.Join(os.TempDir(), "unravis-blackbox.exe")}
	pc := certAuditPC{BlackboxPC: helper, mu: &sync.Mutex{}, calls: &calls, err: auditErr}
	r.bbEnv = newBBEnvWith(t, func(d *BlackboxDeps) { d.ThisPC = pc },
		WithLogger(bufLogger(r.log)), func(h *handler) { h.redisKeeper = r.keeper })
	return r, &calls
}

func fakeServerThisPC(t *testing.T, names ...string) {
	t.Helper()
	oldSQL, oldRedis, oldMongo := sqlThisPC, redisThisPC, mongoThisPC
	t.Cleanup(func() { sqlThisPC, redisThisPC, mongoThisPC = oldSQL, oldRedis, oldMongo })
	is := func(h string) bool {
		for _, n := range names {
			if strings.EqualFold(n, h) {
				return true
			}
		}
		return false
	}
	sqlThisPC, redisThisPC, mongoThisPC = is, is, is
	// The sealed login (bbsql.StoredLogin.Validate) judges by its own rule, so the fake names must reach it too.
	t.Cleanup(bbsql.SetThisMachineHostForTest(is))
}

const (
	skipSentence = "Skipping the certificate check is only allowed for SQL Server on this PC."
	skipEvent    = "certificate check skipped on this PC"
)

// BBC-12: a saved Redis host that is this PC's own name or address counts as this PC; anything else is still refused.
func TestRedisHostIsThisPC(t *testing.T) {
	fakeServerThisPC(t, "pcname", "pcname.corp.example", "192.168.1.20")
	for host, want := range map[string]bool{
		"localhost": true, "LOCALHOST": true, "127.0.0.1": true, "::1": true, "[::1]": true, "127.0.0.2": true,
		"pcname": true, "PCName.Corp.Example": true, "192.168.1.20": true,
		"otherpc": false, "10.0.0.5": false, "": false, "2001:db8::1": false,
	} {
		if got := redisHostIsThisPC(host); got != want {
			t.Errorf("redisHostIsThisPC(%q) = %v; want %v", host, got, want)
		}
	}
}

// BBC-06: SQL asked to skip the certificate check for a server that is not this PC is refused with the plain sentence and a stable code.
func TestSQLSetupRefusesCertSkipForAnotherPC(t *testing.T) {
	fakeServerThisPC(t, "pcname")
	stubAccess(t, readyReport())
	b := newBBEnv(t, nil)
	before := len(b.pc.callLog())
	res := b.post(sqlSetupPath, `{"mode":"login","enable":true,"server":"db01","auth":"sql","username":"u","password":"pw-SECRET","encrypt":"mandatory","trustServerCertificate":true}`)
	if res.Code != http.StatusBadRequest || !strings.Contains(res.Body.String(), skipSentence) || !strings.Contains(res.Body.String(), `"code":"trust-not-this-pc"`) {
		t.Fatalf("setup = %d %s", res.Code, res.Body)
	}
	if strings.Contains(res.Body.String(), "pw-SECRET") {
		t.Fatal("the typed password is in the answer")
	}
	if len(b.pc.callLog()) != before {
		t.Fatal("the helper was called for a refused request")
	}
}

// The skip on this PC is allowed, is audited with the address and the mode alone, and the answer says whether the history has the line.
func TestSQLSetupCertSkipOnThisPCIsAudited(t *testing.T) {
	for _, c := range []struct {
		name     string
		auditErr error
		recorded bool
	}{{"recorded", nil, true}, {"history busy", errors.New("busy"), false}} {
		t.Run(c.name, func(t *testing.T) {
			fakeServerThisPC(t, "pcname")
			stubAccess(t, readyReport())
			var calls [][3]string
			log := &bytes.Buffer{}
			b := newBBEnvWith(t, func(d *BlackboxDeps) {
				if d.ThisPC == nil {
					t.Fatal("the fixture gives no this-PC helper to put the auditor in front of")
				}
				d.ThisPC = certAuditPC{BlackboxPC: d.ThisPC, mu: &sync.Mutex{}, calls: &calls, err: c.auditErr}
			}, WithLogger(bufLogger(log)))
			res := b.post(sqlSetupPath, `{"mode":"login","enable":true,"server":"pcname","auth":"sql","username":"sa-user","password":"pw-SECRET","encrypt":"mandatory","trustServerCertificate":true}`)
			if res.Code != http.StatusOK {
				t.Fatalf("setup = %d %s", res.Code, res.Body)
			}
			if len(calls) != 1 || calls[0] != [3]string{"sql", "pcname", "trust"} {
				t.Fatalf("audit calls: %q", calls)
			}
			body := res.Body.String()
			if c.recorded {
				if !strings.Contains(body, `"auditRecorded":true`) || strings.Contains(body, "auditWarning") || strings.Contains(log.String(), skipEvent) {
					t.Errorf("recorded: %s / %s", body, log)
				}
			} else if !strings.Contains(body, `"auditRecorded":false`) || !strings.Contains(body, blackbox.LocalCertSkipAuditWarning) || !strings.Contains(log.String(), skipEvent) {
				t.Errorf("not recorded: %s / %s", body, log)
			}
			for _, secret := range []string{"pw-SECRET", "sa-user"} {
				if strings.Contains(body, secret) || strings.Contains(log.String(), secret) || strings.Contains(strings.Join(calls[0][:], " "), secret) {
					t.Errorf("%q leaked into the answer, the log or the audit detail", secret)
				}
			}
		})
	}
}

// A login that does not skip the check writes no audit line and carries no auditRecorded.
func TestSQLSetupWithoutCertSkipIsNotAudited(t *testing.T) {
	fakeServerThisPC(t, "pcname")
	stubAccess(t, readyReport())
	var calls [][3]string
	b := newBBEnvWith(t, func(d *BlackboxDeps) {
		if d.ThisPC != nil {
			d.ThisPC = certAuditPC{BlackboxPC: d.ThisPC, mu: &sync.Mutex{}, calls: &calls}
		}
	})
	res := b.post(sqlSetupPath, `{"mode":"login","enable":true,"server":"pcname","auth":"sql","username":"u","password":"pw","encrypt":"mandatory"}`)
	if res.Code != http.StatusOK || strings.Contains(res.Body.String(), "auditRecorded") || len(calls) != 0 {
		t.Fatalf("setup = %d %s calls=%q", res.Code, res.Body, calls)
	}
}

// Redis: "insecure" is always this PC (the dial is 127.0.0.1); it is audited, and a normal encryption setting is not.
func TestRedisCredentialInsecureIsAudited(t *testing.T) {
	r, calls := newCertEnv(t, `{"ok":true}`, nil)
	res := r.post(redisCredPath, `{"user":"u","password":"pw","tlsMode":"insecure"}`)
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"auditRecorded":true`) {
		t.Fatalf("insecure = %d %s", res.Code, res.Body)
	}
	if len(*calls) != 1 || (*calls)[0] != [3]string{"redis", "127.0.0.1", "insecure"} {
		t.Fatalf("audit calls: %q", *calls)
	}
	*calls = nil
	r, calls = newCertEnv(t, `{"ok":true}`, nil)
	res = r.post(redisCredPath, `{"user":"u","password":"pw","tlsMode":"system","serverName":"localhost"}`)
	if res.Code != http.StatusOK || strings.Contains(res.Body.String(), "audit") || len(*calls) != 0 {
		t.Fatalf("system = %d %s calls=%q", res.Code, res.Body, *calls)
	}
}

func TestRedisCredentialInsecureAuditFallsBackToTheAppLog(t *testing.T) {
	r, calls := newCertEnv(t, `{"ok":true}`, errors.New("busy"))
	res := r.post(redisCredPath, `{"user":"planted-user","password":"planted-pw","tlsMode":"insecure"}`)
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"auditRecorded":false`) || !strings.Contains(res.Body.String(), blackbox.LocalCertSkipAuditWarning) {
		t.Fatalf("insecure = %d %s", res.Code, res.Body)
	}
	if len(*calls) != 1 || !strings.Contains(r.log.String(), skipEvent) {
		t.Fatalf("calls=%q log=%s", *calls, r.log)
	}
	if strings.Contains(r.log.String(), "planted-user") || strings.Contains(r.log.String(), "planted-pw") {
		t.Error("a login value is in the log")
	}
}

// Mongo: insecure for an address of this PC is audited with the address and the mode; the remote warning flow (BL-1040) is not touched.
func TestMongoCredentialInsecureOnThisPCIsAudited(t *testing.T) {
	fakeServerThisPC(t, "pcname")
	r, calls := newCertEnv(t, `{"ok":true}`, nil)
	res := r.post("/api/blackbox/this-pc/mongo/credential", `{"address":"pcname:27017","user":"u","password":"pw","tlsMode":"insecure"}`)
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"auditRecorded":true`) {
		t.Fatalf("mongo = %d %s", res.Code, res.Body)
	}
	if len(*calls) != 1 || (*calls)[0] != [3]string{"mongo", "pcname:27017", "insecure"} {
		t.Fatalf("audit calls: %q", *calls)
	}
	// Another PC with insecure still gets the BL-1040 warning and no local audit line.
	r, calls = newCertEnv(t, `{"ok":true}`, nil)
	res = r.post("/api/blackbox/this-pc/mongo/credential", `{"address":"db.example.test:27017","user":"u","password":"pw","tlsMode":"insecure"}`)
	if res.Code != http.StatusBadRequest || !strings.Contains(res.Body.String(), "mongo-remote-warning") || len(*calls) != 0 {
		t.Fatalf("remote = %d %s calls=%q", res.Code, res.Body, *calls)
	}
}

// A3: ownNames lists the lowercased host name, the FQDN when resolvable and localhost; never an address; at most 8.
func TestOwnNames(t *testing.T) {
	oldHost, oldCanon := ownHostname, ownCanonicalName
	t.Cleanup(func() { ownHostname, ownCanonicalName = oldHost, oldCanon; ownNamesCache.names = nil })
	run := func(host string, canon string, canonErr error) []string {
		ownNamesCache.names = nil
		ownHostname = func() (string, error) { return host, nil }
		ownCanonicalName = func(context.Context, string) (string, error) { return canon, canonErr }
		return ownNames()
	}
	eq := func(got []string, want ...string) {
		t.Helper()
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Errorf("ownNames = %q; want %q", got, want)
		}
	}
	eq(run("PCNAME", "PCName.Corp.Example.", nil), "pcname", "pcname.corp.example", "localhost")
	eq(run("PCNAME", "", errors.New("no dns")), "pcname", "localhost")
	eq(run("pcname", "pcname.", nil), "pcname", "localhost")
	eq(run("localhost", "localhost.", nil), "localhost")
	eq(run("10.1.2.3", "192.168.1.5", nil), "localhost") // an address is never a name
	ownNamesCache.names = nil
	ownHostname = func() (string, error) { return "", errors.New("no name") }
	eq(ownNames(), "localhost")
	// Kept for a few minutes: a second read does not ask again.
	asked := 0
	ownNamesCache.names = nil
	ownHostname = func() (string, error) { asked++; return "pcname", nil }
	ownCanonicalName = func(context.Context, string) (string, error) { return "pcname.corp.example", nil }
	first, second := ownNames(), ownNames()
	if asked != 1 || len(first) != 3 || len(second) != 3 {
		t.Errorf("asked %d times: %q %q", asked, first, second)
	}
}

// A3: the this-PC answer carries ownNames (always present, so the page can read pc.ownNames).
func TestThisPCAnswerCarriesOwnNames(t *testing.T) {
	oldHost, oldCanon := ownHostname, ownCanonicalName
	t.Cleanup(func() { ownHostname, ownCanonicalName = oldHost, oldCanon; ownNamesCache.names = nil })
	ownNamesCache.names = nil
	ownHostname = func() (string, error) { return "PCNAME", nil }
	ownCanonicalName = func(context.Context, string) (string, error) { return "pcname.corp.example.", nil }
	hub := &blackboxHub{}
	pc := hub.thisPCBlock(nil, nil, nil)
	if strings.Join(pc.OwnNames, ",") != "pcname,pcname.corp.example,localhost" {
		t.Fatalf("ownNames = %q", pc.OwnNames)
	}
}
