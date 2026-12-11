package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/bbmongo"
	"api-audit-explorer/internal/blackbox"
)

func bl1040CAPEM(t *testing.T) (certPEM, keyPEM string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "bl1040 ca"}, NotBefore: time.Now().Add(-time.Hour),
		NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	kd, _ := x509.MarshalPKCS8PrivateKey(key)
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})), string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: kd}))
}

func bl1040Set(t *testing.T, extra ...string) (code int, out string, mc *mongoCall, r *rig, path string) {
	t.Helper()
	r, path, _ = redisRig(t, credJSON("alice", "pw-planted-1040"))
	mc = &mongoCall{databases: 2, mech: mechSHA256}
	r.d.mongoCheck = mc.fn
	args := append([]string{"set-mongo-credentials", "--config", path, mongoAddrF, mongoAddr, "--credential-stdin", "--json"}, extra...)
	code, out, _ = r.do(args...)
	return code, out, mc, r, path
}

func TestBL1040FlagDefaultIsOffAndStoresNothingNew(t *testing.T) {
	c, out, mc, r, path := bl1040Set(t)
	if c != 0 || mc.tl != (tlsChoice{}) {
		t.Fatalf("%d %s %+v", c, out, mc.tl)
	}
	got, found, err := bbmongo.LoadCredential(mongoDir(r, path), testSealer{})
	if err != nil || !found || got.TLS || got.TLSMode != "" || got.CACert != "" {
		t.Fatalf("%+v %v %v", got, found, err)
	}
}

func TestBL1040FlagModes(t *testing.T) {
	for _, mode := range []string{"off", "system", "insecure"} {
		c, out, mc, r, path := bl1040Set(t, "--mongo-tls", mode)
		want := mode
		if mode == "off" {
			want = ""
		}
		if c != 0 || mc.tl.Mode != want || mc.tl.CA != "" {
			t.Fatalf("%s: %d %s %+v", mode, c, out, mc.tl)
		}
		got, _, err := bbmongo.LoadCredential(mongoDir(r, path), testSealer{})
		if err != nil || got.TLSMode != want || got.TLS != (mode != "off") {
			t.Fatalf("%s: %+v %v", mode, got, err)
		}
	}
}

func TestBL1040FlagCustomReadsTheCAFileIntoTheSealedLogin(t *testing.T) {
	certPEM, _ := bl1040CAPEM(t)
	file := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(file, []byte(certPEM), 0o600); err != nil {
		t.Fatal(err)
	}
	c, out, mc, r, path := bl1040Set(t, "--mongo-tls", "custom", "--mongo-ca-file", file)
	if c != 0 || mc.tl.Mode != "custom" || mc.tl.CA != certPEM {
		t.Fatalf("%d %s", c, out)
	}
	if strings.Contains(out, "BEGIN CERTIFICATE") || strings.Contains(out, "pw-planted-1040") {
		t.Error("the answer holds the CA text or the password")
	}
	got, found, err := bbmongo.LoadCredential(mongoDir(r, path), testSealer{})
	if err != nil || !found || got.TLSMode != "custom" || got.CACert != certPEM {
		t.Fatalf("%+v %v %v", got, found, err)
	}
}

