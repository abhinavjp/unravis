package blackbox

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"time"

	"api-audit-explorer/internal/bbmongo"
	"api-audit-explorer/internal/bbredis"
)

// This file is how Unravis changes the Blackbox on the PC it runs on (decision
// A38). Unravis itself never runs elevated. Each change is the Blackbox program
// run with --json, once, through an Elevator (a Windows permission prompt). The
// service logic is the Manager in service.go, which is tested with fakes; the
// only code here that touches the machine is the Elevator, and tests use a fake.

// Op is one thing the helper does.
type Op string

// Helper operations.
const (
	OpInstall  Op = "install"
	OpStart    Op = "start"
	OpStop     Op = "stop"
	OpApply    Op = "apply"
	OpRemove   Op = "remove"
	OpSnapshot Op = "snapshot"
	// OpBundle saves the last 2 hours of the recorder's own notes into one zip under <folder>\snapshots (BL-AUD-086, the doctor-journey
	// design's "Save a bundle for support"). It reads the settings and writes into the recordings folder, which install locks to
	// administrators, so it runs with Windows approval.
	OpBundle Op = "bundle"
	// OpUpdate replaces the installed recorder program with the one Unravis ships.
	OpUpdate Op = "update"
	// OpSQLSetup installs the SQL service when needed, saves the SQL login (or goes back to Windows sign-in) and can start the service.
	OpSQLSetup Op = "setup-sql"
	// OpEnableSQL clears the persisted off latch and starts and health-checks the installed SQL reader service.
	OpEnableSQL Op = "enable-sql"
	// OpRepairService sets the host recorder service to start automatically and restart after a failure.
	OpRepairService Op = "repair-service"
	// OpRepairSQLService sets the SQL reader service to start automatically and restart after a failure.
	OpRepairSQLService Op = "repair-sql-service"
	// OpClearSQLLogin deletes the saved SQL login.
	OpClearSQLLogin Op = "clear-sql-login"
	// OpSetRedisPassword tests a Redis password the key keeper holds and saves it sealed; OpClearRedisPassword deletes the saved one.
	OpSetRedisPassword   Op = "set-redis-password" //nolint:gosec // an operation name, not a credential
	OpClearRedisPassword Op = "clear-redis-password"
	// OpSetMongoCredentials tests a Mongo login the key keeper holds and saves it sealed; OpClearMongoCredentials deletes the saved one.
	OpSetMongoCredentials   Op = "set-mongo-credentials"   //nolint:gosec // an operation name, not a credential
	OpClearMongoCredentials Op = "clear-mongo-credentials" //nolint:gosec // an operation name, not a credential
)

// NeedsAdmin says whether Windows is asked before the operation runs. Every one is: even a snapshot, which changes nothing, reads the
// settings in the program folder and writes into the recordings folder, and install locks both to administrators (BL-1395).
func (Op) NeedsAdmin() bool { return true }

// NeedsGuard says whether the program is checked against the pinned build before
// the permission prompt. Install, apply and start fail closed: install and apply
// put new settings and a new service in place, and without the guard start would
// run whatever program sits at the given path elevated. Stop and remove
// stay unguarded, so a Blackbox that was installed by another version can always
// be stopped and removed (SEC-FIX-15).
//
// Update fails closed as well: it copies the program that is about to run into
// Program Files, so that program must be the pinned build.
//
// The support bundle (BL-AUD-086) changes no setting but still runs elevated, so it is
// guarded too: it always runs the program shipped beside Unravis, never an older one. The snapshot (BL-1395) is guarded for the same reason.
func (o Op) NeedsGuard() bool {
	return o == OpInstall || o == OpApply || o == OpStart || o == OpUpdate || o == OpSQLSetup || o == OpEnableSQL || o == OpRepairService || o == OpRepairSQLService || o == OpConfigRollback || o == OpConfigHistory || o == OpSetRedisPassword || o == OpSetMongoCredentials || o == OpBundle || o == OpSnapshot
}

// Failure reasons beyond the install and snapshot ones.
const (
	ReasonDeclined   = "declined"
	ReasonNoProgram  = "no-program"
	ReasonNotInstall = "not-installed"
	ReasonConfirm    = "confirm-name"
	ReasonInvalid    = "invalid-config"
	// ReasonHelperChanged: the Blackbox program is not the one Unravis shipped,
	// so no permission prompt was shown (SEC-01).
	ReasonHelperChanged = "helper-changed"
)

// ErrNoAnswer is a helper that ended without writing its answer.
var ErrNoAnswer = errors.New("the Blackbox program ended without an answer")

// ErrDeclined is a Windows permission prompt that was cancelled.
var ErrDeclined = errors.New("The Windows permission prompt was cancelled, so nothing was changed. Press the button again and choose Yes when Windows asks.")

// Elevator runs the Blackbox program and returns what it printed. With elevated
// set it asks Windows for administrator rights first and returns ErrDeclined when
// the person says no. The real one is in elevate_windows.go.
type Elevator interface {
	Run(ctx context.Context, exe string, args []string, elevated bool) ([]byte, error)
}

type windowsPermissionKey struct{}

// WithWindowsPermissionObserver reports when the runas call is waiting on
// Windows. The callback receives no helper arguments or credentials.
func WithWindowsPermissionObserver(ctx context.Context, observe func(bool)) context.Context {
	return context.WithValue(ctx, windowsPermissionKey{}, observe)
}

// HelperRequest is one call of the helper.
type HelperRequest struct {
	RollbackSeq      int  // config-rollback: the change to undo
	ConfirmQueryText bool // config-rollback: the person said yes to keeping query text again
	Op               Op
	Config           Config // install, apply and snapshot (snapshot reads the installed copy)
	KeepSettings     bool   // apply: refuse unless the installed settings still match Config
	DeleteRecordings bool   // remove
	ConfirmName      string // remove with DeleteRecordings: the name, typed

	// setup-sql: where the helper gets the SQL login, or SQLWindows to use Windows sign-in instead; SQLEnable starts the service when it is
	// set up. The login is either in a file the caller made (SQLLoginFile and its SHA-256: the helper only reads it and never writes or
	// deletes it) or held by the key keeper under a one-time id (SQLHandoverID, with the keeper's pipe name in SQLHandoverPipe): the helper
	// fetches it from the keeper itself, so the id on the command line is useless to anyone else and no file is ever made.
	SQLLoginFile    string
	SQLLoginSHA     string
	SQLHandoverID   string
	SQLHandoverPipe string
	SQLWindows      bool
	SQLEnable       bool

	// set-redis-password: the typed credential is held by the key keeper under a one-time id; only the id and the keeper's pipe name travel.
	RedisHandoverID   string
	RedisHandoverPipe string
	// RedisTLS is --redis-tls, --redis-ca-file and --redis-server-name: a mode word, the PATH of a CA file (never its text) and the name on
	// the certificate. All empty means no flag at all, so a setting saved before stays as it is.
	RedisTLS RedisTLS

	// set-mongo-credentials: the user and password are held by the key keeper under a one-time id; only the id, the pipe, the address (no
	// user or password in it), the authentication database and the accept flag travel.
	MongoHandoverID   string
	MongoHandoverPipe string
	MongoAddress      string
	MongoAuthDB       string
	MongoAcceptWide   bool
	// MongoTLS is --mongo-tls and --mongo-ca-file: a mode word and the PATH of a CA file (never its text).
	MongoTLS          MongoTLS
	MongoAcceptRemote bool
	MongoTestOnly     bool

	// AppLogin is a typed Mongo or Redis login that goes to the helper over a one-time private pipe the app serves (no key keeper on this
	// PC). It never reaches the command line: only the pipe name and the nonce do (AppPipe, AppNonce, set by do), in place of the keeper's
	// id and pipe.
	AppLogin          *HandoverLogin
	AppPipe, AppNonce string
}

