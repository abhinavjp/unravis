// Command unravis-blackbox is the Unravis Blackbox recorder. It samples CPU,
// memory, disk, network and process load every few seconds and keeps the last
// days on this server, so the evidence exists when something goes wrong. It only
// reads the machine it runs on and never changes anything but its own folder.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"api-audit-explorer/internal/bbmongo"
	"api-audit-explorer/internal/bbredis"
	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/dotnetdiag"
	"api-audit-explorer/internal/sealedfile"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

const (
	exitOK    = 0
	exitFail  = 1
	exitUsage = 2

	defaultConfigName = "blackbox.json"
	defaultKeyName    = "readkey.sha256"
)

// deps is everything the commands reach out to, so tests can replace it.
type deps struct {
	mgr      *blackbox.Manager
	exeDir   func() string
	hostname func() string
	now      func() time.Time
	disk     blackbox.DiskSpace
	hostRun  func(ctx context.Context, o blackbox.HostOptions) error
	snapOpt  blackbox.SnapshotOptions
	driveOK  func(root string) bool
	sqlMgr   *blackbox.SQLManager
	// sealer is the machine-wide protector for the stored SQL login; nil means
	// Windows DPAPI for this PC. stdin is where set-sql-login --login-stdin
	// reads; nil means the console. Both are test seams.
	sealer func() (sealedfile.Protector, error)
	stdin  io.Reader
	// handover fetches a saved login from the key keeper (setup-sql --login-handover); nil means the real fetch over the keeper's pipe.
	handover func(ctx context.Context, id, pipe string) ([]byte, error)
	// redisEndpoint says whether a --redis-address host is this machine, redisCheckRemote tests a password against one
	// that is not. Nil means the real ones.
	redisEndpoint    func(host string) (local bool, ip string, err error)
	redisCheckRemote func(e bbredis.Endpoint, user, password string) error
	// redisCheck tests a Redis password against this PC's Redis (set-redis-password). Nil means the real check.
	redisCheck func(port int, user, password string) error
	// redisCheckTLS is the same test when the encryption setting is on (set-redis-password with --redis-tls, or a saved tls.sealed). Nil means the
	// real check. redisProbe is the optional PING test of set-redis-tls. Nil means the real one.
	redisCheckTLS func(port int, user, password string, t bbredis.TLSSettings) error
	redisProbe    func(port int, t bbredis.TLSSettings) error
	// mongoCheck tests a Mongo login against this PC's Mongo (set-mongo-credentials). Nil means the real check.
	mongoCheck mongoCheckFunc
	// secretHandover fetches the typed Redis secret from the key keeper (set-redis-password --secret-handover); nil means the real fetch.
	secretHandover func(ctx context.Context, id, pipe string) ([]byte, error)
	// appHandover takes a typed login from the app's one-time pipe (set-redis-password and set-mongo-credentials with --app-pipe); nil means
	// the real fetch.
	appHandover func(ctx context.Context, pipe, nonce, kind string) ([]byte, error)
	// confirmDir proves the SQL data folder for a saved login (see sqlLoginDir); nil means SQLManager.ConfirmLoginDir. Test seam.
	confirmDir func(cfg blackbox.Config, configPath string) (string, error)
	// vmProbe is the vm-probe reading. nil means the real PDH probe (BL-113).
	vmProbe func(n int) blackbox.VMProbeResult
	// sqlRun is the SQL runner of the sql-service mode (BBX-5-10). Tests inject
	// a fake; realDeps binds the real runner in sqlrunner.go.
	sqlRun func(ctx context.Context, o sqlRunOptions) error
	// verifyConfig proves the settings file is administrator-locked (owner and
	// access list). The SQL service runs it at every start before it reads the
	// file (BL-140). It is the file-only proof: the service account cannot read
	// folder access lists, and the folder chain is proven by an administrator at
	// install-sql and enable-sql. realDeps binds the real proof. Now used only by
	// the temporary fallback; a nil value there refuses the start.
	verifyConfig func(path string) error
	// readSettings is the verified reader (BL-140 PR 7): it opens the settings file
	// once, proves it on that handle and returns the bytes. The SQL service tries it
	// first. nil refuses the start (fail closed). For the words access and unreadable
	// only, a TEMPORARY fallback to verifyConfig plus a read by path
	// applies (removed once probe P1 passes).
	readSettings             func(path string) ([]byte, error)
	readSettingsWithWarnings func(string, func(blackbox.SetupWarning)) ([]byte, error)
	// elev is the Windows elevate helper. No command here may use it (C14):
	// this program IS the helper, and the SQL grant is run by the owner in
	// SSMS. It stays nil; tests inject a fake to record that it is never called.
	elev blackbox.Elevator
	// diagProbe is the read-only .NET diagnostic probe (BL-110 step 1). Tests
	// inject a fake; realDeps binds the real transport. Only the literal
	// command diag-probe reaches it; the service entry points never do.
	diagProbe func(ctx context.Context, t dotnetdiag.Target, o dotnetdiag.Options) (dotnetdiag.Result, error)
	// capture is the Windows side of the capture command. nil means the real one; tests inject fakes.
	capture        *captureDeps
	restartStatus  func(context.Context) []byte
	sqlSampleCheck func(folder string, now time.Time) bool
}

func realDeps() deps {
	disk := blackbox.OSDisk{}
	sqlMgr := &blackbox.SQLManager{Svc: blackbox.WinService{}, Env: blackbox.OSEnv{}}
	return deps{
		verifyConfig:             func(path string) error { return blackbox.OSEnv{}.VerifySettingsFileForStart(path) },
		readSettingsWithWarnings: blackbox.OSEnv{}.ReadVerifiedSettingsWithWarnings,
		// remove also removes the SQL service (E2E-10), through the same SQLManager.
		mgr: &blackbox.Manager{Svc: blackbox.WinService{}, Env: blackbox.OSEnv{}, Disk: disk, SQL: sqlMgr},
		// Pinned (wave 7): the SQLManager talks to blackbox.WinService DIRECTLY.
		// internal/setup's bbSvc adapter drops Account/SIDUnrestricted and would
		// create the SQL service as LocalSystem. RevokeScript stays empty: the
		// remove-sql command prints the script through the answer writer.
		sqlMgr:        sqlMgr,
		sqlRun:        runSQLServiceLoop,
		diagProbe:     realDiagProbe,
		restartStatus: readAppRestart,
		disk:          disk,
		exeDir: func() string {
			p, err := blackbox.OSEnv{}.ExePath()
			if err != nil {
				return "."
			}
			return filepath.Dir(p)
		},
		hostname: func() string { h, _ := os.Hostname(); return h },
		now:      time.Now,
		hostRun:  blackbox.RunHost,
		snapOpt:  blackbox.SnapshotOptions{Disk: disk},
		driveOK: func(root string) bool {
			_, err := os.Stat(root)
			return err == nil
		},
	}
}

func main() {
	if handled, code := sqlServiceEntry(os.Args[1:], realDeps()); handled {
		os.Exit(code)
	}
	if handled, code := serviceEntry(os.Args[1:], realDeps()); handled {
		os.Exit(code)
	}
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, realDeps()))
}

// answer prints a result as text or, with --json, as one JSON line.
type answer struct {
	out    io.Writer
	err    io.Writer
	asJSON bool
}

// normalizeWarnings is the one place the CLI answer's warnings are shaped.
// The rule: the CLI's JSON answer always carries "warnings" as an array when the
// answer has that field at all ([] when empty, never null), and the list is
// capped by blackbox.CapSetupWarnings. (The web UI answer omits the field when
// there are none: bbSQLSetupAnswer uses omitempty.)
func normalizeWarnings(fields map[string]any) {
	raw, has := fields["warnings"]
	if !has {
		return
	}
	warnings, isList := raw.([]blackbox.SetupWarning)
	if !isList && raw != nil {
		return // not a setup-warning list: leave it alone
	}
	warnings = blackbox.CapSetupWarningsDefault(warnings)
	if warnings == nil {
		warnings = []blackbox.SetupWarning{}
	}
	fields["warnings"] = warnings
}

func (a answer) ok(text string, fields map[string]any) int {
	if fields == nil {
		fields = map[string]any{}
	}
	normalizeWarnings(fields)
	if a.asJSON {
		fields["ok"] = true
		_ = json.NewEncoder(a.out).Encode(fields)
		return exitOK
	}
	_, _ = fmt.Fprintln(a.out, text)
	if warnings, _ := fields["warnings"].([]blackbox.SetupWarning); len(warnings) != 0 {
		_, _ = fmt.Fprintln(a.out, "Warning:")
		for _, warning := range warnings {
			_, _ = fmt.Fprintln(a.out, warning.Text)
		}
	}
	return exitOK
}

