package bbredis

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"math/big"
	"net"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

// ---- a small PKI made in the test: no files ----

type bl1040PKI struct {
	cert  *x509.Certificate
	key   *ecdsa.PrivateKey
	caPEM string
}

func bl1040NewCA(t *testing.T) *bl1040PKI {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	serial, _ := rand.Int(rand.Reader, big.NewInt(1<<60))
	tpl := &x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: "bl1040 test ca"}, NotBefore: time.Now().Add(-time.Hour),
		NotAfter: time.Now().Add(24 * time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return &bl1040PKI{cert: cert, key: key, caPEM: string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))}
}

func (p *bl1040PKI) leaf(t *testing.T, dns []string, notBefore, notAfter time.Time) tls.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	serial, _ := rand.Int(rand.Reader, big.NewInt(1<<60))
	tpl := &x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: dns[0]}, NotBefore: notBefore, NotAfter: notAfter,
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, DNSNames: dns}
	der, err := x509.CreateCertificate(rand.Reader, tpl, p.cert, &key.PublicKey, p.key)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}

func (p *bl1040PKI) goodLeaf(t *testing.T, name string) tls.Certificate {
	return p.leaf(t, []string{name}, time.Now().Add(-time.Hour), time.Now().Add(time.Hour))
}

// bl1040TLSServer is a TLS-only fake Redis: it answers every command with resp. A connection whose handshake fails never reaches resp.
func bl1040TLSServer(t *testing.T, cert tls.Certificate, resp func([]string) string) (int, *fakeServer) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	tl := tls.NewListener(ln, &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12})
	s := &fakeServer{ln: tl, got: make(chan []string, 64), resp: resp}
	t.Cleanup(func() { _ = tl.Close() })
	go func() {
		for {
			c, err := tl.Accept()
			if err != nil {
				return
			}
			go s.serve(c)
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port, s
}

// bl1040PlainRedis is a plain Redis that is sent a TLS ClientHello: like the real one it answers with an error line and closes.
func bl1040PlainRedis(t *testing.T) int {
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
					_, _ = c.Write([]byte("-ERR Protocol error: invalid multibulk length\r\n"))
				}
			}()
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port
}

func bl1040Permissive(t *testing.T) {
	t.Helper()
	old := TLSPeerCheck
	TLSPeerCheck = func(net.Conn, int, time.Time) error { return nil } // the fake is this test program, not an installed service
	t.Cleanup(func() { TLSPeerCheck = old })
}

func bl1040NothingReceived(t *testing.T, s *fakeServer) {
	t.Helper()
	select {
	case got := <-s.got:
		t.Fatalf("a command reached the server: %v", got)
	case <-time.After(150 * time.Millisecond):
	}
}

func pong([]string) string { return "+PONG\r\n" }

// ---- the sealed file ----

