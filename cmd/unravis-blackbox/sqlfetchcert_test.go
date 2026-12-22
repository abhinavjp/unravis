package main

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"api-audit-explorer/internal/bbredis"
	"api-audit-explorer/internal/blackbox"
)

// A fake SQL Server for sql-fetch-cert: it speaks just enough TDS (PRELOGIN, then the TLS handshake inside TDS packets) and records
// everything the command sends, so the tests can prove it sends nothing after the handshake.

type countConn struct {
	net.Conn
	n *atomic.Int64
}

func (c countConn) Read(p []byte) (int, error) {
	k, err := c.Conn.Read(p)
	c.n.Add(int64(k))
	return k, err
}

// slowWriteConn sleeps before every write: a slow but live server.
type slowWriteConn struct {
	net.Conn
	gap time.Duration
}

func (c slowWriteConn) Write(p []byte) (int, error) {
	time.Sleep(c.gap)
	return c.Conn.Write(p)
}

type fakeTDS struct {
	ln   net.Listener
	cert tls.Certificate
	mode string        // ok, garbage, notsup
	gap  time.Duration // pause before every server write (ok mode)

	mu          sync.Mutex
	firstType   byte
	instance    string
	extraBytes  int64 // bytes the client sent after the handshake finished
	handshaken  bool
	serverError error
	done        chan struct{}
}

func (f *fakeTDS) port() int { return f.ln.Addr().(*net.TCPAddr).Port }

func testCert(t *testing.T, notAfter time.Time) (tls.Certificate, []byte) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tpl := &x509.Certificate{
		SerialNumber: big.NewInt(7), Subject: pkix.Name{CommonName: "fake-sql-host"},
		NotBefore: time.Now().Add(-48 * time.Hour), NotAfter: notAfter,
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, der
}

func startFakeTDS(t *testing.T, mode string, cert tls.Certificate) *fakeTDS {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skipf("no loopback listener: %v", err)
	}
	f := &fakeTDS{ln: ln, cert: cert, mode: mode, done: make(chan struct{})}
	t.Cleanup(func() { _ = ln.Close() })
	// The fake is this test program, not a Windows service: let it pass the listener-owner check (SWP-1129-3). The tests about the
	// check set their own after this.
	fakeSQLFetchListener(t, func(net.Conn, int, time.Time) error { return nil })
	go f.serve()
	return f
}

// preLoginOptionValue finds one option of a PRELOGIN payload.
func preLoginOptionValue(p []byte, token byte) ([]byte, bool) {
	for i := 0; i+5 <= len(p); i += 5 {
		if p[i] == 0xFF {
			return nil, false
		}
		off, ln := int(binary.BigEndian.Uint16(p[i+1:])), int(binary.BigEndian.Uint16(p[i+3:]))
		if p[i] == token && off+ln <= len(p) {
			return p[off : off+ln], true
		}
	}
	return nil, false
}

func (f *fakeTDS) serve() {
	defer close(f.done)
	nc, err := f.ln.Accept()
	if err != nil {
		return
	}
	defer func() { _ = nc.Close() }()
	var n atomic.Int64
	cc := countConn{Conn: nc, n: &n}
	payload, _, err := readTDSPacket(cc)
	if err != nil {
		return
	}
	f.mu.Lock()
	f.firstType = tdsPreLogin
	if v, ok := preLoginOptionValue(payload, 0x02); ok {
		f.instance = strings.TrimRight(string(v), "\x00")
	}
	f.mu.Unlock()
	switch f.mode {
	case "stall": // answers nothing after PRELOGIN, and never closes: only the client's idle limit ends this
		_, _ = io.Copy(io.Discard, nc)
		return
	case "garbage":
		_, _ = nc.Write([]byte("HTTP/1.1 400 Bad Request\r\n\r\n"))
		return
	}
	enc := byte(0x01)
	if f.mode == "notsup" {
		enc = 0x02
	}
	resp := []byte{0x01, 0, 6, 0, 1, 0xFF, enc} // ENCRYPTION option at offset 6, one byte, then the terminator
	pkt := make([]byte, 8, 8+len(resp))
	pkt[0], pkt[1] = 0x04, tdsEOM
	binary.BigEndian.PutUint16(pkt[2:], uint16(8+len(resp))) //nolint:gosec // resp is 7 bytes
	time.Sleep(f.gap)
	if _, err := nc.Write(append(pkt, resp...)); err != nil || enc == 0x02 {
		return
	}
	tc := tls.Server(&tdsTLSConn{raw: slowWriteConn{Conn: cc, gap: f.gap}}, &tls.Config{Certificates: []tls.Certificate{f.cert}, MaxVersion: tls.VersionTLS12}) //nolint:gosec // test server only: the fake SQL Server speaks TLS 1.2
	if err := tc.Handshake(); err != nil {
		f.mu.Lock()
		f.serverError = err
		f.mu.Unlock()
		return
	}
	at := n.Load()
	f.mu.Lock()
	f.handshaken = true
	f.mu.Unlock()
	_ = nc.SetReadDeadline(time.Now().Add(400 * time.Millisecond))
	buf := make([]byte, 256)
	for {
		if _, err := cc.Read(buf); err != nil {
			break
		}
	}
	f.mu.Lock()
	f.extraBytes = n.Load() - at
	f.mu.Unlock()
}

