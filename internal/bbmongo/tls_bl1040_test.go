package bbmongo

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/mongo"
)

// ---- a self-made CA and certificates, all in memory (no files) ----

type testCA struct {
	cert *x509.Certificate
	key  *ecdsa.PrivateKey
	pem  string
}

func newTestCA(t *testing.T, name string) testCA {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tpl := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()), Subject: pkix.Name{CommonName: name},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return testCA{cert: cert, key: key, pem: string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))}
}

func (ca testCA) leaf(t *testing.T, dns string, notBefore, notAfter time.Time) tls.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tpl := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()), Subject: pkix.Name{CommonName: dns}, DNSNames: []string{dns},
		NotBefore: notBefore, NotAfter: notAfter, KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, ca.cert, &key.PublicKey, ca.key)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}

func (ca testCA) goodLeaf(t *testing.T, dns string) tls.Certificate {
	return ca.leaf(t, dns, time.Now().Add(-time.Hour), time.Now().Add(time.Hour))
}

// serve answers every connection with a TLS handshake (cfg set) or by reading a little and closing (cfg nil: a plain listener).
func serve(t *testing.T, cfg *tls.Config) int {
	t.Helper()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Skip("no loopback listener: " + err.Error())
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, aerr := ln.Accept()
			if aerr != nil {
				return
			}
			go func() {
				defer func() { _ = c.Close() }()
				_ = c.SetDeadline(time.Now().Add(5 * time.Second))
				if cfg != nil {
					_ = tls.Server(c, cfg).Handshake() // a client that is not TLS fails here and the connection is closed
					return
				}
				buf := make([]byte, 64)
				_, _ = c.Read(buf)
			}()
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port
}

func probeAt(t *testing.T, port int, c Credential) error {
	t.Helper()
	withListenerCheck(t, func(net.Conn, int, time.Time) error { return nil })
	c.Host, c.Port = "localhost", port
	return probeTLS(context.Background(), newDialer(), c.Host, c.Port, tlsConfigFor(c))
}

// ---- credential: modes, old documents, PEM rules ----

func TestBL1040CredentialRoundTripEveryMode(t *testing.T) {
	ca := newTestCA(t, "bl1040 ca")
	cases := []struct {
		name string
		in   Credential
		want string // the effective mode
	}{
		{"old false", Credential{TLS: false}, TLSModeOff},
		{"old true", Credential{TLS: true}, TLSModeSystem},
		{"off", Credential{TLSMode: TLSModeOff}, TLSModeOff},
		{"system", Credential{TLSMode: TLSModeSystem}, TLSModeSystem},
		{"insecure", Credential{TLSMode: TLSModeInsecure}, TLSModeInsecure},
		{"custom", Credential{TLSMode: TLSModeCustom, CACert: ca.pem}, TLSModeCustom},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			c := goodCredential()
			c.TLS, c.TLSMode, c.CACert = tc.in.TLS, tc.in.TLSMode, tc.in.CACert
			if err := SaveCredential(dir, c, mongoProtector); err != nil {
				t.Fatal(err)
			}
			raw, err := os.ReadFile(filepath.Join(dir, CredentialFile)) //nolint:gosec // test file
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(raw), "BEGIN CERTIFICATE") || strings.Contains(string(raw), "CERTIFICATE") {
				t.Error("the CA text is stored in plain text")
			}
			got, found, err := LoadCredential(dir, mongoProtector)
			if err != nil || !found {
				t.Fatalf("load: found=%v err=%v", found, err)
			}
			if got.EffectiveTLSMode() != tc.want || got.TLSMode != tc.in.TLSMode || got.CACert != tc.in.CACert {
				t.Fatalf("mode %q ca-kept=%v, want %q", got.EffectiveTLSMode(), got.CACert == tc.in.CACert, tc.want)
			}
			// an older program that reads only the tls flag never gets a plain connection unless the mode is off
			if tc.in.TLSMode != "" && got.TLS != (tc.in.TLSMode != TLSModeOff) {
				t.Errorf("tls flag %v for mode %q", got.TLS, tc.in.TLSMode)
			}
		})
	}
}

