package main

import (
	"bufio"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"api-audit-explorer/internal/bbredis"
	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/sealedfile"
)

// ---- a small PKI and a TLS-only fake Redis, made in the test (no files) ----

type bl1040RPKI struct {
	cert  *x509.Certificate
	key   *ecdsa.PrivateKey
	caPEM string
}

func bl1040RNewCA(t *testing.T) *bl1040RPKI {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	serial, _ := rand.Int(rand.Reader, big.NewInt(1<<60))
	tpl := &x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: "bl1040 redis ca"}, NotBefore: time.Now().Add(-time.Hour),
		NotAfter: time.Now().Add(24 * time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return &bl1040RPKI{cert: cert, key: key, caPEM: string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))}
}

func (p *bl1040RPKI) leaf(t *testing.T, name string, notBefore, notAfter time.Time) tls.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	serial, _ := rand.Int(rand.Reader, big.NewInt(1<<60))
	tpl := &x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: name}, NotBefore: notBefore, NotAfter: notAfter,
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, DNSNames: []string{name}}
	der, err := x509.CreateCertificate(rand.Reader, tpl, p.cert, &key.PublicKey, p.key)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}

func (p *bl1040RPKI) good(t *testing.T, name string) tls.Certificate {
	return p.leaf(t, name, time.Now().Add(-time.Hour), time.Now().Add(time.Hour))
}

func bl1040ReadCmd(r *bufio.Reader) ([]string, error) {
	line, err := r.ReadString('\n')
	if err != nil {
		return nil, err
	}
	if !strings.HasPrefix(line, "*") {
		return nil, io.ErrUnexpectedEOF
	}
	n, _ := strconv.Atoi(strings.TrimSpace(line[1:]))
	args := make([]string, 0, n)
	for i := 0; i < n; i++ {
		l, err := r.ReadString('\n')
		if err != nil || len(l) < 2 {
			return nil, io.ErrUnexpectedEOF
		}
		sz, _ := strconv.Atoi(strings.TrimSpace(l[1:]))
		buf := make([]byte, sz+2)
		if _, err := io.ReadFull(r, buf); err != nil {
			return nil, err
		}
		args = append(args, string(buf[:sz]))
	}
	return args, nil
}

// bl1040Redis is a fake Redis. With a cert it is TLS-only (hellos counts the ClientHellos it saw). With pass set it asks for AUTH.
type bl1040Redis struct {
	port int
	mu   sync.Mutex
	cmds []string
	hel  int
}

func (s *bl1040Redis) commands() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.cmds...)
}

func (s *bl1040Redis) hellos() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.hel
}

func (s *bl1040Redis) sawAuth() bool {
	for _, c := range s.commands() {
		if c == "AUTH" {
			return true
		}
	}
	return false
}

func bl1040StartRedis(t *testing.T, cert *tls.Certificate, pass string) *bl1040Redis {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := &bl1040Redis{port: ln.Addr().(*net.TCPAddr).Port}
	l := net.Listener(ln)
	if cert != nil {
		l = tls.NewListener(ln, &tls.Config{Certificates: []tls.Certificate{*cert}, MinVersion: tls.VersionTLS12,
			GetConfigForClient: func(*tls.ClientHelloInfo) (*tls.Config, error) {
				s.mu.Lock()
				s.hel++
				s.mu.Unlock()
				return nil, nil
			}})
	}
	t.Cleanup(func() { _ = l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go s.serve(c, pass)
		}
	}()
	return s
}

func (s *bl1040Redis) serve(c net.Conn, pass string) {
	defer func() { _ = c.Close() }()
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	authed := pass == ""
	r := bufio.NewReader(c)
	for {
		args, err := bl1040ReadCmd(r)
		if err != nil || len(args) == 0 {
			return
		}
		first := strings.ToUpper(args[0])
		s.mu.Lock()
		s.cmds = append(s.cmds, first)
		s.mu.Unlock()
		switch {
		case first == "AUTH":
			if len(args) >= 2 && args[len(args)-1] == pass {
				authed = true
				_, _ = io.WriteString(c, "+OK\r\n")
			} else {
				_, _ = io.WriteString(c, "-WRONGPASS invalid username-password pair\r\n")
			}
		case !authed:
			_, _ = io.WriteString(c, "-NOAUTH Authentication required.\r\n")
		case first == "PING":
			_, _ = io.WriteString(c, "+PONG\r\n")
		case first == "INFO":
			body := "# Server\r\nredis_version:7.0.0\r\n"
			_, _ = io.WriteString(c, fmt.Sprintf("$%d\r\n%s\r\n", len(body), body))
		default:
			_, _ = io.WriteString(c, "+OK\r\n")
		}
	}
}

// bl1040PlainCloser is a plain Redis that is sent a TLS ClientHello: like the real one it answers an error line and closes.
func bl1040PlainCloser(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer func() { _ = c.Close() }()
				_ = c.SetReadDeadline(time.Now().Add(2 * time.Second))
				var b [1]byte
				if _, err := c.Read(b[:]); err == nil {
					_, _ = io.WriteString(c, "-ERR Protocol error: invalid multibulk length\r\n")
				}
			}()
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port
}

