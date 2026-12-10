package main

// mongopassword.go: set-mongo-credentials and clear-mongo-credentials.
//
// The only commands that touch the stored Mongo login (internal/bbmongo/credential.go). They run as an administrator,
// take the user and password from the console, from standard input as JSON or by hand-over (never from an argument, so they are
// not in a process list or a shell history), test the login against the Mongo on this PC before saving, seal it with the
// machine key into the locked <folder>\mongo folder, and never print, log or answer with any part of it: every failure
// is a fixed reason and a fixed sentence. The arguments carry only non-secret things: the address (without user or
// password), the authentication database, the accept flag, the hand-over id and the pipe.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"api-audit-explorer/internal/bbmongo"
	"api-audit-explorer/internal/blackbox"
)

const maxMongoCredentialInput = 5 << 10 // room for the JSON around a 256 byte password and a 128 byte user name
const maxMongoConsoleInput = 256

const maxDatabasesAnswer = 9999

// Fixed reasons of the Mongo credential commands (reasonLoginHandover is shared).
const (
	reasonMongoInvalid      = "mongo-credential-invalid"
	reasonMongoUserInvalid  = "mongo-user-invalid"
	reasonMongoAddress      = "mongo-address-invalid"
	reasonMongoNotLocal     = "mongo-address-not-local"
	reasonMongoUnreachable  = "mongo-unreachable"
	reasonMongoRefused      = "mongo-auth-refused"
	reasonMongoTooWide      = "mongo-role-too-wide"
	reasonMongoCannotRead   = "mongo-cannot-read"
	reasonMongoNoAuth       = "mongo-no-auth-needed"
	reasonMongoSave         = "mongo-credential-save"
	reasonMongoNotTrusted   = "mongo-not-trusted"
	reasonMongoTLSNeeded    = "mongo-tls-needed"
	reasonMongoTLSName      = "mongo-tls-name"
	reasonMongoTLSUntrusted = "mongo-tls-untrusted"
	reasonMongoTLSInvalid   = "mongo-tls-invalid"
	reasonMongoTLSRefused   = "mongo-tls-refused"
	reasonMongoCAFile       = "mongo-ca-file"
	reasonMongoCAKey        = "mongo-ca-key"
	reasonMongoTLSMode      = "mongo-tls-mode"
)

var mongoReasonSentences = map[string]string{
	reasonMongoInvalid:      "The Mongo user name or password is not valid. Use 1 to 128 characters for the user and 1 to 256 for the password, with no line break.",
	reasonMongoUserInvalid:  "The Mongo user name is not valid. Use 1 to 128 characters with no space or line break.",
	reasonMongoAddress:      "The Mongo address is not valid. Use host:port, without a user name or password.",
	reasonMongoNotLocal:     "This Mongo address is not on this machine. The Blackbox only logs in to a Mongo on the machine it runs on: use localhost, this machine's own name or its own IP address, and the port, for example localhost:27017. To record another server, install the Blackbox on that server. Nothing was saved.",
	reasonMongoUnreachable:  "Mongo did not answer at that address. Check that Mongo is running and the port is right. If Mongo listens only on this machine's own address (bindIp), type this machine's name or its own IP address instead of localhost. Nothing was saved.",
	reasonMongoRefused:      "Mongo did not accept that user name and password. Nothing was saved.",
	reasonMongoTooWide:      "That Mongo user may do more than read server figures. Use a monitoring-only user, or accept the wider rights on purpose. Nothing was saved.",
	reasonMongoCannotRead:   "That Mongo user may not run the commands the recorder needs (serverStatus). Nothing was saved.",
	reasonMongoNoAuth:       "This Mongo does not ask for a login. Nothing was saved and nothing was sent.",
	reasonMongoSave:         "The Mongo login could not be saved or removed.",
	reasonMongoNotTrusted:   "A program that is not an installed Mongo service is using the Mongo port, so the login was not sent to it. Nothing was saved.",
	reasonMongoTLSNeeded:    "Mongo closed the connection before it answered. This Mongo may require an encrypted connection (TLS). Set Encryption to On and try again. Nothing was saved.",
	reasonMongoTLSName:      "The certificate does not match the name you typed. Type the server name that is on its certificate (for example the server's own name, not localhost). Nothing was saved.",
	reasonMongoTLSUntrusted: "This machine does not trust the certificate's issuer. If your company uses its own certificate authority, give the CA file. Nothing was saved.",
	reasonMongoTLSInvalid:   "The certificate is expired or not valid yet.",
	reasonMongoTLSRefused:   "Mongo did not accept an encrypted connection. Set Encryption to Off if this Mongo does not use TLS. Nothing was saved.",
	reasonMongoCAFile:       "The CA file could not be read or is not a certificate. Nothing was saved.",
	reasonMongoCAKey:        "This file contains a private key. Use the CA file (ca.pem), never the server's key file. Nothing was saved.",
	reasonMongoTLSMode:      "The encryption setting is not valid. Use off, system, custom (with a CA file) or insecure. Nothing was saved.",
	reasonLoginHandover:     "The password was not handed over in time, or was already used. Type it again and press Save.",
}

