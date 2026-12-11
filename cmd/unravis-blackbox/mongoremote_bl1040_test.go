package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"api-audit-explorer/internal/bbmongo"
	"api-audit-explorer/internal/blackbox"
)

func boundMongoDoc(t *testing.T, address, user, password, mode, caFile, authSource string) []byte {
	t.Helper()
	//nolint:gosec // synthetic keeper document
	doc, err := json.Marshal(mongoCredentialDoc{V: 3, Kind: "mongo", Address: address, User: user, Password: password,
		TLSMode: &mode, CAFile: &caFile, AuthSource: &authSource})
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

// BL-1040: an old keeper ticket has no endpoint and must not reach a connection check.
func TestBL1040MongoRejectsUnboundKeeperTicket(t *testing.T) {
	r, path, _ := redisRig(t, "")
	check := &mongoCall{}
	r.d.mongoCheck = check.fn
	h := &handoverCall{answer: keeperDoc(1, "mongo", "bob", "pw")}
	r.d.secretHandover = h.fetch
	code, out, _ := r.do("set-mongo-credentials", "--config", path, mongoAddrF, "203.0.113.9:27017",
		"--mongo-tls", "off", "--accept-remote", "--test-only", secretHandoverFlags, testHandoverID, "--keeper-pipe", testHandoverPipe, "--json")
	if code != exitFail || !strings.Contains(out, `"reason":"mongo-handover-mismatch"`) || check.n != 0 {
		t.Fatalf("unbound ticket reached check or gave the wrong refusal: %d %s (%d checks)", code, out, check.n)
	}
}

func TestBL1040MongoRejectsAddressOnlyKeeperTicket(t *testing.T) {
	const address = "203.0.113.9:27017"
	r, path, _ := redisRig(t, "")
	check := &mongoCall{}
	r.d.mongoCheck = check.fn
	r.d.secretHandover = (&handoverCall{answer: []byte(`{"v":2,"kind":"mongo","address":"` + address + `","user":"bob","password":"pw"}`)}).fetch
	code, out, _ := r.do("set-mongo-credentials", "--config", path, mongoAddrF, address, "--mongo-tls", "off",
		"--accept-remote", "--test-only", secretHandoverFlags, testHandoverID, "--keeper-pipe", testHandoverPipe, "--json")
	if code != exitFail || !strings.Contains(out, `"reason":"mongo-handover-mismatch"`) || check.n != 0 {
		t.Fatalf("address-only ticket reached check or gave the wrong refusal: %d %s (%d checks)", code, out, check.n)
	}
}

// BL-1040: a saved remote or local ticket is usable only for its exact canonical endpoint.
func TestBL1040MongoKeeperTicketEndpointMustMatch(t *testing.T) {
	const target = "203.0.113.9:27017"
	for _, tc := range []struct {
		bound, requested string
		match            bool
	}{
		{bound: "203.0.113.8:27017", requested: target},
		{bound: "localhost:27017", requested: target},
		{bound: "", requested: target},
		{bound: target, requested: "mongodb://" + target},
		{bound: "db.example.test:27017", requested: "Db.Example.Test:27017"},
		{bound: target, requested: target, match: true},
	} {
		r, path, _ := redisRig(t, "")
		check := &mongoCall{}
		r.d.mongoCheck = check.fn
		h := &handoverCall{answer: boundMongoDoc(t, tc.bound, "bob", "pw", "off", "", "")}
		r.d.secretHandover = h.fetch
		code, out, _ := r.do("set-mongo-credentials", "--config", path, mongoAddrF, tc.requested, "--mongo-tls", "off",
			"--accept-remote", "--test-only", secretHandoverFlags, testHandoverID, "--keeper-pipe", testHandoverPipe, "--json")
		if tc.match {
			if code != exitOK || check.n != 1 {
				t.Errorf("exact endpoint refused: %d %s", code, out)
			}
		} else if code != exitFail || !strings.Contains(out, `"reason":"mongo-handover-mismatch"`) || check.n != 0 {
			t.Errorf("ticket for %q reached %q or gave the wrong refusal: %d %s", tc.bound, tc.requested, code, out)
		}
	}
}

func TestBL1040MongoKeeperTicketSettingsMustMatch(t *testing.T) {
	const address = "203.0.113.9:27017"
	cert, _ := bl1040CAPEM(t)
	dir := t.TempDir()
	caFile, otherCA := filepath.Join(dir, "ca.pem"), filepath.Join(dir, "other.pem")
	for _, path := range []string{caFile, otherCA} {
		if err := os.WriteFile(path, []byte(cert), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		name, ticketMode, ticketCA, mode, ca, authDB string
		match                                        bool
	}{
		{"saved System match", "system", "", "system", "", "ops", true},
		{"saved System to Off", "system", "", "off", "", "ops", false},
		{"saved System to Insecure", "system", "", "insecure", "", "ops", false},
		{"saved System to Custom", "system", "", "custom", caFile, "ops", false},
		{"typed Custom match", "custom", caFile, "custom", caFile, "ops", true},
		{"typed Custom changed CA", "custom", caFile, "custom", otherCA, "ops", false},
		{"typed Custom changed database", "custom", caFile, "custom", caFile, "other", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, path, _ := redisRig(t, "")
			check := &mongoCall{}
			r.d.mongoCheck = check.fn
			r.d.secretHandover = (&handoverCall{answer: boundMongoDoc(t, address, "bob", "pw", tc.ticketMode, tc.ticketCA, "ops")}).fetch
			code, out, _ := r.do("set-mongo-credentials", "--config", path, mongoAddrF, address, "--mongo-tls", tc.mode,
				"--mongo-ca-file", tc.ca, "--auth-db", tc.authDB, "--accept-remote", "--test-only",
				secretHandoverFlags, testHandoverID, "--keeper-pipe", testHandoverPipe, "--json")
			if tc.match {
				if code != exitOK || check.n != 1 || check.authDB != tc.authDB || check.tl.Mode != tc.mode {
					t.Fatalf("matching ticket did not reach the check: %d %s", code, out)
				}
			} else if code != exitFail || !strings.Contains(out, `"reason":"mongo-handover-mismatch"`) || check.n != 0 {
				t.Fatalf("changed settings reached the check or gave the wrong refusal: %d %s", code, out)
			}
		})
	}
}

func TestBL1040MongoKeeperTicketRequiresAllSettings(t *testing.T) {
	const address = "203.0.113.9:27017"
	for _, field := range []string{"address", "tlsMode", "caFile", "authSource"} {
		t.Run(field, func(t *testing.T) {
			var ticket map[string]json.RawMessage
			if err := json.Unmarshal(boundMongoDoc(t, address, "bob", "pw", "off", "", ""), &ticket); err != nil {
				t.Fatal(err)
			}
			delete(ticket, field)
			raw, err := json.Marshal(ticket)
			if err != nil {
				t.Fatal(err)
			}
			r, path, _ := redisRig(t, "")
			check := &mongoCall{}
			r.d.mongoCheck = check.fn
			r.d.secretHandover = (&handoverCall{answer: raw}).fetch
			code, out, _ := r.do("set-mongo-credentials", "--config", path, mongoAddrF, address, "--mongo-tls", "off",
				"--accept-remote", "--test-only", secretHandoverFlags, testHandoverID, "--keeper-pipe", testHandoverPipe, "--json")
			if code != exitFail || !strings.Contains(out, `"reason":"mongo-handover-mismatch"`) || check.n != 0 {
				t.Fatalf("incomplete ticket reached the check or gave the wrong refusal: %d %s", code, out)
			}
		})
	}
}

func TestBL1040MongoKeeperTicketVersionAndFetchFailures(t *testing.T) {
	for _, tc := range []struct {
		name, reason string
		handover     *handoverCall
	}{
		{"future version", "mongo-handover-mismatch", &handoverCall{answer: []byte(`{"v":4,"kind":"mongo","address":"localhost:27017","user":"bob","password":"pw","tlsMode":"off","caFile":"","authSource":""}`)}},
		{"fetch failed", "login-handover", &handoverCall{answerFail: errHandover}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, path, _ := redisRig(t, "")
			check := &mongoCall{}
			r.d.mongoCheck = check.fn
			r.d.secretHandover = tc.handover.fetch
			code, out, _ := r.do("set-mongo-credentials", "--config", path, mongoAddrF, mongoAddr, "--test-only",
				secretHandoverFlags, testHandoverID, "--keeper-pipe", testHandoverPipe, "--json")
			if code != exitFail || !strings.Contains(out, `"reason":"`+tc.reason+`"`) || check.n != 0 {
				t.Fatalf("unexpected handover result: %d %s (%d checks)", code, out, check.n)
			}
		})
	}
}