// HelperAnswer is what the helper printed.
type HelperAnswer struct {
	// config history and config rollback (BL-1073).
	History *ConfigHistory `json:"history"`
	SQLNote string         `json:"sqlNote"`

	Stage      string         `json:"stage"`
	Warnings   []SetupWarning `json:"warnings"`
	WideWarned bool           `json:"wideWarned"`
	OK         bool           `json:"ok"`
	Reason     string         `json:"reason"`
	Message    string         `json:"message"`
	// Detail is the cause behind Message (a failed update only), as plain text.
	Detail string `json:"detail"`

	ReadKey    string `json:"readKey"`
	Service    string `json:"service"`
	Folder     string `json:"folder"`
	Port       int    `json:"port"`
	Name       string `json:"name"`
	ExePath    string `json:"exePath"`
	ConfigPath string `json:"configPath"`
	// Delivered is set by this program, never read from the helper: the login was written to the helper over the private pipe.
	Delivered bool `json:"-"`

	Restarted bool `json:"restarted"`
	// setup-sql
	SQLInstalled bool   `json:"installed"`
	LoginSaved   bool   `json:"loginSaved"`
	Started      bool   `json:"started"`
	GrantScript  string `json:"grantScript"`
	// LoginSavedAt is when the sealed SQL login was written (RFC3339 UTC), only for a SQL login. A time, never a name.
	LoginSavedAt string `json:"loginSavedAt"`
	// SQLSettingsUnlocked is apply's BL-139 warning (ApplyResult).
	SQLSettingsUnlocked bool   `json:"sqlSettingsUnlocked"`
	StartChanged        bool   `json:"startChanged"`
	RecoveryChanged     bool   `json:"recoveryChanged"`
	Updated             bool   `json:"updated"`
	WasRunning          bool   `json:"wasRunning"`
	OldHash             string `json:"oldHash"`
	NewHash             string `json:"newHash"`
	Version             string `json:"version"`
	ServiceRemoved      bool   `json:"serviceRemoved"`
	RecordingsDeleted   bool   `json:"recordingsDeleted"`
	FilesDeleted        int    `json:"filesDeleted"`
	SQLServiceRemoved   bool   `json:"sqlServiceRemoved"`
	Note                string `json:"note"`
	Dir                 string `json:"dir"`
	Bytes               int64  `json:"bytes"`
	Recordings          int    `json:"recordings"`
	Logs                int    `json:"logs"`
	// bundle: the zip, the list of files beside it, the zip's size and its SHA-256.
	Path     string `json:"path"`
	Manifest string `json:"manifest"`
	ZipBytes int64  `json:"zipBytes"`
	Files    int    `json:"files"`
	SHA256   string `json:"sha256"`
	// RemotePinSaved reports a sealed pin written by set-mongo-credentials.
	RemotePinSaved      bool `json:"remotePinSaved"`
	RemoteAuditRecorded bool `json:"remoteAuditRecorded"`
	// Databases is set-mongo-credentials' count of databases the login can see.
	Databases int `json:"databases"`
}

// ThisPCError is a change that did not happen. Message is the plain sentence
// shown to the person; Reason is one of the install or snapshot reasons or one of
// the Reason* constants above.
type ThisPCError struct {
	Stage   string
	Reason  string
	Message string
	Cause   error
}

func (e *ThisPCError) Error() string { return e.Message }
func (e *ThisPCError) Unwrap() error { return e.Cause }

// ThisPC changes the Blackbox on this PC.
type ThisPC struct {
	Elev    Elevator
	Program string // path of unravis-blackbox.exe to run
	// TempRoot is where the short-lived settings file goes ("" is the user temp).
	TempRoot string
	// Guard, when set, checks the program before an administrator prompt is shown
	// (SEC-01: the prompt would otherwise run whatever sits in that file). It
	// returns a release function that is called when the call ends: on Windows
	// the file stays locked against changes until then. An error stops the call.
	Guard func(program string) (release func(), err error)
	// NewHandoverPipe makes the one-shot private pipe for a typed login ("" nonce is never passed). Nil means the real one (Windows only).
	// A test seam.
	NewHandoverPipe func(nonce string, l HandoverLogin) (HandoverPipe, error)
	// Audit is the Manager that writes the administrator history line for a skipped certificate check (AuditLocalCertSkip). Nil means
	// the line cannot be written here: AuditLocalCertSkip then fails and the server falls back to the app-side log event.
	Audit *Manager
}

// AuditLocalCertSkip records, in the recorder's administrator history, that the certificate check was skipped for a database on this PC.
// It delegates to Manager.AuditLocalCertSkip; the detail is the kind, the address and the mode alone.
func (p *ThisPC) AuditLocalCertSkip(kind, address, mode string) error {
	if p == nil || p.Audit == nil {
		return errLocalCertSkip
	}
	return p.Audit.AuditLocalCertSkip(kind, address, mode)
}