// reasonOf maps an error to its fixed reason code (decision A39). It never
// reads error text into the reason.
func reasonOf(err error) string {
	var ie *blackbox.InstallError
	var ae *blackbox.ApplyError
	var se *blackbox.SnapshotError
	var re *blackbox.RemoveError
	var ue *blackbox.UpdateError
	switch {
	case errors.As(err, &ue):
		return string(ue.Reason)
	case errors.As(err, &re):
		return re.Reason
	case errors.As(err, &ie):
		return string(ie.Reason)
	case errors.As(err, &ae):
		return string(ae.Reason)
	case errors.As(err, &se):
		return string(se.Reason)
	case errors.Is(err, blackbox.ErrNotAdmin):
		return string(blackbox.ReasonNoAdmin)
	case errors.Is(err, blackbox.ErrNotInstalled):
		return "not-installed"
	case errors.Is(err, blackbox.ErrNotSQLInstalled):
		return "not-installed"
	case errors.Is(err, blackbox.ErrConfirmName):
		return "confirm-name"
	case errors.Is(err, blackbox.ErrInvalidConfig):
		return "invalid-config"
	}
	return "other"
}

func (a answer) fail(err error) int {
	reason := reasonOf(err)
	if a.asJSON {
		out := map[string]any{"ok": false, "reason": reason, "message": err.Error()}
		var ue *blackbox.UpdateError
		if errors.As(err, &ue) {
			if d := ue.Detail(); d != "" {
				out["detail"] = d // the cause behind the plain message
			}
		}
		_ = json.NewEncoder(a.out).Encode(out)
	} else {
		fmt.Fprintln(a.err, err.Error())
	}
	return exitFail
}

// readCheckedConfig reads the settings file ONCE and refuses it unless its
// SHA-256 is the one Unravis checked before it asked for administrator rights.
// The caller parses the bytes returned here, never the file again (SEC-FIX-08).
func readCheckedConfig(path, want string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("the settings file could not be read: %w", blackbox.ErrInvalidConfig)
	}
	sum := sha256.Sum256(data)
	if !strings.EqualFold(hex.EncodeToString(sum[:]), strings.TrimSpace(want)) {
		return nil, fmt.Errorf("the settings file changed after it was checked, so nothing was changed. Press the button again: %w", blackbox.ErrInvalidConfig)
	}
	return data, nil
}

// checkConfigHash is readCheckedConfig for a caller that only needs the verdict.
func checkConfigHash(path, want string) error {
	_, err := readCheckedConfig(path, want)
	return err
}

// withBindWarning adds the unsafe-listen-address warning to an answer.
func withBindWarning(bind string, fields map[string]any) map[string]any {
	if w := blackbox.BindWarning(bind); w != "" {
		fields["bindWarning"] = w
	}
	return fields
}

func bindWarningText(bind string) string {
	if w := blackbox.BindWarning(bind); w != "" {
		return " Warning: " + w
	}
	return ""
}

// sqlReasonSentences are the ONLY messages a SQL command answer may carry
// (W8-07): one fixed sentence per reason, never err.Error(), so no path,
// configuration text or OS/driver prose reaches --json or the terminal log.
var sqlReasonSentences = map[string]string{
	string(blackbox.ReasonNoAdmin): "This account cannot approve administrator changes. Sign in as an administrator and try again.",
	"not-installed":                "The service is not installed here. Install the Blackbox first.",
	"confirm-name":                 "Type the Blackbox name exactly to confirm (--confirm-name).",
	"invalid-config":               "The settings file is not valid. Fix it and try again.",
	string(blackbox.ReasonExists):  "The SQL service is already installed. Remove it first (remove-sql).",
	string(blackbox.ReasonFolder):  "The SQL data folder could not be made and locked for the SQL service only.",
	"other":                        "The SQL helper gave no usable result. Check unravis-blackbox sql-status, then retry from an administrator PowerShell.",
}

// failSQL answers a SQL command failure with a fixed reason and a fixed
// sentence. The underlying error (which may name paths or carry OS text) is
// deliberately dropped at this boundary (W8-07, C10).
func (a answer) failSQL(err error) int {
	reason := reasonOf(err)
	stage := ""
	var install *blackbox.InstallError
	switch {
	case errors.As(err, &install) && install.Stage != "":
		stage = install.Stage
	case reason == "invalid-config":
		stage = "config-invalid"
	case reason == string(blackbox.ReasonFolder):
		stage = "data-folder"
	case reason == string(blackbox.ReasonExists):
		stage = "already-installed"
	case reason == string(blackbox.ReasonNoAdmin):
		stage = "not-admin" // the stage sentence names the fix: an administrator PowerShell
	case reason == "not-installed" || reason == "confirm-name":
		stage = reason
	}
	msg, ok := blackbox.SQLStageWords(stage)
	if !ok {
		msg, ok = sqlReasonSentences[reason]
	}
	if stage == "" {
		if _, known := blackbox.SQLStageWords(reason); known {
			stage = reason
		}
	}
	if !ok {
		stage = "helper-result"
		msg, _ = blackbox.SQLStageWords(stage)
	}
	if a.asJSON {
		_ = json.NewEncoder(a.out).Encode(map[string]any{"ok": false, "reason": reason, "stage": stage, "message": msg})
	} else {
		fmt.Fprintln(a.err, msg)
	}
	return exitFail
}

func firstShortFlag(args []string) string {
	for _, arg := range args {
		if arg == "--" {
			break
		}
		name, _, _ := strings.Cut(arg, "=")
		if name, ok := strings.CutPrefix(name, "-"); ok {
			name = strings.TrimPrefix(name, "-")
			if len(name) == 1 && strings.Contains("acnt", name) {
				return name
			}
		}
	}
	return ""
}

func rejectShortFlag(stderr io.Writer, cmd, name string) int {
	if sub, ok := strings.CutPrefix(cmd, "config-"); ok {
		cmd = "config " + sub
	}
	_, _ = fmt.Fprintf(stderr, "%s does not take -%s\n", cmd, name)
	return exitUsage
}