// fetchRig is a loginRig whose settings point at the given local port or instance.
func fetchRig(t *testing.T, mut func(*blackbox.Probe)) (*loginRigT, string) {
	t.Helper()
	g, dir := loginRig(t)
	cfg, err := blackbox.LoadConfig(g.cfg)
	if err != nil {
		t.Fatal(err)
	}
	mut(&cfg.Probe)
	if err := blackbox.SaveConfig(g.cfg, cfg, false); err != nil {
		t.Fatal(err)
	}
	return g, dir
}

func shrinkDialGuard(t *testing.T, dial time.Duration) {
	t.Helper()
	d0 := sqlFetchDialGuard
	sqlFetchDialGuard = dial
	t.Cleanup(func() { sqlFetchDialGuard = d0 })
}

func TestFetchCertSavesThePublicCertAndSendsNothingAfterTheHandshake(t *testing.T) {
	cert, der := testCert(t, time.Now().Add(24*time.Hour))
	f := startFakeTDS(t, "ok", cert)
	g, dir := fetchRig(t, func(p *blackbox.Probe) { p.Port = f.port() })
	before, _ := os.ReadFile(g.cfg)
	c, out, errs := g.do("sql-fetch-cert", "--json")
	if c != 0 {
		t.Fatalf("%d %s %s", c, out, errs)
	}
	got, err := os.ReadFile(filepath.Join(dir, blackbox.FetchedCertName)) //nolint:gosec // test file
	if err != nil || !bytes.Equal(got, der) {
		t.Fatalf("the saved file is not the server's certificate: %v", err)
	}
	sum := sha256.Sum256(der)
	ans := jsonAnswer(t, out)
	if ans["ok"] != true || ans["sha256"] != hex.EncodeToString(sum[:]) || ans["file"] != blackbox.FetchedCertName ||
		ans["subject"] != "CN=fake-sql-host" || ans["expired"] != false || !strings.HasPrefix(ans["notAfter"].(string), strconv.Itoa(time.Now().Add(24*time.Hour).UTC().Year())) {
		t.Fatalf("answer: %v", ans)
	}
	<-f.done
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.firstType != tdsPreLogin || !f.handshaken || f.serverError != nil {
		t.Fatalf("the handshake did not run as a client's would: type %x handshaken %v err %v", f.firstType, f.handshaken, f.serverError)
	}
	if f.extraBytes != 0 {
		t.Fatalf("the command sent %d bytes after the handshake (no login, no SQL, no close alert may follow)", f.extraBytes)
	}
	// No setting was changed, and no temporary file is left in the locked folder.
	if after, _ := os.ReadFile(g.cfg); !bytes.Equal(before, after) {
		t.Fatal("sql-fetch-cert changed the settings file")
	}
	ents, _ := os.ReadDir(dir)
	if len(ents) != 1 {
		t.Fatalf("the SQL folder holds more than server.der: %v", ents)
	}
}