// HelperArgs are the command line of one call. The settings travel in a file
// (cfgPath), never in the arguments, so nothing but plain flags is on the line.
// For apply the file is only the carrier of the new settings: the helper saves
// them to the installed config path it works out itself, exactly as install
// does, so the protocol needs no extra flag and stays backward compatible.
func HelperArgs(req HelperRequest, cfgPath string) []string {
	if req.Op == OpConfigHistory || req.Op == OpConfigRollback {
		return configHelperArgs(req)
	}
	args := []string{string(req.Op), "--json"}
	switch req.Op {
	case OpBundle:
		// The window is fixed: the design's bundle is always the last 2 hours. Nothing from the request reaches the command line.
		args = append(args, "--since", BundleSinceForSupport)
	case OpInstall, OpApply:
		args = append(args, "--config", cfgPath)
		if req.Op == OpApply && req.KeepSettings {
			args = append(args, "--keep-settings")
		}
	case OpSQLSetup:
		switch {
		case req.SQLWindows:
			args = append(args, "--windows-signin")
		case req.SQLHandoverID != "":
			args = append(args, "--login-handover", req.SQLHandoverID, "--keeper-pipe", req.SQLHandoverPipe)
		default:
			args = append(args, "--login-file", req.SQLLoginFile, "--login-sha256", req.SQLLoginSHA)
		}
		if req.SQLEnable {
			args = append(args, "--enable")
		}
	case OpSetRedisPassword:
		if req.AppPipe != "" {
			args = append(args, "--app-pipe", req.AppPipe, "--handover-nonce", req.AppNonce)
		} else {
			args = append(args, "--secret-handover", req.RedisHandoverID, "--keeper-pipe", req.RedisHandoverPipe)
		}
		if req.RedisTLS.Mode != "" {
			args = append(args, "--redis-tls", req.RedisTLS.Mode)
		}
		if req.RedisTLS.CAFile != "" {
			args = append(args, "--redis-ca-file", req.RedisTLS.CAFile)
		}
		if req.RedisTLS.ServerName != "" {
			args = append(args, "--redis-server-name", req.RedisTLS.ServerName)
		}
		if req.RedisTLS.Address != "" {
			args = append(args, "--redis-address", req.RedisTLS.Address)
		} else if req.RedisTLS.ThisPCPort != 0 {
			args = append(args, "--redis-address", "127.0.0.1:"+strconv.Itoa(req.RedisTLS.ThisPCPort))
		}
		if req.RedisTLS.AcceptRemote {
			args = append(args, "--accept-remote")
		}
	case OpSetMongoCredentials:
		if req.AppPipe != "" {
			args = append(args, "--app-pipe", req.AppPipe, "--handover-nonce", req.AppNonce, "--mongo-address", req.MongoAddress, "--auth-db", req.MongoAuthDB)
		} else {
			args = append(args, "--secret-handover", req.MongoHandoverID, "--keeper-pipe", req.MongoHandoverPipe, "--mongo-address", req.MongoAddress, "--auth-db", req.MongoAuthDB)
		}
		if req.MongoAcceptWide {
			args = append(args, "--accept-wide")
		}
		if req.MongoAcceptRemote {
			args = append(args, "--accept-remote")
		}
		if req.MongoTestOnly {
			args = append(args, "--test-only")
		}
		if req.MongoTLS.Mode != "" {
			args = append(args, "--mongo-tls", req.MongoTLS.Mode)
		}
		if req.MongoTLS.CAFile != "" {
			args = append(args, "--mongo-ca-file", req.MongoTLS.CAFile)
		}
	case OpRemove:
		if req.DeleteRecordings {
			args = append(args, "--delete-recordings", "--confirm-name", req.ConfirmName)
		}
	case OpEnableSQL, OpRepairService, OpRepairSQLService:
		// No extra flags: nothing from the caller reaches the command line.
	}
	return args
}

// ParseHelperAnswer reads the helper's JSON line. Anything else, including an
// empty answer, is a failure with a plain message, never a success.
func ParseHelperAnswer(out []byte) (HelperAnswer, error) {
	lines := bytes.Split(out, []byte("\n"))
	for i := len(lines) - 1; i >= 0; i-- {
		l := bytes.TrimSpace(lines[i])
		if len(l) == 0 || l[0] != '{' {
			continue
		}
		var a HelperAnswer
		if err := json.Unmarshal(l, &a); err != nil {
			break
		}
		return a, nil
	}
	return HelperAnswer{}, &ThisPCError{Reason: string(ReasonOther), Message: "The Blackbox program gave no readable answer, so Unravis cannot tell whether the change happened. Check the Blackbox status and try again."}
}

// failure turns a helper answer that said no into an error with a plain message.
func failure(a HelperAnswer) error {
	msg := strings.TrimSpace(a.Message)
	reason := a.Reason
	if reason == "" {
		reason = string(ReasonOther)
	}
	switch reason {
	case string(ReasonNoAdmin):
		msg = ErrNotAdmin.Error()
	case ReasonNotInstall:
		if msg == "" {
			msg = ErrNotInstalled.Error()
		}
	case ReasonConfirm:
		msg = ErrConfirmName.Error()
	}
	if msg == "" {
		msg = GenericFailure
	}
	te := &ThisPCError{Reason: reason, Stage: a.Stage, Message: msg}
	if d := strings.TrimSpace(a.Detail); d != "" {
		te.Cause = errors.New(d)
	}
	return te
}

// FailureWords is the plain explanation and the next step for each reason, as the
// wizard and the status screen show them (wireframe 36).
func FailureWords(reason string) (what, next string) {
	switch reason {
	case string(ReasonNoAdmin):
		return "This account cannot approve administrator changes.", "Sign in as an administrator, or use the pack and set the Blackbox up on the server by hand."
	case string(ReasonExists):
		return "A Blackbox service is already installed on this PC.", "Open it from the list, or remove it first."
	case string(ReasonPortBusy):
		return "The status port is used by another program.", "Pick another port in the settings and try again."
	case string(ReasonFolder):
		return "The recordings folder cannot be written to, or the drive has too little free space.", "Pick another folder or free some space."
	case string(ReasonAntivirus):
		return "Antivirus stopped the Blackbox from starting.", "Allow the Blackbox in your antivirus, then try again."
	case ReasonDeclined:
		return "The Windows permission prompt was cancelled.", "Nothing was changed. Press the button again and choose Yes."
	case ReasonNoProgram:
		return "The Blackbox program is missing.", "Reinstall Unravis to restore the Blackbox program."
	case ReasonNotInstall:
		return "No Blackbox is installed on this PC.", "Install one first."
	case ReasonConfirm:
		return "The name typed does not match.", "Type the Blackbox name exactly to delete its recordings."
	case ReasonInvalid:
		return "The settings are not valid.", "Check the settings and try again."
	case string(ReasonSaveFailed):
		return "The new settings could not be saved.", "Nothing was changed. Try again. If it keeps happening, check that the Blackbox program folder is not locked by another program."
	case string(ReasonRestartFailed):
		return "The recorder did not restart with the new settings.", "The previous settings were put back. Try again, and check the Blackbox status if it keeps happening."
	case string(ReasonUpdateFailed):
		return "The recorder could not be updated.", "Your recordings and settings were not touched. Try again, and check the Blackbox status if it keeps happening."
	case string(ReasonFolderUnsafe):
		return "The recordings folder is not a safe place for the Blackbox.", "Choose a new, empty folder on a local drive, such as " + DefaultFolder + ", then try again."
	case ReasonHandoverFailed:
		return handoverFailedWhat, handoverFailedNext
	case ReasonHelperChanged:
		return "The Blackbox program is not the one that came with Unravis, so it was not started.", "Nothing was changed. Reinstall Unravis to restore the program, then try again."
	case string(ReasonRemoveFailed):
		return "The Blackbox could not be removed completely.", "Close any program that has the recordings open, then remove it again. The status shows what is still installed."
	case string(SnapDriveFull):
		return "The drive is full, so the snapshot was not written.", "Free some space or pick another folder. The recordings are untouched."
	case string(SnapFileOpen):
		return "A recording file was locked by another program.", "Try again in a minute. The recordings are untouched."
	}
	return GenericFailure, "Check the Blackbox status to see what state it is in, then try again."
}