// bl1040Trusting makes both listener-owner checks pass: the fake is this test program, not an installed service.
func bl1040Trusting(t *testing.T) {
	t.Helper()
	oldPeer, oldListener := bbredis.TLSPeerCheck, bbredis.ListenerCheck
	bbredis.TLSPeerCheck = func(net.Conn, int, time.Time) error { return nil }
	bbredis.ListenerCheck = func(*bbredis.Client, int) error { return nil }
	t.Cleanup(func() { bbredis.TLSPeerCheck, bbredis.ListenerCheck = oldPeer, oldListener })
}

// ---- flag parsing ----

func bl1040WriteFile(t *testing.T, dir, name, text string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestBL1040RedisTLSChoiceFlagRules(t *testing.T) {
	certPEM, keyPEM := bl1040CAPEM(t)
	dir := t.TempDir()
	good := bl1040WriteFile(t, dir, "ca.pem", certPEM)
	const name = "redis.example.test"

	ok := map[string]struct {
		in   redisTLSFlags
		want bbredis.TLSSettings
	}{
		"nothing given is off":      {redisTLSFlags{}, bbredis.TLSSettings{}},
		"off":                       {redisTLSFlags{Mode: "off"}, bbredis.TLSSettings{}},
		"system with a name":        {redisTLSFlags{Mode: "system", ServerName: name}, bbredis.TLSSettings{Mode: "system", ServerName: name}},
		"system with an IP":         {redisTLSFlags{Mode: "system", ServerName: "10.1.2.3"}, bbredis.TLSSettings{Mode: "system", ServerName: "10.1.2.3"}},
		"insecure needs no name":    {redisTLSFlags{Mode: "insecure"}, bbredis.TLSSettings{Mode: "insecure"}},
		"insecure may carry a name": {redisTLSFlags{Mode: "insecure", ServerName: name}, bbredis.TLSSettings{Mode: "insecure", ServerName: name}},
		"custom reads the CA file":  {redisTLSFlags{Mode: "custom", CAFile: good, ServerName: name}, bbredis.TLSSettings{Mode: "custom", CACert: certPEM, ServerName: name}},
	}
	for label, tc := range ok {
		got, reason := redisTLSChoice(tc.in)
		if reason != "" || got != tc.want {
			t.Errorf("%s: %+v %q", label, got, reason)
		}
	}

	refused := map[string]struct {
		in     redisTLSFlags
		reason string
	}{
		"unknown mode":          {redisTLSFlags{Mode: "strict", ServerName: name}, reasonRedisTLSMode},
		"on is not a mode":      {redisTLSFlags{Mode: "on", ServerName: name}, reasonRedisTLSMode},
		"system without a name": {redisTLSFlags{Mode: "system"}, reasonRedisTLSMode},
		"system with host:port": {redisTLSFlags{Mode: "system", ServerName: "localhost:6379"}, reasonRedisTLSMode},
		"insecure bad name":     {redisTLSFlags{Mode: "insecure", ServerName: "a b"}, reasonRedisTLSMode},
		"name with off":         {redisTLSFlags{Mode: "off", ServerName: name}, reasonRedisTLSMode},
		"name alone":            {redisTLSFlags{ServerName: name}, reasonRedisTLSMode},
		"ca file with off":      {redisTLSFlags{Mode: "off", CAFile: good}, reasonRedisTLSMode},
		"ca file with system":   {redisTLSFlags{Mode: "system", CAFile: good, ServerName: name}, reasonRedisTLSMode},
		"ca file with insecure": {redisTLSFlags{Mode: "insecure", CAFile: good}, reasonRedisTLSMode},
		"ca file alone":         {redisTLSFlags{CAFile: good}, reasonRedisTLSMode},
		"custom without a name": {redisTLSFlags{Mode: "custom", CAFile: good}, reasonRedisTLSMode},
		"custom without a file": {redisTLSFlags{Mode: "custom", ServerName: name}, reasonRedisCAFile},
		"file that is missing":  {redisTLSFlags{Mode: "custom", CAFile: filepath.Join(dir, "missing.pem"), ServerName: name}, reasonRedisCAFile},
		"relative path":         {redisTLSFlags{Mode: "custom", CAFile: "ca.pem", ServerName: name}, reasonRedisCAFile},
		"a folder":              {redisTLSFlags{Mode: "custom", CAFile: dir, ServerName: name}, reasonRedisCAFile},
		"not a certificate":     {redisTLSFlags{Mode: "custom", CAFile: bl1040WriteFile(t, dir, "text.pem", "hello"), ServerName: name}, reasonRedisCAFile},
		"a private key":         {redisTLSFlags{Mode: "custom", CAFile: bl1040WriteFile(t, dir, "key.pem", keyPEM), ServerName: name}, reasonRedisCAKey},
		"certificate and key":   {redisTLSFlags{Mode: "custom", CAFile: bl1040WriteFile(t, dir, "both.pem", certPEM+keyPEM), ServerName: name}, reasonRedisCAKey},
		"too big":               {redisTLSFlags{Mode: "custom", CAFile: bl1040WriteFile(t, dir, "big.pem", certPEM+strings.Repeat("\n", bbredis.MaxCACertBytes)), ServerName: name}, reasonRedisCAFile},
	}
	for label, tc := range refused {
		got, reason := redisTLSChoice(tc.in)
		if reason != tc.reason || got != (bbredis.TLSSettings{}) {
			t.Errorf("%s: %+v %q, want %q", label, got, reason, tc.reason)
		}
	}
}

// ---- set-redis-tls ----

type probeCall struct {
	n   int
	got bbredis.TLSSettings
	err error
}

func (p *probeCall) fn(_ int, t bbredis.TLSSettings) error {
	p.n++
	p.got = t
	return p.err
}

func bl1040RedisSet(t *testing.T, probe *probeCall, args ...string) (code int, out string, r *rig, dir string) {
	t.Helper()
	r, path, dir := redisRig(t, "")
	r.d.redisProbe = probe.fn
	code, out, _ = r.do(append([]string{"set-redis-tls", "--config", path, "--json"}, args...)...)
	return code, out, r, dir
}

func TestBL1040SetRedisTLSSealsTheSettingAndNeverTouchesThePassword(t *testing.T) {
	certPEM, _ := bl1040CAPEM(t)
	ca := bl1040WriteFile(t, t.TempDir(), "ca.pem", certPEM)
	cases := map[string][]string{
		"system":   {"--redis-tls", "system", "--redis-server-name", "redis.example.test"},
		"insecure": {"--redis-tls", "insecure"},
		"custom":   {"--redis-tls", "custom", "--redis-ca-file", ca, "--redis-server-name", "redis.example.test"},
	}
	for mode, args := range cases {
		probe := &probeCall{}
		c, out, _, dir := bl1040RedisSet(t, probe, args...)
		if c != 0 || !strings.Contains(out, `"saved":true`) || probe.n != 1 || probe.got.Mode != mode {
			t.Fatalf("%s: %d %s (probed %d, %+v)", mode, c, out, probe.n, probe.got)
		}
		got, found, err := bbredis.LoadTLS(dir, testSealer{})
		if err != nil || !found || got != probe.got {
			t.Fatalf("%s: %+v %v %v", mode, got, found, err)
		}
		if bbredis.HasPassword(dir) {
			t.Errorf("%s: a password file was made by a command that has no password", mode)
		}
		if strings.Contains(out, "BEGIN") {
			t.Errorf("%s: the answer holds certificate text", mode)
		}
		raw, _ := os.ReadFile(filepath.Join(dir, bbredis.TLSFile)) //nolint:gosec // test file
		if strings.Contains(string(raw), "redis.example.test") || strings.Contains(string(raw), "BEGIN CERTIFICATE") {
			t.Errorf("%s: the stored file is readable text", mode)
		}
	}
}

func TestBL1040SetRedisTLSSkipTestAndRequiredFlag(t *testing.T) {
	probe := &probeCall{err: errRedisUnreachable}
	if c, out, _, dir := bl1040RedisSet(t, probe, "--redis-tls", "insecure", "--skip-test"); c != 0 || probe.n != 0 || !bbredis.HasTLS(dir) {
		t.Fatalf("skip-test: %d %s probed=%d", c, out, probe.n)
	}
	probe = &probeCall{}
	if c, out, _, dir := bl1040RedisSet(t, probe); c != exitFail || !strings.Contains(out, `"reason":"`+reasonRedisTLSMode+`"`) || probe.n != 0 || bbredis.HasTLS(dir) {
		t.Fatalf("no flag: %d %s", c, out)
	}
}

func TestBL1040SetRedisTLSEachStageHasItsOwnReasonAndSavesNothing(t *testing.T) {
	cases := map[error]string{
		errRedisTLSNeeded: reasonRedisTLSNeeded, errRedisTLSName: reasonRedisTLSName, errRedisTLSUntrusted: reasonRedisTLSUntrusted,
		errRedisTLSInvalid: reasonRedisTLSInvalid, errRedisTLSRefused: reasonRedisTLSRefused, errRedisNotTrusted: reasonRedisNotTrusted,
		errRedisUnreachable: reasonRedisUnreachable,
	}
	for cerr, reason := range cases {
		probe := &probeCall{err: cerr}
		c, out, _, dir := bl1040RedisSet(t, probe, "--redis-tls", "system", "--redis-server-name", "redis.example.test")
		if c != exitFail || !strings.Contains(out, `"reason":"`+reason+`"`) || bbredis.HasTLS(dir) {
			t.Errorf("%v: %d %s", cerr, c, out)
		}
		if reason != reasonRedisUnreachable && strings.Contains(out, "redis-unreachable") {
			t.Errorf("%v collapsed to redis-unreachable", cerr)
		}
		if reason != reasonRedisTLSSave && !strings.Contains(out, "Nothing was saved.") && !strings.Contains(out, "was not sent") {
			t.Errorf("%v: the sentence does not say nothing was saved: %s", cerr, out)
		}
	}
	for label, flags := range map[string][]string{
		"unknown mode":    {"--redis-tls", "strict", "--redis-server-name", "a.test"},
		"system no name":  {"--redis-tls", "system"},
		"ca file missing": {"--redis-tls", "custom", "--redis-server-name", "a.test", "--redis-ca-file", filepath.Join(t.TempDir(), "none.pem")},
	} {
		probe := &probeCall{}
		c, out, _, dir := bl1040RedisSet(t, probe, flags...)
		if c != exitFail || probe.n != 0 || bbredis.HasTLS(dir) {
			t.Errorf("%s: %d %s probed=%d", label, c, out, probe.n)
		}
	}
}

func TestBL1040SetRedisTLSOffAndClearRemoveTheSetting(t *testing.T) {
	for _, args := range [][]string{{"--redis-tls", "off"}, {"--clear"}} {
		r, path, dir := redisRig(t, "")
		r.d.redisProbe = (&probeCall{}).fn
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := bbredis.SaveTLS(dir, bbredis.TLSSettings{Mode: "insecure"}, testSealer{}); err != nil {
			t.Fatal(err)
		}
		if c, out, _ := r.do(append([]string{"set-redis-tls", "--config", path, "--json"}, args...)...); c != 0 || bbredis.HasTLS(dir) {
			t.Fatalf("%v: %d %s", args, c, out)
		}
		if c, _, _ := r.do(append([]string{"set-redis-tls", "--config", path}, args...)...); c != 0 {
			t.Fatalf("%v twice: %d", args, c)
		}
	}
	// --clear takes no setting
	r, path, dir := redisRig(t, "")
	if c, out, _ := r.do("set-redis-tls", "--config", path, "--json", "--clear", "--redis-tls", "system", "--redis-server-name", "a.test"); c != exitFail || !strings.Contains(out, reasonRedisTLSMode) || bbredis.HasTLS(dir) {
		t.Fatalf("clear with a setting: %d %s", c, out)
	}
}

func TestBL1040SetRedisTLSNeedsAnAdministrator(t *testing.T) {
	r, path, dir := redisRig(t, "")
	probe := &probeCall{}
	r.d.redisProbe = probe.fn
	r.env.admin = false
	if c, _, _ := r.do("set-redis-tls", "--config", path, "--json", "--redis-tls", "insecure"); c == 0 || probe.n != 0 || bbredis.HasTLS(dir) {
		t.Fatalf("a non-administrator changed the setting: %d probed=%d", c, probe.n)
	}
}

// ---- set-redis-password with the same flags ----

type tlsCheckCall struct {
	n          int
	pass       string
	got        bbredis.TLSSettings
	err        error
	plainCalls int
}

func (c *tlsCheckCall) fn(_ int, _, pw string, t bbredis.TLSSettings) error {
	c.n++
	c.pass, c.got = pw, t
	return c.err
}

func (c *tlsCheckCall) plain(int, string, string) error { c.plainCalls++; return nil }

func TestBL1040SetRedisPasswordWithFlagsSavesBothInOneStep(t *testing.T) {
	r, path, dir := redisRig(t, "pw-planted-1040\n")
	cc := &tlsCheckCall{}
	r.d.redisCheckTLS = cc.fn
	r.d.redisCheck = cc.plain
	c, out, errs := r.do("set-redis-password", "--config", path, "--json", "--redis-tls", "system", "--redis-server-name", "redis.example.test")
	if c != 0 || cc.n != 1 || cc.plainCalls != 0 || cc.got.Mode != "system" || cc.got.ServerName != "redis.example.test" || cc.pass != "pw-planted-1040" {
		t.Fatalf("%d %s %s (%+v)", c, out, errs, cc)
	}
	if strings.Contains(out+errs, "pw-planted-1040") {
		t.Fatal("the password was printed")
	}
	if pw, found, err := bbredis.LoadPassword(dir, testSealer{}); err != nil || !found || pw != "pw-planted-1040" { //nolint:gosec // a fake test password
		t.Fatalf("password: %v %v", found, err)
	}
	if got, found, err := bbredis.LoadTLS(dir, testSealer{}); err != nil || !found || got.Mode != "system" {
		t.Fatalf("tls: %+v %v %v", got, found, err)
	}
}

func TestBL1040SetRedisPasswordWithoutFlagsChangesNothingAboutTLS(t *testing.T) {
	// no setting saved: the plain check, no tls.sealed (today's installs are untouched)
	r, path, dir := redisRig(t, "pw\n")
	cc := &tlsCheckCall{}
	r.d.redisCheckTLS = cc.fn
	r.d.redisCheck = cc.plain
	if c, out, _ := r.do("set-redis-password", "--config", path, "--json"); c != 0 || cc.plainCalls != 1 || cc.n != 0 || bbredis.HasTLS(dir) {
		t.Fatalf("%d %s plain=%d tls=%d", c, out, cc.plainCalls, cc.n)
	}
	// a setting is saved: it is the one used and it stays as it is
	saved := bbredis.TLSSettings{Mode: "system", ServerName: "redis.example.test"}
	if err := bbredis.SaveTLS(dir, saved, testSealer{}); err != nil {
		t.Fatal(err)
	}
	before := bbredis.TLSSnapshot(dir)
	r.d.stdin = strings.NewReader("pw2\n")
	if c, out, _ := r.do("set-redis-password", "--config", path, "--json"); c != 0 || cc.n != 1 || cc.got != saved || cc.plainCalls != 1 {
		t.Fatalf("%d %s plain=%d tls=%d %+v", c, out, cc.plainCalls, cc.n, cc.got)
	}
	if string(bbredis.TLSSnapshot(dir)) != string(before) {
		t.Fatal("the saved setting was rewritten")
	}
	// an explicit --redis-tls off removes it, and the check is then plain
	r.d.stdin = strings.NewReader("pw3\n")
	if c, out, _ := r.do("set-redis-password", "--config", path, "--json", "--redis-tls", "off"); c != 0 || cc.n != 1 || cc.plainCalls != 2 || bbredis.HasTLS(dir) {
		t.Fatalf("%d %s plain=%d tls=%d", c, out, cc.plainCalls, cc.n)
	}
}

func TestBL1040SetRedisPasswordSavesNothingWhenTheCheckFailsOrTheFlagIsBad(t *testing.T) {
	for cerr, reason := range map[error]string{errRedisTLSName: reasonRedisTLSName, errRedisTLSUntrusted: reasonRedisTLSUntrusted, errRedisTLSNeeded: reasonRedisTLSNeeded} {
		r, path, dir := redisRig(t, "pw\n")
		r.d.redisCheckTLS = (&tlsCheckCall{err: cerr}).fn
		c, out, _ := r.do("set-redis-password", "--config", path, "--json", "--redis-tls", "system", "--redis-server-name", "redis.example.test")
		if c != exitFail || !strings.Contains(out, `"reason":"`+reason+`"`) || bbredis.HasTLS(dir) || bbredis.HasPassword(dir) {
			t.Errorf("%v: %d %s", cerr, c, out)
		}
	}
	// a bad flag is refused before the typed password is read
	r, path, dir := redisRig(t, "")
	in := strings.NewReader("pw\n")
	r.d.stdin = in
	cc := &tlsCheckCall{}
	r.d.redisCheckTLS = cc.fn
	c, out, _ := r.do("set-redis-password", "--config", path, "--json", "--redis-tls", "custom", "--redis-server-name", "a.test")
	if c != exitFail || !strings.Contains(out, reasonRedisCAFile) || in.Len() != 3 || cc.n != 0 || bbredis.HasPassword(dir) {
		t.Fatalf("%d %s unread=%d", c, out, in.Len())
	}
}

type bl1040SealSecondFails struct{ n *int }

func (s bl1040SealSecondFails) Protect(b []byte) ([]byte, error) {
	*s.n++
	if *s.n >= 2 {
		return nil, errors.New("seal failed")
	}
	return xorAll(b), nil
}
func (bl1040SealSecondFails) Unprotect(b []byte) ([]byte, error) { return xorAll(b), nil }

func TestBL1040FailedPasswordSavePutsTheOldTLSSettingBack(t *testing.T) {
	for _, hadBefore := range []bool{false, true} {
		r, path, dir := redisRig(t, "pw\n")
		r.d.redisCheckTLS = (&tlsCheckCall{}).fn
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		var before []byte
		if hadBefore {
			if err := bbredis.SaveTLS(dir, bbredis.TLSSettings{Mode: "insecure"}, testSealer{}); err != nil {
				t.Fatal(err)
			}
			before = bbredis.TLSSnapshot(dir)
		}
		n := 0
		r.d.sealer = func() (sealedfile.Protector, error) { return bl1040SealSecondFails{&n}, nil }
		c, out, _ := r.do("set-redis-password", "--config", path, "--json", "--redis-tls", "system", "--redis-server-name", "redis.example.test")
		if c != exitFail || !strings.Contains(out, reasonRedisSave) || bbredis.HasPassword(dir) {
			t.Fatalf("had=%v: %d %s", hadBefore, c, out)
		}
		if string(bbredis.TLSSnapshot(dir)) != string(before) || bbredis.HasTLS(dir) != hadBefore {
			t.Errorf("had=%v: the setting was not put back", hadBefore)
		}
	}
}

// ---- a real TLS server: each stage, and the order guarantee ----

func TestBL1040RealServerEachFailureStageNeverReceivesThePassword(t *testing.T) {
	bl1040Trusting(t)
	pki, other := bl1040RNewCA(t), bl1040RNewCA(t)
	const name = "redis.example.test"
	now := time.Now()
	custom := func(ca string) bbredis.TLSSettings {
		return bbredis.TLSSettings{Mode: "custom", CACert: ca, ServerName: name}
	}
	cases := []struct {
		label string
		cert  tls.Certificate
		set   bbredis.TLSSettings
		want  error
	}{
		{"wrong name", pki.good(t, name), bbredis.TLSSettings{Mode: "custom", CACert: pki.caPEM, ServerName: "other.example.test"}, errRedisTLSName},
		{"unknown CA", other.good(t, name), custom(pki.caPEM), errRedisTLSUntrusted},
		{"system roots do not know the CA", pki.good(t, name), bbredis.TLSSettings{Mode: "system", ServerName: name}, errRedisTLSUntrusted},
		{"expired", pki.leaf(t, name, now.Add(-48*time.Hour), now.Add(-24*time.Hour)), custom(pki.caPEM), errRedisTLSInvalid},
		{"not valid yet", pki.leaf(t, name, now.Add(24*time.Hour), now.Add(48*time.Hour)), custom(pki.caPEM), errRedisTLSInvalid},
	}
	for _, tc := range cases {
		cert := tc.cert
		s := bl1040StartRedis(t, &cert, "secret-pass")
		if err := redisCheckTLS(s.port, "", "secret-pass", tc.set); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, want %v", tc.label, err, tc.want)
		}
		if err := redisProbeTLS(s.port, tc.set); !errors.Is(err, tc.want) {
			t.Errorf("%s (probe): %v, want %v", tc.label, err, tc.want)
		}
		if cmds := s.commands(); len(cmds) != 0 {
			t.Errorf("%s: the server was sent %v after a failed certificate check", tc.label, cmds)
		}
	}
}

