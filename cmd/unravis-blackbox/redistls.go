package main

// redistls.go: BL-1040 part 3, TLS for the Redis path. set-redis-tls (and --clear) and the three flags --redis-tls, --redis-ca-file and
// --redis-server-name that set-redis-password accepts too.
//
// The setting is kept sealed in the locked redis folder (internal/bbredis/tls.go, tls.sealed), next to the password. For this machine the dial is
// 127.0.0.1 (bbredis.Dial and DialTLS take no host): the server name is only the name the certificate is checked against. A Redis on
// another server keeps its encryption inside its sealed password (redispassword.go). Nothing
// about the CA file or the certificate is printed: every failure is a fixed reason and a fixed sentence.

import (
	"errors"
	"io"
	"path/filepath"
	"runtime"
	"time"

	"api-audit-explorer/internal/bbmongo"
	"api-audit-explorer/internal/bbredis"
	"api-audit-explorer/internal/blackbox"
)

// redisTLSFlags are --redis-tls, --redis-ca-file and --redis-server-name as typed.
type redisTLSFlags struct {
	Mode       string // --redis-tls; "" when it was not given (the flag's default, off, is only what the help says)
	CAFile     string // --redis-ca-file
	ServerName string // --redis-server-name
	// --redis-address, --accept-remote and --no-password (set-redis-password, BL-1196).
	Address      string
	AcceptRemote bool
	NoPassword   bool
}

var (
	errRedisTLSNeeded    = errors.New("redis may require tls")
	errRedisTLSName      = errors.New("redis certificate name does not match")
	errRedisTLSUntrusted = errors.New("redis certificate issuer not trusted")
	errRedisTLSInvalid   = errors.New("redis certificate expired or not yet valid")
	errRedisTLSRefused   = errors.New("redis did not accept tls")
)

// redisTLSChoice reads the three flags into a setting. The CA file is read here, by the administrator's process; its text is checked as
// certificates (no private key) and kept only inside the sealed file. A reason is returned, with nothing read, for a mode that is not
// one, a CA file without custom, a missing server name with system or custom, or a server name that is not a name.
func redisTLSChoice(f redisTLSFlags) (bbredis.TLSSettings, string) {
	mode := f.Mode
	switch {
	case mode == "":
		mode = bbredis.TLSModeOff
	case !bbredis.ValidTLSMode(mode):
		return bbredis.TLSSettings{}, reasonRedisTLSMode
	}
	if mode == bbredis.TLSModeOff {
		if f.CAFile != "" || f.ServerName != "" {
			return bbredis.TLSSettings{}, reasonRedisTLSMode // a name or a CA file with Encryption off would be ignored: say so
		}
		return bbredis.TLSSettings{}, ""
	}
	if mode != bbredis.TLSModeCustom && f.CAFile != "" {
		return bbredis.TLSSettings{}, reasonRedisTLSMode
	}
	if (mode == bbredis.TLSModeSystem || mode == bbredis.TLSModeCustom) && !bbredis.ValidServerName(f.ServerName) {
		return bbredis.TLSSettings{}, reasonRedisTLSMode
	}
	if f.ServerName != "" && !bbredis.ValidServerName(f.ServerName) {
		return bbredis.TLSSettings{}, reasonRedisTLSMode
	}
	t := bbredis.TLSSettings{Mode: mode, ServerName: f.ServerName}
	if mode == bbredis.TLSModeCustom {
		pemText, why := readRedisCAFile(f.CAFile)
		if why != "" {
			return bbredis.TLSSettings{}, why
		}
		t.CACert = pemText
	}
	return t, ""
}

// readRedisCAFile reads a CA certificate file: an absolute path, a regular file of at most bbredis.MaxCACertBytes, certificate text only.
// (The same rule as readCAFile for Mongo, with the Redis reasons.)
func readRedisCAFile(path string) (string, string) {
	if len(path) > 260 || !filepath.IsAbs(path) || (runtime.GOOS == "windows" && !blackbox.MongoCAPathOK(path)) { // a local drive path only: never a share or a device
		return "", reasonRedisCAFile
	}
	f, err := blackbox.OpenCAFile(path) // on Windows: a file on a local disk only, never a device, a network drive or a link (SWP-1213-5)
	if err != nil {
		return "", reasonRedisCAFile
	}
	defer func() { _ = f.Close() }()
	if fi, err := f.Stat(); err != nil || !fi.Mode().IsRegular() {
		return "", reasonRedisCAFile
	}
	raw, err := io.ReadAll(io.LimitReader(f, bbredis.MaxCACertBytes+1))
	if err != nil {
		return "", reasonRedisCAFile
	}
	if bbredis.CAHasPrivateKey(string(raw)) {
		return "", reasonRedisCAKey // the key text is dropped here and never stored or shown
	}
	pemText, ok := bbmongo.NormalizeCAPEM(string(raw)) // certificates only, re-encoded: nothing else from the file is kept
	if !ok || !bbredis.ValidCAPEM(pemText) {
		return "", reasonRedisCAFile
	}
	return pemText, ""
}

// redisDialFor opens the connection of a check: plain as before, or with TLS (listener-owner check, then the handshake that checks the
// certificate) when the setting asks for it. Nothing secret is sent by either.
func redisDialFor(port int, t bbredis.TLSSettings) (*bbredis.Client, error) {
	if !t.Enabled() {
		return bbredis.Dial(port, 3*time.Second)
	}
	return bbredis.DialTLS(port, 3*time.Second, t)
}

