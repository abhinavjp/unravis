package main

// sqllogin.go: set-sql-login and clear-sql-login.
//
// These are the only commands that touch the stored SQL login (see
// internal/bbsql/login.go). They run as an administrator, never run SQL and
// never print, log or answer with any part of the login: every failure is a
// fixed reason and a fixed sentence. The login arrives either on standard
// input (an administrator at a console) or in a short-lived file that Unravis
// made and hashed before the permission prompt (--login-file with
// --login-sha256). The file is only read here; Unravis removes it.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/sealedfile"
)

const maxLoginInput = 8 << 10

// Fixed reasons of the login commands.
const (
	reasonLoginInvalid = "login-invalid"
	reasonLoginSave    = "login-save"
	reasonLoginNoSQL   = "login-no-sql"
)

func init() {
	sqlReasonSentences[reasonLoginInvalid] = "The SQL login settings are not valid. Check the server name, login and password."
	sqlReasonSentences[reasonLoginSave] = "The SQL login could not be saved or removed. Run the command again in an administrator PowerShell and check that the recordings drive has free space."
	sqlReasonSentences[reasonLoginNoSQL] = "Install the SQL service first (install-sql). The login is saved inside its locked folder."
}

// loginInput is the document the command reads. Unknown fields are refused.
type loginInput struct {
	Server                 string `json:"server"`
	User                   string `json:"user"`
	Password               string `json:"password"`
	TrustServerCertificate bool   `json:"trustServerCertificate"`
}

type loginErr string

func (e loginErr) Error() string { return string(e) }

func (a answer) failLogin(reason string) int {
	msg, ok := blackbox.SQLStageWords(reason)
	if !ok {
		msg = sqlReasonSentences[reason]
	}
	if a.asJSON {
		_ = json.NewEncoder(a.out).Encode(map[string]any{"ok": false, "reason": reason, "stage": reason, "message": msg})
	} else {
		_, _ = fmt.Fprintln(a.err, msg)
	}
	return exitFail
}

// sealer is the machine-wide protector for the saved login.
func (d deps) loginSealer() (sealedfile.Protector, error) {
	if d.sealer != nil {
		return d.sealer()
	}
	return sealedfile.LocalMachine()
}

// readLoginInput reads the login document from the hash-bound file or stdin.
func (d deps) readLoginInput(file, sha string, stdin bool) ([]byte, error) {
	switch {
	case file != "" && !stdin:
		if sha == "" {
			return nil, loginErr(reasonLoginInvalid)
		}
		fi, err := os.Lstat(file) //nolint:gosec // G703: the path Unravis made; the hash below binds the content
		if err != nil || !fi.Mode().IsRegular() || fi.Size() > maxLoginInput {
			return nil, loginErr(reasonLoginInvalid)
		}
		// This program only READS the file: it never writes or deletes a path it was handed (a path in a folder an ordinary user can change
		// could be swapped for a link). The hash binds the content, so a swapped file is refused; Unravis, which made the file, removes it.
		f, err := os.Open(file) //nolint:gosec // the path Unravis made; the hash below binds the content
		if err != nil {
			return nil, loginErr(reasonLoginInvalid)
		}
		b, err := io.ReadAll(io.LimitReader(f, maxLoginInput+1))
		_ = f.Close()
		if err != nil || len(b) > maxLoginInput {
			wipe(b)
			return nil, loginErr(reasonLoginInvalid)
		}
		sum := sha256.Sum256(b)
		if !strings.EqualFold(hex.EncodeToString(sum[:]), strings.TrimSpace(sha)) {
			wipe(b)
			return nil, loginErr(reasonLoginInvalid)
		}
		return b, nil
	case stdin && file == "":
		in := d.stdin
		if in == nil {
			in = os.Stdin
		}
		b, err := io.ReadAll(io.LimitReader(in, maxLoginInput+1))
		if err != nil || len(b) > maxLoginInput {
			wipe(b)
			return nil, loginErr(reasonLoginInvalid)
		}
		return b, nil
	}
	return nil, loginErr(reasonLoginInvalid)
}