func TestBL1040RealServerCustomCAWithTheRightNameIsAcceptedAndAuthRuns(t *testing.T) {
	bl1040Trusting(t)
	pki := bl1040RNewCA(t)
	cert := pki.good(t, "redis.example.test")
	s := bl1040StartRedis(t, &cert, "secret-pass")
	set := bbredis.TLSSettings{Mode: "custom", CACert: pki.caPEM, ServerName: "redis.example.test"}
	if err := redisProbeTLS(s.port, set); err != nil {
		t.Fatalf("probe: %v", err)
	}
	if err := redisCheckTLS(s.port, "", "wrong", set); !errors.Is(err, errRedisRefused) {
		t.Fatalf("wrong password: %v", err)
	}
	if err := redisCheckTLS(s.port, "", "secret-pass", set); err != nil {
		t.Fatalf("right password: %v", err)
	}
	if !s.sawAuth() {
		t.Fatal("no AUTH reached the server")
	}
	// a TLS Redis with no password: nothing is sent, and a typed password is told so
	open := bl1040StartRedis(t, &cert, "")
	if err := redisCheckTLS(open.port, "", "pw", set); !errors.Is(err, errRedisNoPassword) || open.sawAuth() {
		t.Fatalf("no-password TLS server: %v auth=%v", err, open.sawAuth())
	}
	if err := redisCheckTLS(open.port, "", "", set); err != nil {
		t.Fatalf("TLS without a password: %v", err)
	}
}