func run(args []string, stdout, stderr io.Writer, d deps) int {
	if len(args) == 0 {
		fmt.Fprintf(stderr, usageText, version)
		return exitUsage
	}
	cmd, rest := args[0], args[1:]
	if cmd != "set-mongo-credentials" {
		for _, arg := range rest {
			if arg == "--" {
				break
			}
			name, _, _ := strings.Cut(arg, "=")
			if cmd == "set-redis-password" && (name == "--accept-remote" || name == "-accept-remote") {
				continue
			}
			if slices.Contains([]string{"--accept-remote", "-accept-remote", "--test-only", "-test-only"}, name) {
				_, _ = fmt.Fprintf(stderr, "%s does not take %s\n", cmd, name)
				return exitUsage
			}
		}
	}
	// These commands bypass the shared flag set below.
	if slices.Contains([]string{"help", "-h", "--help", "version", "--version", "vm-probe", "diag-probe", "capture", "security-names"}, cmd) {
		if short := firstShortFlag(rest); short != "" {
			return rejectShortFlag(stderr, cmd, short)
		}
	}
	if cmd == "help" {
		return runHelp(args[1:], stdout, stderr)
	}
	if cmd == "-h" || cmd == "--help" {
		return runHelp(nil, stdout, stderr)
	}
	if wantsHelp(rest) && printVerbHelp(stdout, cmd) {
		return exitOK
	}
	if cmd == "version" || cmd == "--version" {
		fmt.Fprintln(stdout, "unravis-blackbox "+version)
		return exitOK
	}
	if cmd == "vm-probe" {
		return runVMProbe(rest, stdout, stderr, d.vmProbe)
	}
	if cmd == "security-names" {
		return runSecurityNames(rest, stdout, stderr)
	}
	// capture needs no config, key or manager either (BL-823, BL-824).
	if cmd == "capture" {
		return runCapture(rest, stdout, stderr, d.capture)
	}
	// diag-probe needs no config, key or manager: dispatch before all of that.
	if cmd == "diag-probe" {
		return runDiagProbe(rest, stdout, stderr, d)
	}
	var cfgWords []string
	if cmd == "config" {
		sub, words, flags, ok := configSub(rest)
		if !ok {
			if short := firstShortFlag(rest); short != "" {
				return rejectShortFlag(stderr, cmd, short)
			}
			_, _ = fmt.Fprintln(stderr, configUsage)
			return exitUsage
		}
		cmd, cfgWords, rest = sub, words, flags
	}
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	fs.SetOutput(stderr)
	configPath := fs.String("config", "", "blackbox.json")
	keyPath := fs.String("key-file", "", "read key hash file")
	asJSON := fs.Bool("json", false, "answer as JSON")
	onlyChecks := fs.String("only", "", "check ids to run, comma separated (doctor)")
	name := fs.String("name", "", "Blackbox name (install)")
	folder := fs.String("folder", "", "recordings folder (install)")
	port := fs.Int("port", 0, "status port (install)")
	bind := fs.String("bind", "", "address the status page listens on (install)")
	delRec := fs.Bool("delete-recordings", false, "also delete the recordings (remove)")
	loginFile := fs.String("login-file", "", "file holding the SQL login, made by Unravis (set-sql-login)")
	loginSHA := fs.String("login-sha256", "", "SHA-256 of that file (set-sql-login)")
	loginHandover := fs.String("login-handover", "", "one-time id of a saved SQL login the key keeper holds (setup-sql)")
	keeperPipe := fs.String("keeper-pipe", "", "the key keeper's pipe the login is fetched from (setup-sql, with --login-handover)")
	credStdin := fs.Bool("credential-stdin", false, "read the Redis user and password as JSON from standard input (set-redis-password)")
	secretHandover := fs.String("secret-handover", "", "one-time id of a typed Redis secret the key keeper holds (set-redis-password)")
	mongoAddress := fs.String("mongo-address", "", "the Mongo address, host:port, without user or password (set-mongo-credentials)")
	authDB := fs.String("auth-db", "", "the Mongo authentication database, admin when empty (set-mongo-credentials)")
	appPipe := fs.String("app-pipe", "", "internal, set by Unravis: the app's one-time pipe the login is taken from (set-redis-password, set-mongo-credentials)")
	handoverNonce := fs.String("handover-nonce", "", "internal, set by Unravis: the one-time word said first on that pipe (with --app-pipe)")
	mongoTLS := fs.String("mongo-tls", "off", "Mongo encryption (set-mongo-credentials): off = no TLS (the default); system = TLS, trust the certificates this machine trusts; custom = TLS, trust only the CA file given with --mongo-ca-file; insecure = TLS but do NOT check the certificate (use only on a network you trust)")
	mongoCAFile := fs.String("mongo-ca-file", "", "full path of the CA certificate file (PEM) for --mongo-tls custom, an ordinary file on a local disk of this machine (not on a network drive, not itself a link, not a OneDrive online-only file); read by this command and kept in the sealed login (set-mongo-credentials)")
	redisTLS := fs.String("redis-tls", "off", "Redis encryption (set-redis-password, set-redis-tls): off = no TLS (the default); system = TLS, trust the certificates this machine trusts; custom = TLS, trust only the CA file given with --redis-ca-file; insecure = TLS but do NOT check the certificate (use only on a network you trust)")
	redisCAFile := fs.String("redis-ca-file", "", "full path of the CA certificate file (PEM) for --redis-tls custom, an ordinary file on a local disk of this machine (not on a network drive, not itself a link, not a OneDrive online-only file); read by this command and kept in the sealed setting (set-redis-password, set-redis-tls)")
	redisServerName := fs.String("redis-server-name", "", "the server name on Redis's certificate, required with --redis-tls system or custom; the connection itself is always to 127.0.0.1 (set-redis-password, set-redis-tls)")
	redisClear := fs.Bool("clear", false, "remove the saved Redis encryption setting (set-redis-tls)")
	redisAddress := fs.String("redis-address", "", "the Redis server, host:port, without user or password; leave out for the Redis on this machine (set-redis-password)")
	redisNoPassword := fs.Bool("no-password", false, "the Redis on the other server asks for no password: save only its address and encryption (set-redis-password with --redis-address)")
	redisSkipTest := fs.Bool("skip-test", false, "save the Redis encryption setting without the PING test (set-redis-tls)")
	acceptWide := fs.Bool("accept-wide", false, "compatibility flag for set-mongo-credentials (no longer needed)")
	var acceptRemote, mongoTestOnly bool
	windowsSignin := fs.Bool("windows-signin", false, "use Windows sign-in, not a saved SQL login (setup-sql)")
	enableSQL := fs.Bool("enable", false, "start the SQL service when it is set up (setup-sql)")
	loginStdin := fs.Bool("login-stdin", false, "read the SQL login from standard input (set-sql-login)")
	confirm := fs.String("confirm-name", "", "the Blackbox name, to confirm deleting the recordings (remove)")
	answerFile := fs.String(strings.TrimPrefix(blackbox.AnswerFileFlag, "--"), "", "write the answer to this file instead of the console (set by Unravis)")
	expectSHA := fs.String("expect-sha256", "", "SHA-256 the new program must have (update)")
	forMarker := fs.String(strings.TrimPrefix(blackbox.ForMarkerFlag, "--"), "", "internal, set by the recorder's own updater: the word that names the pending marker this update was started for (update)")
	since := fs.String("since", "", "how far back the bundle goes: 90m, 2h, 1d (bundle)")
	outName := fs.String("out", "", "bundle file name, without folder and .zip (bundle)")
	every := fs.String("every", "", "how often a collector runs: seconds or 60s, 5m (config set)")
	configSHA := fs.String("config-sha256", "", "SHA-256 of the settings file Unravis checked (install, apply)")
	expectSeq := fs.Int("expect-seq", 0, "undo only change number N, and only while it is still the newest (changes-undo)")
	confirmQueryText := fs.Bool("confirm-query-text", false, "say yes to keeping query text again (changes-undo)")
	keepSettings := fs.Bool("keep-settings", false, "refuse apply unless the installed settings match the checked file (apply)")
	// Short names for typing by hand on a server where nothing can be pasted (BL-1040).
	type aliasTarget struct {
		longName string
		value    *string
	}
	var aliases map[string]aliasTarget
	switch cmd {
	case "set-mongo-credentials":
		fs.BoolVar(&acceptRemote, "accept-remote", false, "accept the other-server warning for this Mongo address")
		fs.BoolVar(&mongoTestOnly, "test-only", false, "test the Mongo login without saving it")
		aliases = map[string]aliasTarget{
			"a": {"mongo-address", mongoAddress},
			"c": {"mongo-ca-file", mongoCAFile},
			"t": {"mongo-tls", mongoTLS},
		}
	case "set-redis-password", "set-redis-tls":
		if cmd == "set-redis-password" {
			fs.BoolVar(&acceptRemote, "accept-remote", false, "accept the other-server warning for this Redis address")
		}
		aliases = map[string]aliasTarget{
			"c": {"redis-ca-file", redisCAFile},
			"n": {"redis-server-name", redisServerName},
			"t": {"redis-tls", redisTLS},
		}
		if cmd == "set-redis-password" {
			aliases["a"] = aliasTarget{"redis-address", redisAddress}
		}
	}
	shortNames := []string{"a", "c", "n", "t"}
	for _, short := range shortNames {
		if alias, ok := aliases[short]; ok {
			fs.String(short, "", "short for --"+alias.longName)
			continue
		}
		// Recognize an unsupported alias even when there is no value to parse.
		fs.BoolFunc(short, "unsupported by this command", func(string) error { return nil })
	}
	parseErr := fs.Parse(rest)
	typed := make(map[string]*flag.Flag)
	fs.Visit(func(f *flag.Flag) { typed[f.Name] = f })
	for _, short := range shortNames {
		if typed[short] == nil {
			continue
		}
		alias, ok := aliases[short]
		if !ok {
			return rejectShortFlag(stderr, cmd, short)
		}
		if typed[alias.longName] == nil {
			*alias.value = typed[short].Value.String()
		}
	}
	if parseErr != nil {
		return exitUsage
	}
	if bad := appPipeUsage(cmd, *appPipe, *handoverNonce, *keeperPipe, *secretHandover, *credStdin); bad != "" {
		_, _ = fmt.Fprintln(stderr, bad)
		return exitUsage
	}
	if strings.HasPrefix(cmd, "config-") {
		// The config verbs take only the flags they name. In particular they never take --answer-file (which would
		// open and overwrite a file as the caller) or the install flags, which would be ignored without a word.
		allowed := map[string]bool{"json": true}
		switch cmd {
		case "config-show":
			allowed["config"] = true
		case "config-set":
			allowed["every"] = true
		}
		bad := ""
		fs.Visit(func(f *flag.Flag) {
			if !allowed[f.Name] && bad == "" {
				bad = f.Name
			}
		})
		if bad != "" {
			_, _ = fmt.Fprintf(stderr, "config %s does not take --%s\n", strings.TrimPrefix(cmd, "config-"), bad)
			return exitUsage
		}
	}
	// BL-1073: the app's own two calls. Unravis runs them elevated, so they take --answer-file; the config verbs never do.
	if cmd == "changes-list" || cmd == "changes-undo" {
		bad := ""
		fs.Visit(func(f *flag.Flag) {
			own := cmd == "changes-undo" && (f.Name == "expect-seq" || f.Name == "confirm-query-text")
			if f.Name != "json" && f.Name != strings.TrimPrefix(blackbox.AnswerFileFlag, "--") && !own && bad == "" {
				bad = f.Name
			}
		})
		if bad != "" {
			_, _ = fmt.Fprintf(stderr, "%s does not take --%s\n", cmd, bad)
			return exitUsage
		}
		if cmd == "changes-undo" && *expectSeq < 1 {
			_, _ = fmt.Fprintln(stderr, "changes-undo needs --expect-seq <change number>")
			return exitUsage
		}
	}
	if cmd == "repair-service" || cmd == "repair-sql-service" {
		answerFlag := strings.TrimPrefix(blackbox.AnswerFileFlag, "--")
		bad := ""
		fs.Visit(func(f *flag.Flag) {
			if f.Name != "json" && f.Name != answerFlag && bad == "" {
				bad = f.Name
			}
		})
		if bad != "" {
			_, _ = fmt.Fprintf(stderr, "%s does not take --%s\n", cmd, bad)
			return exitUsage
		}
	}
	if cmd == "config-set" || cmd == "config-validate" {
		cfgWords = append(cfgWords, fs.Args()...)
	} else if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "unexpected argument %q\n", fs.Arg(0))
		return exitUsage
	}
	if *answerFile != "" {
		// Unravis starts this program elevated and directly, so the answer cannot
		// come back on the console. Only the owner and administrators can read it.
		// SEC-FIX-04: Unravis made this file before the prompt, so it is opened
		// as it is (never created) and a link is refused.
		f, err := blackbox.OpenAnswerFile(*answerFile)
		if err != nil {
			fmt.Fprintln(stderr, "cannot write the answer file: Unravis makes it before this program starts. Press the button in Unravis again")
			return exitFail
		}
		defer f.Close()
		stdout = f
	}
	ans := answer{out: stdout, err: stderr, asJSON: *asJSON}
	paths := blackbox.Paths{ConfigPath: *configPath, KeyPath: *keyPath}
	// Install reads its settings from next to this program (the unpacked zip) and
	// puts the live copies in the program folder. Every other command works on
	// the installed copies when there are any, so "apply" from the unpacked zip
	// does not read a file the service never sees.
	progDir := ""
	if cmd != "install" {
		if pd, err := d.mgr.Env.ProgramDir(); err == nil {
			progDir = pd
		}
	}
	pick := func(given, name string) string {
		if given != "" {
			return given
		}
		if progDir != "" {
			if _, err := os.Stat(filepath.Join(progDir, name)); err == nil {
				return filepath.Join(progDir, name)
			}
		}
		if cmd == "apply" || cmd == "remove" || cmd == "setup-sql" || cmd == "enable-sql" || cmd == "repair-service" || cmd == "repair-sql-service" || cmd == "clear-sql-login" || cmd == "set-sql-login" || cmd == "sql-fetch-cert" ||
			cmd == "set-redis-password" || cmd == "clear-redis-password" || cmd == "set-redis-tls" ||
			cmd == "set-mongo-credentials" || cmd == "clear-mongo-credentials" || cmd == "doctor" || cmd == "changes-list" || cmd == "changes-undo" {
			// SEC-15: these run elevated from the app, whose folder an ordinary
			// user can write to on a per-user install. Never take settings or a
			// key file from there: use the installed copy (which may be missing,
			// and then the command says so) and nothing else.
			if progDir != "" {
				return filepath.Join(progDir, name)
			}
			return ""
		}
		return filepath.Join(d.exeDir(), name)
	}
	installedConfigPath := pick("", defaultConfigName)
	paths.ConfigPath = pick(paths.ConfigPath, defaultConfigName)
	paths.KeyPath = pick(paths.KeyPath, defaultKeyName)
	// W8-09: the SQL commands bind the config path into the service registry,
	// so it must be resolved to an absolute canonical path HERE — under the
	// installer's working directory — before both loading and registration. A
	// relative path would resolve against the SCM's different working
	// directory at service startup and read a different (or no) file.
	switch cmd {
	case "install-sql", "remove-sql", "enable-sql", "set-sql-login", "clear-sql-login", "setup-sql", "sql-fetch-cert", "doctor":
		if paths.ConfigPath != "" {
			if abs, err := filepath.Abs(paths.ConfigPath); err == nil {
				paths.ConfigPath = abs
			}
		}
	}

	// cfgData is the one read of the settings file for install and apply.
	var cfgData []byte
	if cmd == "install" || cmd == "apply" {
		switch {
		case *configSHA != "":
			// SEC-05: the settings Unravis checked and showed are the ones used. A
			// file rewritten while the permission prompt was open is refused, and
			// the bytes hashed here are the bytes parsed below (SEC-FIX-08).
			b, err := readCheckedConfig(paths.ConfigPath, *configSHA)
			if err != nil {
				return ans.fail(err)
			}
			cfgData = b
		case *answerFile != "":
			// Unravis always sends the hash; a call that runs elevated for it
			// without one is not from Unravis, so it is not trusted to read a file.
			return ans.fail(fmt.Errorf("the settings were not checked first, so nothing was changed. Press the button in Unravis again: %w", blackbox.ErrInvalidConfig))
		}
	}

	switch cmd {
	case "install":
		cfg, err := installConfig(paths.ConfigPath, cfgData, d, *name, *folder, *port, *bind)
		if err != nil {
			return ans.fail(err)
		}
		res, err := d.mgr.Install(cfg)
		if err != nil {
			return ans.fail(err)
		}
		if *answerFile != "" {
			// Installed from Unravis: it updates this recorder together with itself (blackbox.ManagedMarkerName).
			_ = blackbox.MarkManaged(filepath.Dir(res.ExePath))
		}
		return ans.ok(fmt.Sprintf("Installed. The %s service is running, and Windows is set to restart it if it fails.\nFolder: %s\nProgram and settings: %s\nStatus port: %d\n\nRead key (shown once, copy it now):\n  %s\n\nOnly a fingerprint of the key is kept on this server.",
			res.Service, res.Folder, filepath.Dir(res.ExePath), res.Port, res.ReadKey)+bindWarningText(cfg.Bind),
			withBindWarning(cfg.Bind, map[string]any{"readKey": res.ReadKey, "service": res.Service, "folder": res.Folder, "port": res.Port, "name": cfg.Name,
				"exePath": res.ExePath, "configPath": res.ConfigPath, "warnings": res.Warnings}))
	case "start":
		if err := d.mgr.Start(); err != nil {
			return ans.fail(err)
		}
		return ans.ok("The Blackbox is running.", nil)
	case "stop":
		if err := d.mgr.Stop(); err != nil {
			return ans.fail(err)
		}
		return ans.ok("The Blackbox is stopped. Recordings are kept.", nil)
	case "apply":
		var res blackbox.ApplyResult
		var err error
		bind := ""
		if *keepSettings && cfgData == nil {
			return ans.fail(fmt.Errorf("The settings on this PC changed while Windows was asking, so nothing was saved. Check them and try again.: %w", blackbox.ErrInvalidConfig)) //nolint:staticcheck // shown to the person as a sentence
		}
		if cfgData != nil {
			cfg, perr := blackbox.ParseConfig(cfgData)
			if perr != nil {
				return ans.fail(perr)
			}
			if *keepSettings {
				installed, lerr := loadInstalledConfig(installedConfigPath)
				if lerr != nil || !configsMatch(installed, cfg) {
					return ans.fail(fmt.Errorf("The settings on this PC changed while Windows was asking, so nothing was saved. Check them and try again.: %w", blackbox.ErrInvalidConfig)) //nolint:staticcheck // shown to the person as a sentence
				}
			}
			bind = cfg.Bind
			res, err = d.mgr.ApplyConfig(cfg)
		} else {
			res, err = d.mgr.Apply(paths.ConfigPath)
			if c, lerr := blackbox.LoadConfig(paths.ConfigPath); lerr == nil {
				bind = c.Bind
			}
		}
		if err != nil {
			return ans.fail(err)
		}
		sqlNote := ""
		if res.SQLSettingsUnlocked {
			sqlNote = " " + blackbox.SQLSettingsUnlockedText
		}
		if !res.Restarted {
			return ans.ok("Settings saved. The Blackbox is stopped: they apply at its next start."+sqlNote+bindWarningText(bind), withBindWarning(bind, map[string]any{"restarted": false, "sqlSettingsUnlocked": res.SQLSettingsUnlocked}))
		}
		return ans.ok("Settings applied. The Blackbox restarted."+sqlNote+bindWarningText(bind), withBindWarning(bind, map[string]any{"restarted": true, "sqlSettingsUnlocked": res.SQLSettingsUnlocked}))
	case "update":
		d.mgr.ExpectSHA256 = *expectSHA
		d.mgr.ForMarker = *forMarker
		res, err := d.mgr.Update()
		if err != nil {
			return ans.fail(err)
		}
		if *answerFile != "" {
			// Updated from Unravis: it updates this recorder together with itself (blackbox.ManagedMarkerName).
			if progDir, perr := d.mgr.Env.ProgramDir(); perr == nil {
				_ = blackbox.MarkManaged(progDir)
			}
		}
		text := "The recorder is already up to date. Nothing was stopped or restarted."
		switch {
		case res.Updated && res.Restarted:
			text = "The recorder was updated and restarted. Settings, key and recordings were not touched."
		case res.Updated:
			text = "The recorder was updated. It was stopped, so it stays stopped until you start it."
		}
		return ans.ok(strings.TrimSpace(text+" "+res.SQLNote), map[string]any{"updated": res.Updated, "wasRunning": res.WasRunning, "restarted": res.Restarted,
			"oldHash": res.OldHash, "newHash": res.NewHash, "version": version, "sqlRestarted": res.SQLRestarted, "sqlNote": res.SQLNote})
	case "remove":
		cfg, err := blackbox.LoadConfig(paths.ConfigPath)
		if err != nil {
			if *delRec {
				return ans.fail(fmt.Errorf("cannot find which folder to delete: %w", err))
			}
			cfg = blackbox.Default()
		}
		res, err := d.mgr.Remove(cfg, paths.KeyPath, *delRec, *confirm)
		if err != nil {
			return ans.fail(err)
		}
		text := "The service is removed. The recordings are kept in " + cfg.Folder + "."
		if res.RecordingsDeleted {
			text = fmt.Sprintf("The service is removed and %d recording items were deleted.", res.FilesDeleted)
		}
		if res.SQLServiceRemoved {
			text += " The SQL service was removed too."
		}
		extra := map[string]any{"serviceRemoved": res.ServiceRemoved, "recordingsDeleted": res.RecordingsDeleted, "filesDeleted": res.FilesDeleted, "sqlServiceRemoved": res.SQLServiceRemoved}
		if res.SQLNote != "" {
			extra["note"] = res.SQLNote
		}
		return ans.ok(text, extra)
	case "config-set":
		op, perr := parseSetArgs(cfgWords, *every)
		if perr != nil {
			return ans.fail(fmt.Errorf("%s: %w", perr.Error(), blackbox.ErrInvalidConfig))
		}
		res, err := d.mgr.ChangeConfig(op)
		if err != nil {
			return ans.fail(err)
		}
		text := "Changed: " + res.Line.Detail + "."
		if res.Restarted {
			text += " The recorder restarted and was healthy for the whole check."
		} else {
			text += " The recorder is stopped; the change applies at its next start."
		}
		if changesSQLService(op) && res.Config.SQLHeavyOutsideDeep() {
			text += " " + blackbox.SQLHeavyWarning
		}
		if op.Verb == blackbox.OpKeepDays {
			text += " " + keepDaysNote(res.Config.MaxGB)
		}
		if op.Verb == blackbox.OpProcessScope {
			if lvl, _ := blackbox.ParseProcessScope(op.Scope); lvl.Value != "top10" {
				text += " " + processScopeNote(op.Scope)
			}
		}
		extra := map[string]any{"change": res.Line, "restarted": res.Restarted}
		if changesSQLService(op) {
			sqlRestarted, note := restartSQLAfterSettingChange(d, paths.ConfigPath)
			extra["sqlRestarted"] = sqlRestarted
			if note != "" {
				text += " " + note
				extra["sqlNote"] = note
			}
		}
		return ans.ok(text, extra)
	case "config-rollback", "changes-undo":
		before, _ := blackbox.LoadConfig(paths.ConfigPath)
		var res blackbox.ChangeResult
		var err error
		if cmd == "changes-undo" {
			res, err = d.mgr.RollbackConfigAt(*expectSeq, *confirmQueryText)
		} else {
			res, err = d.mgr.RollbackConfig()
		}
		if err != nil {
			return ans.fail(err)
		}
		text := "The previous settings are back. " + map[bool]string{true: "The recorder restarted and was healthy.", false: "The recorder is stopped; they apply at its next start."}[res.Restarted]
		extra := map[string]any{"change": res.Line, "restarted": res.Restarted}
		if probeReachDiffers(before.Probe, res.Config.Probe) || sqlSettingsDiffer(before.SQL, res.Config.SQL) {
			sqlRestarted, note := restartSQLAfterSettingChange(d, paths.ConfigPath)
			extra["sqlRestarted"] = sqlRestarted
			if note != "" {
				text += " " + note
				extra["sqlNote"] = note
			}
		}
		return ans.ok(text, extra)
	case "config-history", "changes-list":
		h, err := d.mgr.History()
		if err != nil {
			return ans.fail(err)
		}
		return ans.ok(historyText(h), map[string]any{"history": h})
	case "config-validate":
		if len(cfgWords) != 1 {
			return ans.fail(fmt.Errorf("usage: config validate <file>: %w", blackbox.ErrInvalidConfig))
		}
		cfg, err := validateFile(cfgWords[0])
		if err != nil {
			return ans.fail(err)
		}
		return ans.ok("The settings are valid. Nothing was changed.", map[string]any{"valid": true, "collectors": cfg.CollectorStates()})
	case "sql-status":
		cfg, err := blackbox.LoadConfigForRead(paths.ConfigPath)
		if err != nil {
			// BL-1104: the settings file is damaged, but the SQL service may be running on the last settings that worked.
			folder, ok := d.sqlMgr.SettingsFallbackFolder(paths.ConfigPath)
			if !ok {
				return ans.fail(readConfigError(err))
			}
			cfg.Folder = folder
		}
		st, serr := d.sqlMgr.Svc.State(blackbox.SQLServiceName)
		run, facts := blackbox.ReadSQLStatusFacts(cfg.Folder, d.now()) // the public file first, then the runner's own file
		w := blackbox.DescribeSQL(st, serr, run)
		text := w.Say
		if line := blackbox.SQLReasonSay(w.Reason); line != "" {
			text += "\nLast failed connect: " + w.Reason + ". " + line
		}
		if w.Code != "" || w.FailedAt != nil {
			text += "\n" + sqlLastFailureLine(w)
		}
		if w.Note != "" {
			text += "\nNote: " + w.Note
		}
		if p := run.CrashReport; p != nil {
			text += fmt.Sprintf("\nPrevious SQL crashes: %d; newest UTC: %s.", p.Count, p.NewestUTC.UTC().Format(time.RFC3339))
		}
		if run.SettingsFallback {
			text += "\nWarning: " + sqlSettingsFallbackLine
		}
		if w.Next != "" {
			text += "\nNext: unravis-blackbox " + w.Next
		}
		extra := map[string]any{"sql": sqlStatusObject(w, facts)}
		if w.ShowGrant {
			text += "\n\nRun this grant in SSMS as an admin (the Blackbox never runs it for you):\n" + grantScript
			extra["grantScript"] = grantScript
		}
		return ans.ok(text, extra)
	case "status":
		return runStatus(*folder, paths.ConfigPath, d, ans)
	case "doctor":
		if *onlyChecks != "" {
			only, perr := parseDoctorOnly(*onlyChecks)
			if perr != nil {
				_, _ = fmt.Fprintf(stderr, "usage: unravis-blackbox doctor [--json] [--only id1,id2]\n%v\n", perr)
				return exitUsage
			}
			return runDoctorOnly(paths.ConfigPath, d, ans, only)
		}
		return runDoctor(paths.ConfigPath, d, ans)
	case "sql-revoke-script":
		return runSQLRevokeScript(ans)
	case "update-status":
		return runUpdateStatus(paths.ConfigPath, d, ans)
	case "redis-status":
		return runRedisStatus(paths.ConfigPath, d, ans)
	case "mongo-status":
		return runMongoStatus(paths.ConfigPath, d, ans)
	case "config-show":
		cfg, err := blackbox.LoadConfigForRead(paths.ConfigPath)
		if err != nil {
			return ans.fail(readConfigError(err))
		}
		states := cfg.CollectorStates()
		return ans.ok(configShowText(cfg, states), map[string]any{"config": cfg, "collectors": states})
	case "set-mongo-credentials", "clear-mongo-credentials":
		explicitSource := typed["credential-stdin"] != nil || typed["secret-handover"] != nil || typed["keeper-pipe"] != nil || typed["app-pipe"] != nil || typed["handover-nonce"] != nil
		explicitOff := (typed["mongo-tls"] != nil || typed["t"] != nil) && *mongoTLS == bbmongo.TLSModeOff
		return runMongoCredentials(cmd, paths.ConfigPath, d, ans, mongoSource{CredStdin: *credStdin, HandoverID: *secretHandover, Pipe: *keeperPipe, Address: *mongoAddress, AuthDB: *authDB, Accept: *acceptWide, AcceptRemote: acceptRemote, TestOnly: mongoTestOnly, TLSMode: *mongoTLS, CAFile: *mongoCAFile, AppPipe: *appPipe, Nonce: *handoverNonce, ExplicitSource: explicitSource, ExplicitOff: explicitOff})
	case "set-redis-password", "clear-redis-password", "set-redis-tls":
		// Only a flag that was typed counts: the default "off" must not undo a saved setting.
		tf := redisTLSFlags{CAFile: *redisCAFile, ServerName: *redisServerName, Address: *redisAddress, AcceptRemote: acceptRemote, NoPassword: *redisNoPassword}
		if typed["redis-tls"] != nil || typed["t"] != nil {
			tf.Mode = *redisTLS
		}
		if cmd == "set-redis-tls" {
			return runRedisTLS(paths.ConfigPath, d, ans, tf, *redisClear, *redisSkipTest)
		}
		return runRedisPassword(cmd, paths.ConfigPath, d, ans, redisSource{CredStdin: *credStdin, HandoverID: *secretHandover, Pipe: *keeperPipe, AppPipe: *appPipe, Nonce: *handoverNonce}, tf)
	case "snapshot":
		cfg, err := blackbox.LoadConfig(paths.ConfigPath)
		if err != nil {
			return ans.fail(err)
		}
		res, err := blackbox.Snapshot(cfg, d.now(), d.snapOpt)
		if err != nil {
			return ans.fail(err)
		}
		return ans.ok(fmt.Sprintf("Snapshot saved: %s (%s). Recordings: %d files. Log files: %d.", res.Dir, humanBytes(res.Bytes), res.Recordings, res.Logs),
			map[string]any{"dir": res.Dir, "bytes": res.Bytes, "recordings": res.Recordings, "logs": res.Logs})
	case "bundle":
		cfg, err := blackbox.LoadConfig(paths.ConfigPath)
		if err != nil {
			return ans.fail(err)
		}
		win, perr := blackbox.ParseBundleSince(*since)
		if perr != nil {
			return ans.fail(fmt.Errorf("%s: %w", perr.Error(), blackbox.ErrInvalidConfig))
		}
		res, err := blackbox.MakeBundle(cfg, d.now(), blackbox.BundleOptions{Since: win, Out: *outName, Disk: d.disk})
		if err != nil {
			return ans.fail(err)
		}
		return ans.ok(fmt.Sprintf("Bundle saved: %s (%s, %d files, SHA-256 %s). The list of files is beside it: %s.", res.Path, humanBytes(res.ZipBytes), res.Files, res.SHA256, res.ManifestPath),
			map[string]any{"path": res.Path, "manifest": res.ManifestPath, "files": res.Files, "bytes": res.Bytes, "zipBytes": res.ZipBytes, "sha256": res.SHA256, "from": res.From, "to": res.To, "notes": res.Notes})
	case "run":
		return runForeground(paths, d, ans, stderr)
	case "install-sql":
		// Creates the service STOPPED and PRINTS the grant; it never runs SQL,
		// never grants and never calls the elevate helper (C14). The owner runs
		// the grant in SSMS and then activates with enable-sql (W8-03): starting
		// before the grant would latch a denial that survives restarts. The
		// service is bound to the exact absolute config validated here, so it
		// locks and uses the same folder (BBX-5-02, W8-09).
		if d.sqlMgr != nil && d.sqlMgr.Env != nil && !d.sqlMgr.Env.IsAdmin() {
			return ans.failSQL(blackbox.ErrNotAdmin)
		}
		cfg, err := loadInstalledConfig(paths.ConfigPath)
		if err != nil {
			return ans.failSQL(err)
		}
		var warnings []blackbox.SetupWarning
		if err := d.sqlMgr.InstallSQL(cfg, paths.ConfigPath, &warnings); err != nil {
			return ans.failSQL(err)
		}
		if st, _ := bbsql.Load(bbsql.StatePath(cfg.Folder)); st.State == bbsql.StateWaitingGrant {
			return ans.ok("The "+blackbox.SQLServiceName+" service is installed and waiting for the grant (sql.auto is on).\n\nRun this grant in SSMS as an admin (the Blackbox never runs it for you):\n"+grantScript+"\n\nThe service checks once an hour for 7 days and then starts the Standard checks by itself; each refused try is a failed-login line in the SQL Server log. Other SQL settings apply after unravis-blackbox enable-sql, which also starts it now.",
				map[string]any{"service": blackbox.SQLServiceName, "account": blackbox.SQLServiceAccount, "grantScript": grantScript, "started": false, "waitingGrant": true, "warnings": warnings})
		}
		return ans.ok("The "+blackbox.SQLServiceName+" service is installed and stopped. Windows is set to restart it if it fails.\n\n1. Run this grant in SSMS as an admin (the Blackbox never runs it for you):\n"+grantScript+"\n\n2. Then activate the service:\n  unravis-blackbox enable-sql",
			map[string]any{"service": blackbox.SQLServiceName, "account": blackbox.SQLServiceAccount, "grantScript": grantScript, "started": false, "warnings": warnings})
	case "enable-sql":
		// Administrator-only owner activation (W8-03): confirms the installed
		// settings/folder, durably clears only the persisted off latch, and
		// starts/checks the service. Never runs SQL or the grant itself.
		if d.sqlMgr != nil && d.sqlMgr.Env != nil && !d.sqlMgr.Env.IsAdmin() {
			return ans.failSQL(blackbox.ErrNotAdmin)
		}
		cfg, err := loadInstalledConfig(paths.ConfigPath)
		if err != nil {
			return ans.failSQL(err)
		}
		var warnings []blackbox.SetupWarning
		if err := d.sqlMgr.EnableSQL(cfg, paths.ConfigPath, &warnings); err != nil {
			return ans.failSQL(err)
		}
		// FM-013: Running is not proof. If the service exits a moment later, say so instead of reporting success.
		if reason, ok := sqlStaysUp(d.sqlMgr.Svc); !ok {
			sentence, _ := sqlHealthFailure(reason)
			return ans.failSQLReason(reason, sentence)
		}
		// BL-1103: Running is still not proof of sampling. Wait until the SQL service has written a reading.
		if reason, ok := sqlWaitsForSample(d.sqlMgr.Svc, cfg.Folder, d.now, d.sqlSampleCheck); !ok {
			sentence, _ := sqlHealthFailure(reason)
			return ans.failSQLReason(reason, sentence)
		}
		return ans.ok("The "+blackbox.SQLServiceName+" service is enabled and running. It reads SQL Server figures.",
			map[string]any{"service": blackbox.SQLServiceName, "started": true, "warnings": warnings})
	case "repair-service":
		res, err := d.mgr.RepairService()
		if err != nil {
			return ans.fail(err)
		}
		text := "The service now starts by itself and restarts after a failure."
		if !res.StartChanged && !res.RecoveryChanged {
			text = "The service already was set up that way, so nothing was changed."
		}
		return ans.ok(text, map[string]any{"service": blackbox.ServiceName, "startChanged": res.StartChanged, "recoveryChanged": res.RecoveryChanged})
	case "repair-sql-service":
		res, err := d.sqlMgr.RepairSQLService()
		if err != nil {
			return ans.failSQL(err)
		}
		text := "The service now starts by itself and restarts after a failure."
		if !res.StartChanged && !res.RecoveryChanged {
			text = "The service already was set up that way, so nothing was changed."
		}
		return ans.ok(text, map[string]any{"service": blackbox.SQLServiceName, "startChanged": res.StartChanged, "recoveryChanged": res.RecoveryChanged})
	case "remove-sql":
		if d.sqlMgr != nil && d.sqlMgr.Env != nil && !d.sqlMgr.Env.IsAdmin() {
			return ans.failSQL(blackbox.ErrNotAdmin)
		}
		cfg, err := loadInstalledConfig(paths.ConfigPath)
		if err != nil {
			return ans.failSQL(err)
		}
		if err := d.sqlMgr.RemoveSQL(cfg, *confirm); err != nil {
			return ans.failSQL(err)
		}
		return ans.ok("The "+blackbox.SQLServiceName+" service is removed. The SQL data is kept.\n\nRun this revoke in SSMS (the Blackbox never runs it for you):\n"+revokeScript,
			map[string]any{"serviceRemoved": true, "revokeScript": revokeScript})
	case "set-sql-login":
		return runSetSQLLogin(ans, d, paths.ConfigPath, *loginFile, *loginSHA, *loginStdin)
	case "setup-sql":
		return runSetupSQL(ans, d, paths.ConfigPath, loginSource{File: *loginFile, SHA: *loginSHA, HandoverID: *loginHandover, Pipe: *keeperPipe}, *windowsSignin, *enableSQL)
	case "clear-sql-login":
		return runClearSQLLogin(ans, d, paths.ConfigPath)
	case "sql-fetch-cert":
		return runSQLFetchCert(ans, d, paths.ConfigPath)
	case "sql-service":
		return runSQLForeground(paths, d, ans, stderr)
	}
	fmt.Fprintf(stderr, "unknown command %q\n\n", cmd)
	fmt.Fprintf(stderr, usageText, version)
	return exitUsage
}