func wipe(b []byte) {
	for i := range b {
		b[i] = 0
	}
}

// sqlLoginDir is the SQL data folder a login may be saved into or removed from. The administrator check comes first; then the folder is
// proved to be the one install-sql made and locked (d.confirmDir, normally SQLManager.ConfirmLoginDir). A settings path an ordinary user
// handed in cannot point the login at an open folder: the folder comes from the admin-locked install record.
func (d deps) sqlLoginDir(configPath string) (string, error) {
	if !d.sqlMgr.Env.IsAdmin() {
		return "", blackbox.ErrNotAdmin
	}
	cfg, err := loadInstalledConfig(configPath)
	if err != nil {
		return "", err
	}
	if d.confirmDir != nil {
		return d.confirmDir(cfg, configPath)
	}
	return d.sqlMgr.ConfirmLoginDir(cfg, configPath)
}

// readLogin reads and checks the login document without touching the service or the folder, so a bad or missing file is found before
// anything is stopped. It returns "" on success or the fixed reason of the failure.
func readLogin(d deps, file, sha string, stdin bool) (bbsql.StoredLogin, string) {
	raw, err := d.readLoginInput(file, sha, stdin)
	if err != nil {
		return bbsql.StoredLogin{}, reasonLoginInvalid
	}
	return parseLogin(raw)
}

// readHandover fetches the login document from the key keeper (see handover.go) and checks it the same way as a file. The keeper gives it
// once, so a failure here means starting the set-up again.
func readHandover(d deps, id, pipe string) (bbsql.StoredLogin, string) {
	fetch := d.handover
	if fetch == nil {
		fetch = fetchHandover
	}
	raw, err := fetch(context.Background(), id, pipe)
	if err != nil {
		return bbsql.StoredLogin{}, reasonLoginHandover
	}
	return parseLogin(raw)
}

// parseLogin checks the login document and wipes it. It returns "" on success or the fixed reason of the failure.
func parseLogin(raw []byte) (bbsql.StoredLogin, string) {
	defer wipe(raw)
	var in loginInput
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if dec.Decode(&in) != nil {
		return bbsql.StoredLogin{}, reasonLoginInvalid
	}
	s := bbsql.StoredLogin{Server: in.Server, Login: bbsql.Login{User: in.User, Password: in.Password}, TrustServerCertificate: in.TrustServerCertificate}
	if s.Validate() != nil {
		return bbsql.StoredLogin{}, reasonLoginInvalid
	}
	return s, ""
}

// sealLogin seals a checked login into dir. It returns "" on success or the fixed reason of the failure.
func sealLogin(d deps, dir string, s bbsql.StoredLogin) string {
	if fi, serr := os.Stat(dir); serr != nil || !fi.IsDir() {
		return reasonLoginNoSQL
	}
	p, err := d.loginSealer()
	if err != nil {
		return reasonLoginSave
	}
	if err := bbsql.SaveLogin(dir, s, p); err != nil {
		return reasonLoginSave
	}
	return ""
}

// saveLogin reads the login document and seals it into dir. It returns "" on success or the fixed reason of the failure.
func saveLogin(d deps, dir, file, sha string, stdin bool) string {
	if fi, serr := os.Stat(dir); serr != nil || !fi.IsDir() {
		return reasonLoginNoSQL
	}
	s, reason := readLogin(d, file, sha, stdin)
	if reason != "" {
		return reason
	}
	return sealLogin(d, dir, s)
}

// publishSignIn writes the public sign-in file (blackbox.PublishSQLSignIn) so the app sees the change at once, and puts the saved-login
// time in the answer for a SQL login (the same value the file holds). The file holds closed-set words and a time only: no name, server
// or password reaches it or this answer. A failed write is not an error here: the running recorder repairs the file within a minute.
func publishSignIn(d deps, folder, signIn string, fields map[string]any) {
	now := time.Now()
	if d.now != nil {
		now = d.now()
	}
	if t, _ := blackbox.PublishSQLSignIn(folder, signIn, now.UTC()); t != nil {
		fields["loginSavedAt"] = t.UTC()
	}
}