// GenericFailure is the words for a failure with no reason of its own.
const GenericFailure = "The change did not finish."

func (t *ThisPC) check() error {
	if t == nil || t.Elev == nil {
		return &ThisPCError{Reason: ReasonNoProgram, Message: "Changing the Blackbox on this PC is not available in this build."}
	}
	if t.Program == "" {
		return &ThisPCError{Reason: ReasonNoProgram, Message: ErrNoProgram.Error(), Cause: ErrNoProgram}
	}
	return nil
}

// do runs one request and returns the helper's answer when it said yes.
func (t *ThisPC) do(ctx context.Context, req HelperRequest) (HelperAnswer, error) {
	if err := t.check(); err != nil {
		return HelperAnswer{}, err
	}
	if req.Op == OpEnableSQL && !reflect.DeepEqual(req, HelperRequest{Op: OpEnableSQL}) {
		return HelperAnswer{}, &ThisPCError{Reason: ReasonInvalid, Message: "enable-sql takes no extra settings."}
	}
	if req.Op == OpRepairService && !reflect.DeepEqual(req, HelperRequest{Op: OpRepairService}) {
		return HelperAnswer{}, &ThisPCError{Reason: ReasonInvalid, Message: "repair-service takes no extra settings."}
	}
	if req.Op == OpBundle && !reflect.DeepEqual(req, HelperRequest{Op: OpBundle}) {
		return HelperAnswer{}, &ThisPCError{Reason: ReasonInvalid, Message: "bundle takes no extra settings."}
	}
	if req.Op == OpSnapshot && !reflect.DeepEqual(req, HelperRequest{Op: OpSnapshot}) {
		return HelperAnswer{}, &ThisPCError{Reason: ReasonInvalid, Message: "snapshot takes no extra settings."}
	}
	if req.Op == OpRepairSQLService && !reflect.DeepEqual(req, HelperRequest{Op: OpRepairSQLService}) {
		return HelperAnswer{}, &ThisPCError{Reason: ReasonInvalid, Message: "repair-sql-service takes no extra settings."}
	}
	if req.DeleteRecordings && (req.ConfirmName == "" || req.ConfirmName != req.Config.Name) {
		// Caught here so a typo never costs a permission prompt.
		return HelperAnswer{}, &ThisPCError{Reason: ReasonConfirm, Message: ErrConfirmName.Error(), Cause: ErrConfirmName}
	}
	if req.SQLLoginFile != "" {
		// The helper only reads the login file, which the app wrote itself (a login the person typed, or one a per-user Unravis holds): it is
		// removed here when the call ends, however it ends. A login the key keeper holds is never in a file (SQLHandoverID).
		defer removeLoginFile(req.SQLLoginFile)
	}
	cfgPath := ""
	cfgSum := ""
	if req.Op == OpInstall || req.Op == OpApply {
		if err := req.Config.Validate(); err != nil {
			return HelperAnswer{}, &ThisPCError{Reason: ReasonInvalid, Message: err.Error(), Cause: err}
		}
		data, err := req.Config.Marshal()
		if err != nil {
			return HelperAnswer{}, &ThisPCError{Reason: string(ReasonOther), Message: err.Error(), Cause: err}
		}
		dir, err := os.MkdirTemp(t.TempRoot, "unravis-bb-")
		if err != nil {
			return HelperAnswer{}, &ThisPCError{Reason: string(ReasonOther), Message: "Unravis could not make a temporary folder for the settings.", Cause: err}
		}
		defer os.RemoveAll(dir)
		cfgPath = filepath.Join(dir, ConfigFileName)
		if err := os.WriteFile(cfgPath, data, 0o600); err != nil {
			return HelperAnswer{}, &ThisPCError{Reason: string(ReasonOther), Message: "Unravis could not write the settings for the helper.", Cause: err}
		}
		// SEC-05, SEC-FIX-07: the hash is of the bytes written above, held in
		// memory, never of a second read of the file. The helper refuses a file
		// that is not these bytes.
		sum := sha256.Sum256(data)
		cfgSum = hex.EncodeToString(sum[:])
	}
	args := HelperArgs(req, cfgPath)
	if cfgPath != "" {
		args = append(args, "--config-sha256", cfgSum)
	}
	if t.Guard != nil && req.Op.NeedsGuard() {
		release, gerr := t.Guard(t.Program)
		if gerr != nil {
			return HelperAnswer{}, &ThisPCError{Reason: ReasonHelperChanged, Message: "The Blackbox program is not the one that came with Unravis, so no permission prompt was shown and nothing was changed. Reinstall Unravis to restore it, then try again.", Cause: gerr}
		}
		if release != nil {
			defer release()
		}
	}
	var pipe HandoverPipe
	if req.AppLogin != nil {
		var perr error
		if pipe, args, perr = t.handoverPipe(&req, args); perr != nil {
			return HelperAnswer{}, &ThisPCError{Reason: ReasonHandoverFailed, Message: handoverFailedWhat, Cause: perr}
		}
		defer func() { _ = pipe.Close() }()
		req.AppLogin = nil
	}
	var out []byte
	var err error
	if pipe != nil {
		// handoverPipe has checked that the elevator can serve it.
		out, err = t.Elev.(HandoverElevator).RunHandover(ctx, t.Program, args, pipe)
	} else {
		out, err = t.Elev.Run(ctx, t.Program, args, req.Op.NeedsAdmin())
	}
	if err != nil {
		if errors.Is(err, ErrDeclined) {
			return HelperAnswer{}, &ThisPCError{Reason: ReasonDeclined, Message: ErrDeclined.Error(), Cause: err}
		}
		return HelperAnswer{}, &ThisPCError{Reason: string(ReasonOther), Message: startFailureWords(err), Cause: err}
	}
	a, err := ParseHelperAnswer(out)
	if err != nil {
		return HelperAnswer{}, err
	}
	if pipe != nil {
		a.Delivered = pipe.Delivered()
	}
	if !a.OK {
		return a, failure(a)
	}
	return a, nil
}

