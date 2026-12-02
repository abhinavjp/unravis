package bbsql

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/microsoft/go-mssqldb/msdsn"
)

// conn_port_test.go pins BL-811 part (b): a local port reaches the DSN and the
// driver, an instance and a port never mix, the host stays local, and the DER
// pin a fetched certificate gives is accepted for that certificate only.

func TestDSNLocalPort(t *testing.T) {
	for _, server := range []string{"(local)", ".", "localhost", "127.0.0.1"} {
		dsn, err := connDSN(ConnConfig{Server: server, Port: 1655})
		if err != nil {
			t.Fatalf("%s: connDSN: %v", server, err)
		}
		u, err := url.Parse(dsn)
		if err != nil {
			t.Fatalf("%s: %v", server, err)
		}
		if u.Port() != "1655" {
			t.Errorf("%s: DSN port = %q, want 1655 (%s)", server, u.Port(), dsn)
		}
		if u.User != nil {
			t.Errorf("%s: DSN carries credentials", server)
		}
		mc, err := msdsn.Parse(dsn)
		if err != nil {
			t.Fatalf("%s: driver cannot parse: %v", server, err)
		}
		if mc.Port != 1655 || mc.Host != "localhost" && mc.Host != "127.0.0.1" {
			t.Errorf("%s: driver host/port = %q/%d", server, mc.Host, mc.Port)
		}
		if mc.Instance != "" {
			t.Errorf("%s: driver instance = %q", server, mc.Instance)
		}
		if strings.Contains(strings.ToLower(dsn), "trustservercertificate") {
			t.Errorf("%s: trustservercertificate must never be set", server)
		}
	}
}

func TestDSNNoPortIsUnchanged(t *testing.T) {
	dsn, err := connDSN(ConnConfig{Server: "(local)"})
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(dsn)
	if u.Port() != "" || u.Host != "(local)" {
		t.Fatalf("host = %q, want the bare (local) as before", u.Host)
	}
}

func TestDSNInstanceKeepsItsOwnPortLookup(t *testing.T) {
	dsn, err := connDSN(ConnConfig{Server: `(local)\INST2022`})
	if err != nil {
		t.Fatal(err)
	}
	mc, err := msdsn.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	if mc.Instance != "INST2022" || mc.Port != 0 {
		t.Fatalf("instance/port = %q/%d, want INST2022 with no fixed port", mc.Instance, mc.Port)
	}
}

func TestPortRefusals(t *testing.T) {
	cases := map[string]ConnConfig{
		"negative":          {Server: "(local)", Port: -1},
		"too large":         {Server: "(local)", Port: 65536},
		"huge":              {Server: "(local)", Port: 1 << 40},
		"with an instance":  {Server: `(local)\INST`, Port: 1655},
		"remote host":       {Server: "sql.corp.example", Port: 1655},
		"remote with login": {Server: "sql.corp.example", Port: 1655, Login: &Login{User: "u", Password: "p"}},
	}
	for name, cfg := range cases {
		t.Run(name, func(t *testing.T) {
			if dsn, err := connDSN(cfg); err == nil {
				t.Fatalf("connDSN accepted it: %s", dsn)
			}
		})
	}
	for _, ok := range []int{1, 1433, 1655, 65535} {
		if _, err := connDSN(ConnConfig{Server: "(local)", Port: ok}); err != nil {
			t.Errorf("port %d refused: %v", ok, err)
		}
	}
}

// A port never lets the target leave the machine: the loopback dialer still
// refuses a non-loopback address whatever the port.
func TestPortKeepsLoopbackOnly(t *testing.T) {
	if err := CheckLocalTarget("sql.corp.example"); err == nil {
		t.Fatal("a remote host passed the local check")
	}
	if _, err := connDSN(ConnConfig{Server: "10.0.0.5", Port: 1655}); err == nil {
		t.Fatal("a remote IP with a port was accepted")
	}
}

// makeSelfSigned returns a DER self-signed certificate for the pin tests.
func makeSelfSigned(t *testing.T, cn string) []byte {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()),
		Subject:      pkix.Name{CommonName: cn},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return der
}