func runSetSQLLogin(a answer, d deps, configPath, file, sha string, stdin bool) int {
	dir, err := d.sqlLoginDir(configPath)
	if err != nil {
		return a.failSQL(err)
	}
	if reason := saveLogin(d, dir, file, sha, stdin); reason != "" {
		return a.failLogin(reason)
	}
	fields := map[string]any{"saved": true}
	if cfg, cerr := loadInstalledConfig(configPath); cerr == nil {
		publishSignIn(d, cfg.Folder, blackbox.SQLSignInSQL, fields)
	}
	return a.ok("The SQL login is saved on this PC. Restart the SQL service (enable-sql) to use it. It is not in the settings file, the logs or any pack.",
		fields)
}

// loginSource is where setup-sql gets a SQL login: a file Unravis made and hashed (File, SHA), or the key keeper (HandoverID, Pipe).
type loginSource struct {
	File, SHA, HandoverID, Pipe string
}

// runSetupSQL is the one elevated call the app makes to turn SQL collection on: it installs the SQL service when it is not there,
// saves the login (from --login-file, or fetched from the key keeper with --login-handover; or goes back to Windows sign-in with
// --windows-signin) and, with --enable, starts it. With Windows sign-in the owner
// must run the printed grant first, so the app calls it without --enable and enables later; with a SQL login there is no grant.
func runSetupSQL(a answer, d deps, configPath string, src loginSource, windows, enable bool) int {
	ways := 0
	for _, on := range []bool{windows, src.File != "", src.HandoverID != ""} {
		if on {
			ways++
		}
	}
	// exactly one of --windows-signin, --login-file and --login-handover (which needs a well-formed id and pipe name)
	if ways != 1 || src.HandoverID != "" && !validHandover(src.HandoverID, src.Pipe) {
		return a.failLogin(reasonLoginInvalid)
	}
	if !d.sqlMgr.Env.IsAdmin() {
		return a.failSQL(blackbox.ErrNotAdmin)
	}
	cfg, err := loadInstalledConfig(configPath)
	if err != nil {
		return a.failSQL(err)
	}
	// The login is read and checked before anything is installed or stopped: a missing, swapped or invalid file must not leave a working
	// service stopped.
	var login bbsql.StoredLogin
	if !windows {
		var reason string
		if src.HandoverID != "" {
			login, reason = readHandover(d, src.HandoverID, src.Pipe)
		} else {
			login, reason = readLogin(d, src.File, src.SHA, false)
		}
		if reason != "" {
			return a.failLogin(reason)
		}
	}
	st, err := d.sqlMgr.Svc.State(blackbox.SQLServiceName)
	if err != nil {
		return a.failSQL(blackbox.SQLStageError("service-query", err))
	}
	fields := map[string]any{"service": blackbox.SQLServiceName}
	var warnings []blackbox.SetupWarning
	if st == blackbox.SvcNotInstalled {
		if err := d.sqlMgr.InstallSQL(cfg, configPath, &warnings); err != nil {
			return a.failSQL(err)
		}
		fields["installed"] = true
	} else {
		warnings, err = d.sqlMgr.CheckSQLSettings(configPath)
		if err != nil {
			return a.failSQL(blackbox.SQLStageError("config-lock", err))
		}
	}
	// The folder is proved only now: the install record and the folder lock exist once install-sql has run.
	dir, err := d.sqlLoginDir(configPath)
	if err != nil {
		return a.failSQL(err)
	}
	// The service reads its login only when it starts. A running service is stopped here so it never goes on using the old login unnoticed;
	// with a SQL login it is started again below (a restart), with Windows sign-in it stays stopped until the owner has run the grant.
	wasRunning := st == blackbox.SvcRunning || st == blackbox.SvcStartPending
	// A failure after the stop puts the service back the way it was (best effort), so collection that worked is not left off.
	back := func() {
		if wasRunning {
			_ = d.sqlMgr.EnableSQL(cfg, configPath)
		}
	}
	if wasRunning {
		if err := stopSQLService(d, 30*time.Second); err != nil {
			return a.failSQL(blackbox.SQLStageError("service-stop", err))
		}
		fields["stopped"] = true
	}
	if windows {
		if err := bbsql.RemoveLogin(dir); err != nil {
			back()
			return a.failLogin(reasonLoginSave)
		}
		publishSignIn(d, cfg.Folder, blackbox.SQLSignInWindows, fields)
		if !enable {
			// Stopped is not enough for a service that starts by itself: latch it off until the owner has run the grant and enables it.
			if err := d.sqlMgr.UnarmSQL(cfg); err != nil {
				return a.failSQL(blackbox.SQLStageError("state-write", err))
			}
		}
		fields["loginSaved"] = false
		fields["account"] = blackbox.SQLServiceAccount
		fields["grantScript"] = grantScript
	} else {
		if reason := sealLogin(d, dir, login); reason != "" {
			back()
			return a.failLogin(reason)
		}
		fields["loginSaved"] = true
		publishSignIn(d, cfg.Folder, blackbox.SQLSignInSQL, fields)
	}
	if enable || (wasRunning && !windows) {
		reason, err := enableSQLChecked(d, cfg, configPath, &warnings)
		if err != nil {
			return a.failSQL(err)
		}
		if reason != "" {
			sentence, _ := sqlHealthFailure(reason)
			return a.failSQLReason(reason, "The login was saved. "+sentence)
		}
		fields["started"] = true
	} else {
		fields["started"] = false
	}
	fields["warnings"] = warnings
	return a.ok("The SQL service is set up.", fields)
}