func TestBL1040TLSFileAbsentIsOffAndRoundTrips(t *testing.T) {
	dir := t.TempDir()
	if got, found, err := LoadTLS(dir, xorProtector{}); found || err != nil || got.Enabled() || HasTLS(dir) || !TLSMark(dir).ModTime().IsZero() {
		t.Fatalf("absent file: %+v %v %v", got, found, err)
	}
	pki := bl1040NewCA(t)
	want := TLSSettings{Mode: TLSModeCustom, CACert: pki.caPEM, ServerName: "uk-01-redis.example.co.uk"}
	if err := SaveTLS(dir, want, xorProtector{}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(tlsPath(dir))
	if err != nil || strings.Contains(string(raw), "BEGIN CERTIFICATE") || strings.Contains(string(raw), "uk-01-redis") {
		t.Fatalf("the stored file is readable text: %v", err)
	}
	got, found, err := LoadTLS(dir, xorProtector{})
	if err != nil || !found || got != want || !HasTLS(dir) || TLSMark(dir).ModTime().IsZero() {
		t.Fatalf("round trip: %+v %v %v", got, found, err)
	}
	for _, s := range []TLSSettings{{Mode: TLSModeSystem, ServerName: "redis.example.test"}, {Mode: TLSModeInsecure}, {Mode: TLSModeInsecure, ServerName: "10.0.0.5"}} {
		if err := SaveTLS(dir, s, xorProtector{}); err != nil {
			t.Fatalf("%+v: %v", s, err)
		}
		if got, _, err := LoadTLS(dir, xorProtector{}); err != nil || got != s {
			t.Fatalf("%+v: %+v %v", s, got, err)
		}
	}
	if err := RemoveTLS(dir); err != nil || HasTLS(dir) {
		t.Fatal("remove")
	}
	if err := RemoveTLS(dir); err != nil {
		t.Fatalf("removing twice: %v", err)
	}
	// the password file is a different file and is not touched by any of this
	if HasPassword(dir) {
		t.Fatal("a password file appeared")
	}
}

func TestBL1040TLSFileRefusesBadSettings(t *testing.T) {
	pki := bl1040NewCA(t)
	key := "-----BEGIN PRIVATE KEY-----\nMIGHAgEAMBMGByqGSM49AgEGCCqGSM49AwEHBG0wawIBAQQg\n-----END PRIVATE KEY-----\n"
	cases := map[string]TLSSettings{
		"off is no file":            {Mode: TLSModeOff},
		"empty is no file":          {},
		"unknown mode":              {Mode: "strict", ServerName: "a.test"},
		"on is not a mode":          {Mode: "on", ServerName: "a.test"},
		"custom with garbage":       {Mode: TLSModeCustom, CACert: "hello", ServerName: "a.test"},
		"custom with no CA":         {Mode: TLSModeCustom, ServerName: "a.test"},
		"custom with a key":         {Mode: TLSModeCustom, CACert: key, ServerName: "a.test"},
		"custom with cert and key":  {Mode: TLSModeCustom, CACert: pki.caPEM + key, ServerName: "a.test"},
		"custom without a name":     {Mode: TLSModeCustom, CACert: pki.caPEM},
		"custom too big":            {Mode: TLSModeCustom, CACert: pki.caPEM + strings.Repeat("\n", MaxCACertBytes), ServerName: "a.test"},
		"system without a name":     {Mode: TLSModeSystem},
		"system with a CA":          {Mode: TLSModeSystem, CACert: pki.caPEM, ServerName: "a.test"},
		"system with a bad name":    {Mode: TLSModeSystem, ServerName: "localhost:6379"},
		"insecure with a CA":        {Mode: TLSModeInsecure, CACert: pki.caPEM},
		"insecure with a bad name":  {Mode: TLSModeInsecure, ServerName: "a b"},
		"custom with a bad name":    {Mode: TLSModeCustom, CACert: pki.caPEM, ServerName: "https://a.test"},
		"off with a name":           {Mode: TLSModeOff, ServerName: "a.test"},
		"custom with an empty name": {Mode: TLSModeCustom, CACert: pki.caPEM, ServerName: ""},
	}
	for name, s := range cases {
		dir := t.TempDir()
		if err := SaveTLS(dir, s, xorProtector{}); !errors.Is(err, ErrTLSFile) || HasTLS(dir) {
			t.Errorf("%s: err=%v file=%v", name, err, HasTLS(dir))
		}
	}
	if err := SaveTLS(t.TempDir(), TLSSettings{Mode: TLSModeInsecure}, nil); !errors.Is(err, ErrTLSFile) {
		t.Errorf("no protector: %v", err)
	}
	if err := SaveTLS(t.TempDir()+"/missing", TLSSettings{Mode: TLSModeInsecure}, xorProtector{}); !errors.Is(err, ErrTLSFile) {
		t.Errorf("a folder that is not there: %v", err)
	}
}

func TestBL1040TLSFileDamagedIsAnErrorNeverOff(t *testing.T) {
	dir := t.TempDir()
	write := func(doc string) {
		if err := os.WriteFile(tlsPath(dir), xor([]byte(doc)), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for name, doc := range map[string]string{
		"not json":         "{",
		"wrong version":    `{"v":2,"mode":"insecure"}`,
		"stored off":       `{"v":1,"mode":"off"}`,
		"unknown mode":     `{"v":1,"mode":"strict"}`,
		"system no name":   `{"v":1,"mode":"system"}`,
		"custom bad CA":    `{"v":1,"mode":"custom","caCert":"x","serverName":"a.test"}`,
		"insecure with CA": `{"v":1,"mode":"insecure","caCert":"x"}`,
	} {
		write(doc)
		if got, found, err := LoadTLS(dir, xorProtector{}); !errors.Is(err, ErrTLSFile) || !found || got.Enabled() {
			t.Errorf("%s: %+v %v %v", name, got, found, err)
		}
	}
	write(`{"v":1,"mode":"insecure"}`)
	if got, found, err := LoadTLS(dir, xorProtector{}); err != nil || !found || got.Mode != TLSModeInsecure {
		t.Errorf("a good file: %+v %v %v", got, found, err)
	}
	if err := os.WriteFile(tlsPath(dir), make([]byte, maxTLSFile+1), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, found, err := LoadTLS(dir, xorProtector{}); !errors.Is(err, ErrTLSFile) || !found {
		t.Errorf("too big: %v %v", found, err)
	}
	if _, found, err := LoadTLS(dir, nil); !errors.Is(err, ErrTLSFile) || !found {
		t.Errorf("no protector: %v %v", found, err)
	}
}

func TestBL1040ServerNameValidation(t *testing.T) {
	long63 := strings.Repeat("a", 63)
	for _, s := range []string{"redis.example.co.uk", "uk-01", "a.b", "127.0.0.1", "::1", "2001:db8::1", "Redis-1.Example.Test", "a1.b2", long63 + "." + long63 + "." + long63 + "." + strings.Repeat("a", 61)} {
		if !ValidServerName(s) {
			t.Errorf("%q was refused", s)
		}
	}
	for _, s := range []string{"", "-a.com", "a-.com", "a..b", ".a", "a.", "a b", "a_b", "x/y", "localhost:6379", "[::1]", "fe80::1%eth0", "1.2.3", "300.1.1.1",
		"https://x", "a\x00b", "a\nb", "例え.jp", long63 + "a.com", long63 + "." + long63 + "." + long63 + "." + strings.Repeat("a", 62)} {
		if ValidServerName(s) {
			t.Errorf("%q was accepted", s)
		}
	}
}

func TestBL1040CAPEMRules(t *testing.T) {
	pki := bl1040NewCA(t)
	key := "-----BEGIN EC PRIVATE KEY-----\nMHcCAQEE\n-----END EC PRIVATE KEY-----\n" //nolint:gosec // a fake key fragment for the refusal test
	if !ValidCAPEM(pki.caPEM) || !ValidCAPEM(pki.caPEM+pki.caPEM) {
		t.Error("a certificate was refused")
	}
	for name, s := range map[string]string{"empty": "", "text": "hello", "key": key, "both": pki.caPEM + key, "big": pki.caPEM + strings.Repeat(" ", MaxCACertBytes)} {
		if ValidCAPEM(s) {
			t.Errorf("%s was accepted", name)
		}
	}
	if !CAHasPrivateKey(key) || !CAHasPrivateKey(pki.caPEM+key) || CAHasPrivateKey(pki.caPEM) {
		t.Error("CAHasPrivateKey")
	}
}

// ---- the client configuration per mode ----

func TestBL1040ClientConfigPerMode(t *testing.T) {
	if (TLSSettings{}).ClientConfig() != nil || (TLSSettings{Mode: TLSModeOff}).ClientConfig() != nil {
		t.Fatal("off must be a plain connection")
	}
	sys := TLSSettings{Mode: TLSModeSystem, ServerName: "redis.example.test"}.ClientConfig()
	if sys == nil || sys.ServerName != "redis.example.test" || sys.RootCAs != nil || sys.InsecureSkipVerify || sys.MinVersion < tls.VersionTLS12 {
		t.Fatalf("system: %+v", sys)
	}

	pki, other := bl1040NewCA(t), bl1040NewCA(t)
	cust := TLSSettings{Mode: TLSModeCustom, CACert: pki.caPEM, ServerName: "redis.example.test"}.ClientConfig()
	if cust == nil || cust.RootCAs == nil || cust.InsecureSkipVerify || cust.ServerName != "redis.example.test" {
		t.Fatalf("custom: %+v", cust)
	}
	verify := func(roots *x509.CertPool, c tls.Certificate) error {
		leaf, err := x509.ParseCertificate(c.Certificate[0])
		if err != nil {
			t.Fatal(err)
		}
		_, err = leaf.Verify(x509.VerifyOptions{Roots: roots, DNSName: "redis.example.test", KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}})
		return err
	}
	if err := verify(cust.RootCAs, pki.goodLeaf(t, "redis.example.test")); err != nil {
		t.Errorf("the given CA does not verify its own certificate: %v", err)
	}
	if err := verify(cust.RootCAs, other.goodLeaf(t, "redis.example.test")); err == nil {
		t.Error("custom trusted a certificate of another CA")
	}
	// A CA text that does not parse gives an empty pool, never the system roots.
	bad := TLSSettings{Mode: TLSModeCustom, CACert: "not a certificate", ServerName: "redis.example.test"}.ClientConfig()
	if bad.RootCAs == nil || verify(bad.RootCAs, pki.goodLeaf(t, "redis.example.test")) == nil {
		t.Error("an unreadable CA must trust nothing")
	}

	ins := TLSSettings{Mode: TLSModeInsecure}.ClientConfig()
	if ins == nil || !ins.InsecureSkipVerify || ins.VerifyConnection == nil {
		t.Fatalf("insecure: %+v", ins)
	}
	if ins.VerifyConnection(tls.ConnectionState{}) == nil {
		t.Error("insecure accepted a server that sent no certificate")
	}
	if err := ins.VerifyConnection(tls.ConnectionState{PeerCertificates: []*x509.Certificate{pki.cert}}); err != nil {
		t.Errorf("insecure refused a certificate: %v", err)
	}

	// Any mode this code does not know is the strict one, never the plain or the unchecked one.
	odd := TLSSettings{Mode: "weird", ServerName: "redis.example.test"}.ClientConfig()
	if odd == nil || odd.InsecureSkipVerify {
		t.Fatalf("unknown mode: %+v", odd)
	}
}

// ---- a real in-process TLS server ----

func TestBL1040DialTLSCustomCAAcceptedWithTheRightName(t *testing.T) {
	bl1040Permissive(t)
	pki := bl1040NewCA(t)
	port, s := bl1040TLSServer(t, pki.goodLeaf(t, "redis.example.test"), pong)
	c, err := DialTLS(port, 3*time.Second, TLSSettings{Mode: TLSModeCustom, CACert: pki.caPEM, ServerName: "redis.example.test"})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	if r, err := c.Do("PING"); err != nil || r.Str != "PONG" {
		t.Fatalf("%+v %v", r, err)
	}
	if got := <-s.got; len(got) != 1 || got[0] != "PING" {
		t.Fatalf("server saw %v", got)
	}
	// the password goes through the same encrypted connection
	if err := c.Auth("pw"); err != nil {
		t.Fatal(err)
	}
	if got := <-s.got; len(got) != 2 || got[0] != "AUTH" {
		t.Fatalf("server saw %v", got)
	}
}

func TestBL1040DialTLSEachFailureStageHasItsOwnError(t *testing.T) {
	bl1040Permissive(t)
	pki, other := bl1040NewCA(t), bl1040NewCA(t)
	const name = "redis.example.test"
	now := time.Now()
	cases := []struct {
		label string
		cert  tls.Certificate
		set   TLSSettings
		want  error
	}{
		{"wrong name", pki.goodLeaf(t, name), TLSSettings{Mode: TLSModeCustom, CACert: pki.caPEM, ServerName: "other.example.test"}, ErrTLSName},
		{"unknown CA", other.goodLeaf(t, name), TLSSettings{Mode: TLSModeCustom, CACert: pki.caPEM, ServerName: name}, ErrTLSUntrusted},
		{"system roots do not know the test CA", pki.goodLeaf(t, name), TLSSettings{Mode: TLSModeSystem, ServerName: name}, ErrTLSUntrusted},
		{"expired", pki.leaf(t, []string{name}, now.Add(-48*time.Hour), now.Add(-24*time.Hour)), TLSSettings{Mode: TLSModeCustom, CACert: pki.caPEM, ServerName: name}, ErrTLSInvalid},
		{"not valid yet", pki.leaf(t, []string{name}, now.Add(24*time.Hour), now.Add(48*time.Hour)), TLSSettings{Mode: TLSModeCustom, CACert: pki.caPEM, ServerName: name}, ErrTLSInvalid},
	}
	for _, tc := range cases {
		port, s := bl1040TLSServer(t, tc.cert, pong)
		c, err := DialTLS(port, 3*time.Second, tc.set)
		if c != nil {
			_ = c.Close()
		}
		if !errors.Is(err, tc.want) {
			t.Errorf("%s: got %v, want %v", tc.label, err, tc.want)
		}
		for _, e := range []error{ErrTLSName, ErrTLSUntrusted, ErrTLSInvalid, ErrTLSRefused} {
			if e != tc.want && errors.Is(err, e) {
				t.Errorf("%s: also reads as %v", tc.label, e)
			}
		}
		bl1040NothingReceived(t, s) // nothing was sent after a failed check
	}
}

func TestBL1040DialTLSInsecureSkipsTheCheckButStillTalksTLS(t *testing.T) {
	bl1040Permissive(t)
	pki := bl1040NewCA(t)
	now := time.Now()
	for label, cert := range map[string]tls.Certificate{
		"wrong name": pki.goodLeaf(t, "somebody-else.test"),
		"expired":    pki.leaf(t, []string{"redis.example.test"}, now.Add(-48*time.Hour), now.Add(-24*time.Hour)),
	} {
		port, _ := bl1040TLSServer(t, cert, pong)
		c, err := DialTLS(port, 3*time.Second, TLSSettings{Mode: TLSModeInsecure, ServerName: "redis.example.test"})
		if err != nil {
			t.Errorf("%s: %v", label, err)
			continue
		}
		if r, err := c.Do("PING"); err != nil || r.Str != "PONG" {
			t.Errorf("%s: %+v %v", label, r, err)
		}
		_ = c.Close()
	}
}

func TestBL1040TLSClientToAPlainListenerIsRefused(t *testing.T) {
	bl1040Permissive(t)
	port := bl1040PlainRedis(t) // a plain Redis: it does not understand a ClientHello, answers an error line and closes
	for _, set := range []TLSSettings{
		{Mode: TLSModeSystem, ServerName: "redis.example.test"},
		{Mode: TLSModeInsecure},
	} {
		c, err := DialTLS(port, 3*time.Second, set)
		if c != nil {
			_ = c.Close()
		}
		if !errors.Is(err, ErrTLSRefused) {
			t.Errorf("%s: %v", set.Mode, err)
		}
	}
}

func TestBL1040PlainClientToATLSOnlyListenerSeesAClosedConnection(t *testing.T) {
	pki := bl1040NewCA(t)
	port, s := bl1040TLSServer(t, pki.goodLeaf(t, "redis.example.test"), pong)
	c, err := Dial(port, 3*time.Second) // the TCP connection works; the first command is what is refused
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	_, err = c.Do("PING")
	if err == nil || !IsClosed(err) {
		t.Fatalf("want a closed connection, got %v", err)
	}
	bl1040NothingReceived(t, s)
	if IsClosed(os.ErrDeadlineExceeded) || IsClosed(&RedisError{Word: "NOAUTH"}) || IsClosed(nil) {
		t.Error("IsClosed is too wide")
	}
}

func TestBL1040DialTLSOffDialsPlainAndBadSettingsOpenNoConnection(t *testing.T) {
	s := newFakeServer(t, pong)
	c, err := DialTLS(s.port(), 2*time.Second, TLSSettings{})
	if err != nil {
		t.Fatal(err)
	}
	if r, err := c.Do("PING"); err != nil || r.Str != "PONG" {
		t.Fatalf("%+v %v", r, err)
	}
	_ = c.Close()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	port := ln.Addr().(*net.TCPAddr).Port
	accepted := make(chan struct{}, 4)
	go func() {
		for {
			cn, err := ln.Accept()
			if err != nil {
				return
			}
			accepted <- struct{}{}
			_ = cn.Close()
		}
	}()
	for _, bad := range []TLSSettings{{Mode: TLSModeSystem}, {Mode: TLSModeCustom, ServerName: "a.test"}, {Mode: "strict", ServerName: "a.test"}, {Mode: TLSModeSystem, ServerName: "a b"}} {
		if _, err := DialTLS(port, time.Second, bad); !errors.Is(err, ErrTLSSettings) {
			t.Errorf("%+v: %v", bad, err)
		}
	}
	if _, err := DialTLS(0, time.Second, TLSSettings{Mode: TLSModeInsecure}); !errors.Is(err, ErrNotLocal) {
		t.Errorf("port 0: %v", err)
	}
	select {
	case <-accepted:
		t.Error("a bad setting still opened a connection")
	case <-time.After(150 * time.Millisecond):
	}
}

// The ORDER guarantee: the listener-owner check runs on the TCP connection BEFORE any TLS byte. When it fails, the server sees no
// ClientHello at all (so no handshake) and, of course, no password.
func TestBL1040ListenerOwnerCheckFailsBeforeAnyTLSByte(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	port := ln.Addr().(*net.TCPAddr).Port
	type seen struct {
		n   int
		err error
	}
	done := make(chan seen, 1)
	go func() {
		cn, err := ln.Accept()
		if err != nil {
			done <- seen{err: err}
			return
		}
		defer func() { _ = cn.Close() }()
		_ = cn.SetReadDeadline(time.Now().Add(2 * time.Second))
		buf := make([]byte, 4096)
		n, err := cn.Read(buf) // returns when the client closes (0 bytes) or sends something
		done <- seen{n: n, err: err}
	}()

	old := TLSPeerCheck
	defer func() { TLSPeerCheck = old }()
	var checkedPort int
	var remote string
	TLSPeerCheck = func(c net.Conn, p int, _ time.Time) error {
		checkedPort, remote = p, c.RemoteAddr().String()
		return ErrUntrustedListener
	}
	pki := bl1040NewCA(t)
	c, derr := DialTLS(port, 3*time.Second, TLSSettings{Mode: TLSModeCustom, CACert: pki.caPEM, ServerName: "redis.example.test"})
	if c != nil {
		_ = c.Close()
	}
	if !errors.Is(derr, ErrUntrustedListener) {
		t.Fatalf("got %v", derr)
	}
	if checkedPort != port || remote != net.JoinHostPort("127.0.0.1", strconv.Itoa(port)) {
		t.Errorf("the check ran for port %d, remote %s", checkedPort, remote)
	}
	got := <-done
	if got.n != 0 {
		t.Fatalf("the server received %d bytes after a failed owner check", got.n)
	}
}

// And when the owner check passes, it has run before the handshake: the order of events seen from the server is check, then ClientHello.
func TestBL1040OwnerCheckRunsBeforeTheHandshakeWhenItPasses(t *testing.T) {
	pki := bl1040NewCA(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	events := make(chan string, 8)
	cfg := &tls.Config{
		Certificates: []tls.Certificate{pki.goodLeaf(t, "redis.example.test")}, MinVersion: tls.VersionTLS12,
		GetConfigForClient: func(*tls.ClientHelloInfo) (*tls.Config, error) { events <- "hello"; return nil, nil },
	}
	tl := tls.NewListener(ln, cfg)
	defer func() { _ = tl.Close() }()
	s := &fakeServer{ln: tl, got: make(chan []string, 8), resp: pong}
	go func() {
		for {
			c, err := tl.Accept()
			if err != nil {
				return
			}
			go s.serve(c)
		}
	}()
	old := TLSPeerCheck
	defer func() { TLSPeerCheck = old }()
	TLSPeerCheck = func(net.Conn, int, time.Time) error { events <- "owner-check"; return nil }
	c, err := DialTLS(ln.Addr().(*net.TCPAddr).Port, 3*time.Second, TLSSettings{Mode: TLSModeCustom, CACert: pki.caPEM, ServerName: "redis.example.test"})
	if err != nil {
		t.Fatal(err)
	}
	_ = c.Close()
	if first, second := <-events, <-events; first != "owner-check" || second != "hello" {
		t.Fatalf("order: %s then %s", first, second)
	}
}

// BL-1040 security review: a failed look at the setting file is not "no setting": the caller must refuse, never dial plain.
func TestBL1040HasTLSTreatsAnUnreadableFileAsPresent(t *testing.T) {
	if !HasTLS("bad\x00dir") {
		t.Fatal("an error other than not-found was read as no TLS setting")
	}
	if HasTLS(t.TempDir()) {
		t.Fatal("an empty folder has a TLS setting")
	}
}
