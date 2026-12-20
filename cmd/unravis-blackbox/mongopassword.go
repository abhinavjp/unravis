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

	"api-audit-explorer/internal/bbmongo"
	"api-audit-explorer/internal/blackbox"
)

const maxMongoCredentialInput = 5 << 10 // room for the JSON around a 256 byte password and a 128 byte user name
const maxMongoConsoleInput = 256

const maxDatabasesAnswer = 9999

// Fixed reasons of the Mongo credential commands (reasonLoginHandover is shared).
const (
	reasonMongoInvalid          = "mongo-credential-invalid"
	reasonMongoUserInvalid      = "mongo-user-invalid"
	reasonMongoAddress          = "mongo-address-invalid"
	reasonMongoNotLocal         = "mongo-address-not-local"
	reasonMongoUnreachable      = "mongo-unreachable"
	reasonMongoRefused          = "mongo-auth-refused"
	reasonMongoTooWide          = "mongo-role-too-wide"
	reasonMongoCannotRead       = "mongo-cannot-read"
	reasonMongoNoAuth           = "mongo-no-auth-needed"
	reasonMongoSave             = "mongo-credential-save"
	reasonMongoNotTrusted       = "mongo-not-trusted"
	reasonMongoTLSNeeded        = "mongo-tls-needed"
	reasonMongoTLSName          = "mongo-tls-name"
	reasonMongoTLSUntrusted     = "mongo-tls-untrusted"
	reasonMongoTLSInvalid       = "mongo-tls-invalid"
	reasonMongoTLSRefused       = "mongo-tls-refused"
	reasonMongoCAFile           = "mongo-ca-file"
	reasonMongoCAKey            = "mongo-ca-key"
	reasonMongoTLSMode          = "mongo-tls-mode"
	reasonMongoHandoverMismatch = "mongo-handover-mismatch"
	reasonMongoRemoteEncryption = "mongo-remote-encryption-needed"
)

// mongoUnknownReasonSentence is the one answer for a reason this build has no sentence for: it still says what to do.
const mongoUnknownReasonSentence = "The Mongo command could not be completed. Run it again in an administrator PowerShell; if it fails again, run unravis-blackbox status and check that MongoDB is running."

func (a answer) failMongo(reason string) int {
	return a.failMongoWarned(reason, "")
}

// failMongoWarned is failMongo that also carries the wide-rights warning when the check had computed one before it failed:
// the failure keeps its own sentence and the warning rides beside it (JSON "warnings", or a "Warning:" line on stderr).
func (a answer) failMongoWarned(reason, warning string) int {
	msg, ok := mongoReasonSentences[reason]
	if !ok || msg == "" {
		msg = mongoUnknownReasonSentence
	}
	if warning == "" {
		return a.failMongoWithWords(reason, msg)
	}
	if a.asJSON {
		_ = json.NewEncoder(a.out).Encode(map[string]any{"ok": false, "reason": reason, "message": msg,
			"warnings": blackbox.CapSetupWarningsDefault([]blackbox.SetupWarning{{Code: "wide-rights", Text: warning}}), "wideWarned": true})
	} else {
		_, _ = fmt.Fprintln(a.err, msg)
		_, _ = fmt.Fprintln(a.err, "Warning:")
		_, _ = fmt.Fprintln(a.err, warning)
	}
	return exitFail
}