// installConfig is the settings of an install: the file if there is one, else
// the defaults, then the options given on the command line.
func installConfig(path string, data []byte, d deps, name, folder string, port int, bind string) (blackbox.Config, error) {
	var cfg blackbox.Config
	var err error
	if data != nil {
		cfg, err = blackbox.ParseConfigDraft(data)
	} else {
		cfg, err = blackbox.LoadConfigDraft(path)
	}
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return cfg, err
		}
		cfg = blackbox.Default()
	}
	if name != "" {
		cfg.Name = name
	}
	if cfg.Name == "" {
		cfg.Name = safeName(d.hostname())
	}
	if cfg.Folder == blackbox.DefaultFolder {
		// The pack's template names D:. A server with no D: drive gets C:.
		cfg.Folder = blackbox.ChooseFolder(d.driveOK)
	}
	if folder != "" {
		cfg.Folder = folder
	}
	if port != 0 {
		cfg.Port = port
	}
	if bind != "" {
		cfg.Bind = bind
	}
	return cfg, nil
}

// safeName turns a computer name into a Blackbox name.
func safeName(host string) string {
	var b strings.Builder
	for _, r := range host {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '-' || r == '_' || r == '.':
			b.WriteByte('-')
		}
	}
	s := strings.Trim(b.String(), "-")
	if s == "" {
		return "blackbox"
	}
	if len(s) > 63 {
		s = s[:63]
	}
	return s
}