// BL-1040: a remote flag never turns the default encryption mode into an explicit choice.
func TestBL1040MongoRemoteOffMustBeTyped(t *testing.T) {
	for _, tls := range [][]string{nil, {"--mongo-tls="}, {"--mongo-tls", "off"}, {"-t", "off"}} {
		r, path, _ := redisRig(t, credJSON("alice", "pw"))
		check := &mongoCall{}
		r.d.mongoCheck = check.fn
		args := []string{"set-mongo-credentials", "--config", path, mongoAddrF, "203.0.113.9:27017",
			"--accept-remote", "--test-only", "--credential-stdin", "--json"}
		code, out, _ := r.do(append(args, tls...)...)
		if len(tls) < 2 {
			if code != exitFail || !strings.Contains(out, "mongo-remote-encryption-needed") || check.n != 0 {
				t.Errorf("%v: default Off reached the check: %d %s", tls, code, out)
			}
		} else if code != exitOK || check.n != 1 {
			t.Errorf("%v: explicit Off did not reach the check: %d %s", tls, code, out)
		}
	}
}

// BL-1040: a local save does not report or attempt a remote audit, even with the flag.
func TestBL1040MongoLocalFlagSkipsAcceptanceAudit(t *testing.T) {
	r, path, _ := redisRig(t, credJSON("alice", "pw"))
	if err := os.MkdirAll(r.env.prog, 0o700); err != nil {
		t.Fatal(err)
	}
	r.d.mongoCheck = (&mongoCall{}).fn
	code, out, stderr := r.do("set-mongo-credentials", "--config", path, mongoAddrF, mongoAddr, "--accept-remote", "--credential-stdin", "--json")
	entries, problem, err := blackbox.ReadAudit(filepath.Join(r.env.prog, blackbox.ConfigChangeDir))
	if code != exitOK || strings.Contains(out, "remoteAuditRecorded") || strings.Contains(stderr, "audit history") ||
		err != nil || problem != "" || len(entries) != 0 {
		t.Fatalf("local save reported a remote audit: %d %s %s", code, out, stderr)
	}
}