// TestDERPinFromFetchedFile ties the pieces together: a DER file (the shape
// sql-fetch-cert writes) set as ServerCertificate reaches the DSN, the driver
// loads it, and its handshake callback accepts exactly that certificate and
// rejects another. The fetched self-signed certificate is therefore enough to
// satisfy encrypt=true without TrustServerCertificate.
func TestDERPinFromFetchedFile(t *testing.T) {
	good := makeSelfSigned(t, "sql-instance")
	other := makeSelfSigned(t, "somebody-else")
	path := filepath.Join(t.TempDir(), "server.der")
	if err := os.WriteFile(path, good, 0o600); err != nil {
		t.Fatal(err)
	}
	dsn, err := connDSN(ConnConfig{Server: "(local)", Port: 1655, ServerCertificate: path})
	if err != nil {
		t.Fatalf("connDSN: %v", err)
	}
	if strings.Contains(strings.ToLower(dsn), "trustservercertificate") {
		t.Fatal("trustservercertificate must never be set")
	}
	mc, err := msdsn.Parse(dsn)
	if err != nil {
		t.Fatalf("driver cannot read the DER pin: %v", err)
	}
	if mc.Encryption != msdsn.EncryptionRequired || mc.TLSConfig == nil || mc.TLSConfig.VerifyPeerCertificate == nil {
		t.Fatal("the pin callback is not installed with encryption required")
	}
	verify := mc.TLSConfig.VerifyPeerCertificate
	if err := verify([][]byte{good}, nil); err != nil {
		t.Errorf("the pinned certificate was rejected: %v", err)
	}
	if err := verify([][]byte{other}, nil); err == nil {
		t.Error("a different certificate was accepted by the pin")
	}
}

// A stored login that reaches another server or names an instance keeps its
// own port lookup: the probe port is dropped for it, not turned into a
// refusal. A local stored login keeps the port.
func TestStoredLoginAndProbePort(t *testing.T) {
	base := ConnConfig{Server: "(local)", Port: 1655}
	l := Login{User: "u", Password: "p"}
	if c := (StoredLogin{Server: "sql01.corp.example,1433", Login: l}).Conn(base); c.Port != 0 {
		t.Errorf("remote stored login kept the probe port %d", c.Port)
	}
	if c := (StoredLogin{Server: `(local)\INST`, Login: l}).Conn(base); c.Port != 0 {
		t.Errorf("instance stored login kept the probe port %d", c.Port)
	}
	c := (StoredLogin{Server: "(local)", Login: l}).Conn(base)
	if c.Port != 1655 {
		t.Errorf("local stored login lost the probe port: %d", c.Port)
	}
	if _, err := connDSN(c); err != nil {
		t.Errorf("local stored login with a port refused: %v", err)
	}
	// An out-of-range port is never silently dropped.
	if c := (StoredLogin{Server: "(local)", Login: l}).Conn(ConnConfig{Server: "(local)", Port: 70000}); c.Port != 70000 {
		t.Errorf("a bad port was silently changed to %d", c.Port)
	}
}

// BL-811 review: probe.instance reaches a stored login for this PC's default
// instance (the base carries it in Server), while a stored server that names
// its own instance or another machine keeps its own name.
func TestStoredLoginKeepsTheProbeInstance(t *testing.T) {
	l := Login{User: "u", Password: "p"}
	base := ConnConfig{Server: `(local)\SQL2022`, Port: 1655}
	for _, server := range []string{"(local)", "localhost", ".", "127.0.0.1"} {
		c := (StoredLogin{Server: server, Login: l}).Conn(base)
		if c.Server != `(local)\SQL2022` {
			t.Errorf("%s: server = %q, want the probe instance kept", server, c.Server)
		}
		if c.Port != 0 {
			t.Errorf("%s: an instance never takes a fixed port, got %d", server, c.Port)
		}
		if _, err := connDSN(c); err != nil {
			t.Errorf("%s: refused: %v", server, err)
		}
	}
	for _, server := range []string{"sql01.corp.example", "sql01.corp.example,1433", `sql01.corp.example\PROD`, `(local)\OWN`, `localhost\OWN`} {
		if c := (StoredLogin{Server: server, Login: l}).Conn(base); c.Server != server {
			t.Errorf("%s: server = %q, the stored name must win", server, c.Server)
		}
	}
	// No probe instance: the stored name is used as before, with the probe port.
	c := (StoredLogin{Server: "localhost", Login: l}).Conn(ConnConfig{Server: "(local)", Port: 1655})
	if c.Server != "localhost" || c.Port != 1655 {
		t.Errorf("no probe instance: server/port = %q/%d, want localhost/1655", c.Server, c.Port)
	}
}