func humanBytes(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.0f MB", float64(n)/(1<<20))
	}
	return fmt.Sprintf("%d KB", (n+1023)>>10)
}

// runForeground records in this window until Ctrl+C. It is the same code the
// service runs.
func runForeground(p blackbox.Paths, d deps, ans answer, stderr io.Writer) int {
	cfg, err := blackbox.LoadConfig(p.ConfigPath)
	if err != nil {
		return ans.fail(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	err = d.hostRun(ctx, blackbox.HostOptions{
		Config: cfg, KeyPath: p.KeyPath, Version: version, CrashCapture: true,
		Log:   func(f string, a ...any) { fmt.Fprintf(stderr, f+"\n", a...) },
		Ready: func(addr string) { fmt.Fprintf(stderr, "status page on %s\n", addr) },
	})
	if err != nil {
		return ans.fail(err)
	}
	return exitOK
}

// configsMatch compares two configs by their marshalled blackbox.json bytes,
// so hand-edited empty slices or processScope top/top10 count as equal.
func configsMatch(a, b blackbox.Config) bool {
	ab, aerr := a.Marshal()
	if aerr != nil {
		return false
	}
	bb, berr := b.Marshal()
	if berr != nil {
		return false
	}
	return bytes.Equal(ab, bb)
}

// loadInstalledConfig reads the installed settings the SQL commands work on.
// Without an installed Blackbox there is no folder to lock: say so plainly.
func loadInstalledConfig(path string) (blackbox.Config, error) {
	cfg, err := blackbox.LoadConfig(path)
	if errors.Is(err, os.ErrNotExist) {
		err = blackbox.ErrNotInstalled
	} else if err != nil {
		err = blackbox.SQLConfigError(err)
		if !errors.Is(err, blackbox.ErrInvalidConfig) {
			err = blackbox.SQLStageError("config-missing", err)
		}
	}
	return cfg, err
}

// sqlRunOptions wires one run of the SQL service. Dir is the locked SQL data
// folder (<folder>\sql). There is no listener and no port: the SQL service
// never serves HTTP (C14).
type sqlRunOptions struct {
	Config blackbox.Config
	Dir    string
	Log    func(string, ...any)
	// FellBack marks a start on the last-known-good settings (BL-1104): query text is not sampled, but what is on disk is not purged,
	// because nobody switched it off.
	FellBack bool
}

// errSQLSettingsNotLocked is the fixed sentence for a start the proof refused.
var errSQLSettingsNotLocked = errors.New("The SQL service did not start: its settings file is not locked to administrators. Run enable-sql again from an elevated prompt.")

// loadSQLSettings reads the SQL service settings. BL-140: the service reads this file with its own rights at every start, so the file is
// proven here, not only at install-sql and enable-sql. It reads through the verified reader (one open, proof on that handle, no second open
// by path). A missing reader, an untagged or unknown refusal, or a refusal for any word except access and unreadable, stops the start with
// the fixed "not locked" sentence and logs the fixed word.
//
// TEMPORARY FALLBACK (removed once probe P1 passes on the PC, see docs/design/bl-140-settings-folder-proof.md decision 7): for those two
// case only (the open of the file was refused with access or unreadable: this account cannot open the file, the open unknown of P1) the
// service logs one line and uses the old by-path proof plus a read by path. A failure after the file was opened (a handle query, the final
// path, the owner or list read, the read itself) never falls back, whatever its word: the one-handle proof was already running. That path is weaker than the handle proof (no link count, no final path, no share-deny-write during the read, an
// unbounded read) and it re-opens the proof-to-read window; a person who controls a folder in the path can force "access" and so reach it.
// It is allowed only where the verified read could not run at all. A missing by-path proof also refuses. Bytes that were proven but do not parse are a settings error and are returned as they are.
//
// BL-1104: when the live file was read but is not valid settings, the service starts on the last-known-good copy instead (fellBack). That
// copy goes through the same verified one-handle read, never through the by-path fallback and never through LoadConfigWithFallback; if it
// cannot be proven or parsed, the live file's error stands. A live file that is refused as not locked never reaches the copy.
func loadSQLSettings(path string, d deps, logf func(string, ...any)) (cfg blackbox.Config, fellBack bool, err error) {
	read := d.readSettings
	if d.readSettingsWithWarnings != nil {
		read = func(path string) ([]byte, error) {
			return d.readSettingsWithWarnings(path, func(warning blackbox.SetupWarning) {
				if logf != nil {
					logf("sql: warning: %s", warning.Text)
				}
			})
		}
	}
	cfg, err = loadLiveSQLSettings(read, path, d, logf)
	if err == nil || errors.Is(err, errSQLSettingsNotLocked) {
		return cfg, false, err
	}
	lkg, lerr := blackbox.ParseVerifiedSettings(read, path+blackbox.LastKnownGoodSuffix, nil)
	if lerr != nil {
		if logf != nil && errors.Is(lerr, blackbox.ErrSettingsNotProven) {
			logf("sql: last-good-refused (%s, %s)", blackbox.RefusalWord(lerr), blackbox.RefusalStage(lerr))
		}
		return blackbox.Config{}, false, err
	}
	if logf != nil {
		logf("sql: settings fallback: the settings file could not be read, so the SQL service started on the last settings that worked, with query text off")
	}
	return withoutQueryText(lkg), true, nil
}

// withoutQueryText switches query text, the Query Store reader and the object names off. The last-known-good copy can be older than the moment a person turned
// them off, so a fallback never keeps text or opens the user databases, whatever the copy says.
func withoutQueryText(cfg blackbox.Config) blackbox.Config {
	if cfg.SQL != nil {
		sql := *cfg.SQL
		sql.QueryText, sql.QueryStore, sql.ObjectNames = false, false, false
		cfg.SQL = &sql
	}
	return cfg
}

// loadLiveSQLSettings reads the live settings file: the verified read, or the temporary by-path fallback described above.
func loadLiveSQLSettings(read func(string) ([]byte, error), path string, d deps, logf func(string, ...any)) (blackbox.Config, error) {
	cfg, err := blackbox.ParseVerifiedSettings(read, path, nil)
	if err == nil || !errors.Is(err, blackbox.ErrSettingsNotProven) {
		return cfg, err
	}
	word := blackbox.RefusalWord(err) // for the log only; the decision is taken from the reader's own error
	stage := blackbox.RefusalStage(err)
	if !blackbox.FallbackAllowedFor(err) {
		if logf != nil {
			logf("sql: settings-not-locked (%s, %s)", word, stage)
		}
		return blackbox.Config{}, errSQLSettingsNotLocked
	}
	if logf != nil {
		logf("sql: verified settings read refused (%s, %s), using the temporary by-path fallback", word, stage)
	}
	if d.verifyConfig == nil || d.verifyConfig(path) != nil {
		if logf != nil {
			logf("sql: settings-not-locked (by-path)")
		}
		return blackbox.Config{}, errSQLSettingsNotLocked
	}
	return blackbox.LoadConfig(path)
}

// sqlStopLimit and hostStopLimit are how long a stop waits for the SQL runner and for the recorder to end. Tests shorten them.
var (
	sqlStopLimit  = blackbox.ServiceStopLimit
	hostStopLimit = blackbox.ServiceStopLimit
)

// sqlOffLimit is how long a stop that gave up on its runner still tries to publish the off status: the same disk may be what hangs.
const sqlOffLimit = 2 * time.Second

// runHostService runs the recorder until ctx is done. A recorder that does not end in time after a stop is left behind (BL-1552): the
// process exits right after, and the next start finds the recordings as after a power cut.
func runHostService(ctx context.Context, d deps, o blackbox.HostOptions) error {
	ended, err := blackbox.EndRun(ctx, hostStopLimit, func() error { return d.hostRun(ctx, o) })
	if !ended && o.Log != nil {
		o.Log("recorder: stop-forced")
	}
	return err
}

// runSQLService loads the settings and runs the SQL runner until ctx is done.
// It never starts the host recorder or its status page: no HTTP in this mode.
// A clean stop publishes the off status (W8-04) so the host never keeps
// advertising an old enabled:true record after the service ends.
func runSQLService(ctx context.Context, p blackbox.Paths, d deps, logf func(string, ...any)) error {
	cfg, fellBack, err := loadSQLSettings(p.ConfigPath, d, logf)
	if err != nil {
		return err
	}
	ended, err := blackbox.EndRun(ctx, sqlStopLimit, func() error {
		return d.sqlRun(ctx, sqlRunOptions{Config: cfg, Dir: blackbox.SQLDataDir(cfg.Folder), Log: logf, FellBack: fellBack})
	})
	if !ended {
		if logf != nil {
			logf("sql: stop-forced")
		}
		off := make(chan struct{})
		go func() { defer close(off); _ = blackbox.PublishSQLStopped(cfg.Folder) }()
		select {
		case <-off:
		case <-time.After(sqlOffLimit):
		}
		return nil // a stop, not a failure: an error would have Windows start the service again
	}
	if err == nil {
		if perr := blackbox.PublishSQLStopped(cfg.Folder); perr != nil && logf != nil {
			logf("sql: status-off")
		}
	}
	return err
}

// runSQLForeground is the console form of the hidden sql-service command. It is
// DIAGNOSTIC wiring only (W10-11): production sampling runs exclusively inside
// the UnravisBlackboxSql service under its own virtual account, and the real
// runner refuses any other identity through the same folder/identity controls
// (bbsql.CheckFolderAccess). It serves no HTTP and uses the same fixed-sentence
// answer boundary as the other SQL commands.
func runSQLForeground(p blackbox.Paths, d deps, ans answer, stderr io.Writer) int {
	fmt.Fprintln(stderr, "sql-service console mode is diagnostic only; production runs as the UnravisBlackboxSql service.")
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	err := runSQLService(ctx, p, d, func(f string, a ...any) { fmt.Fprintf(stderr, f+"\n", a...) })
	if err != nil {
		return ans.failSQL(err)
	}
	return exitOK
}

// configShowText is the plain-text answer of "config show": the main limits, then one line per collector.
func configShowText(cfg blackbox.Config, states []blackbox.CollectorState) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s: every %d s, keeps %d days, at most %.1f GB, folder %s\n", cfg.Name, cfg.IntervalSeconds, cfg.KeepDays, cfg.MaxGB, cfg.Folder)
	b.WriteString(sqlShowText(cfg))
	b.WriteString(autoSnapshotShowText(cfg))
	if cfg.Privacy != nil && cfg.Privacy.ShowNames {
		b.WriteString("  privacy.showNames on (dependency names and addresses are readable in recordings, exports and support bundles)\n")
	} else {
		b.WriteString("  privacy.showNames off (" + blackbox.ShowNamesNotice + ")\n")
	}
	b.WriteString(servicesShowText(cfg, servicesWatchReport))
	fmt.Fprintf(&b, "  record.processScope %s\n", cfg.Record.ProcessScopeName())
	for _, s := range states {
		state := "on"
		switch {
		case s.Always:
			state = "on (always)"
		case !s.On:
			state = "off"
		}
		fmt.Fprintf(&b, "  %-18s %-8s %-12s every %3d s  %s\n", s.ID, s.Kind, state, s.EverySec, s.Title)
	}
	return strings.TrimRight(b.String(), "\n")
}

// sqlSettingsFallbackLine is the sql-status warning while the SQL service runs on the last-known-good settings (BL-1104).
const sqlSettingsFallbackLine = "The SQL service started on the last settings that worked, because its settings file was damaged. It keeps no query text while it runs like this. Repair the file, then restart the SQL service as administrator: net stop " + blackbox.SQLServiceName + ", then net start " + blackbox.SQLServiceName + "."

// sqlStatusObject is the "sql" object of `sql-status --json`: the words as they are, plus signIn and loginSavedAt when the recorder
// wrote them (blackbox.CapSQLSignInFacts). Both are a closed-set word or a time; neither holds a name, server or password. The words
// are marshalled first and the two keys added to that object, so the words keep whatever shape they have.
func sqlStatusObject(w blackbox.SQLWords, f blackbox.SQLFacts) any {
	if f.SignIn == "" && w.Runner.CrashReport == nil && !w.Runner.SettingsFallback {
		return w
	}
	b, err := json.Marshal(w)
	if err != nil {
		return w
	}
	var obj map[string]any
	if json.Unmarshal(b, &obj) != nil || obj == nil {
		return w
	}
	if w.Runner.SettingsFallback {
		obj["settingsFallback"] = "lkg"
	}
	if f.SignIn != "" {
		obj["signIn"] = f.SignIn
	}
	if w.Runner.CrashReport != nil {
		obj["crashReport"] = w.Runner.CrashReport
	}
	if f.LoginSavedAt != nil {
		obj["loginSavedAt"] = f.LoginSavedAt.UTC()
	}
	return obj
}

// sqlLastFailureLine prints the last SQL failure from fixed words only: the public code, the reason word and the UTC time.
func sqlLastFailureLine(w blackbox.SQLWords) string {
	var parts []string
	if w.Code != "" {
		parts = append(parts, w.Code)
	}
	if w.Reason != "" {
		parts = append(parts, "reason "+w.Reason)
	}
	if w.FailedAt != nil {
		parts = append(parts, w.FailedAt.UTC().Format(time.RFC3339))
	}
	return "last failure: " + strings.Join(parts, ", ")
}