func TestBL1040OldSealedDocumentLoadsAsSystem(t *testing.T) {
	dir := t.TempDir()
	old := `{"v":1,"user":"u","password":"pw","host":"db.example.test","port":27017,"authDb":"admin","tls":true,"mech":"","acceptWide":false}`
	sealed, _ := mongoProtector.Protect([]byte(old))
	if err := os.WriteFile(filepath.Join(dir, CredentialFile), sealed, 0o600); err != nil {
		t.Fatal(err)
	}
	got, found, err := LoadCredential(dir, mongoProtector)
	if err != nil || !found {
		t.Fatalf("old document: found=%v err=%v", found, err)
	}
	if got.TLSMode != "" || got.CACert != "" || got.EffectiveTLSMode() != TLSModeSystem {
		t.Fatalf("old tls:true = %q (%q)", got.EffectiveTLSMode(), got.TLSMode)
	}
	// the new document keeps the old key
	b, _ := json.Marshal(credentialDoc{V: 1, TLS: true}) //nolint:gosec // a test document with no secret
	if !strings.Contains(string(b), `"tls":true`) {
		t.Error("the tls key is gone")
	}
}

func TestBL1040BadPEMAndPrivateKeyRefused(t *testing.T) {
	ca := newTestCA(t, "bl1040 ca")
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	keyDER, _ := x509.MarshalPKCS8PrivateKey(key)
	keyPEM := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}))
	rsaPEM := string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: []byte("not really a key")}))
	encPEM := string(pem.EncodeToMemory(&pem.Block{Type: "ENCRYPTED PRIVATE KEY", Bytes: []byte("x")}))
	bad := map[string]string{
		"empty": "", "text": "hello", "key only": keyPEM, "cert then key": ca.pem + keyPEM, "key then cert": keyPEM + ca.pem,
		"rsa key": ca.pem + rsaPEM, "encrypted key": encPEM + ca.pem, "garbage cert": "-----BEGIN CERTIFICATE-----\nAAAA\n-----END CERTIFICATE-----\n",
		"too big": ca.pem + strings.Repeat("\n", MaxCACertBytes),
	}
	for name, text := range bad {
		if ValidCAPEM(text) {
			t.Errorf("%s: accepted", name)
		}
		c := goodCredential()
		c.TLSMode, c.CACert = TLSModeCustom, text
		if err := SaveCredential(t.TempDir(), c, mongoProtector); !errors.Is(err, ErrCredential) {
			t.Errorf("%s: saved (%v)", name, err)
		}
	}
	if !ValidCAPEM(ca.pem) || !ValidCAPEM(ca.pem+newTestCA(t, "second").pem) {
		t.Error("one or two certificates refused")
	}
	// the CA text belongs to custom only; custom needs it; a mode must be a known one
	for name, c := range map[string]Credential{
		"ca with system": {TLSMode: TLSModeSystem, CACert: ca.pem}, "ca with no mode": {CACert: ca.pem},
		"custom without ca": {TLSMode: TLSModeCustom}, "unknown mode": {TLSMode: "strict"},
	} {
		full := goodCredential()
		full.TLS, full.TLSMode, full.CACert = c.TLS, c.TLSMode, c.CACert
		if err := SaveCredential(t.TempDir(), full, mongoProtector); !errors.Is(err, ErrCredential) {
			t.Errorf("%s: saved (%v)", name, err)
		}
	}
	for _, m := range []string{"", "off", "system", "custom", "insecure"} {
		if !ValidTLSMode(m) {
			t.Errorf("mode %q refused", m)
		}
	}
	if ValidTLSMode("on") || ValidTLSMode("SYSTEM") {
		t.Error("an unknown mode is accepted")
	}
}