// handoverPipe makes the one-shot pipe for req.AppLogin and returns it with the command line that names it (and the nonce). It fails
// before any permission prompt when the elevator cannot serve a pipe.
func (t *ThisPC) handoverPipe(req *HelperRequest, args []string) (HandoverPipe, []string, error) {
	if _, ok := t.Elev.(HandoverElevator); !ok {
		return nil, args, ErrHandoverUnsupported
	}
	nonce, err := newNonce()
	if err != nil {
		return nil, args, err
	}
	mk := t.NewHandoverPipe
	if mk == nil {
		mk = newHandoverPipe
	}
	pipe, err := mk(nonce, *req.AppLogin)
	if err != nil {
		return nil, args, err
	}
	req.AppPipe, req.AppNonce = pipe.Name(), nonce
	return pipe, HelperArgs(*req, ""), nil
}

// removeLoginFile wipes and removes a login file, and its folder when Unravis made one just for it.
func removeLoginFile(path string) {
	if fi, err := os.Lstat(path); err == nil && fi.Mode().IsRegular() && fi.Size() <= 8<<10 {
		_ = os.WriteFile(path, make([]byte, fi.Size()), 0o600)
	}
	_ = os.Remove(path)
}

// startFailureWords is the plain sentence for a Blackbox program that Windows
// could not start. The OS error text stays in Cause: it names paths and codes
// that mean nothing to the person.
func startFailureWords(err error) string {
	switch {
	case errors.Is(err, ErrNoAnswer):
		return "The Blackbox program ended without an answer. The change may or may not have happened: check the Blackbox status before trying again."
	case errors.Is(err, os.ErrNotExist):
		return "Windows could not find the Blackbox program, so nothing was changed. Reinstall Unravis, or put unravis-blackbox.exe next to it."
	case errors.Is(err, os.ErrPermission):
		return "Windows would not let the Blackbox program start, so nothing was changed. Antivirus may be blocking unravis-blackbox.exe: allow it, then try again."
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
		return "The Blackbox program did not finish in time. The change may or may not have happened: check the Blackbox status before trying again."
	}
	return "Windows could not start the Blackbox program, so nothing was changed. Antivirus or a Windows policy may be blocking it. Allow unravis-blackbox.exe, then try again."
}

// InstallOutcome is a finished install. ReadKey is the one time the key is known:
// the caller seals it at once and drops it, and it is never shown or logged.
type InstallOutcome struct {
	Warnings   []SetupWarning
	ReadKey    string
	Name       string
	Folder     string
	Port       int
	ExePath    string
	ConfigPath string
}

// Install installs the Blackbox service on this PC with the settings given.
func (t *ThisPC) Install(ctx context.Context, cfg Config) (InstallOutcome, error) {
	a, err := t.do(ctx, HelperRequest{Op: OpInstall, Config: cfg})
	if err != nil {
		return InstallOutcome{}, err
	}
	if a.ReadKey == "" {
		return InstallOutcome{}, &ThisPCError{Reason: string(ReasonOther), Message: "The Blackbox installed but gave no read key, so Unravis cannot read it. Remove it and install again."}
	}
	return InstallOutcome{Warnings: a.Warnings, ReadKey: a.ReadKey, Name: a.Name, Folder: a.Folder, Port: a.Port, ExePath: a.ExePath, ConfigPath: a.ConfigPath}, nil
}

// SQLSetupOutcome is a finished setup-sql as the helper answered it.
type SQLSetupOutcome struct {
	Warnings    []SetupWarning
	Installed   bool   // the SQL service was installed by this call
	LoginSaved  bool   // a SQL login is now saved (false: Windows sign-in)
	Started     bool   // the SQL service was started
	GrantScript string // with Windows sign-in: what the owner runs in SSMS first
	// LoginSavedAt is when the recorder says it sealed the login, in UTC. Zero when it said nothing or said something that is not a time.
	LoginSavedAt time.Time
}

// parseLoginSavedAt reads the helper's loginSavedAt leniently: a missing or bad value is the zero time, never an error, so an older
// helper (which prints none) still finishes a set-up.
func parseLoginSavedAt(raw string) time.Time {
	t, err := time.Parse(time.RFC3339, strings.TrimSpace(raw))
	if err != nil || t.IsZero() {
		return time.Time{}
	}
	return t.UTC()
}

// SetupSQLHandover is SetupSQL for a saved login the key keeper holds: the helper fetches it from the keeper over the keeper's pipe with
// the one-time id, so the login is in no file and never reaches this process.
func (t *ThisPC) SetupSQLHandover(ctx context.Context, handoverID, keeperPipe string, enable bool) (SQLSetupOutcome, error) {
	if handoverID == "" {
		return SQLSetupOutcome{}, &ThisPCError{Reason: ReasonInvalid, Message: "There is no saved login to hand to the Blackbox."}
	}
	a, err := t.do(ctx, HelperRequest{Op: OpSQLSetup, SQLHandoverID: handoverID, SQLHandoverPipe: keeperPipe, SQLEnable: enable})
	if err != nil {
		return SQLSetupOutcome{}, err
	}
	return SQLSetupOutcome{Warnings: a.Warnings, Installed: a.SQLInstalled, LoginSaved: a.LoginSaved, Started: a.Started, GrantScript: a.GrantScript, LoginSavedAt: parseLoginSavedAt(a.LoginSavedAt)}, nil
}

// SetupSQL turns SQL collection on: one administrator prompt. Give loginFile and its SHA-256 for a SQL login, or windows for Windows
// sign-in; enable starts the service (with Windows sign-in only after the owner ran the grant). The file is removed when the call ends.
func (t *ThisPC) SetupSQL(ctx context.Context, loginFile, loginSHA string, windows, enable bool) (SQLSetupOutcome, error) {
	a, err := t.do(ctx, HelperRequest{Op: OpSQLSetup, SQLLoginFile: loginFile, SQLLoginSHA: loginSHA, SQLWindows: windows, SQLEnable: enable})
	if err != nil {
		return SQLSetupOutcome{}, err
	}
	return SQLSetupOutcome{Warnings: a.Warnings, Installed: a.SQLInstalled, LoginSaved: a.LoginSaved, Started: a.Started, GrantScript: a.GrantScript, LoginSavedAt: parseLoginSavedAt(a.LoginSavedAt)}, nil
}

// EnableSQL clears the persisted off latch and starts and health-checks the
// already installed SQL reader service. It never installs the service, never
// touches a saved SQL login, and never runs SQL or the grant.
func (t *ThisPC) EnableSQL(ctx context.Context) (SQLSetupOutcome, error) {
	a, err := t.do(ctx, HelperRequest{Op: OpEnableSQL})
	if err != nil {
		return SQLSetupOutcome{}, err
	}
	return SQLSetupOutcome{Started: a.Started, Warnings: a.Warnings}, nil
}