func (a answer) failMongoWithWords(reason, msg string) int {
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
type mongoCheckFunc func(bbmongo.Credential) (databases int, mech string, warning string, err error)

func realMongoCheck(cred bbmongo.Credential) (int, string, string, error) {
	return mongoCheckTLS(dialMongo, cred)
}

// mongoSource holds the non-secret arguments and the source flags for the login.
type mongoSource struct {
	CredStdin    bool
	HandoverID   string
	Pipe         string
	Address      string
	AuthDB       string
	Accept       bool
	AcceptRemote bool
	TestOnly     bool
	// TLSMode is --mongo-tls (off when empty); CAFile is --mongo-ca-file, only with custom.
	TLSMode     string
	CAFile      string
	ExplicitOff bool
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
	if cmd == "set-mongo-credentials" && src.TestOnly {
		if !d.mgr.Env.IsAdmin() {
			return ans.fail(blackbox.ErrNotAdmin)
		}
		return d.setMongoCredentials("", ans, src)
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
	host, port, err := bbmongo.ParseAddress(src.Address)
	if err != nil {
		return ans.failMongo(reasonMongoAddress)
	}
	if !src.valid() {
		return ans.failMongo(reasonMongoInvalid)
	}
	var user, pw, reason string
	if src.HandoverID != "" {
		// Check the ticket's endpoint and settings before resolving the host or opening the CA file.
		user, pw, reason = d.mongoSecretFromKeeper(src)
		if reason != "" {
			return ans.failMongo(reason)
		}
	}
	if !bbmongo.ValidTLSMode(src.TLSMode) || (src.TLSMode != bbmongo.TLSModeCustom && src.CAFile != "") {
		return ans.failMongo(reasonMongoTLSMode)
	}
	addr := bbmongo.Address(host, port)
	local, ip, targetErr := bbmongo.EndpointForSetup(context.Background(), host)
	if errors.Is(targetErr, bbmongo.ErrAddressNotLocal) {
		return ans.failMongo(mongoCheckReason(targetErr))
	}
	if !local {
		if !src.AcceptRemote {
			words := bbmongo.RemoteWarning + " " + bbmongo.RemoteEncryptionWarning(src.TLSMode) + " Nothing was saved."
			return ans.failMongoWithWords(reasonMongoNotLocal, words)
		}
		if (src.TLSMode == "" || src.TLSMode == bbmongo.TLSModeOff) && !src.ExplicitOff {
			return ans.failMongo(reasonMongoRemoteEncryption)
		}
		if targetErr != nil {
			return ans.failMongo(mongoCheckReason(targetErr))
		}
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
	if !local {
		_, _ = fmt.Fprintln(ans.err, bbmongo.RemoteWarning, bbmongo.RemoteEncryptionWarning(tl.Mode))
	}
	if src.HandoverID == "" {
		user, pw, reason = d.readMongoSecret(src)
		if reason != "" {
			return ans.failMongo(reason)
		}
	}
	cred := bbmongo.Credential{User: user, Password: pw, Host: host, Port: port, AuthDB: authDB, AcceptWide: src.Accept,
		TLS: tl.Mode != "", TLSMode: tl.Mode, CACert: tl.CA}
	if !local {
		cred.AcceptedRemote = addr
		if bbmongo.RemoteNeedsIP(cred.EffectiveTLSMode()) {
			cred.AcceptedRemoteIP = ip
		}
	}
	check := d.mongoCheck
	if check == nil {
		check = realMongoCheck
	}
	n, mech, warning, err := check(cred)
	if err != nil {
		return ans.failMongoWarned(mongoCheckReason(err), warning)
	}
	fields := map[string]any{}
	if warning != "" {
		fields["warnings"] = []blackbox.SetupWarning{{Code: "wide-rights", Text: warning}}
		fields["wideWarned"] = true
	}
	if n >= 0 {
		fields["databases"] = min(n, maxDatabasesAnswer)
	}
	if src.TestOnly {
		return ans.ok("The Mongo login passed the test. Nothing was saved.", fields)
	}
	prot, err := d.loginSealer()
	if err != nil {
		return ans.failMongo(reasonMongoSave)
	}
	cred.Mech = mech
	if err := bbmongo.SaveCredential(dir, cred, prot); err != nil {
		return ans.failMongo(reasonMongoSave)
	}
	fields["saved"] = true
	if cred.RemotePin() != "" {
		fields["remotePinSaved"] = true
		recorded := d.mgr.AuditMongoRemoteAcceptance(addr, cred.EffectiveTLSMode()) == nil
		fields["remoteAuditRecorded"] = recorded
		if !recorded {
			_, _ = fmt.Fprintln(ans.err, blackbox.MongoRemoteAuditWarning)
		}
	}
	return ans.ok("The Mongo login was saved, sealed for this machine. The Blackbox uses it at its next sample.", fields)
}

// mongoTLSChoice reads --mongo-tls and --mongo-ca-file. The default (off) is the stored form of "no TLS": an empty mode, so a login saved
// without these flags is the same file as before. The CA file is read here, by the administrator's process; its text is checked as
// certificates (no private key) and kept only inside the sealed credential.
func mongoTLSChoice(src mongoSource) (tlsChoice, string) {
	mode := src.TLSMode
	if mode == bbmongo.TLSModeOff {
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
	f, err := blackbox.OpenCAFile(path) // on Windows: a file on a local disk only, never a device, a network drive or a link (SWP-1213-5)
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
	case errors.Is(err, bbmongo.ErrAddressNotLocal):
		return reasonMongoNotLocal
	case errors.Is(err, errMongoInvalid):
		return reasonMongoInvalid
	case errors.Is(err, errMongoNotTrusted):
		return reasonMongoNotTrusted
	case errors.Is(err, errMongoRefused):
		return reasonMongoRefused
	case errors.Is(err, errMongoCannotRead):
		return reasonMongoCannotRead
	}
	return reasonMongoUnreachable
}

// readMongoSecret reads from the private app pipe, standard input or the console after validating the source flags.
func (d deps) readMongoSecret(src mongoSource) (user, pw, reason string) {
	if src.AppPipe != "" {
		return d.mongoSecretFromApp(src)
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
	var bound mongoCredentialDoc
	if json.Unmarshal(doc, &bound) != nil || bound.V != bbmongo.HandoverDocVersion || bound.Kind != "mongo" ||
		bound.Address != src.Address || !bbmongo.ValidPinnedAddress(bound.Address) ||
		bound.TLSMode == nil || bound.CAFile == nil || bound.AuthSource == nil ||
		*bound.CAFile != src.CAFile || *bound.AuthSource != src.AuthDB {
		return "", "", reasonMongoHandoverMismatch
	}
	// Omitted TLS flags and explicit Off use the same encryption mode. Remote Off still requires the explicit flag.
	ticketTLS := bbmongo.Credential{TLSMode: *bound.TLSMode}
	requestedTLS := bbmongo.Credential{TLSMode: src.TLSMode}
	if ticketTLS.EffectiveTLSMode() != requestedTLS.EffectiveTLSMode() {
		return "", "", reasonMongoHandoverMismatch
	}
	return validateMongoCredential(bound.User, bound.Password, true)
}

type mongoCredentialDoc struct {
	V          int     `json:"v"`
	Kind       string  `json:"kind"`
	User       string  `json:"user"`
	Password   string  `json:"password"`
	Address    string  `json:"address"`
	TLSMode    *string `json:"tlsMode,omitempty"`
	CAFile     *string `json:"caFile,omitempty"`
	AuthSource *string `json:"authSource,omitempty"`
}

// parseMongoCredential reads a v1 private app pipe document or the user and password from standard input.
func parseMongoCredential(raw []byte, fromApp bool) (user, pw, reason string) {
	var doc mongoCredentialDoc
	if json.Unmarshal(raw, &doc) != nil || fromApp && (doc.V != 1 || doc.Kind != "mongo") {
		return "", "", reasonMongoInvalid
	}
	return validateMongoCredential(doc.User, doc.Password, fromApp)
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