func TestBL1040RealServerInsecureAcceptsAWrongNameOnPurpose(t *testing.T) {
	bl1040Trusting(t)
	pki := bl1040RNewCA(t)
	cert := pki.good(t, "somebody-else.test")
	s := bl1040StartRedis(t, &cert, "secret-pass")
	if err := redisCheckTLS(s.port, "", "secret-pass", bbredis.TLSSettings{Mode: "insecure"}); err != nil || !s.sawAuth() {
		t.Fatalf("insecure: %v auth=%v", err, s.sawAuth())
	}
}

func TestBL1040RealServerPlainClientToTLSOnlyIsTheTLSNeededStage(t *testing.T) {
	bl1040Trusting(t)
	pki := bl1040RNewCA(t)
	cert := pki.good(t, "redis.example.test")
	s := bl1040StartRedis(t, &cert, "secret-pass")
	for label, err := range map[string]error{
		"password check": redisCheckTLS(s.port, "", "secret-pass", bbredis.TLSSettings{}),
		"redisCheck":     redisCheck(s.port, "", "secret-pass"),
		"probe":          redisProbeTLS(s.port, bbredis.TLSSettings{}),
	} {
		if !errors.Is(err, errRedisTLSNeeded) {
			t.Errorf("%s: %v", label, err)
		}
	}
	if s.sawAuth() || len(s.commands()) != 0 {
		t.Fatalf("a plain client got through to the commands: %v", s.commands())
	}
	if redisTLSReason(errRedisTLSNeeded) != reasonRedisTLSNeeded {
		t.Fatal("the reason is not redis-tls-needed")
	}
}