// RepairOutcome says what a service repair changed.
type RepairOutcome struct {
	StartChanged    bool
	RecoveryChanged bool
}

// RepairService sets the host recorder service to start automatically and restart
// after a failure. It does not change any other field and does not start or stop it.
func (t *ThisPC) RepairService(ctx context.Context) (RepairOutcome, error) {
	a, err := t.do(ctx, HelperRequest{Op: OpRepairService})
	if err != nil {
		return RepairOutcome{}, err
	}
	return RepairOutcome{StartChanged: a.StartChanged, RecoveryChanged: a.RecoveryChanged}, nil
}

// RepairSQLService sets the SQL reader service to start automatically and restart
// after a failure. It does not change any other field, does not start or stop it,
// and leaves SQL settings, locks and install record untouched.
func (t *ThisPC) RepairSQLService(ctx context.Context) (RepairOutcome, error) {
	a, err := t.do(ctx, HelperRequest{Op: OpRepairSQLService})
	if err != nil {
		return RepairOutcome{}, err
	}
	return RepairOutcome{StartChanged: a.StartChanged, RecoveryChanged: a.RecoveryChanged}, nil
}

// ClearSQLLogin deletes the saved SQL login. The SQL service goes back to Windows sign-in at its next start.
func (t *ThisPC) ClearSQLLogin(ctx context.Context) error {
	_, err := t.do(ctx, HelperRequest{Op: OpClearSQLLogin})
	return err
}

// SetRedisPassword has the helper fetch the Redis credential the key keeper holds under the one-time id, test it against Redis and save it
// sealed. The credential is on no command line and in no file.
func (t *ThisPC) SetRedisPassword(ctx context.Context, handoverID, keeperPipe string, tl RedisTLS) error {
	if handoverID == "" {
		return &ThisPCError{Reason: ReasonInvalid, Message: "There is no Redis password to hand to the Blackbox."}
	}
	if err := redisHelperTLS(tl); err != nil {
		return err
	}
	_, err := t.do(ctx, HelperRequest{Op: OpSetRedisPassword, RedisHandoverID: handoverID, RedisHandoverPipe: keeperPipe, RedisTLS: tl})
	return err
}

// RedisTLS is the Redis encryption setting handed to the helper: Mode is "", off, system, custom or insecure; CAFile is the absolute path
// of a CA certificate file, only with custom; ServerName is the name on Redis's certificate (required with system and custom). The helper
// reads the file itself (an administrator action); the text never travels here. Address is empty for the Redis on this machine (dialled on
// 127.0.0.1), or the canonical host:port of another server, with AcceptRemote when the person accepted its warning (BL-1196).
type RedisTLS struct {
	Mode         string
	CAFile       string
	ServerName   string
	Address      string
	AcceptRemote bool
	// ThisPCPort, when set, names this PC's Redis on purpose (127.0.0.1 and this port). It is needed only to go back from a Redis on
	// another server: the helper refuses a password with no address while one is saved (BL-1205). Never with Address.
	ThisPCPort int
}

// RedisTLSValid says whether tl is a setting the helper would take (the same rule as the helper's flags). The empty setting is valid: no flag.
func RedisTLSValid(tl RedisTLS) bool {
	if !bbredis.ValidTLSMode(tl.Mode) {
		return false
	}
	switch tl.Mode {
	case "":
		return tl.CAFile == "" && tl.ServerName == ""
	case bbredis.TLSModeOff:
		return tl.CAFile == "" && tl.ServerName == ""
	case bbredis.TLSModeSystem:
		return tl.CAFile == "" && bbredis.ValidServerName(tl.ServerName)
	case bbredis.TLSModeCustom:
		return MongoCAPathOK(tl.CAFile) && bbredis.ValidServerName(tl.ServerName)
	}
	return tl.CAFile == "" && (tl.ServerName == "" || bbredis.ValidServerName(tl.ServerName)) // insecure
}

// redisHelperTLS refuses a TLS setting the helper could not take, with the same fixed reason the helper would give.
func redisHelperTLS(tl RedisTLS) error {
	if tl.Address != "" && !bbmongo.ValidPinnedAddress(tl.Address) {
		return &ThisPCError{Reason: ReasonInvalid, Message: "The Redis address is not valid."}
	}
	if tl.ThisPCPort < 0 || tl.ThisPCPort > 65535 || tl.ThisPCPort != 0 && (tl.Address != "" || tl.AcceptRemote) {
		return &ThisPCError{Reason: ReasonInvalid, Message: "The Redis address is not valid."}
	}
	if !RedisTLSValid(tl) {
		return &ThisPCError{Reason: ReasonInvalid, Message: "The Redis encryption setting is not valid."}
	}
	return nil
}

// ClearRedisPassword deletes the saved Redis password.
func (t *ThisPC) ClearRedisPassword(ctx context.Context) error {
	_, err := t.do(ctx, HelperRequest{Op: OpClearRedisPassword})
	return err
}

// maxMongoDatabases is the largest database count taken from the helper's answer.
const maxMongoDatabases = 9999

// SetMongoCredentials has the helper fetch the Mongo user and password the key keeper holds under the one-time id, test them against the
// Mongo on this PC and save them sealed. Neither is on a command line or in a file. It returns the number of databases the login can see,
// clamped to 0..9999. An empty authDB means the helper's default.
func (t *ThisPC) SetMongoCredentials(ctx context.Context, handoverID, keeperPipe, address, authDB string, acceptWide bool, tl MongoTLS) (int, error) {
	a, err := t.RunMongoCredential(ctx, HelperRequest{MongoHandoverID: handoverID, MongoHandoverPipe: keeperPipe,
		MongoAddress: address, MongoAuthDB: authDB, MongoAcceptWide: acceptWide, MongoTLS: tl})
	return a.Databases, err
}

// RunMongoCredential tests or saves using the same elevated helper and one-time handover for both actions.
func (t *ThisPC) RunMongoCredential(ctx context.Context, req HelperRequest) (HelperAnswer, error) {
	if req.AppLogin == nil && req.MongoHandoverID == "" {
		return HelperAnswer{}, &ThisPCError{Reason: ReasonInvalid, Message: "There is no Mongo login to hand to the Blackbox."}
	}
	address, aerr := mongoHelperAddress(req.MongoAddress, req.MongoAuthDB)
	if aerr == nil {
		aerr = mongoHelperTLS(req.MongoTLS)
	}
	if aerr != nil {
		return HelperAnswer{}, aerr
	}
	req.Op, req.MongoAddress = OpSetMongoCredentials, address
	a, err := t.do(ctx, req)
	if err != nil {
		return HelperAnswer{Delivered: a.Delivered}, err
	}
	a.Databases = min(max(a.Databases, 0), maxMongoDatabases)
	return a, nil
}