// mapRedisDialErr turns a failed dial into the fixed error of its stage.
func mapRedisDialErr(err error) error {
	switch {
	case errors.Is(err, bbredis.ErrUntrustedListener):
		return errRedisNotTrusted
	case errors.Is(err, bbredis.ErrTLSName):
		return errRedisTLSName
	case errors.Is(err, bbredis.ErrTLSUntrusted):
		return errRedisTLSUntrusted
	case errors.Is(err, bbredis.ErrTLSInvalid):
		return errRedisTLSInvalid
	case errors.Is(err, bbredis.ErrTLSRefused):
		return errRedisTLSRefused
	}
	return errRedisUnreachable
}

// redisProbeTLS is the optional test of set-redis-tls: connect with the setting and send one PING. No password is ever sent. A server
// that answers PONG, or asks for a password (NOAUTH), has accepted the connection, which is all this tests.
func redisProbeTLS(port int, t bbredis.TLSSettings) error {
	c, err := redisDialFor(port, t)
	if err != nil {
		return mapRedisDialErr(err)
	}
	defer func() { _ = c.Close() }()
	_, perr := c.Do("PING")
	switch {
	case perr == nil || bbredis.IsNoAuth(perr) || bbredis.IsNoPerm(perr):
		return nil
	case !t.Enabled() && bbredis.IsClosed(perr):
		return errRedisTLSNeeded
	}
	return errRedisUnreachable
}

// redisTLSReason is the fixed reason of a failed check (the stages of TLS first, then redisCheckReason's).
func redisTLSReason(err error) string {
	switch {
	case errors.Is(err, errRedisTLSNeeded):
		return reasonRedisTLSNeeded
	case errors.Is(err, errRedisTLSName):
		return reasonRedisTLSName
	case errors.Is(err, errRedisTLSUntrusted):
		return reasonRedisTLSUntrusted
	case errors.Is(err, errRedisTLSInvalid):
		return reasonRedisTLSInvalid
	case errors.Is(err, errRedisTLSRefused):
		return reasonRedisTLSRefused
	}
	return redisCheckReason(err)
}

// savedRedisTLS reads the saved setting for a check that was given none: the setting that is saved is the setting that is used (the
// recorder does the same). A file that cannot be read fails closed, so a password is never tested or sent in plain text because of it.
func (d deps) savedRedisTLS(dir string) (bbredis.TLSSettings, bool) {
	if !bbredis.HasTLS(dir) {
		return bbredis.TLSSettings{}, true
	}
	prot, err := d.loginSealer()
	if err != nil {
		return bbredis.TLSSettings{}, false
	}
	t, _, err := bbredis.LoadTLS(dir, prot)
	return t, err == nil
}

// savedRedisRemote says whether the saved password is for a Redis on another server, whose encryption is part of it.
func (d deps) savedRedisRemote(dir string) bool {
	if !bbredis.HasPassword(dir) {
		return false
	}
	prot, err := d.loginSealer()
	if err != nil {
		return false
	}
	s, _, err := bbredis.LoadSaved(dir, prot)
	return err == nil && s.Remote != nil
}

// runRedisTLS handles set-redis-tls (with --clear or --redis-tls off removing the setting).
func runRedisTLS(configPath string, d deps, ans answer, f redisTLSFlags, remove, skipTest bool) int {
	cfg, err := loadInstalledConfig(configPath)
	if err != nil {
		return ans.fail(err)
	}
	dir, err := d.redisPasswordDir(cfg)
	if err != nil {
		if errors.Is(err, blackbox.ErrNotAdmin) {
			return ans.fail(err)
		}
		return ans.failRedis(reasonRedisTLSSave)
	}
	if remove {
		if (f.Mode != "" && f.Mode != bbredis.TLSModeOff) || f.CAFile != "" || f.ServerName != "" {
			return ans.failRedis(reasonRedisTLSMode) // --clear takes no setting
		}
		if bbredis.RemoveTLS(dir) != nil {
			return ans.failRedis(reasonRedisTLSSave)
		}
		return ans.ok("The saved Redis encryption setting was removed. The Blackbox connects to Redis without TLS.", map[string]any{"removed": true})
	}
	if d.savedRedisRemote(dir) {
		return ans.failRedis(reasonRedisTLSRemote)
	}
	if f.Mode == "" {
		return ans.failRedis(reasonRedisTLSMode) // set-redis-tls needs --redis-tls (or --clear): it never guesses
	}
	t, reason := redisTLSChoice(f)
	if reason != "" {
		return ans.failRedis(reason)
	}
	if !skipTest {
		probe := d.redisProbe
		if probe == nil {
			probe = redisProbeTLS
		}
		if err := probe(cfg.RedisPort(), t); err != nil {
			return ans.failRedis(redisTLSReason(err))
		}
	}
	if !t.Enabled() { // off: the same as no setting
		if bbredis.RemoveTLS(dir) != nil {
			return ans.failRedis(reasonRedisTLSSave)
		}
		return ans.ok("Redis encryption is Off. The Blackbox connects to Redis without TLS.", map[string]any{"saved": true, "tlsMode": bbredis.TLSModeOff})
	}
	prot, err := d.loginSealer()
	if err != nil {
		return ans.failRedis(reasonRedisTLSSave)
	}
	if bbredis.SaveTLS(dir, t, prot) != nil {
		return ans.failRedis(reasonRedisTLSSave)
	}
	return ans.ok("The Redis encryption setting was saved, sealed for this machine. The Blackbox uses it at its next sample.", map[string]any{"saved": true, "tlsMode": t.Mode})
}
