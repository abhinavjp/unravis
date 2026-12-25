package main

// sqlfetchcert.go: sql-fetch-cert (BL-811 part c).
//
// It reads the PUBLIC certificate the local SQL Server presents and saves it as
// server.der in the locked SQL data folder, so the owner can pin it with
// `config set probe.serverCertificate fetched`. The service then verifies the
// server against that one file; nothing else is trusted.
//
// What it does, and what it never does:
//   - It is local only (C12): it dials 127.0.0.1, then ::1, on the port or named
//     instance in the installed settings (default port 1433). There is no host,
//     path or port flag.
//   - It sends a TDS PRELOGIN packet and runs the TLS handshake inside TDS
//     packets, exactly as a SQL client does, then closes the TCP connection. No
//     LOGIN7 packet and no SQL is ever sent, no password is read, no setting is
//     changed, and no close_notify is written after the handshake.
//   - TLS verification is skipped ONLY to read the certificate: a self-signed
//     instance certificate cannot be verified before it is pinned. The bytes read
//     are public. The address is this machine's loopback and the program that
//     accepted the connection must be a Windows service or run under a service
//     account (see below), so a man in the middle needs a service account or
//     administrator rights on this PC. The owner can still
//     compare the printed SHA-256 with the one SQL Server shows before pinning.
//   - It writes one file, <SQL data folder>\server.der (any other folder is
//     refused: the folder comes from the admin-locked install record), through a
//     temporary file in that folder, and refuses to replace anything that is not
//     a regular file.
//   - Before the first byte (SWP-1129-3) it checks who accepted the connection:
//     the program on the port must run under a service account or be an active
//     Windows service (bbredis.ConnTrustedSince, the Redis and Mongo check). Any local
//     user can open the port while SQL Server is stopped; such a program is sent
//     nothing, and no certificate is read or saved.
//     For a named instance, a forged SQL Browser answer (UDP 1434) can only
//     name a port; the TCP connection to that port is then checked like any other.
//   - Limit load, not duration (owner rule): there is no overall timeout. A slow
//     server is waited for. The connect guard (sqlFetchDialGuard) bounds the
//     connect; after it, only a peer that sends nothing at all for
//     sqlFetchIdleGap ends the wait (every byte that arrives restarts the gap,
//     so it is an idle limit, not a duration limit).

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"

	"api-audit-explorer/internal/bbredis"
	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/sealedfile"
)

// Guards of the fetch. They are variables only so tests can shrink them.
var (
	// sqlFetchDialGuard is the connect (and SQL Browser answer) guard, the same 5 s as the service's connect.
	sqlFetchDialGuard = 5 * time.Second
	// sqlBrowserAddr is where a named instance's port is asked for: this PC, UDP 1434.
	sqlBrowserAddr = "127.0.0.1:1434"
	// sqlFetchIdleGap (SWP-1129-3) is the longest silence between two reads (or a write that cannot go out): a server that answers,
	// however slowly, is waited for; one that has stopped sending anything is not.
	sqlFetchIdleGap = time.Minute
	// sqlFetchListenerCheck is the listener-owner check (bbredis.ConnTrustedSince, bounded by the dial start). A variable so
	// tests run without Windows.
	sqlFetchListenerCheck = bbredis.ConnTrustedSince
)

const (
	tdsPreLogin   = 0x12 // packet type of PRELOGIN (and of the TLS handshake records that travel inside TDS packets)
	tdsEOM        = 0x01
	tdsHeaderLen  = 8
	tdsMaxPacket  = 4096
	tdsMaxPreResp = 8 << 10 // a PRELOGIN answer is a few dozen bytes; anything bigger is not one
	sqlDefaultTCP = 1433
)

// Fixed reasons of sql-fetch-cert; the sentences are the only text a failure carries.
const (
	reasonFetchConnect  = "fetch-connect"
	reasonFetchTimeout  = "fetch-timeout"
	reasonFetchTLS      = "fetch-tls"
	reasonFetchProtocol = "fetch-protocol"
	reasonFetchInstance = "fetch-instance"
	reasonFetchSave     = "fetch-save"
	// SWP-1129-3: the program on the port is not a Windows service or a program running under a service account.
	reasonFetchNotTrusted = "fetch-not-trusted"
)