func TestBL1040DamagedDocumentWithBadCAIsRefusedOnLoad(t *testing.T) {
	dir := t.TempDir()
	doc, _ := json.Marshal(credentialDoc{V: 1, User: "u", Pass: "pw", //nolint:gosec // a test document with a fake password
		Host: "db.example.test", Port: 27017, AuthDB: "admin", TLS: true, TLSMode: TLSModeCustom, CACert: "nope"})
	sealed, _ := mongoProtector.Protect(doc)
	if err := os.WriteFile(filepath.Join(dir, CredentialFile), sealed, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, found, err := LoadCredential(dir, mongoProtector); !found || !errors.Is(err, ErrCredential) {
		t.Fatalf("found=%v err=%v", found, err)
	}
}

// ---- client options per mode ----

func TestBL1040ClientOptionsPerMode(t *testing.T) {
	ca := newTestCA(t, "bl1040 ca")
	base := Credential{User: "u", Password: "p", Host: "uk-01-mongo.example.test", Port: 27017}
	with := func(mod func(*Credential)) *tls.Config {
		c := base
		mod(&c)
		return clientOptionsWith(c, newDialer()).TLSConfig
	}
	if with(func(c *Credential) {}) != nil || with(func(c *Credential) { c.TLSMode = TLSModeOff }) != nil || with(func(c *Credential) { c.TLS, c.TLSMode = true, TLSModeOff }) != nil {
		t.Error("off must give no TLS config")
	}
	for name, cfg := range map[string]*tls.Config{
		"old true": with(func(c *Credential) { c.TLS = true }),
		"system":   with(func(c *Credential) { c.TLSMode = TLSModeSystem }),
		"unknown":  with(func(c *Credential) { c.TLSMode = "strict" }),
	} {
		if cfg == nil || cfg.ServerName != base.Host || cfg.MinVersion != tls.VersionTLS12 || cfg.InsecureSkipVerify || cfg.RootCAs != nil || cfg.VerifyConnection != nil {
			t.Errorf("%s: %+v", name, cfg)
		}
	}
	custom := with(func(c *Credential) { c.TLSMode, c.CACert = TLSModeCustom, ca.pem })
	if custom == nil || custom.ServerName != base.Host || custom.MinVersion != tls.VersionTLS12 || custom.InsecureSkipVerify || custom.RootCAs == nil {
		t.Fatalf("custom: %+v", custom)
	}
	if n := len(custom.RootCAs.Subjects()); n != 1 { //nolint:staticcheck // counts the pool; no system roots may be in it
		t.Errorf("custom pool holds %d certificates, want only the one given", n)
	}
	broken := with(func(c *Credential) { c.TLSMode, c.CACert = TLSModeCustom, "nope" })
	if broken == nil || broken.RootCAs == nil || len(broken.RootCAs.Subjects()) != 0 || broken.InsecureSkipVerify { //nolint:staticcheck // an unusable CA is an empty pool, never the system roots
		t.Errorf("custom with a bad CA: %+v", broken)
	}
	ins := with(func(c *Credential) { c.TLSMode = TLSModeInsecure })
	if ins == nil || !ins.InsecureSkipVerify || ins.ServerName != base.Host || ins.VerifyConnection == nil {
		t.Fatalf("insecure: %+v", ins)
	}
	if ins.VerifyConnection(tls.ConnectionState{}) == nil {
		t.Error("insecure accepts a connection with no certificate")
	}
	if ins.VerifyConnection(tls.ConnectionState{PeerCertificates: []*x509.Certificate{ca.cert}}) != nil {
		t.Error("insecure refuses a connection with a certificate")
	}
}

// ---- real handshakes against in-process servers ----

// BL-1040: a pin cannot bypass certificate verification or send Mongo traffic before TLS.
func TestBL1040PinnedMongoRejectsCertificateBeforeMongoTraffic(t *testing.T) {
	c := goodCredential()
	c.AcceptedRemote = Address(c.Host, c.Port)
	ca := newTestCA(t, "remote CA")
	c.TLSMode, c.CACert = TLSModeCustom, ca.pem
	fakeMachine(t, map[string][]string{c.Host: {"203.0.113.9"}}, nil)
	serverTLS := &tls.Config{
		MinVersion:   tls.VersionTLS12,
		Certificates: []tls.Certificate{ca.goodLeaf(t, "wrong.example.test")},
	}
	type readResult struct {
		n   int
		err error
	}
	reads := make(chan readResult, 1)
	d := newDialer()
	d.dial = func(context.Context, string, string) (net.Conn, error) {
		client, peer := net.Pipe()
		go func() {
			defer func() { _ = peer.Close() }()
			_ = peer.SetDeadline(time.Now().Add(time.Second))
			var b [1]byte
			n, err := tls.Server(peer, serverTLS).Read(b[:])
			select {
			case reads <- readResult{n, err}:
			default:
			}
		}()
		return client, nil
	}
	client, err := mongo.Connect(clientOptionsWith(c, d))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = client.Disconnect(context.Background()) }()
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	if err := client.Ping(ctx, nil); err == nil {
		t.Fatal("the driver accepted a certificate for another name")
	}
	select {
	case got := <-reads:
		var header tls.RecordHeaderError
		if got.n != 0 || got.err == nil || errors.As(got.err, &header) {
			t.Fatalf("the peer received data outside verified TLS: %d bytes, err=%v", got.n, got.err)
		}
	case <-time.After(time.Second):
		t.Fatal("the pinned server did not receive a TLS attempt")
	}
}