func TestBL1040RealServerTLSClientToPlainListenerIsRefused(t *testing.T) {
	bl1040Trusting(t)
	port := bl1040PlainCloser(t)
	for _, set := range []bbredis.TLSSettings{{Mode: "system", ServerName: "redis.example.test"}, {Mode: "insecure"}} {
		if err := redisCheckTLS(port, "", "pw", set); !errors.Is(err, errRedisTLSRefused) {
			t.Errorf("%s: %v", set.Mode, err)
		}
		if err := redisProbeTLS(port, set); !errors.Is(err, errRedisTLSRefused) {
			t.Errorf("%s (probe): %v", set.Mode, err)
		}
	}
	// nothing at all on the port is "no answer", not a TLS stage
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	free := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	if err := redisProbeTLS(free, bbredis.TLSSettings{Mode: "insecure"}); !errors.Is(err, errRedisUnreachable) {
		t.Errorf("nothing listening: %v", err)
	}
	if err := redisProbeTLS(free, bbredis.TLSSettings{}); !errors.Is(err, errRedisUnreachable) {
		t.Errorf("nothing listening, plain: %v", err)
	}
}

// The ORDER guarantee, from the helper's side. (1) The listener-owner check fails: the server sees no ClientHello and no command.
// (2) It passes and the certificate is good but the check on the encrypted connection fails: PING only, never AUTH.
func TestBL1040ListenerOwnerCheckFailsMeansNoHandshakeAndNoAuth(t *testing.T) {
	pki := bl1040RNewCA(t)
	cert := pki.good(t, "redis.example.test")
	set := bbredis.TLSSettings{Mode: "custom", CACert: pki.caPEM, ServerName: "redis.example.test"}

	s := bl1040StartRedis(t, &cert, "secret-pass")
	oldPeer, oldListener := bbredis.TLSPeerCheck, bbredis.ListenerCheck
	t.Cleanup(func() { bbredis.TLSPeerCheck, bbredis.ListenerCheck = oldPeer, oldListener })
	bbredis.ListenerCheck = func(*bbredis.Client, int) error { return nil }
	bbredis.TLSPeerCheck = func(net.Conn, int, time.Time) error { return bbredis.ErrUntrustedListener }
	if err := redisCheckTLS(s.port, "", "secret-pass", set); !errors.Is(err, errRedisNotTrusted) {
		t.Fatalf("(1): %v", err)
	}
	if err := redisProbeTLS(s.port, set); !errors.Is(err, errRedisNotTrusted) {
		t.Fatalf("(1) probe: %v", err)
	}
	time.Sleep(100 * time.Millisecond)
	if s.hellos() != 0 || len(s.commands()) != 0 {
		t.Fatalf("(1): the server saw %d hellos and %v", s.hellos(), s.commands())
	}

	bbredis.TLSPeerCheck = func(net.Conn, int, time.Time) error { return nil }
	bbredis.ListenerCheck = func(*bbredis.Client, int) error { return bbredis.ErrUntrustedListener }
	if err := redisCheckTLS(s.port, "", "secret-pass", set); !errors.Is(err, errRedisNotTrusted) {
		t.Fatalf("(2): %v", err)
	}
	if s.sawAuth() || s.hellos() != 1 {
		t.Fatalf("(2): hellos=%d commands=%v", s.hellos(), s.commands())
	}
	for _, c := range s.commands() {
		if c != "PING" {
			t.Fatalf("(2): %q was sent to an untrusted listener", c)
		}
	}
}

