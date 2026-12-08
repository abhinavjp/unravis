package main

// redispassword.go: set-redis-password and clear-redis-password.
//
// The only commands that touch the stored Redis password (internal/bbredis/password.go). They run as an
// administrator, read the password from standard input (never from an argument, so it is not in a process list or a
// shell history), test it against the Redis on this PC before saving, seal it with the machine key into the locked
// <folder>\redis folder, and never print, log or answer with any part of it: every failure is a fixed reason and a
// fixed sentence.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"api-audit-explorer/internal/bbredis"
	"api-audit-explorer/internal/blackbox"
)

const (
	maxRedisPasswordInput   = 1 << 10
	maxRedisCredentialInput = 5 << 10 // room for the JSON around a 256 byte password and a 64 byte user name
)

// Fixed reasons of the Redis password commands.
const (
	reasonRedisInvalid     = "redis-password-invalid"
	reasonRedisUnreachable = "redis-unreachable"
	reasonRedisRefused     = "redis-password-refused"
	reasonRedisSave        = "redis-password-save"
	reasonRedisNoPassword  = "redis-no-password"
	reasonRedisNotTrusted  = "redis-not-trusted"

	reasonRedisUserInvalid    = "redis-user-invalid"
	reasonRedisNoACL          = "redis-no-acl"
	reasonRedisUserCannotRead = "redis-user-cannot-read"
)

var redisReasonSentences = map[string]string{
	reasonRedisInvalid:     "The Redis password is not valid. Use 1 to 256 characters with no line break, on standard input.",
	reasonRedisUnreachable: "Redis did not answer on this machine. Check the port in the Blackbox settings and that Redis is running. Nothing was saved.",
	reasonRedisRefused:     "Redis did not accept that password. Nothing was saved.",
	reasonRedisSave:        "The Redis password could not be saved or removed.",
	reasonRedisNoPassword:  "This Redis does not ask for a password. Nothing was saved and nothing was sent.",
	reasonRedisNotTrusted:  "The program on the Redis port is not an installed program or a service. The password was not sent and nothing was saved.",

	reasonRedisUserInvalid:    "The Redis user name is not valid. Use 1 to 64 characters with no space or line break.",
	reasonRedisNoACL:          "This Redis is older than version 6, so it has no separate users. Use its password without a user name. Nothing was saved.",
	reasonRedisUserCannotRead: "That Redis user may not run the commands the recorder needs (PING and INFO). Nothing was saved.",
}

func (a answer) failRedis(reason string) int {
	msg := redisReasonSentences[reason]
	if a.asJSON {
		_ = json.NewEncoder(a.out).Encode(map[string]any{"ok": false, "reason": reason, "message": msg})
	} else {
		_, _ = fmt.Fprintln(a.err, msg)
	}
	return exitFail
}

// redisCheck tests a password against the Redis on this PC. A variable (on deps) so tests need no server. The
// password is sent only when the server asks for one AND the program on the port is an installed one or a service
// account (any local user can open a port, so loopback alone is not proof).
func redisCheck(port int, user, password string) error {
	c, err := bbredis.Dial(port, 3*time.Second)
	if err != nil {
		return errRedisUnreachable
	}
	defer func() { _ = c.Close() }()
	_, perr := c.Do("PING")
	switch {
	case perr == nil:
		if password != "" || user != "" {
			return errRedisNoPassword // nothing asks for a password: do not send one
		}
		return nil
	case !bbredis.IsNoAuth(perr):
		return errRedisUnreachable
	case password == "":
		return errRedisRefused
	}
	if bbredis.ListenerCheck(c, port) != nil {
		return errRedisNotTrusted
	}
	if err := redisAuth(c, user, password); err != nil {
		return err
	}
	return redisCheckRights(c, user != "")
}

// redisAuth sends the secret: the one-argument AUTH for the default user, the two-argument AUTH for a named user.
func redisAuth(c *bbredis.Client, user, password string) error {
	if user == "" {
		return mapRedisAuthErr(c.Auth(password), false)
	}
	return mapRedisAuthErr(c.AuthUser(user, password), true)
}

func mapRedisAuthErr(err error, named bool) error {
	var re *bbredis.RedisError
	switch {
	case err == nil:
		return nil
	case bbredis.IsNoAuth(err):
		return errRedisRefused
	case !named && errors.As(err, &re) && re.Word == "ERR":
		return errRedisRefused // a Redis before version 6 answers a wrong password with "ERR invalid password"
	case named && errors.As(err, &re) && re.Word == "ERR":
		return errRedisNoACL // a Redis before version 6 does not know AUTH with a user
	}
	return errRedisUnreachable
}