func init() {
	sqlReasonSentences[reasonFetchConnect] = "The local SQL Server could not be reached. Check that the SQL Server service is running and that probe.port or probe.instance names the right one."
	sqlReasonSentences[reasonFetchTimeout] = "The local SQL Server stopped answering. Nothing was changed."
	sqlReasonSentences[reasonFetchTLS] = "The local SQL Server did not offer a certificate. Its encryption may be switched off."
	sqlReasonSentences[reasonFetchProtocol] = "The answer was not a SQL Server answer. Check probe.port."
	sqlReasonSentences[reasonFetchInstance] = "The SQL Server Browser did not give a port for that instance. Check probe.instance, or set probe.port."
	sqlReasonSentences[reasonFetchSave] = "The certificate could not be saved in the SQL data folder."
	sqlReasonSentences[reasonFetchNotTrusted] = "Unravis could not confirm that the program on the local SQL Server port is a Windows service or runs under a service account, so nothing was sent to it and no certificate was saved. Check that the SQL Server service is running and that probe.port or probe.instance names it."
}

// fetchErr carries only a fixed reason; the underlying error is dropped at this boundary (C10).
type fetchErr string

func (e fetchErr) Error() string { return string(e) }

// fetchReasonOf maps a network failure to a fixed reason: a guard that ran out is a timeout, anything else about reaching the server is
// a connect failure.
func fetchReasonOf(err error) string {
	var ne net.Error
	if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &ne) && ne.Timeout()) {
		return reasonFetchTimeout
	}
	return reasonFetchConnect
}

// tdsTLSConn carries the TLS handshake inside TDS packets, the way SQL Server expects it before login: each handshake write is one
// (or more) PRELOGIN-typed packets, each read strips one packet header.
type tdsTLSConn struct {
	raw     net.Conn
	pending []byte
	id      byte
}

func (c *tdsTLSConn) Write(p []byte) (int, error) {
	sent := 0
	for len(p) > 0 {
		n := len(p)
		if n > tdsMaxPacket-tdsHeaderLen {
			n = tdsMaxPacket - tdsHeaderLen
		}
		c.id++
		status := byte(0)
		if n == len(p) {
			status = tdsEOM
		}
		pkt := make([]byte, tdsHeaderLen, tdsHeaderLen+n)
		pkt[0], pkt[1] = tdsPreLogin, status
		binary.BigEndian.PutUint16(pkt[2:], uint16(tdsHeaderLen+n))
		pkt[6] = c.id
		pkt = append(pkt, p[:n]...)
		if _, err := c.raw.Write(pkt); err != nil {
			return sent, err
		}
		sent += n
		p = p[n:]
	}
	return sent, nil
}

func (c *tdsTLSConn) Read(p []byte) (int, error) {
	for len(c.pending) == 0 {
		payload, _, err := readTDSPacket(c.raw)
		if err != nil {
			return 0, err
		}
		c.pending = payload
	}
	n := copy(p, c.pending)
	c.pending = c.pending[n:]
	return n, nil
}

func (c *tdsTLSConn) Close() error                       { return c.raw.Close() }
func (c *tdsTLSConn) LocalAddr() net.Addr                { return c.raw.LocalAddr() }
func (c *tdsTLSConn) RemoteAddr() net.Addr               { return c.raw.RemoteAddr() }
func (c *tdsTLSConn) SetDeadline(t time.Time) error      { return c.raw.SetDeadline(t) }
func (c *tdsTLSConn) SetReadDeadline(t time.Time) error  { return c.raw.SetReadDeadline(t) }
func (c *tdsTLSConn) SetWriteDeadline(t time.Time) error { return c.raw.SetWriteDeadline(t) }