func TestFetchCertTextTellsTheNextStep(t *testing.T) {
	cert, der := testCert(t, time.Now().Add(-time.Hour))
	f := startFakeTDS(t, "ok", cert)
	g, _ := fetchRig(t, func(p *blackbox.Probe) { p.Port = f.port() })
	c, out, errs := g.do("sql-fetch-cert")
	if c != 0 {
		t.Fatalf("%d %s %s", c, out, errs)
	}
	sum := sha256.Sum256(der)
	for _, must := range []string{"SHA-256: " + hex.EncodeToString(sum[:]), "Subject: CN=fake-sql-host", "Expires: ", "already expired", "still pins it by exact match", "config set probe.serverCertificate fetched"} {
		if !strings.Contains(out, must) {
			t.Fatalf("text lacks %q:\n%s", must, out)
		}
	}
}

func TestFetchCertWaitsForASlowButLiveServer(t *testing.T) {
	// Limit load, not duration: the server pauses before every answer for longer than the (shrunk) dial guard, which only covers the
	// connect, so the slow answers must not fail the fetch. There is no read or write deadline at all.
	shrinkDialGuard(t, 300*time.Millisecond)
	cert, der := testCert(t, time.Now().Add(time.Hour))
	f := startFakeTDS(t, "ok", cert)
	f.gap = 400 * time.Millisecond
	g, dir := fetchRig(t, func(p *blackbox.Probe) { p.Port = f.port() })
	start := time.Now()
	c, out, errs := g.do("sql-fetch-cert", "--json")
	if c != 0 {
		t.Fatalf("%d %s %s", c, out, errs)
	}
	if took := time.Since(start); took < 800*time.Millisecond {
		t.Fatalf("the fake was not slow enough to prove anything: %v", took)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, blackbox.FetchedCertName)); !bytes.Equal(got, der) { //nolint:gosec // test file
		t.Fatal("not saved")
	}
}

func TestFetchCertFailuresAreFixedReasons(t *testing.T) {
	cert, _ := testCert(t, time.Now().Add(time.Hour))
	closed, _ := net.Listen("tcp", "127.0.0.1:0")
	closedPort := closed.Addr().(*net.TCPAddr).Port
	_ = closed.Close()
	cases := []struct {
		name   string
		mode   string
		port   int
		reason string
	}{
		{"not a SQL Server answer", "garbage", 0, reasonFetchProtocol},
		{"server without encryption", "notsup", 0, reasonFetchTLS},
		{"nothing listening fails fast on connect", "", closedPort, reasonFetchConnect},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			shrinkDialGuard(t, 2*time.Second)
			port := tc.port
			if tc.mode != "" {
				port = startFakeTDS(t, tc.mode, cert).port()
			}
			g, dir := fetchRig(t, func(p *blackbox.Probe) { p.Port = port })
			c, out, errs := g.do("sql-fetch-cert", "--json")
			ans := jsonAnswer(t, out+errs)
			if c == 0 || ans["ok"] != false || ans["reason"] != tc.reason || ans["message"] != sqlReasonSentences[tc.reason] {
				t.Fatalf("%d %v", c, ans)
			}
			if _, err := os.Stat(filepath.Join(dir, blackbox.FetchedCertName)); err == nil {
				t.Fatal("a file was saved after a failed fetch")
			}
			if strings.Contains(out+errs, "127.0.0.1") || strings.Contains(out+errs, strconv.Itoa(port)) {
				t.Fatalf("an address leaked into the answer: %s %s", out, errs)
			}
		})
	}
}

func TestFetchCertDefaultPortIsTheStandardOne(t *testing.T) {
	addrs, err := fetchTargets(t.Context(), blackbox.Probe{})
	if err != nil || len(addrs) != 2 || addrs[0] != "127.0.0.1:1433" || addrs[1] != "[::1]:1433" {
		t.Fatalf("%v %v", addrs, err)
	}
	addrs, _ = fetchTargets(t.Context(), blackbox.Probe{Port: 1655})
	if addrs[0] != "127.0.0.1:1655" {
		t.Fatalf("%v", addrs)
	}
}