// redisCheckRights runs the two commands the recorder needs after a good AUTH (PING and INFO server) and reads the major
// version from INFO. A user on a Redis older than 6 is refused; a version that cannot be read is not a failure.
func redisCheckRights(c *bbredis.Client, named bool) error {
	if _, err := c.Do("PING"); err != nil {
		if bbredis.IsNoPerm(err) {
			return errRedisCannotRead
		}
		return errRedisRefused
	}
	rep, err := c.Do("INFO", "server")
	if err != nil {
		if bbredis.IsNoPerm(err) {
			return errRedisCannotRead
		}
		return nil
	}
	if major, ok := redisMajorVersion(rep.Str); ok && named && major < 6 {
		return errRedisNoACL
	}
	return nil
}

// redisMajorVersion reads the major number of "redis_version:x.y.z" from INFO text.
func redisMajorVersion(info string) (int, bool) {
	const key = "redis_version:"
	i := strings.Index(info, key)
	if i < 0 {
		return 0, false
	}
	n, digits := 0, 0
	for _, ch := range info[i+len(key):] {
		if ch < '0' || ch > '9' || digits > 3 {
			break
		}
		n = n*10 + int(ch-'0')
		digits++
	}
	return n, digits > 0
}

var (
	errRedisUnreachable = errors.New("redis unreachable")
	errRedisRefused     = errors.New("redis refused")
	errRedisNoPassword  = errors.New("redis has no password")
	errRedisNotTrusted  = errors.New("redis port not trusted")
	errRedisNoACL       = errors.New("redis has no users")
	errRedisCannotRead  = errors.New("redis user may not read")
)

// redisPasswordDir returns the locked folder for the password, creating it when it is not there. The administrator
// check comes first. The folder is under the Blackbox folder of the INSTALLED settings (the caller passes the installed
// copy, never a path an ordinary user handed in).
func (d deps) redisPasswordDir(cfg blackbox.Config) (string, error) {
	if !d.mgr.Env.IsAdmin() {
		return "", blackbox.ErrNotAdmin
	}
	dir := blackbox.RedisDataDir(cfg.Folder)
	fi, err := os.Lstat(dir)
	switch {
	case err == nil && fi.IsDir() && fi.Mode()&os.ModeSymlink == 0:
		// Already there: write its locked permissions again, so a folder somebody loosened is closed before use.
		if serr := d.mgr.Env.SecureDir(dir, false); serr != nil {
			return "", errRedisSaveFailed
		}
	case err == nil:
		return "", errRedisSaveFailed // a file or a link where the folder should be
	case errors.Is(err, os.ErrNotExist):
		// Made with its locked permissions in the create call, so there is no moment when it has inherited rights. An
		// Env without that (a test fake) makes a plain folder and locks it right after.
		if sc, ok := d.mgr.Env.(blackbox.SecureCreator); ok {
			if cerr := sc.CreateSecureDir(dir, false); cerr != nil {
				return "", errRedisSaveFailed
			}
		} else {
			if merr := os.Mkdir(dir, 0o700); merr != nil {
				return "", errRedisSaveFailed
			}
			if serr := d.mgr.Env.SecureDir(dir, false); serr != nil {
				return "", errRedisSaveFailed
			}
		}
	default:
		return "", errRedisSaveFailed
	}
	return dir, nil
}

var errRedisSaveFailed = errors.New("redis password save failed")

// runRedisPassword handles set-redis-password and clear-redis-password.
func runRedisPassword(cmd, configPath string, d deps, ans answer, src redisSource) int {
	cfg, err := loadInstalledConfig(configPath)
	if err != nil {
		return ans.fail(err)
	}
	dir, err := d.redisPasswordDir(cfg)
	if err != nil {
		if errors.Is(err, blackbox.ErrNotAdmin) {
			return ans.fail(err)
		}
		return ans.failRedis(reasonRedisSave)
	}
	if cmd == "clear-redis-password" {
		if err := bbredis.RemovePassword(dir); err != nil {
			return ans.failRedis(reasonRedisSave)
		}
		return ans.ok("The saved Redis password was removed.", map[string]any{"removed": true})
	}
	user, pw, reason := d.readRedisSecret(src)
	if reason != "" {
		return ans.failRedis(reason)
	}
	check := d.redisCheck
	if check == nil {
		check = redisCheck
	}
	if err := check(cfg.RedisPort(), user, pw); err != nil {
		return ans.failRedis(redisCheckReason(err))
	}
	prot, err := d.loginSealer()
	if err != nil {
		return ans.failRedis(reasonRedisSave)
	}
	if err := bbredis.SaveCredential(dir, user, pw, prot); err != nil {
		return ans.failRedis(reasonRedisSave)
	}
	return ans.ok("The Redis password was saved, sealed for this machine. The Blackbox uses it at its next sample.", map[string]any{"saved": true})
}

func redisCheckReason(err error) string {
	switch {
	case errors.Is(err, errRedisRefused):
		return reasonRedisRefused
	case errors.Is(err, errRedisNoPassword):
		return reasonRedisNoPassword
	case errors.Is(err, errRedisNotTrusted):
		return reasonRedisNotTrusted
	case errors.Is(err, errRedisNoACL):
		return reasonRedisNoACL
	case errors.Is(err, errRedisCannotRead):
		return reasonRedisUserCannotRead
	}
	return reasonRedisUnreachable
}