// stopSQLService stops the SQL service and waits for it to be stopped.
func stopSQLService(d deps, within time.Duration) error {
	svc := d.sqlMgr.Svc
	if err := svc.Stop(blackbox.SQLServiceName); err != nil {
		return err
	}
	deadline := time.Now().Add(within)
	for {
		st, err := svc.State(blackbox.SQLServiceName)
		if err != nil {
			return err
		}
		if st == blackbox.SvcStopped || st == blackbox.SvcNotInstalled {
			return nil
		}
		if time.Now().After(deadline) {
			return errors.New("the SQL service did not stop")
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func runClearSQLLogin(a answer, d deps, configPath string) int {
	dir, err := d.sqlLoginDir(configPath)
	if err != nil {
		return a.failSQL(err)
	}
	// Stop a running service: it would go on using the old login until its next start. After the grant for Windows sign-in, enable-sql starts it.
	wasRunning := false
	if st, serr := d.sqlMgr.Svc.State(blackbox.SQLServiceName); serr == nil && (st == blackbox.SvcRunning || st == blackbox.SvcStartPending) {
		if err := stopSQLService(d, 30*time.Second); err != nil {
			return a.failSQL(err)
		}
		wasRunning = true
	}
	if err := bbsql.RemoveLogin(dir); err != nil {
		if wasRunning { // the login is still there: put the service back as it was (best effort)
			if cfg, cerr := loadInstalledConfig(configPath); cerr == nil {
				_ = d.sqlMgr.EnableSQL(cfg, configPath)
			}
		}
		return a.failLogin(reasonLoginSave)
	}
	if cfg, cerr := loadInstalledConfig(configPath); cerr == nil {
		publishSignIn(d, cfg.Folder, blackbox.SQLSignInWindows, map[string]any{})
		if err := d.sqlMgr.UnarmSQL(cfg); err != nil {
			return a.failSQL(err)
		}
	}
	return a.ok("The saved SQL login is removed and the SQL service is stopped. Run the grant for Windows sign-in, then start it again (enable-sql).", map[string]any{"saved": false})
}