// browserFake answers one SQL Browser request on UDP and records it.
func browserFake(t *testing.T, answer func(req []byte) []byte) (addr string, got *atomic.Value) {
	t.Helper()
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Skipf("no UDP loopback: %v", err)
	}
	t.Cleanup(func() { _ = pc.Close() })
	got = &atomic.Value{}
	go func() {
		buf := make([]byte, 512)
		n, from, err := pc.ReadFrom(buf)
		if err != nil {
			return
		}
		got.Store(append([]byte(nil), buf[:n]...))
		if r := answer(buf[:n]); r != nil {
			_, _ = pc.WriteTo(r, from)
		}
	}()
	return pc.LocalAddr().String(), got
}

func browserAnswer(instance string, port int) []byte {
	body := "ServerName;FAKE;InstanceName;" + instance + ";IsClustered;No;Version;16.0.1000.6;tcp;" + strconv.Itoa(port) + ";;"
	out := []byte{0x05, 0, 0}
	binary.LittleEndian.PutUint16(out[1:], uint16(len(body))) //nolint:gosec // test body is a few bytes
	return append(out, body...)
}

func TestFetchCertFindsANamedInstanceThroughTheBrowser(t *testing.T) {
	cert, der := testCert(t, time.Now().Add(time.Hour))
	f := startFakeTDS(t, "ok", cert)
	addr, req := browserFake(t, func([]byte) []byte { return browserAnswer("SQLB", f.port()) })
	old := sqlBrowserAddr
	sqlBrowserAddr = addr
	t.Cleanup(func() { sqlBrowserAddr = old })
	g, dir := fetchRig(t, func(p *blackbox.Probe) { p.Instance = "SQLB" })
	if c, out, errs := g.do("sql-fetch-cert", "--json"); c != 0 {
		t.Fatalf("%d %s %s", c, out, errs)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, blackbox.FetchedCertName)); !bytes.Equal(got, der) { //nolint:gosec // test file
		t.Fatal("not saved")
	}
	if r, _ := req.Load().([]byte); !bytes.Equal(r, append([]byte{0x04}, "SQLB"...)) {
		t.Fatalf("the Browser request was %q", r)
	}
	<-f.done
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.instance != "SQLB" {
		t.Fatalf("the PRELOGIN did not name the instance: %q", f.instance)
	}
}