// End to end through the command, over the network: the right setting saves both files, the wrong name saves nothing and sends no AUTH.
func TestBL1040SetRedisPasswordEndToEndOverTLS(t *testing.T) {
	bl1040Trusting(t)
	pki := bl1040RNewCA(t)
	cert := pki.good(t, "redis.example.test")
	s := bl1040StartRedis(t, &cert, "secret-pass")
	ca := bl1040WriteFile(t, t.TempDir(), "ca.pem", pki.caPEM)

	r, path, dir := redisRig(t, "")
	cfg, err := blackbox.LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Redis = &blackbox.RedisSettings{Port: s.port}
	if err := blackbox.SaveConfig(path, cfg, false); err != nil {
		t.Fatal(err)
	}
	r.d.redisCheck, r.d.redisCheckTLS = nil, nil // the real checks

	r.d.stdin = strings.NewReader("secret-pass\n")
	c, out, _ := r.do("set-redis-password", "--config", path, "--json", "--redis-tls", "custom", "--redis-ca-file", ca, "--redis-server-name", "wrong.example.test")
	if c != exitFail || !strings.Contains(out, `"reason":"`+reasonRedisTLSName+`"`) || s.sawAuth() || bbredis.HasPassword(dir) || bbredis.HasTLS(dir) {
		t.Fatalf("wrong name: %d %s auth=%v", c, out, s.sawAuth())
	}

	r.d.stdin = strings.NewReader("secret-pass\n")
	c, out, _ = r.do("set-redis-password", "--config", path, "--json", "--redis-tls", "custom", "--redis-ca-file", ca, "--redis-server-name", "redis.example.test")
	if c != 0 || !strings.Contains(out, `"saved":true`) || strings.Contains(out, "secret-pass") || !s.sawAuth() {
		t.Fatalf("right name: %d %s", c, out)
	}
	if pw, found, err := bbredis.LoadPassword(dir, testSealer{}); err != nil || !found || pw != "secret-pass" {
		t.Fatalf("password: %v %v", found, err)
	}
	if got, found, err := bbredis.LoadTLS(dir, testSealer{}); err != nil || !found || got.Mode != "custom" || got.CACert != pki.caPEM || got.ServerName != "redis.example.test" {
		t.Fatalf("tls: %+v %v %v", got, found, err)
	}

	// the same setting through set-redis-tls with the real probe
	if c, out, _ := r.do("set-redis-tls", "--config", path, "--json", "--redis-tls", "custom", "--redis-ca-file", ca, "--redis-server-name", "redis.example.test"); c != 0 {
		t.Fatalf("set-redis-tls: %d %s", c, out)
	}
	if c, out, _ := r.do("set-redis-tls", "--config", path, "--json", "--redis-tls", "system", "--redis-server-name", "redis.example.test"); c != exitFail || !strings.Contains(out, reasonRedisTLSUntrusted) {
		t.Fatalf("system with a private CA: %d %s", c, out)
	}
}