func (a answer) failMongo(reason string) int {
	msg := mongoReasonSentences[reason]
	if a.asJSON {
		_ = json.NewEncoder(a.out).Encode(map[string]any{"ok": false, "reason": reason, "message": msg})
	} else {
		_, _ = fmt.Fprintln(a.err, msg)
	}
	return exitFail
}

var errMongoSaveFailed = errors.New("mongo credential save failed")

// mongoCheckFunc is the connect test (a seam on deps). The mechanism it returns is saved with the login so the
// recorder logs in the way that worked.
type mongoCheckFunc func(addr, user, pw, authDb string, accept bool, tl tlsChoice) (databases int, mech string, err error)

func realMongoCheck(addr, user, pw, authDb string, accept bool, tl tlsChoice) (int, string, error) {
	return mongoCheckTLS(dialMongo, addr, user, pw, authDb, accept, tl)
}

// mongoSource holds the non-secret arguments and the source flags for the login.
type mongoSource struct {
	CredStdin  bool
	HandoverID string
	Pipe       string
	Address    string
	AuthDB     string
	Accept     bool
	// TLSMode is --mongo-tls (off when empty); CAFile is --mongo-ca-file, only with custom.
	TLSMode string
	CAFile  string
	// AppPipe and Nonce: the login comes from the app's own one-time pipe (no key keeper on this PC). Never with the other sources.
	AppPipe string
	Nonce   string
	// ExplicitSource suppresses the console fallback when a source flag was given with an empty value.
	ExplicitSource bool
}

func (s mongoSource) valid() bool {
	if s.AppPipe != "" || s.Nonce != "" {
		return !s.CredStdin && s.HandoverID == "" && s.Pipe == "" && validAppPipe(s.AppPipe) && validNonce(s.Nonce)
	}
	if s.HandoverID == "" && s.Pipe == "" {
		return true
	}
	return !s.CredStdin && validHandover(s.HandoverID, s.Pipe)
}

// mongoLocalHost applies the shared rule: the password is only ever sent to a Mongo on this machine (localhost, a
// loopback or own address, or a name that resolves only to such addresses).
func mongoLocalHost(host string) bool { return bbmongo.ThisMachineHost(host) }

// mongoTarget validates the address argument and returns it parsed, or the fixed reason.
func mongoTarget(addr string) (host string, port int, reason string) {
	host, port, err := bbmongo.ParseAddress(addr)
	if err != nil {
		return "", 0, reasonMongoAddress
	}
	if !mongoLocalHost(host) {
		return "", 0, reasonMongoNotLocal
	}
	return host, port, ""
}

// lockedDir creates or re-locks the folder, administrator first (the check is the caller's). The folder is under the
// Blackbox folder of the INSTALLED settings.
func (d deps) lockedDir(dir string) error {
	fi, err := os.Lstat(dir)
	switch {
	case err == nil && fi.IsDir() && fi.Mode()&os.ModeSymlink == 0:
		// Already there: write its locked permissions again, so a folder somebody loosened is closed before use.
		if d.mgr.Env.SecureDir(dir, false) != nil {
			return errMongoSaveFailed
		}
	case err == nil:
		return errMongoSaveFailed // a file or a link where the folder should be
	case errors.Is(err, os.ErrNotExist):
		if sc, ok := d.mgr.Env.(blackbox.SecureCreator); ok {
			return mongoSaveErr(sc.CreateSecureDir(dir, false))
		}
		if os.Mkdir(dir, 0o700) != nil {
			return errMongoSaveFailed
		}
		return mongoSaveErr(d.mgr.Env.SecureDir(dir, false))
	default:
		return errMongoSaveFailed
	}
	return nil
}

func mongoSaveErr(err error) error {
	if err != nil {
		return errMongoSaveFailed
	}
	return nil
}

func (d deps) mongoCredentialDir(cfg blackbox.Config) (string, error) {
	if !d.mgr.Env.IsAdmin() {
		return "", blackbox.ErrNotAdmin
	}
	dir := blackbox.MongoDataDir(cfg.Folder)
	if err := d.lockedDir(dir); err != nil {
		return "", err
	}
	return dir, nil
}