// readTDSPacket reads one TDS packet and returns its payload and status byte.
func readTDSPacket(r io.Reader) ([]byte, byte, error) {
	var h [tdsHeaderLen]byte
	if _, err := io.ReadFull(r, h[:]); err != nil {
		return nil, 0, err
	}
	n := int(binary.BigEndian.Uint16(h[2:]))
	if n < tdsHeaderLen || n > tdsMaxPreResp {
		return nil, 0, fetchErr(reasonFetchProtocol)
	}
	payload := make([]byte, n-tdsHeaderLen)
	if _, err := io.ReadFull(r, payload); err != nil {
		return nil, 0, err
	}
	return payload, h[1], nil
}

// preLoginRequest is a PRELOGIN packet that asks for an encrypted session: VERSION, ENCRYPTION (on), INSTOPT and MARS (off), the same
// four options a SQL client sends.
func preLoginRequest(instance string) []byte {
	inst := append([]byte(instance), 0)
	const tableLen = 4*5 + 1
	var table, data bytes.Buffer
	add := func(token byte, v []byte) {
		table.WriteByte(token)
		_ = binary.Write(&table, binary.BigEndian, uint16(tableLen+data.Len())) //nolint:gosec // a pre-login option table stays far below 65535 bytes
		_ = binary.Write(&table, binary.BigEndian, uint16(len(v)))              //nolint:gosec // an option value is a few bytes
		data.Write(v)
	}
	add(0x00, []byte{0, 0, 0, 0, 0, 0})
	add(0x01, []byte{0x01}) // ENCRYPT_ON
	add(0x02, inst)
	add(0x04, []byte{0})
	table.WriteByte(0xFF)
	payload := append(table.Bytes(), data.Bytes()...)
	pkt := make([]byte, tdsHeaderLen, tdsHeaderLen+len(payload))
	pkt[0], pkt[1] = tdsPreLogin, tdsEOM
	binary.BigEndian.PutUint16(pkt[2:], uint16(tdsHeaderLen+len(payload))) //nolint:gosec // the request is a few dozen bytes
	pkt[6] = 1
	return append(pkt, payload...)
}

// preLoginEncryption reads the PRELOGIN answer and returns the server's ENCRYPTION option.
func preLoginEncryption(r io.Reader) (byte, error) {
	var all []byte
	for {
		payload, status, err := readTDSPacket(r)
		if err != nil {
			return 0, err
		}
		all = append(all, payload...)
		if len(all) > tdsMaxPreResp {
			return 0, fetchErr(reasonFetchProtocol)
		}
		if status&tdsEOM != 0 {
			break
		}
	}
	for i := 0; i+5 <= len(all); i += 5 {
		token := all[i]
		if token == 0xFF {
			break
		}
		off := int(binary.BigEndian.Uint16(all[i+1:]))
		ln := int(binary.BigEndian.Uint16(all[i+3:]))
		if token == 0x01 {
			if ln != 1 || off >= len(all) {
				return 0, fetchErr(reasonFetchProtocol)
			}
			return all[off], nil
		}
	}
	return 0, fetchErr(reasonFetchProtocol)
}