// ---- words and help ----

// The word tables are one text in two places: the helper prints a reason, the app shows the sentence from its own table.
func TestBL1040RedisWordTablesAreIdentical(t *testing.T) {
	reasons := []string{reasonRedisTLSNeeded, reasonRedisTLSName, reasonRedisTLSUntrusted, reasonRedisTLSInvalid, reasonRedisTLSRefused,
		reasonRedisCAFile, reasonRedisCAKey, reasonRedisTLSMode, reasonRedisTLSSave}
	for _, reason := range reasons {
		mine, ok := redisReasonSentences[reason]
		if !ok {
			t.Errorf("%s is missing from the helper table", reason)
			continue
		}
		app, ok := blackbox.RedisReasonWords(reason)
		if !ok || app != mine {
			t.Errorf("%s: helper %q, app %q (known: %v)", reason, mine, app, ok)
		}
		if !strings.HasSuffix(mine, ".") {
			t.Errorf("%s: %q", reason, mine)
		}
	}
	// the fixed sentences the owner asked for, word for word
	want := map[string]string{
		"redis-tls-needed":    "Redis closed the connection before it answered. This Redis may require an encrypted connection (TLS). Set Encryption to On and try again. Nothing was saved.",
		"redis-tls-name":      "The certificate does not match the name you typed. Type the server name that is on its certificate (not localhost). Nothing was saved.",
		"redis-tls-untrusted": "This machine does not trust the certificate's issuer. If your company uses its own certificate authority, give the CA file. Nothing was saved.",
		"redis-tls-refused":   "Redis did not accept an encrypted connection. Set Encryption to Off if this Redis does not use TLS. Nothing was saved.",
		"redis-ca-file":       "The CA file could not be read or is not a certificate. It must be an ordinary file on a local disk of this machine, not on a network drive, not itself a link and not a OneDrive online-only file. Copy it to a local folder and give that path. Nothing was saved.",
		"redis-ca-key":        "This file contains a private key. Use the CA file (ca.pem), never the server's key file. Nothing was saved.",
	}
	for reason, sentence := range want {
		if got, _ := blackbox.RedisReasonWords(reason); got != sentence {
			t.Errorf("%s: %q", reason, got)
		}
	}
	// redis-unreachable keeps its own sentence: no answer at all
	if s, _ := blackbox.RedisReasonWords("redis-unreachable"); !strings.HasPrefix(s, "Redis did not answer on this machine.") {
		t.Errorf("redis-unreachable changed: %q", s)
	}
	seen := map[string]string{}
	for _, reason := range reasons {
		if other, dup := seen[redisReasonSentences[reason]]; dup {
			t.Errorf("%s and %s have the same sentence", reason, other)
		}
		seen[redisReasonSentences[reason]] = reason
	}
}