func TestBrowserPortRefusals(t *testing.T) {
	shrinkDialGuard(t, 300*time.Millisecond)
	old := sqlBrowserAddr
	t.Cleanup(func() { sqlBrowserAddr = old })
	for name, answer := range map[string]func([]byte) []byte{
		"another instance":  func([]byte) []byte { return browserAnswer("OTHER", 1655) },
		"bad port":          func([]byte) []byte { return browserAnswer("SQLB", 0) },
		"not a Browser":     func([]byte) []byte { return []byte("nope") },
		"no answer at all":  func([]byte) []byte { return nil },
		"port too big":      func([]byte) []byte { return browserAnswer("SQLB", 70000) },
		"no tcp in answer":  func([]byte) []byte { return append([]byte{0x05, 0, 0}, "InstanceName;SQLB;np;pipe;;"...) },
		"not a number":      func([]byte) []byte { return append([]byte{0x05, 0, 0}, "InstanceName;SQLB;tcp;x;;"...) },
		"truncated answer":  func([]byte) []byte { return []byte{0x05} },
		"empty body answer": func([]byte) []byte { return []byte{0x05, 0, 0} },
	} {
		addr, _ := browserFake(t, answer)
		sqlBrowserAddr = addr
		if _, err := browserPort(t.Context(), "SQLB"); err == nil || err.Error() != reasonFetchInstance {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestFetchCertDirectoryAndFileRules(t *testing.T) {
	cert, der := testCert(t, time.Now().Add(time.Hour))
	f := startFakeTDS(t, "ok", cert)
	g, dir := fetchRig(t, func(p *blackbox.Probe) { p.Port = f.port() })
	// A folder named server.der is never replaced.
	target := filepath.Join(dir, blackbox.FetchedCertName)
	if err := os.Mkdir(target, 0o700); err != nil {
		t.Fatal(err)
	}
	c, out, errs := g.do("sql-fetch-cert", "--json")
	if ans := jsonAnswer(t, out+errs); c == 0 || ans["reason"] != reasonFetchSave {
		t.Fatalf("%d %v", c, ans)
	}
	if fi, err := os.Stat(target); err != nil || !fi.IsDir() {
		t.Fatal("the folder was touched")
	}
	_ = os.Remove(target)
	// An older regular file is replaced whole, through a temporary file.
	f2 := startFakeTDS(t, "ok", cert)
	g2, dir2 := fetchRig(t, func(p *blackbox.Probe) { p.Port = f2.port() })
	old := filepath.Join(dir2, blackbox.FetchedCertName)
	if err := os.WriteFile(old, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if c, out, errs := g2.do("sql-fetch-cert", "--json"); c != 0 {
		t.Fatalf("%d %s %s", c, out, errs)
	}
	if got, _ := os.ReadFile(old); !bytes.Equal(got, der) { //nolint:gosec // test file
		t.Fatal("the older file was not replaced")
	}
}

func TestFetchCertIsAdminOnlyAndWritesNowhereElse(t *testing.T) {
	cert, _ := testCert(t, time.Now().Add(time.Hour))
	f := startFakeTDS(t, "ok", cert)
	g, dir := fetchRig(t, func(p *blackbox.Probe) { p.Port = f.port() })
	g.admin.admin = false
	c, out, errs := g.do("sql-fetch-cert", "--json")
	if ans := jsonAnswer(t, out+errs); c == 0 || ans["reason"] != string(blackbox.ReasonNoAdmin) {
		t.Fatalf("%d %v", c, ans)
	}
	g.admin.admin = true
	// A folder the install record does not vouch for is refused before anything is dialled or written.
	g.d.confirmDir = func(blackbox.Config, string) (string, error) { return "", blackbox.ErrNotSQLInstalled }
	c, out, errs = g.do("sql-fetch-cert", "--json")
	if ans := jsonAnswer(t, out+errs); c == 0 || ans["reason"] != "not-installed" {
		t.Fatalf("%d %v", c, ans)
	}
	// The SQL folder is not there at all.
	gone := filepath.Join(t.TempDir(), "gone")
	g.d.confirmDir = func(blackbox.Config, string) (string, error) { return gone, nil }
	c, out, errs = g.do("sql-fetch-cert", "--json")
	if ans := jsonAnswer(t, out+errs); c == 0 || ans["reason"] != reasonLoginNoSQL {
		t.Fatalf("%d %v", c, ans)
	}
	if _, err := os.Stat(filepath.Join(dir, blackbox.FetchedCertName)); err == nil {
		t.Fatal("a file was written")
	}
	// There is no flag to name a folder, a file, a host or a port. (--out is the shared answer redirect: it moves the printed answer, never the certificate.)
	for _, flag := range []string{"--dir", "--host", "--port", "--file"} {
		if c, _, _ := g.do("sql-fetch-cert", flag, "x"); c != exitUsage {
			t.Errorf("%s was accepted (exit %d)", flag, c)
		}
	}
	select {
	case <-f.done:
		t.Fatal("the fake server was dialled although the command was refused")
	default:
	}
}

func TestFetchCertNotInstalledSettings(t *testing.T) {
	g, _ := loginRig(t)
	if err := os.Remove(g.cfg); err != nil {
		t.Fatal(err)
	}
	c, out, errs := g.do("sql-fetch-cert", "--json")
	if ans := jsonAnswer(t, out+errs); c == 0 || ans["reason"] != "not-installed" {
		t.Fatalf("%d %v", c, ans)
	}
}

func TestUsageNamesFetchCertAndTheProbeWords(t *testing.T) {
	for _, must := range []string{"sql-fetch-cert", "probe.port", "probe.instance", "probe.serverCertificate", "connect, tls, login,"} {
		if !strings.Contains(usageText, must) {
			t.Errorf("usage lacks %q", must)
		}
	}
}

func TestPlainCertText(t *testing.T) {
	if got := plainCertText("CN=a\r\nb\x00c\x1b"); strings.ContainsAny(got, "\r\n\x00\x1b") {
		t.Fatalf("%q", got)
	}
	if got := plainCertText(strings.Repeat("é", 500)); len([]rune(got)) != 200 {
		t.Fatalf("%d", len([]rune(got)))
	}
}

func TestTDSTLSConnSplitsAndJoinsPackets(t *testing.T) {
	a, b := net.Pipe()
	defer func() { _ = a.Close() }()
	defer func() { _ = b.Close() }()
	big := bytes.Repeat([]byte{0xAB}, 10000)
	w := &tdsTLSConn{raw: a}
	r := &tdsTLSConn{raw: b}
	go func() { _, _ = w.Write(big); _ = a.Close() }()
	var got []byte
	buf := make([]byte, 3000)
	for len(got) < len(big) {
		n, err := r.Read(buf)
		got = append(got, buf[:n]...)
		if err != nil {
			break
		}
	}
	if !bytes.Equal(got, big) {
		t.Fatalf("%d bytes back", len(got))
	}
}

func TestReadTDSPacketRefusesBadLengths(t *testing.T) {
	for name, hdr := range map[string][]byte{
		"shorter than a header": {0x04, 1, 0, 4, 0, 0, 0, 0},
		"far too long":          {0x04, 1, 0xFF, 0xFF, 0, 0, 0, 0},
	} {
		if _, _, err := readTDSPacket(bytes.NewReader(hdr)); err == nil || err.Error() != reasonFetchProtocol {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := preLoginEncryption(bytes.NewReader([]byte{0x04, 1, 0, 9, 0, 0, 0, 0, 0xFF})); err == nil {
		t.Error("an answer with no ENCRYPTION option was accepted")
	}
	if _, err := preLoginEncryption(bytes.NewReader([]byte{0x04, 1, 0, 14, 0, 0, 0, 0, 0x01, 0, 6, 0, 2, 0xFF})); err == nil {
		t.Error("an ENCRYPTION option of two bytes was accepted")
	}
}

func TestPreLoginRequestShape(t *testing.T) {
	p := preLoginRequest("SQLB")
	if p[0] != tdsPreLogin || p[1] != tdsEOM || int(binary.BigEndian.Uint16(p[2:])) != len(p) {
		t.Fatalf("header %x", p[:8])
	}
	pl := p[8:]
	if v, ok := preLoginOptionValue(pl, 0x01); !ok || len(v) != 1 || v[0] != 0x01 {
		t.Fatalf("ENCRYPTION %v %v", v, ok)
	}
	if v, ok := preLoginOptionValue(pl, 0x02); !ok || string(v) != "SQLB\x00" {
		t.Fatalf("INSTOPT %q", v)
	}
	if bytes.Contains(p, []byte{0x10}) && p[0] == 0x10 {
		t.Fatal("a LOGIN7 packet was built")
	}
}

func TestFetchReasonOf(t *testing.T) {
	_, err := net.DialTimeout("tcp", "127.0.0.1:1", time.Nanosecond)
	if err == nil {
		t.Skip("dial unexpectedly succeeded")
	}
	if got := fetchReasonOf(err); got != reasonFetchTimeout && got != reasonFetchConnect {
		t.Fatal(got)
	}
	if fetchReasonOf(os.ErrDeadlineExceeded) != reasonFetchTimeout {
		t.Fatal("an expired deadline is a timeout")
	}
	if fetchReasonOf(os.ErrNotExist) != reasonFetchConnect {
		t.Fatal("anything else about reaching the server is connect")
	}
}

// SWP-1129-3: who accepted the connection is checked before the first byte.

func fakeSQLFetchListener(t *testing.T, f func(net.Conn, int, time.Time) error) {
	t.Helper()
	old := sqlFetchListenerCheck
	sqlFetchListenerCheck = f
	t.Cleanup(func() { sqlFetchListenerCheck = old })
}

func TestFetchCertSendsAnImpostorNothingAndSavesNothing(t *testing.T) {
	cert, _ := testCert(t, time.Now().Add(time.Hour))
	f := startFakeTDS(t, "ok", cert)
	var checked atomic.Int64
	fakeSQLFetchListener(t, func(c net.Conn, port int, _ time.Time) error {
		if ra, ok := c.RemoteAddr().(*net.TCPAddr); !ok || ra.Port != port || port != f.port() {
			t.Errorf("the check was not given this very connection: %v, port %d", c.RemoteAddr(), port)
		}
		checked.Add(1)
		return errors.New("not a service")
	})
	g, dir := fetchRig(t, func(p *blackbox.Probe) { p.Port = f.port() })
	c, out, errs := g.do("sql-fetch-cert", "--json")
	ans := jsonAnswer(t, out+errs)
	if c == 0 || ans["ok"] != false || ans["reason"] != reasonFetchNotTrusted || ans["message"] != sqlReasonSentences[reasonFetchNotTrusted] {
		t.Fatalf("%d %v", c, ans)
	}
	if checked.Load() != 1 {
		t.Fatalf("checked %d times; want once (an impostor answered: the next address is not tried)", checked.Load())
	}
	if _, err := os.Stat(filepath.Join(dir, blackbox.FetchedCertName)); err == nil {
		t.Fatal("a certificate was saved from a program the check refused")
	}
	<-f.done
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.firstType != 0 || f.handshaken {
		t.Fatalf("the refused program was sent a PRELOGIN (type %x, handshaken %v); want nothing at all", f.firstType, f.handshaken)
	}
}

func TestFetchCertEndsWhenThePeerSendsNothing(t *testing.T) {
	// An idle limit, not a duration limit: the fake takes the PRELOGIN and then sends nothing, ever.
	cert, _ := testCert(t, time.Now().Add(time.Hour))
	f := startFakeTDS(t, "stall", cert)
	old := sqlFetchIdleGap
	sqlFetchIdleGap = 200 * time.Millisecond
	t.Cleanup(func() { sqlFetchIdleGap = old })
	g, dir := fetchRig(t, func(p *blackbox.Probe) { p.Port = f.port() })
	c, out, errs := g.do("sql-fetch-cert", "--json")
	ans := jsonAnswer(t, out+errs)
	if c == 0 || ans["reason"] != reasonFetchTimeout {
		t.Fatalf("%d %v; want %s", c, ans, reasonFetchTimeout)
	}
	if _, err := os.Stat(filepath.Join(dir, blackbox.FetchedCertName)); err == nil {
		t.Fatal("saved after a stalled fetch")
	}
	<-f.done
}

// deadlineConn records the deadlines idleConn sets.
type deadlineConn struct {
	net.Conn
	reads, writes []time.Time
}

func (d *deadlineConn) SetReadDeadline(t time.Time) error { d.reads = append(d.reads, t); return nil }
func (d *deadlineConn) SetWriteDeadline(t time.Time) error {
	d.writes = append(d.writes, t)
	return nil
}
func (d *deadlineConn) Read(p []byte) (int, error)  { return len(p), nil }
func (d *deadlineConn) Write(p []byte) (int, error) { return len(p), nil }

func TestIdleConnRestartsTheGapOnEveryReadAndWrite(t *testing.T) {
	d := &deadlineConn{}
	c := idleConn{Conn: d, gap: time.Hour}
	before := time.Now()
	for i := 0; i < 3; i++ {
		_, _ = c.Read(make([]byte, 1))
		_, _ = c.Write([]byte{1})
	}
	if len(d.reads) != 3 || len(d.writes) != 3 {
		t.Fatalf("deadlines set: %d reads, %d writes; want one before each", len(d.reads), len(d.writes))
	}
	for _, at := range append(d.reads, d.writes...) {
		if at.Before(before.Add(time.Hour)) {
			t.Fatalf("a deadline %v is not a fresh now+gap", at)
		}
	}
}

func TestFetchListenerCheckIsTheSharedOne(t *testing.T) {
	// The defaults, read before any test replaced them: the Redis and Mongo check, and a long idle gap.
	if reflect.ValueOf(defaultSQLFetchListenerCheck).Pointer() != reflect.ValueOf(bbredis.ConnTrustedSince).Pointer() {
		t.Fatal("sql-fetch-cert must use bbredis.ConnTrustedSince")
	}
	if defaultSQLFetchIdleGap < 30*time.Second {
		t.Fatal("the idle gap is a guard against a silent peer, not a duration limit: keep it long")
	}
}

var (
	defaultSQLFetchListenerCheck = sqlFetchListenerCheck
	defaultSQLFetchIdleGap       = sqlFetchIdleGap
)