func TestBL1040CustomCAAcceptedWithRightName(t *testing.T) {
	ca := newTestCA(t, "bl1040 ca")
	port := serve(t, &tls.Config{Certificates: []tls.Certificate{ca.goodLeaf(t, "localhost")}})
	if err := probeAt(t, port, Credential{TLSMode: TLSModeCustom, CACert: ca.pem}); err != nil {
		t.Fatalf("a good certificate was classified as %v", err)
	}
}

func TestBL1040WrongNameIsErrTLSName(t *testing.T) {
	ca := newTestCA(t, "bl1040 ca")
	port := serve(t, &tls.Config{Certificates: []tls.Certificate{ca.goodLeaf(t, "uk-01-mongo.example.test")}})
	if err := probeAt(t, port, Credential{TLSMode: TLSModeCustom, CACert: ca.pem}); !errors.Is(err, ErrTLSName) {
		t.Fatalf("err = %v", err)
	}
}

func TestBL1040UnknownCAIsErrTLSUntrusted(t *testing.T) {
	ca, other := newTestCA(t, "server ca"), newTestCA(t, "some other ca")
	port := serve(t, &tls.Config{Certificates: []tls.Certificate{ca.goodLeaf(t, "localhost")}})
	if err := probeAt(t, port, Credential{TLSMode: TLSModeCustom, CACert: other.pem}); !errors.Is(err, ErrTLSUntrusted) {
		t.Fatalf("custom with another CA: %v", err)
	}
	// custom never adds the system roots, and system roots do not hold a private CA
	if err := probeAt(t, port, Credential{TLSMode: TLSModeSystem}); !errors.Is(err, ErrTLSUntrusted) {
		t.Fatalf("system with a private CA: %v", err)
	}
}

func TestBL1040ExpiredIsErrTLSInvalid(t *testing.T) {
	ca := newTestCA(t, "bl1040 ca")
	old := ca.leaf(t, "localhost", time.Now().Add(-48*time.Hour), time.Now().Add(-24*time.Hour))
	port := serve(t, &tls.Config{Certificates: []tls.Certificate{old}})
	if err := probeAt(t, port, Credential{TLSMode: TLSModeCustom, CACert: ca.pem}); !errors.Is(err, ErrTLSInvalid) {
		t.Fatalf("expired: %v", err)
	}
	future := ca.leaf(t, "localhost", time.Now().Add(24*time.Hour), time.Now().Add(48*time.Hour))
	port = serve(t, &tls.Config{Certificates: []tls.Certificate{future}})
	if err := probeAt(t, port, Credential{TLSMode: TLSModeCustom, CACert: ca.pem}); !errors.Is(err, ErrTLSInvalid) {
		t.Fatalf("not yet valid: %v", err)
	}
}

func TestBL1040InsecureSkipsTheCheckOnly(t *testing.T) {
	ca := newTestCA(t, "bl1040 ca")
	port := serve(t, &tls.Config{Certificates: []tls.Certificate{ca.goodLeaf(t, "somewhere-else.example.test")}})
	if err := probeAt(t, port, Credential{TLSMode: TLSModeInsecure}); err != nil {
		t.Fatalf("insecure refused a wrong name and an unknown CA: %v", err)
	}
	if err := probeAt(t, port, Credential{TLSMode: TLSModeSystem}); err == nil {
		t.Fatal("system accepted a wrong name and an unknown CA")
	}
}