func TestBL1040RedisTLSReasonMapping(t *testing.T) {
	cases := map[error]string{
		errRedisTLSNeeded: reasonRedisTLSNeeded, errRedisTLSName: reasonRedisTLSName, errRedisTLSUntrusted: reasonRedisTLSUntrusted,
		errRedisTLSInvalid: reasonRedisTLSInvalid, errRedisTLSRefused: reasonRedisTLSRefused, errRedisUnreachable: reasonRedisUnreachable,
		errRedisRefused: reasonRedisRefused, errRedisNotTrusted: reasonRedisNotTrusted, errRedisNoPassword: reasonRedisNoPassword,
	}
	for err, want := range cases {
		if got := redisTLSReason(err); got != want {
			t.Errorf("%v: %s, want %s", err, got, want)
		}
	}
	dial := map[error]error{
		bbredis.ErrUntrustedListener: errRedisNotTrusted, bbredis.ErrTLSName: errRedisTLSName, bbredis.ErrTLSUntrusted: errRedisTLSUntrusted,
		bbredis.ErrTLSInvalid: errRedisTLSInvalid, bbredis.ErrTLSRefused: errRedisTLSRefused, os.ErrDeadlineExceeded: errRedisUnreachable,
	}
	for in, want := range dial {
		if got := mapRedisDialErr(in); !errors.Is(got, want) {
			t.Errorf("%v -> %v, want %v", in, got, want)
		}
	}
}

func TestBL1040HelpTextNamesTheFlagsTheNewCommandAndTheRisk(t *testing.T) {
	h := verbHelp["set-redis-password"]
	for _, want := range []string{"--redis-tls", "--redis-ca-file", "--redis-server-name", "off", "system", "custom", "insecure", "NOT"} {
		if !strings.Contains(h, want) {
			t.Errorf("set-redis-password help lacks %q", want)
		}
	}
	h = verbHelp["set-redis-tls"]
	for _, want := range []string{"set-redis-tls", "--redis-tls", "--redis-ca-file", "--redis-server-name", "--skip-test", "--clear", "Administrator"} {
		if !strings.Contains(h, want) {
			t.Errorf("set-redis-tls help lacks %q", want)
		}
	}
	if !strings.Contains(usageText, "set-redis-tls") {
		t.Error("usageText does not list set-redis-tls")
	}
	r := newRig(t)
	if c, out, _ := r.do("set-redis-tls", "--help"); c != 0 || out != verbHelp["set-redis-tls"]+"\n" {
		t.Errorf("set-redis-tls --help: %d %q", c, out)
	}
}

// BL-1040: -t, -c and -n are short for --redis-tls, --redis-ca-file and --redis-server-name.
func TestBL1040RedisShortFlagsMatchTheLongOnes(t *testing.T) {
	certPEM, _ := bl1040CAPEM(t)
	ca := bl1040WriteFile(t, t.TempDir(), "ca.pem", certPEM)
	p := &probeCall{}
	c, out, _, dir := bl1040RedisSet(t, p, "-t", "custom", "-c", ca, "-n", "redis.example.test")
	if c != 0 || !bbredis.HasTLS(dir) || p.got.Mode != "custom" || p.got.CACert != certPEM || p.got.ServerName != "redis.example.test" {
		t.Fatalf("%d %s %+v", c, out, p.got)
	}
}