func TestBL1040FlagRefusals(t *testing.T) {
	certPEM, keyPEM := bl1040CAPEM(t)
	dir := t.TempDir()
	write := func(name, text string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	good := write("ca.pem", certPEM)
	cases := map[string]struct {
		flags  []string
		reason string
	}{
		"unknown mode":          {[]string{"--mongo-tls", "strict"}, reasonMongoTLSMode},
		"on is not a mode":      {[]string{"--mongo-tls", "on"}, reasonMongoTLSMode},
		"ca file with system":   {[]string{"--mongo-tls", "system", "--mongo-ca-file", good}, reasonMongoTLSMode},
		"ca file with default":  {[]string{"--mongo-ca-file", good}, reasonMongoTLSMode},
		"custom without a file": {[]string{"--mongo-tls", "custom"}, reasonMongoCAFile},
		"file that is missing":  {[]string{"--mongo-tls", "custom", "--mongo-ca-file", filepath.Join(dir, "missing.pem")}, reasonMongoCAFile},
		"relative path":         {[]string{"--mongo-tls", "custom", "--mongo-ca-file", "ca.pem"}, reasonMongoCAFile},
		"a folder":              {[]string{"--mongo-tls", "custom", "--mongo-ca-file", dir}, reasonMongoCAFile},
		"not a certificate":     {[]string{"--mongo-tls", "custom", "--mongo-ca-file", write("text.pem", "hello")}, reasonMongoCAFile},
		"a private key":         {[]string{"--mongo-tls", "custom", "--mongo-ca-file", write("key.pem", keyPEM)}, reasonMongoCAKey},
		"certificate and key":   {[]string{"--mongo-tls", "custom", "--mongo-ca-file", write("both.pem", certPEM+keyPEM)}, reasonMongoCAKey},
		"too big":               {[]string{"--mongo-tls", "custom", "--mongo-ca-file", write("big.pem", certPEM+strings.Repeat("\n", bbmongo.MaxCACertBytes))}, reasonMongoCAFile},
	}
	for name, tc := range cases {
		c, out, mc, r, path := bl1040Set(t, tc.flags...)
		if c != exitFail || !strings.Contains(out, tc.reason) || mc.n != 0 || bbmongo.HasCredential(mongoDir(r, path)) {
			t.Errorf("%s: %d %s (checked %d times)", name, c, out, mc.n)
		}
		if strings.Contains(out, "BEGIN") || strings.Contains(out, dir) {
			t.Errorf("%s: the answer holds file text or the path: %s", name, out)
		}
	}
}

func TestBL1040TLSStagesReachTheAnswerWithTheirOwnReason(t *testing.T) {
	cases := map[error]string{
		errMongoTLSNeeded: reasonMongoTLSNeeded, errMongoTLSName: reasonMongoTLSName, errMongoTLSUntrusted: reasonMongoTLSUntrusted,
		errMongoTLSInvalid: reasonMongoTLSInvalid, errMongoTLSRefused: reasonMongoTLSRefused, errMongoUnreachable: reasonMongoUnreachable,
	}
	for cerr, reason := range cases {
		r, path, _ := redisRig(t, credJSON("alice", "pw"))
		r.d.mongoCheck = (&mongoCall{err: cerr}).fn
		c, out, _ := r.do("set-mongo-credentials", "--config", path, mongoAddrF, mongoAddr, "--credential-stdin", "--json")
		if c != exitFail || !strings.Contains(out, `"reason":"`+reason+`"`) || bbmongo.HasCredential(mongoDir(r, path)) {
			t.Errorf("%v: %d %s", cerr, c, out)
		}
		if reason != reasonMongoUnreachable && strings.Contains(out, "mongo-unreachable") {
			t.Errorf("%v collapsed to mongo-unreachable", cerr)
		}
		if cerr != errMongoTLSInvalid && !strings.Contains(out, "Nothing was saved.") {
			t.Errorf("%v: the sentence does not say nothing was saved: %s", cerr, out)
		}
	}
}

func TestBL1040MapMongoErrKeepsTheTLSStages(t *testing.T) {
	cases := map[error]error{
		bbmongo.ErrTLSNeeded: errMongoTLSNeeded, bbmongo.ErrTLSName: errMongoTLSName, bbmongo.ErrTLSUntrusted: errMongoTLSUntrusted,
		bbmongo.ErrTLSInvalid: errMongoTLSInvalid, bbmongo.ErrTLSRefused: errMongoTLSRefused, bbmongo.ErrUnreachable: errMongoUnreachable,
	}
	for in, want := range cases {
		if got := mapMongoErr(in); !errors.Is(got, want) {
			t.Errorf("%v -> %v, want %v", in, got, want)
		}
	}
}

func TestBL1040CheckGivesTheDialerTheTLSSetting(t *testing.T) {
	var seen bbmongo.Credential
	dial := func(c bbmongo.Credential) (mongoSession, error) {
		seen = c
		return nil, errors.New("stop")
	}
	_, _, _, err := mongoCheckTLS(dial, bbmongo.Credential{Host: "localhost", Port: 27017, User: "u", Password: "pw", TLSMode: "custom", CACert: "PEM-TEXT"})
	if !errors.Is(err, errMongoUnreachable) || seen.TLSMode != "custom" || seen.CACert != "PEM-TEXT" || seen.Host != "localhost" {
		t.Fatalf("%v %+v", err, seen)
	}
}

// The word tables are one text in two places: the helper prints a reason, the app shows the sentence from its own table.
func TestBL1040WordTablesAreIdentical(t *testing.T) {
	for reason, sentence := range mongoReasonSentences {
		got, ok := blackbox.MongoReasonWords(reason)
		if !ok || got != sentence {
			t.Errorf("%s: helper %q, app %q (known: %v)", reason, sentence, got, ok)
		}
	}
	for _, reason := range []string{reasonMongoTLSNeeded, reasonMongoTLSName, reasonMongoTLSUntrusted, reasonMongoTLSInvalid, reasonMongoTLSRefused,
		reasonMongoCAFile, reasonMongoTLSMode, "mongo-remote-warning", reasonMongoRemoteEncryption, "mongo-remote-insecure-warning", "mongo-remote-verified-warning"} {
		if _, ok := mongoReasonSentences[reason]; !ok {
			t.Errorf("%s is missing from the helper table", reason)
		}
	}
	for _, reason := range []string{"mongo-tls-needed", "mongo-tls-name", "mongo-tls-untrusted", "mongo-tls-invalid", "mongo-tls-refused", "mongo-ca-file"} {
		if s, ok := blackbox.MongoReasonWords(reason); !ok || !strings.HasSuffix(s, ".") {
			t.Errorf("%s: %q", reason, s)
		}
	}
	const mismatchWords = "The Blackbox and Unravis disagree about this connection's settings or versions. Update both to the same version, then try again. Nothing was saved."
	if got := mongoReasonSentences["mongo-handover-mismatch"]; got != mismatchWords {
		t.Errorf("mongo-handover-mismatch: %q", got)
	}
}

func TestBL1040HelpTextNamesBothFlagsAndTheRisk(t *testing.T) {
	h := verbHelp["set-mongo-credentials"]
	for _, want := range []string{"--mongo-tls", "--mongo-ca-file", "off", "system", "custom", "insecure", "NOT"} {
		if !strings.Contains(h, want) {
			t.Errorf("help lacks %q", want)
		}
	}
}

// BL-1040: the short names (-a, -t, -c) do the same as the long ones, for typing by hand on a server where nothing can be pasted.
func TestBL1040ShortFlagsMatchTheLongOnes(t *testing.T) {
	certPEM, _ := bl1040CAPEM(t)
	file := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(file, []byte(certPEM), 0o600); err != nil {
		t.Fatal(err)
	}
	r, path, _ := redisRig(t, credJSON("alice", "pw-planted-1040"))
	mc := &mongoCall{databases: 2, mech: mechSHA256}
	r.d.mongoCheck = mc.fn
	c, out, _ := r.do("set-mongo-credentials", "--config", path, "-a", mongoAddr, "--credential-stdin", "--json", "-t", "custom", "-c", file)
	if c != 0 || mc.tl.Mode != "custom" || mc.tl.CA != certPEM {
		t.Fatalf("%d %s %+v", c, out, mc.tl)
	}
}