func TestBL1040PlainClientAgainstTLSOnlyListenerIsErrTLSNeeded(t *testing.T) {
	ca := newTestCA(t, "bl1040 ca")
	port := serve(t, &tls.Config{Certificates: []tls.Certificate{ca.goodLeaf(t, "localhost")}})
	if err := probeAt(t, port, Credential{}); !errors.Is(err, ErrTLSNeeded) {
		t.Fatalf("err = %v", err)
	}
}

func TestBL1040TLSClientAgainstPlainListenerIsErrTLSRefused(t *testing.T) {
	port := serve(t, nil) // reads a little, then closes
	for _, mode := range []string{TLSModeSystem, TLSModeInsecure} {
		if err := probeAt(t, port, Credential{TLSMode: mode}); !errors.Is(err, ErrTLSRefused) {
			t.Fatalf("%s against a closing plain listener: %v", mode, err)
		}
	}
	// a plain server that answers with text, as Mongo would not: "first record does not look like a TLS handshake"
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Skip(err.Error())
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, aerr := ln.Accept()
			if aerr != nil {
				return
			}
			go func() {
				defer func() { _ = c.Close() }()
				buf := make([]byte, 64)
				_, _ = c.Read(buf)
				_, _ = io.WriteString(c, "HTTP/1.1 400 Bad Request\r\n\r\n")
			}()
		}
	}()
	if err := probeAt(t, ln.Addr().(*net.TCPAddr).Port, Credential{TLSMode: TLSModeSystem}); !errors.Is(err, ErrTLSRefused) {
		t.Fatalf("against a talking plain listener: %v", err)
	}
}

func TestBL1040ProbeStaysQuietWhenNothingListens(t *testing.T) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Skip(err.Error())
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	if err := probeAt(t, port, Credential{TLSMode: TLSModeSystem}); err != nil {
		t.Fatalf("a closed port is not a TLS stage: %v", err)
	}
}

func TestBL1040ProbeDoesNotDialAnUntrustedListener(t *testing.T) {
	port := serve(t, nil)
	withListenerCheck(t, func(net.Conn, int, time.Time) error { return errors.New("not a service") })
	d := newDialer()
	if err := probeTLS(context.Background(), d, "localhost", port, nil); err != nil {
		t.Fatalf("err = %v", err)
	}
	if !d.untrusted.Load() {
		t.Error("the listener-owner check was skipped")
	}
}

// ---- classify on the errors a handshake (and the driver) produce, with no driver and no socket: tls.Client over net.Pipe ----

func pipeHandshake(t *testing.T, server, client *tls.Config) error {
	t.Helper()
	a, b := net.Pipe()
	defer func() { _ = a.Close(); _ = b.Close() }()
	_ = a.SetDeadline(time.Now().Add(5 * time.Second))
	_ = b.SetDeadline(time.Now().Add(5 * time.Second))
	go func() { _ = tls.Server(b, server).Handshake(); _ = b.Close() }()
	return tls.Client(a, client).Handshake()
}