// fetchServerCert dials addr, asks for an encrypted session, runs the handshake and returns the server's leaf certificate (DER). It
// sends nothing after the handshake and closes the TCP connection without a close alert. TLS verification is skipped here, and only here,
// because the certificate is what is being read.
func fetchServerCert(ctx context.Context, addr, instance string) ([]byte, error) {
	d := net.Dialer{Timeout: sqlFetchDialGuard}
	start := time.Now()
	raw, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, fetchErr(fetchReasonOf(err))
	}
	defer func() { _ = raw.Close() }() // the plain close: no TLS close alert is sent after the handshake
	// The owner of the server end of this very connection, before PRELOGIN (SWP-1129-3).
	_, ps, _ := net.SplitHostPort(addr)
	if port, perr := strconv.Atoi(ps); perr != nil || sqlFetchListenerCheck(raw, port, start) != nil {
		return nil, fetchErr(reasonFetchNotTrusted)
	}
	nc := idleConn{Conn: raw, gap: sqlFetchIdleGap}
	if _, err := nc.Write(preLoginRequest(instance)); err != nil {
		return nil, fetchErr(fetchReasonOf(err))
	}
	enc, err := preLoginEncryption(nc)
	if err != nil {
		var fe fetchErr
		if errors.As(err, &fe) {
			return nil, fe
		}
		if r := fetchReasonOf(err); r == reasonFetchTimeout {
			return nil, fetchErr(r)
		}
		return nil, fetchErr(reasonFetchProtocol)
	}
	if enc == 0x02 { // ENCRYPT_NOT_SUP: the server offers no TLS, so there is no certificate to read
		return nil, fetchErr(reasonFetchTLS)
	}
	//nolint:gosec // G402: verification is skipped only to read the PUBLIC certificate of this PC's own SQL Server; nothing is sent after the handshake.
	tc := tls.Client(&tdsTLSConn{raw: nc}, &tls.Config{InsecureSkipVerify: true, MinVersion: tls.VersionTLS10})
	if err := tc.HandshakeContext(ctx); err != nil {
		if r := fetchReasonOf(err); r == reasonFetchTimeout {
			return nil, fetchErr(r)
		}
		return nil, fetchErr(reasonFetchTLS)
	}
	certs := tc.ConnectionState().PeerCertificates
	if len(certs) == 0 || len(certs[0].Raw) == 0 {
		return nil, fetchErr(reasonFetchTLS)
	}
	return append([]byte(nil), certs[0].Raw...), nil
}

// idleConn sets a fresh deadline of now+gap before every read and every write, so a peer that sends nothing for gap ends the wait,
// while a slow one that keeps sending is waited for as long as it takes.
type idleConn struct {
	net.Conn
	gap time.Duration
}

func (c idleConn) Read(p []byte) (int, error) {
	if err := c.SetReadDeadline(time.Now().Add(c.gap)); err != nil {
		return 0, err
	}
	return c.Conn.Read(p)
}

func (c idleConn) Write(p []byte) (int, error) {
	if err := c.SetWriteDeadline(time.Now().Add(c.gap)); err != nil {
		return 0, err
	}
	return c.Conn.Write(p)
}

// browserPort asks the SQL Server Browser on this PC (UDP 1434) for the TCP port of a named instance. It is one datagram out and one
// back; the dial guard is the only wait limit.
func browserPort(ctx context.Context, instance string) (int, error) {
	d := net.Dialer{Timeout: sqlFetchDialGuard}
	c, err := d.DialContext(ctx, "udp", sqlBrowserAddr)
	if err != nil {
		return 0, fetchErr(reasonFetchInstance)
	}
	defer func() { _ = c.Close() }()
	_ = c.SetDeadline(time.Now().Add(sqlFetchDialGuard))
	if _, err := c.Write(append([]byte{0x04}, instance...)); err != nil {
		return 0, fetchErr(reasonFetchInstance)
	}
	buf := make([]byte, 4096)
	n, err := c.Read(buf)
	if err != nil || n < 3 || buf[0] != 0x05 {
		return 0, fetchErr(reasonFetchInstance)
	}
	fields := strings.Split(string(buf[3:n]), ";")
	named := false
	for i := 0; i+1 < len(fields); i++ {
		switch {
		case strings.EqualFold(fields[i], "InstanceName"):
			named = strings.EqualFold(fields[i+1], instance)
		case named && strings.EqualFold(fields[i], "tcp"):
			p, err := strconv.Atoi(fields[i+1])
			if err != nil || p < 1 || p > 65535 {
				return 0, fetchErr(reasonFetchInstance)
			}
			return p, nil
		}
	}
	return 0, fetchErr(reasonFetchInstance)
}

// fetchTargets are the loopback addresses to try, in order, for the installed probe settings.
func fetchTargets(ctx context.Context, p blackbox.Probe) ([]string, error) {
	port := p.Port
	if port == 0 && p.Instance != "" {
		bp, err := browserPort(ctx, p.Instance)
		if err != nil {
			return nil, err
		}
		port = bp
	}
	if port == 0 {
		port = sqlDefaultTCP
	}
	ps := strconv.Itoa(port)
	return []string{net.JoinHostPort("127.0.0.1", ps), net.JoinHostPort("::1", ps)}, nil
}