// BL-1040: explicitly accepting remote use cannot authorize a special-use IP literal.
func TestBL1040MongoCLIRefusesProhibitedRemoteTargets(t *testing.T) {
	for _, address := range []string{"169.254.169.254:27017", "0.0.0.0:27017", "224.0.0.1:27017", "255.255.255.255:27017", "[::1]:27017"} {
		r, path, _ := redisRig(t, credJSON("alice", "pw"))
		check := &mongoCall{}
		r.d.mongoCheck = check.fn
		code, out, _ := r.do("set-mongo-credentials", "--config", path, mongoAddrF, address, "--mongo-tls", "system",
			"--accept-remote", "--test-only", "--credential-stdin", "--json")
		if code != exitFail || !strings.Contains(out, reasonMongoNotLocal) || !strings.Contains(out, "an IPv6 or special-use address") || check.n != 0 {
			t.Errorf("%s reached the check or gave the wrong refusal: %d %s", address, code, out)
		}
	}
}

// BL-1040: a failed administrator audit is visible even though the login was saved.
func TestBL1040MongoCLIAuditFailureKeepsSave(t *testing.T) {
	r, path, _ := redisRig(t, credJSON("alice", "pw"))
	auditPath := filepath.Join(r.env.prog, blackbox.ConfigChangeDir)
	if err := os.MkdirAll(filepath.Dir(auditPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(auditPath, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	r.d.mongoCheck = (&mongoCall{}).fn
	code, out, stderr := r.do("set-mongo-credentials", "--config", path, mongoAddrF, "203.0.113.9:27017",
		"--mongo-tls", "system", "--accept-remote", "--credential-stdin", "--json")
	cred, found, err := bbmongo.LoadCredential(mongoDir(r, path), testSealer{})
	if code != exitOK || !found || err != nil || cred.RemotePin() != "203.0.113.9:27017" || cred.AcceptedRemoteIP != "" ||
		!strings.Contains(out, `"remotePinSaved":true`) || !strings.Contains(out, `"remoteAuditRecorded":false`) ||
		!strings.Contains(stderr, "The Mongo login was saved. The administrator audit history could not be updated.") ||
		!strings.Contains(stderr, "The Blackbox service will keep connecting to it over the network.") {
		t.Fatalf("audit failure should leave a name-only System pin and report a warning: %d %s %s (%v)", code, out, stderr, err)
	}
}