func TestBL1040ClassifyHandshakeErrorsOverPipe(t *testing.T) {
	ca, other := newTestCA(t, "server ca"), newTestCA(t, "other ca")
	srv := &tls.Config{Certificates: []tls.Certificate{ca.goodLeaf(t, "uk-01-mongo.example.test")}}
	expired := &tls.Config{Certificates: []tls.Certificate{ca.leaf(t, "uk-01-mongo.example.test", time.Now().Add(-48*time.Hour), time.Now().Add(-time.Hour))}}
	cfg := func(host, caPEM string) *tls.Config {
		return tlsConfigFor(Credential{Host: host, TLSMode: TLSModeCustom, CACert: caPEM})
	}
	for name, tc := range map[string]struct {
		err  error
		want error
	}{
		"name":      {pipeHandshake(t, srv, cfg("localhost", ca.pem)), ErrTLSName},
		"untrusted": {pipeHandshake(t, srv, cfg("uk-01-mongo.example.test", other.pem)), ErrTLSUntrusted},
		"expired":   {pipeHandshake(t, expired, cfg("uk-01-mongo.example.test", ca.pem)), ErrTLSInvalid},
	} {
		if tc.err == nil {
			t.Errorf("%s: the handshake worked", name)
			continue
		}
		// the way the driver delivers it: wrapped, and with its own text around it
		wrapped := fmt.Errorf("connection() error occurred during connection handshake: %w", tc.err)
		if got := classify(wrapped); !errors.Is(got, tc.want) {
			t.Errorf("%s: classify = %v, want %v", name, got, tc.want)
		}
		if got := ClassifyHandshake(tc.err); !errors.Is(got, tc.want) {
			t.Errorf("%s: ClassifyHandshake = %v, want %v", name, got, tc.want)
		}
		if strings.Contains(classify(wrapped).Error(), "uk-01-mongo") {
			t.Errorf("%s: the host name is in the fixed sentence", name)
		}
	}
	// a plain server on the other end of a TLS client
	a, b := net.Pipe()
	defer func() { _ = a.Close() }()
	go func() {
		buf := make([]byte, 16)
		_, _ = b.Read(buf)
		go func() { _, _ = io.Copy(io.Discard, b) }() // net.Pipe is synchronous: keep reading the rest of the hello while answering
		_, _ = io.WriteString(b, "plain text, not TLS\r\n")
		_ = b.Close()
	}()
	_ = a.SetDeadline(time.Now().Add(5 * time.Second))
	err := tls.Client(a, &tls.Config{ServerName: "x"}).Handshake()
	if got := classify(fmt.Errorf("wrapped: %w", err)); !errors.Is(got, ErrTLSRefused) {
		t.Errorf("record header error: %v (%v)", got, err)
	}
}

func TestBL1040ClosedPlainConnectionIsTLSNeededOnlyWithTLSOff(t *testing.T) {
	for _, e := range []error{io.EOF, io.ErrUnexpectedEOF, net.ErrClosed, fmt.Errorf("server selection: %w", io.EOF)} {
		if got := classifyMode(e, false); !errors.Is(got, ErrTLSNeeded) {
			t.Errorf("%v with TLS off: %v", e, got)
		}
		if got := classifyMode(e, true); !errors.Is(got, ErrUnreachable) {
			t.Errorf("%v with TLS on: %v", e, got)
		}
	}
	if got := classifyMode(errors.New("dial tcp: connection refused"), false); !errors.Is(got, ErrUnreachable) {
		t.Errorf("no answer at all: %v", got)
	}
}

// BL-1040 security review: the CA text is kept as certificates only, a key file is refused, and a sealed file the loader would refuse is
// never written.
func TestBL1040NormalizeCAPEMKeepsCertificatesOnly(t *testing.T) {
	ca := newTestCA(t, "norm ca")
	noisy := "junk <>&\x01 before\n" + ca.pem + "\ntrailing text & more\n-----BEGIN PRIVATE KEY-----\nAAAA\n"
	if _, ok := NormalizeCAPEM(noisy + "-----END PRIVATE KEY-----\n"); ok {
		t.Fatal("a file with a private key block was accepted")
	}
	out, ok := NormalizeCAPEM("junk <>&\x01 before\n" + ca.pem + "\ntrailing text & more\n")
	if !ok || strings.Contains(out, "junk") || strings.Contains(out, "trailing") || !strings.HasPrefix(out, "-----BEGIN CERTIFICATE-----") {
		t.Fatalf("normalised = %q ok = %v", out, ok)
	}
	if _, ok := NormalizeCAPEM("not a certificate"); ok {
		t.Fatal("text with no certificate was accepted")
	}
}

func TestBL1040SaveRefusesAFileTheLoaderWouldRefuse(t *testing.T) {
	dir := t.TempDir()
	huge := strings.Repeat("A", maxCredentialFile+1)
	err := SaveCredential(dir, Credential{User: "u", Password: "p", Host: "localhost", Port: 27017, TLSMode: TLSModeCustom, CACert: huge}, xorProtector{})
	if err == nil {
		t.Fatal("an over-size credential was written")
	}
}