// MongoTLS is the encryption setting handed to the helper: Mode is "", off, system, custom or insecure; CAFile is the absolute path of
// a CA certificate file, only with custom. The helper reads the file itself (an administrator action); the text never travels here.
type MongoTLS struct {
	Mode   string
	CAFile string
}

// MongoCAPathOK says whether p can be a CA file path: a local drive path (C:... or C:/...), at most 260 characters, no control
// character. A UNC path, a \? or \. path, a rooted path and a stream name are refused: the helper runs elevated and must not open
// a network share or a device.
func MongoCAPathOK(p string) bool {
	if p == "" || len(p) > 260 || strings.ContainsFunc(p, func(r rune) bool { return r < 0x20 || r == 0x7f }) {
		return false
	}
	if len(p) < 3 || strings.Contains(p[2:], ":") { // no stream name (C:\x:stream)
		return false
	}
	return p[1] == ':' && (p[2] == '\\' || p[2] == '/') && (p[0]|0x20 >= 'a' && p[0]|0x20 <= 'z')
}

// mongoHelperTLS refuses a TLS setting the helper could not take, with the same fixed reason the helper would give.
func mongoHelperTLS(tl MongoTLS) error {
	bad := !bbmongo.ValidTLSMode(tl.Mode) || (tl.CAFile != "" && tl.Mode != bbmongo.TLSModeCustom) ||
		(tl.Mode == bbmongo.TLSModeCustom && !MongoCAPathOK(tl.CAFile))
	if bad {
		return &ThisPCError{Reason: ReasonInvalid, Message: "The Mongo encryption setting is not valid."}
	}
	return nil
}

// mongoHelperAddress checks the address and login database and returns the address in the form the helper's command line carries.
func mongoHelperAddress(address, authDB string) (string, error) {
	host, port, perr := bbmongo.ParseAddress(address)
	if perr != nil || (authDB != "" && !bbmongo.ValidAuthDB(authDB)) {
		return "", &ThisPCError{Reason: ReasonInvalid, Message: "The Mongo address or authentication database is not valid. Use host:port, without a user name or password."}
	}
	return bbmongo.Address(host, port), nil
}

// SetMongoCredentialsPipe is SetMongoCredentials for a PC with no key keeper: the typed login is served to the helper once over a private
// pipe (see handover_pipe.go) instead of being fetched from the keeper. The address stays on the command line, so a forged login can only
// be tested against this PC. delivered says whether the login was written to the helper (for the audit line); it is never the login.
func (t *ThisPC) SetMongoCredentialsPipe(ctx context.Context, user, password, address, authDB string, acceptWide bool, tl MongoTLS) (databases int, delivered bool, err error) {
	a, err := t.RunMongoCredential(ctx, HelperRequest{AppLogin: &HandoverLogin{Kind: HandoverMongo, User: user, Password: password},
		MongoAddress: address, MongoAuthDB: authDB, MongoAcceptWide: acceptWide, MongoTLS: tl})
	return a.Databases, a.Delivered, err
}

// SetRedisPasswordPipe is SetRedisPassword for a PC with no key keeper (see SetMongoCredentialsPipe). user may be empty.
func (t *ThisPC) SetRedisPasswordPipe(ctx context.Context, user, password string, tl RedisTLS) (delivered bool, err error) {
	if err := redisHelperTLS(tl); err != nil {
		return false, err
	}
	a, err := t.do(ctx, HelperRequest{Op: OpSetRedisPassword, AppLogin: &HandoverLogin{Kind: HandoverRedis, User: user, Password: password, Address: tl.Address}, RedisTLS: tl})
	return a.Delivered, err
}

// ClearMongoCredentials deletes the saved Mongo login.
func (t *ThisPC) ClearMongoCredentials(ctx context.Context) error {
	_, err := t.do(ctx, HelperRequest{Op: OpClearMongoCredentials})
	return err
}

// Start starts the service.
func (t *ThisPC) Start(ctx context.Context) error {
	_, err := t.do(ctx, HelperRequest{Op: OpStart})
	return err
}

// Stop stops the service. The recordings are kept.
func (t *ThisPC) Stop(ctx context.Context) error {
	_, err := t.do(ctx, HelperRequest{Op: OpStop})
	return err
}

// Apply saves new settings to the installed blackbox.json and restarts the
// service. The settings travel in a short-lived file, but the helper saves them
// to the installed copy the service reads, so the selection outlives the
// temporary file. It reports whether it restarted (a stopped Blackbox applies
// them at its next start) and whether the SQL service's settings lock could not
// be put back after the save (BL-139).
func (t *ThisPC) Apply(ctx context.Context, cfg Config) (ApplyOutcome, error) {
	a, err := t.do(ctx, HelperRequest{Op: OpApply, Config: cfg})
	return ApplyOutcome{Restarted: a.Restarted, SQLSettingsUnlocked: a.SQLSettingsUnlocked}, err
}

// ApplyKeep is Apply with --keep-settings, so the helper refuses unless the
// installed settings still match cfg.
func (t *ThisPC) ApplyKeep(ctx context.Context, cfg Config) (ApplyOutcome, error) {
	a, err := t.do(ctx, HelperRequest{Op: OpApply, Config: cfg, KeepSettings: true})
	return ApplyOutcome{Restarted: a.Restarted, SQLSettingsUnlocked: a.SQLSettingsUnlocked}, err
}

// ApplyOutcome is a finished apply as the helper answered it.
type ApplyOutcome struct {
	Restarted           bool
	SQLSettingsUnlocked bool
}

// UpdateOutcome is a finished update. Updated is false when the installed
// recorder already was the one Unravis ships (nothing was stopped or restarted).
type UpdateOutcome struct {
	Updated    bool
	WasRunning bool
	Restarted  bool
	// OldHash and NewHash are the first 12 characters of the program hashes
	// (OldHash is empty when the installed program was missing). NewVersion is the
	// version the new program reports ("dev" for a local build).
	OldHash    string
	NewHash    string
	NewVersion string
}

// Update replaces the installed recorder program with the one that came with
// Unravis and restarts the recorder if it was running. Settings, key and
// recordings are kept. One administrator prompt.
func (t *ThisPC) Update(ctx context.Context) (UpdateOutcome, error) {
	a, err := t.do(ctx, HelperRequest{Op: OpUpdate})
	if err != nil {
		return UpdateOutcome{}, err
	}
	return UpdateOutcome{Updated: a.Updated, WasRunning: a.WasRunning, Restarted: a.Restarted,
		OldHash: ShortHash(a.OldHash), NewHash: ShortHash(a.NewHash), NewVersion: a.Version}, nil
}