// redisSource says where the secret comes from: plain standard input (the password only), standard input holding a JSON
// credential, or a hand-over the key keeper holds. At most one.
type redisSource struct {
	CredStdin  bool
	HandoverID string
	Pipe       string
	// AppPipe and Nonce: the login comes from the app's own one-time pipe (no key keeper on this PC). Never with the other sources.
	AppPipe string
	Nonce   string
}

func (s redisSource) valid() bool {
	if s.AppPipe != "" || s.Nonce != "" {
		return !s.CredStdin && s.HandoverID == "" && s.Pipe == "" && validAppPipe(s.AppPipe) && validNonce(s.Nonce)
	}
	if s.HandoverID == "" && s.Pipe == "" {
		return true
	}
	return !s.CredStdin && validHandover(s.HandoverID, s.Pipe)
}

// readRedisSecret returns the user (maybe empty) and password, or the fixed reason it could not. Nothing is read or sent
// when the flags name more than one source. With a hand-over, standard input is not read at all.
func (d deps) readRedisSecret(src redisSource) (user, pw, reason string) {
	if !src.valid() {
		return "", "", reasonRedisInvalid
	}
	if src.AppPipe != "" {
		return d.redisSecretFromApp(src)
	}
	if src.HandoverID != "" {
		return d.redisSecretFromKeeper(src)
	}
	if d.stdin == nil && !src.CredStdin && stdinIsConsole() {
		pw, reason = d.redisPasswordFromConsole()
		return "", pw, reason
	}
	in := d.stdin
	if in == nil {
		in = os.Stdin
	}
	limit := int64(maxRedisPasswordInput)
	if src.CredStdin {
		limit = maxRedisCredentialInput
	}
	raw, err := io.ReadAll(io.LimitReader(in, limit+1))
	defer wipe(raw)
	if err != nil || int64(len(raw)) > limit {
		return "", "", reasonRedisInvalid
	}
	if src.CredStdin {
		return parseRedisCredential(raw, false)
	}
	pw = strings.TrimRight(string(raw), "\r\n")
	if !bbredis.ValidPassword(pw) {
		return "", "", reasonRedisInvalid
	}
	return "", pw, ""
}

// Seams for tests: whether standard input is a console, and the prompt that reads it with echo off.
var (
	stdinIsConsole = consoleStdin
	promptSecret   = readSecretNoEcho
)

// redisPasswordFromConsole asks for the password on the console with echo off.
func (d deps) redisPasswordFromConsole() (pw, reason string) {
	raw, err := promptSecret("Redis password: ", maxRedisPasswordInput)
	defer wipe(raw)
	pw = string(raw)
	if err != nil || !bbredis.ValidPassword(pw) {
		return "", reasonRedisInvalid
	}
	return pw, ""
}

// redisSecretFromApp takes the credential from the app's one-time pipe. Every way it can fail is the one fixed reason.
func (d deps) redisSecretFromApp(src redisSource) (user, pw, reason string) {
	fetch := d.appHandover
	if fetch == nil {
		fetch = fetchAppPipe
	}
	doc, err := fetch(context.Background(), src.AppPipe, src.Nonce, "redis")
	defer wipe(doc)
	if err != nil {
		return "", "", reasonLoginHandover
	}
	return parseRedisCredential(doc, true)
}

func (d deps) redisSecretFromKeeper(src redisSource) (user, pw, reason string) {
	fetch := d.secretHandover
	if fetch == nil {
		fetch = fetchSecretHandover
	}
	doc, err := fetch(context.Background(), src.HandoverID, src.Pipe)
	defer wipe(doc)
	if err != nil {
		return "", "", reasonLoginHandover
	}
	return parseRedisCredential(doc, true)
}

// parseRedisCredential reads the JSON document. From the keeper it is {"v":1,"kind":"redis","user","password"}; from
// standard input it is {"user","password"}. A bad user name from standard input has its own reason.
func parseRedisCredential(raw []byte, fromKeeper bool) (user, pw, reason string) {
	var doc struct {
		V        int    `json:"v"`
		Kind     string `json:"kind"`
		User     string `json:"user"`
		Password string `json:"password"`
	}
	if json.Unmarshal(raw, &doc) != nil || fromKeeper && (doc.V != 1 || doc.Kind != "redis") || !bbredis.ValidPassword(doc.Password) {
		return "", "", reasonRedisInvalid
	}
	if doc.User != "" && !bbredis.ValidUser(doc.User) {
		if fromKeeper {
			return "", "", reasonRedisInvalid
		}
		return "", "", reasonRedisUserInvalid
	}
	return doc.User, doc.Password, ""
}