// runMongoCredentials handles set-mongo-credentials and clear-mongo-credentials.
func runMongoCredentials(cmd, configPath string, d deps, ans answer, src mongoSource) int {
	cfg, err := loadInstalledConfig(configPath)
	if err != nil {
		return ans.fail(err)
	}
	dir, err := d.mongoCredentialDir(cfg)
	if err != nil {
		if errors.Is(err, blackbox.ErrNotAdmin) {
			return ans.fail(err)
		}
		return ans.failMongo(reasonMongoSave)
	}
	if cmd == "clear-mongo-credentials" {
		if err := bbmongo.RemoveCredential(dir); err != nil {
			return ans.failMongo(reasonMongoSave)
		}
		return ans.ok("The saved Mongo login was removed.", map[string]any{"removed": true})
	}
	return d.setMongoCredentials(dir, ans, src)
}

func (d deps) setMongoCredentials(dir string, ans answer, src mongoSource) int {
	host, port, reason := mongoTarget(src.Address)
	if reason != "" {
		return ans.failMongo(reason)
	}
	authDB := src.AuthDB
	if authDB == "" {
		authDB = bbmongo.DefaultAuthDB
	}
	if !bbmongo.ValidAuthDB(authDB) {
		return ans.failMongo(reasonMongoInvalid)
	}
	tl, reason := mongoTLSChoice(src)
	if reason != "" {
		return ans.failMongo(reason)
	}
	user, pw, reason := d.readMongoSecret(src)
	if reason != "" {
		return ans.failMongo(reason)
	}
	check := d.mongoCheck
	if check == nil {
		check = realMongoCheck
	}
	n, mech, err := check(mongoAddrText(host, port), user, pw, authDB, src.Accept, tl)
	if err != nil {
		return ans.failMongo(mongoCheckReason(err))
	}
	prot, err := d.loginSealer()
	if err != nil {
		return ans.failMongo(reasonMongoSave)
	}
	cred := bbmongo.Credential{User: user, Password: pw, Host: host, Port: port, AuthDB: authDB, Mech: mech, AcceptWide: src.Accept, TLS: tl.Mode != "", TLSMode: tl.Mode, CACert: tl.CA}
	if err := bbmongo.SaveCredential(dir, cred, prot); err != nil {
		return ans.failMongo(reasonMongoSave)
	}
	fields := map[string]any{"saved": true}
	if n >= 0 {
		fields["databases"] = min(n, maxDatabasesAnswer)
	}
	return ans.ok("The Mongo login was saved, sealed for this machine. The Blackbox uses it at its next sample.", fields)
}

// mongoAddrText is host:port with brackets around an IPv6 host, the form ParseAddress reads back.
func mongoAddrText(host string, port int) string {
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	return fmt.Sprintf("%s:%d", host, port)
}

// mongoTLSChoice reads --mongo-tls and --mongo-ca-file. The default (off) is the stored form of "no TLS": an empty mode, so a login saved
// without these flags is the same file as before. The CA file is read here, by the administrator's process; its text is checked as
// certificates (no private key) and kept only inside the sealed credential.
func mongoTLSChoice(src mongoSource) (tlsChoice, string) {
	mode := src.TLSMode
	switch {
	case !bbmongo.ValidTLSMode(mode):
		return tlsChoice{}, reasonMongoTLSMode
	case mode != bbmongo.TLSModeCustom && src.CAFile != "":
		return tlsChoice{}, reasonMongoTLSMode
	case mode == bbmongo.TLSModeOff:
		mode = ""
	}
	if mode != bbmongo.TLSModeCustom {
		return tlsChoice{Mode: mode}, ""
	}
	pemText, why := readCAFile(src.CAFile)
	if why != "" {
		return tlsChoice{}, why
	}
	return tlsChoice{Mode: mode, CA: pemText}, ""
}

// readCAFile reads a CA certificate file: an absolute path, a regular file of at most bbmongo.MaxCACertBytes, certificate text only.
func readCAFile(path string) (string, string) {
	if len(path) > 260 || !filepath.IsAbs(path) || (runtime.GOOS == "windows" && !blackbox.MongoCAPathOK(path)) { // a local drive path only: never a share or a device
		return "", reasonMongoCAFile
	}
	f, err := os.Open(path) //nolint:gosec // an administrator names the file on purpose
	if err != nil {
		return "", reasonMongoCAFile
	}
	defer func() { _ = f.Close() }()
	if fi, err := f.Stat(); err != nil || !fi.Mode().IsRegular() {
		return "", reasonMongoCAFile
	}
	raw, err := io.ReadAll(io.LimitReader(f, bbmongo.MaxCACertBytes+1))
	if err != nil {
		return "", reasonMongoCAFile
	}
	if bbmongo.CAHasPrivateKey(string(raw)) {
		return "", reasonMongoCAKey // the key text is dropped here and never stored or shown
	}
	pemText, ok := bbmongo.NormalizeCAPEM(string(raw)) // certificates only, re-encoded: nothing else from the file is kept
	if !ok {
		return "", reasonMongoCAFile
	}
	return pemText, ""
}