// RemoveOutcome is a finished remove.
type RemoveOutcome struct {
	ServiceRemoved    bool
	RecordingsDeleted bool
	FilesDeleted      int
	SQLServiceRemoved bool
	// Note is a warning from the remove that did not stop it (for example SQL
	// launch permissions to take back by hand).
	Note string
}

// Remove removes the service. The recordings stay unless deleteRecordings is set
// and confirmName is the Blackbox name, typed exactly.
func (t *ThisPC) Remove(ctx context.Context, name string, deleteRecordings bool, confirmName string) (RemoveOutcome, error) {
	a, err := t.do(ctx, HelperRequest{Op: OpRemove, Config: Config{Name: name}, DeleteRecordings: deleteRecordings, ConfirmName: confirmName})
	if err != nil {
		return RemoveOutcome{}, err
	}
	return RemoveOutcome{ServiceRemoved: a.ServiceRemoved, RecordingsDeleted: a.RecordingsDeleted, FilesDeleted: a.FilesDeleted, SQLServiceRemoved: a.SQLServiceRemoved, Note: a.Note}, nil
}

// SnapshotOutcome is a finished snapshot.
type SnapshotOutcome struct {
	Dir        string
	Bytes      int64
	Recordings int
	Logs       int
}

// Snapshot copies the recordings into the snapshots folder. It needs administrator rights (the settings and the recordings folder are
// locked to administrators), so Windows asks first (BL-1395).
func (t *ThisPC) Snapshot(ctx context.Context) (SnapshotOutcome, error) {
	a, err := t.do(ctx, HelperRequest{Op: OpSnapshot})
	if err != nil {
		return SnapshotOutcome{}, err
	}
	return SnapshotOutcome{Dir: a.Dir, Bytes: a.Bytes, Recordings: a.Recordings, Logs: a.Logs}, nil
}

// BundleSinceForSupport is the window of the support bundle the doctor saves (the approved design: "the last 2 hours").
const BundleSinceForSupport = "2h"

// BundleOutcome is a finished support bundle.
type BundleOutcome struct {
	Path     string
	Manifest string
	ZipBytes int64
	Files    int
	SHA256   string
}

// Bundle saves the last 2 hours of the recorder's own notes into one zip in <folder>\snapshots. It needs administrator rights (the
// settings and the recordings folder are locked to administrators), so Windows asks first.
func (t *ThisPC) Bundle(ctx context.Context) (BundleOutcome, error) {
	a, err := t.do(ctx, HelperRequest{Op: OpBundle})
	if err != nil {
		return BundleOutcome{}, err
	}
	// The path goes to the screen as plain text. Only a zip in the recordings folder's snapshots folder is taken as saved.
	if !bundlePathOK(a.Path) {
		return BundleOutcome{}, &ThisPCError{Reason: string(ReasonOther), Message: GenericFailure}
	}
	return BundleOutcome{Path: a.Path, Manifest: a.Manifest, ZipBytes: a.ZipBytes, Files: a.Files, SHA256: a.SHA256}, nil
}

// LocalFound is what a look at this PC found (the "Found on this PC" list of
// wireframe 35). It reads the service and its installed settings; it does not
// open the network and never reads a key.
type LocalFound struct {
	Installed bool     `json:"installed"`
	State     SvcState `json:"-"`
	Running   bool     `json:"running"`
	// SQLInstalled and SQLRunning are the state of the second service (UnravisBlackboxSql), read from the service manager only. Whether it
	// holds a login is not readable by an ordinary user (the folder is locked), so it is not claimed here.
	SQLInstalled bool   `json:"sqlInstalled,omitempty"`
	SQLRunning   bool   `json:"sqlRunning,omitempty"`
	Name         string `json:"name,omitempty"`
	Folder       string `json:"folder,omitempty"`
	Port         int    `json:"port,omitempty"`
	Bind         string `json:"bind,omitempty"`
	// ConfigUnreadable is set when the service exists but its settings could not be read.
	ConfigUnreadable bool `json:"configUnreadable,omitempty"`
	// Settings is the whole blackbox.json that was read (it holds no secret). nil when unreadable.
	Settings *Config `json:"-"`
}

// ScanThisPC looks for a Blackbox service on this PC. A failure to ask the
// service manager is not "none found": it is returned.
func ScanThisPC(svc ServiceControl, env Env, load func(path string) (Config, error)) (LocalFound, error) {
	st, err := svc.State(ServiceName)
	if err != nil {
		return LocalFound{}, err
	}
	if st == SvcNotInstalled {
		return LocalFound{}, nil
	}
	f := LocalFound{Installed: true, State: st, Running: st == SvcRunning || st == SvcStartPending}
	if ss, serr := svc.State(SQLServiceName); serr == nil && ss != SvcNotInstalled {
		f.SQLInstalled, f.SQLRunning = true, ss == SvcRunning || ss == SvcStartPending
	}
	dir, err := env.ProgramDir()
	if err != nil || load == nil {
		f.ConfigUnreadable = true
		return f, nil
	}
	cfg, err := load(filepath.Join(dir, ConfigFileName))
	if err != nil {
		// The program folder is for administrators only: read the copy the recorder keeps for this (BL-166).
		if p := TrustedPublicConfigPath(); p != "" {
			cfg, err = load(p)
		}
	}
	if err != nil {
		f.ConfigUnreadable = true
		return f, nil
	}
	f.Name, f.Folder, f.Port, f.Bind = cfg.Name, cfg.Folder, cfg.Port, cfg.Bind
	settings := cfg
	f.Settings = &settings
	return f, nil
}

// LocalURL is where the status page of a Blackbox on this PC answers. A recorder bound to one address answers only there,
// so the host comes from the bind address (ProbeHost); an empty or any-address bind answers on 127.0.0.1.
func (f LocalFound) LocalURL() string {
	if !f.Installed || f.Port == 0 {
		return ""
	}
	return "http://" + net.JoinHostPort(ProbeHost(f.Bind), strconv.Itoa(f.Port))
}

// bundlePathOK says whether the helper's answer names a zip directly inside a folder called snapshots, as the recorder's
// bundle command writes it (<folder>\snapshots\<name>.zip). Windows and slash forms are both read.
func bundlePathOK(p string) bool {
	q := strings.ReplaceAll(p, `\`, "/")
	abs := strings.HasPrefix(q, "/") || (len(q) > 2 && q[1] == ':' && q[2] == '/')
	if !abs || strings.Contains(q, "/../") || strings.ContainsAny(p, "\x00\r\n") || !strings.HasSuffix(strings.ToLower(q), ".zip") {
		return false
	}
	parts := strings.Split(q, "/")
	return len(parts) >= 3 && strings.EqualFold(parts[len(parts)-2], SnapshotsDir) && len(parts[len(parts)-1]) > len(".zip")
}