// fetchLocalCert tries each loopback address; a refused or unreachable one moves on to the next, anything the server did answer is final.
func fetchLocalCert(ctx context.Context, p blackbox.Probe) ([]byte, error) {
	addrs, err := fetchTargets(ctx, p)
	if err != nil {
		return nil, err
	}
	var last error
	for _, a := range addrs {
		der, err := fetchServerCert(ctx, a, p.Instance)
		if err == nil {
			return der, nil
		}
		last = err
		if fe, ok := err.(fetchErr); !ok || string(fe) != reasonFetchConnect { //nolint:errorlint // fetchErr is never wrapped
			break // the server answered (or timed out): another address would not change that
		}
	}
	return nil, last
}

// saveFetchedCert writes the DER into dir as server.der. It refuses anything that is not a regular file at that name, and replaces it
// through a temporary file in the same (locked) folder, so a reader sees the old or the new file and never a partial one.
func saveFetchedCert(dir string, der []byte) error {
	target := filepath.Join(dir, blackbox.FetchedCertName)
	if fi, err := os.Lstat(target); err == nil {
		if !fi.Mode().IsRegular() {
			return fetchErr(reasonFetchSave)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fetchErr(reasonFetchSave)
	}
	if err := sealedfile.WriteAtomic(target, blackbox.FetchedCertName+".*.tmp", der); err != nil {
		return fetchErr(reasonFetchSave)
	}
	return nil
}

// plainCertText drops control characters and caps the length of text taken from a certificate before it is printed.
func plainCertText(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
	if r := []rune(s); len(r) > 200 {
		s = string(r[:200])
	}
	return s
}

// runSQLFetchCert is sql-fetch-cert. The administrator check and the folder proof come first (sqlLoginDir), so a settings file an
// ordinary user handed in cannot point the write at another folder.
func runSQLFetchCert(a answer, d deps, configPath string) int {
	dir, err := d.sqlLoginDir(configPath)
	if err != nil {
		return a.failSQL(err)
	}
	if fi, serr := os.Stat(dir); serr != nil || !fi.IsDir() {
		return a.failLogin(reasonLoginNoSQL)
	}
	cfg, err := loadInstalledConfig(configPath)
	if err != nil {
		return a.failSQL(err)
	}
	der, err := fetchLocalCert(context.Background(), cfg.Probe)
	if err != nil {
		var fe fetchErr
		if errors.As(err, &fe) {
			return a.failLogin(string(fe))
		}
		return a.failLogin(reasonFetchConnect)
	}
	cert, perr := x509.ParseCertificate(der)
	if perr != nil || len(der) > blackbox.MaxFetchedCertBytes {
		return a.failLogin(reasonFetchTLS)
	}
	if err := saveFetchedCert(dir, der); err != nil {
		return a.failLogin(reasonFetchSave)
	}
	sum := sha256.Sum256(der)
	fp := hex.EncodeToString(sum[:])
	subject := plainCertText(cert.Subject.String())
	notAfter := cert.NotAfter.UTC().Format(time.RFC3339)
	now := time.Now
	if d.now != nil {
		now = d.now
	}
	expired := now().After(cert.NotAfter)
	text := fmt.Sprintf("Saved the public certificate of the local SQL Server as %s in the SQL data folder.\nSHA-256: %s\nSubject: %s\nExpires: %s",
		blackbox.FetchedCertName, fp, subject, notAfter)
	if expired {
		text += "\nThis certificate has already expired. The service still pins it by exact match, but SQL Server clients that check dates will refuse it."
	}
	text += "\nCheck the SHA-256 against your SQL Server, then pin it: unravis-blackbox config set probe.serverCertificate fetched"
	return a.ok(text, map[string]any{"saved": true, "file": blackbox.FetchedCertName, "sha256": fp, "subject": subject, "notAfter": notAfter, "expired": expired})
}