func mongoCheckReason(err error) string {
	switch {
	case errors.Is(err, errMongoTLSNeeded):
		return reasonMongoTLSNeeded
	case errors.Is(err, errMongoTLSName):
		return reasonMongoTLSName
	case errors.Is(err, errMongoTLSUntrusted):
		return reasonMongoTLSUntrusted
	case errors.Is(err, errMongoTLSInvalid):
		return reasonMongoTLSInvalid
	case errors.Is(err, errMongoTLSRefused):
		return reasonMongoTLSRefused
	case errors.Is(err, bbmongo.ErrAddress):
		return reasonMongoAddress
	case errors.Is(err, errMongoInvalid):
		return reasonMongoInvalid
	case errors.Is(err, errMongoNotTrusted):
		return reasonMongoNotTrusted
	case errors.Is(err, errMongoRefused):
		return reasonMongoRefused
	case errors.Is(err, errMongoTooWide):
		return reasonMongoTooWide
	case errors.Is(err, errMongoCannotRead):
		return reasonMongoCannotRead
	}
	return reasonMongoUnreachable
}

// readMongoSecret returns the user and password, or the fixed reason it could not. Nothing is read or sent when the
// flags name more than one source. With a hand-over, standard input is not read at all.
func (d deps) readMongoSecret(src mongoSource) (user, pw, reason string) {
	if !src.valid() {
		return "", "", reasonMongoInvalid
	}
	if src.AppPipe != "" {
		return d.mongoSecretFromApp(src)
	}
	if src.HandoverID != "" {
		return d.mongoSecretFromKeeper(src)
	}
	if !src.CredStdin {
		if !src.ExplicitSource && d.stdin == nil && stdinIsConsole() {
			return mongoCredentialFromConsole()
		}
		return "", "", reasonMongoInvalid
	}
	in := d.stdin
	if in == nil {
		in = os.Stdin
	}
	raw, err := io.ReadAll(io.LimitReader(in, maxMongoCredentialInput+1))
	defer wipe(raw)
	if err != nil || len(raw) > maxMongoCredentialInput {
		return "", "", reasonMongoInvalid
	}
	return parseMongoCredential(raw, false)
}

func mongoCredentialFromConsole() (user, pw, reason string) {
	rawUser, err := promptLine("Mongo user: ", maxMongoConsoleInput)
	defer wipe(rawUser)
	if err != nil {
		return "", "", reasonMongoInvalid
	}
	rawPassword, err := promptSecret("Mongo password: ", maxMongoConsoleInput)
	defer wipe(rawPassword)
	if err != nil {
		return "", "", reasonMongoInvalid
	}
	return validateMongoCredential(string(rawUser), string(rawPassword), false)
}

// mongoSecretFromApp takes the login from the app's one-time pipe. Every way it can fail is the one fixed reason.
func (d deps) mongoSecretFromApp(src mongoSource) (user, pw, reason string) {
	fetch := d.appHandover
	if fetch == nil {
		fetch = fetchAppPipe
	}
	doc, err := fetch(context.Background(), src.AppPipe, src.Nonce, "mongo")
	defer wipe(doc)
	if err != nil {
		return "", "", reasonLoginHandover
	}
	return parseMongoCredential(doc, true)
}

func (d deps) mongoSecretFromKeeper(src mongoSource) (user, pw, reason string) {
	fetch := d.secretHandover
	if fetch == nil {
		fetch = fetchSecretHandover
	}
	doc, err := fetch(context.Background(), src.HandoverID, src.Pipe)
	defer wipe(doc)
	if err != nil {
		return "", "", reasonLoginHandover
	}
	return parseMongoCredential(doc, true)
}

// parseMongoCredential reads the JSON document. From the keeper it is {"v":1,"kind":"mongo","user","password"}; from
// standard input it is {"user","password"}. A bad user name from standard input has its own reason.
func parseMongoCredential(raw []byte, fromKeeper bool) (user, pw, reason string) {
	var doc struct {
		V        int    `json:"v"`
		Kind     string `json:"kind"`
		User     string `json:"user"`
		Password string `json:"password"`
	}
	if json.Unmarshal(raw, &doc) != nil || fromKeeper && (doc.V != 1 || doc.Kind != "mongo") {
		return "", "", reasonMongoInvalid
	}
	return validateMongoCredential(doc.User, doc.Password, fromKeeper)
}

func validateMongoCredential(user, pw string, fromKeeper bool) (string, string, string) {
	if !bbmongo.ValidPassword(pw) {
		return "", "", reasonMongoInvalid
	}
	if !bbmongo.ValidUser(user) {
		if fromKeeper {
			return "", "", reasonMongoInvalid
		}
		return "", "", reasonMongoUserInvalid
	}
	return user, pw, ""
}
