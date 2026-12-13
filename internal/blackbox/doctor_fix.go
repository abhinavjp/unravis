package blackbox

import (
	"context"
	"errors"
	"slices"
)

// FixAction identifies one doctor-offered automated fix.
type FixAction string

const (
	FixStartRecorder    FixAction = "start-recorder"
	FixInstallSQL       FixAction = "install-sql"
	FixSetSQLPort       FixAction = "set-sql-port"
	FixUpdateRecorder   FixAction = "update-recorder"
	FixApplySettings    FixAction = "apply-settings"
	FixEnableSQL        FixAction = "enable-sql"
	FixRepairService    FixAction = "repair-service"
	FixRepairSQLService FixAction = "repair-sql-service"
)

// FixSpec describes one fix in the catalogue shown before user consent.
type FixSpec struct {
	Action    FixAction `json:"action"`
	Title     string    `json:"title"`
	Consent   string    `json:"consent"`
	Checks    []string  `json:"checks,omitempty"`
	NeedsPort bool      `json:"needsPort"`
	Manual    []string  `json:"manual"`
}

var fixCatalogue = []FixSpec{
	{
		Action:    FixStartRecorder,
		Title:     "Start the Blackbox recorder",
		Consent:   "Unravis will ask Windows for administrator approval, then start the Blackbox recorder service on this PC. It only starts the service; nothing else is changed.",
		Checks:    []string{CheckHostService, CheckRecording},
		NeedsPort: false,
		Manual:    []string{"unravis-blackbox start"},
	},
	{
		Action:    FixInstallSQL,
		Title:     "Add the SQL reader service",
		Consent:   `Unravis will ask Windows for administrator approval, then add the small Blackbox SQL reader service and set it to sign in to SQL Server as its own Windows identity (NT SERVICE\UnravisBlackboxSql). It only runs when no SQL reader service exists yet, does not change any existing SQL login, role or permission, and does not start recording yet.`,
		Checks:    []string{CheckSQLService, CheckSQLInstallRecord},
		NeedsPort: false,
		Manual:    []string{"unravis-blackbox install-sql"},
	},
	{
		Action:    FixSetSQLPort,
		Title:     "Save the SQL Server port",
		Consent:   "Unravis will ask Windows for administrator approval, then save the SQL Server port you confirm (it is written into the Blackbox settings and replaces the SQL instance name there; the recorder restarts to use it).",
		Checks:    []string{CheckSQLPort, CheckSQLReader},
		NeedsPort: true,
		Manual:    []string{"unravis-blackbox config set probe.port <number>"},
	},
	{
		Action:    FixUpdateRecorder,
		Title:     "Update the Blackbox recorder",
		Consent:   "Unravis will ask Windows for administrator approval, then replace the Blackbox recorder program on this PC with the one that came with Unravis, and start the recorder again if it was running. Your settings, key and recordings are kept.",
		Checks:    []string{CheckRecording, CheckSettings},
		NeedsPort: false,
		Manual:    []string{"unravis-blackbox update"},
	},
	{
		Action:    FixApplySettings,
		Title:     "Save the Blackbox settings again",
		Consent:   "Unravis will ask Windows for administrator approval, then save the current Blackbox settings again and restart the recorder. The settings are not changed.",
		Checks:    []string{CheckRecording, CheckSettings, CheckSQLInstallRecord},
		NeedsPort: false,
		Manual:    []string{"unravis-blackbox apply"},
	},
	{
		Action:    FixEnableSQL,
		Title:     "Turn on the SQL reader service",
		Consent:   "Unravis will ask Windows for administrator approval, then start the Blackbox SQL reader service that is already installed on this PC, and clear its \"switched off\" mark so it keeps recording. It does not run the SQL Server grant and does not change any SQL Server setting. Run the grant in SSMS first. If the reader was stopped for using too much of the server, it may stop itself again.",
		Checks:    []string{CheckSQLService, CheckSQLReader},
		NeedsPort: false,
		Manual:    []string{"unravis-blackbox enable-sql"},
	},
	{
		Action:    FixRepairService,
		Title:     "Make the recorder service start by itself and restart after a failure",
		Consent:   "Unravis will ask Windows for administrator approval, then set the Blackbox recorder service to start by itself when Windows starts, and to restart itself after a failure. Nothing else about the service is changed, and the service is not started. If someone turned it off on purpose, this undoes that.",
		Checks:    []string{CheckHostService},
		NeedsPort: false,
		Manual: []string{
			"sc.exe config " + ServiceName + " start= auto",
			"sc.exe failure " + ServiceName + " reset= 86400 actions= restart/5000/restart/15000/restart/60000",
			"sc.exe failureflag " + ServiceName + " 1",
		},
	},
	{
		Action:    FixRepairSQLService,
		Title:     "Make the SQL reader service start by itself and restart after a failure",
		Consent:   "Unravis will ask Windows for administrator approval, then set the Blackbox SQL reader service to start by itself when Windows starts, and to restart itself after a failure. Nothing else about the service is changed, and the service is not started. If someone turned it off on purpose, this undoes that.",
		Checks:    []string{CheckSQLService},
		NeedsPort: false,
		Manual: []string{
			"sc.exe config " + SQLServiceName + " start= auto",
			"sc.exe failure " + SQLServiceName + " reset= 86400 actions= restart/5000/restart/15000/restart/60000",
			"sc.exe failureflag " + SQLServiceName + " 1",
		},
	},
}

// FixCatalogue returns a deep copy of the fixed-order fix catalogue so callers cannot mutate it.
func FixCatalogue() []FixSpec {
	out := make([]FixSpec, len(fixCatalogue))
	for i, s := range fixCatalogue {
		out[i] = FixSpec{
			Action:    s.Action,
			Title:     s.Title,
			Consent:   s.Consent,
			Checks:    slices.Clone(s.Checks),
			NeedsPort: s.NeedsPort,
			Manual:    slices.Clone(s.Manual),
		}
	}
	return out
}

func findFixSpec(action FixAction) (FixSpec, bool) {
	for _, s := range fixCatalogue {
		if s.Action == action {
			return FixSpec{
				Action:    s.Action,
				Title:     s.Title,
				Consent:   s.Consent,
				Checks:    slices.Clone(s.Checks),
				NeedsPort: s.NeedsPort,
				Manual:    slices.Clone(s.Manual),
			}, true
		}
	}
	return FixSpec{}, false
}

// FixOutcome is the typed result of running a doctor fix.
type FixOutcome string

const (
	FixDone         FixOutcome = "done"
	FixCancelled    FixOutcome = "cancelled"
	FixNotPermitted FixOutcome = "not-permitted"
	FixFailed       FixOutcome = "failed"
	FixTimedOut     FixOutcome = "timed-out"
	FixRefused      FixOutcome = "refused"
	FixPartial      FixOutcome = "partial"
)

// FixPC is the subset of ThisPC needed to execute doctor fixes.
type FixPC interface {
	Start(ctx context.Context) error
	Apply(ctx context.Context, cfg Config) (ApplyOutcome, error)
	ApplyKeep(ctx context.Context, cfg Config) (ApplyOutcome, error)
	Update(ctx context.Context) (UpdateOutcome, error)
	SetupSQL(ctx context.Context, loginFile, loginSHA string, windows, enable bool) (SQLSetupOutcome, error)
	EnableSQL(ctx context.Context) (SQLSetupOutcome, error)
	RepairService(ctx context.Context) (RepairOutcome, error)
	RepairSQLService(ctx context.Context) (RepairOutcome, error)
}

var _ FixPC = (*ThisPC)(nil)

// FixInput carries the validated caller inputs for RunFix.
type FixInput struct {
	Action   FixAction
	Port     int
	Settings *Config
	// SQLBlock is why install-sql or enable-sql must not run now ("" = nothing blocks it): the answer is decided by the caller from a fresh read,
	// and anything unknown is a block, never a pass. Reasons: sql-login-saved, sql-already-installed, sql-not-installed, sql-already-running, marked-for-delete, sql-state-unknown.
	SQLBlock string
	// Block is why update-recorder, apply-settings, repair-service or repair-sql-service must not run now ("" = nothing blocks it): the answer is decided by the caller
	// from a fresh read, and anything unknown is a block, never a pass. Reasons: not-installed, settings-unreadable, marked-for-delete, state-unknown, already-fine.
	Block string
}

// FixResult is the user-facing outcome of RunFix.
type FixResult struct {
	Action  FixAction  `json:"action"`
	Outcome FixOutcome `json:"outcome"`
	Reason  string     `json:"reason"`
	Say     string     `json:"say"`
	Next    string     `json:"next"`
	Manual  []string   `json:"manual,omitempty"`
}

// RunFix runs one approved doctor fix on this PC and maps any failure into plain words.
func RunFix(ctx context.Context, pc FixPC, in FixInput) FixResult {
	spec, ok := findFixSpec(in.Action)
	if !ok {
		return FixResult{
			Action:  in.Action,
			Outcome: FixRefused,
			Reason:  "unknown-action",
			Say:     "That fix action is not known.",
			Next:    "Choose one of the available fixes and try again.",
		}
	}
	if pc == nil {
		return FixResult{
			Action:  spec.Action,
			Outcome: FixRefused,
			Reason:  "unavailable",
			Say:     "Changing the Blackbox on this PC is not available in this build.",
			Next:    "Run the command on this PC instead.",
			Manual:  slices.Clone(spec.Manual),
		}
	}

	var err error
	var doneSay string

	switch spec.Action {
	case FixStartRecorder:
		err = pc.Start(ctx)
		doneSay = "The recorder was started. Recording resumes in about 15 seconds."
	case FixInstallSQL:
		if in.SQLBlock != "" {
			return sqlBlockedResult(spec, in.SQLBlock)
		}
		// Always use Windows sign-in and never enable before the owner runs the SQL grant.
		_, err = pc.SetupSQL(ctx, "", "", true, false)
		doneSay = "The SQL reader service is installed. It signs in as its own Windows identity and is not recording yet."
	case FixEnableSQL:
		if in.SQLBlock != "" {
			return sqlBlockedResult(spec, in.SQLBlock)
		}
		_, err = pc.EnableSQL(ctx)
		doneSay = "The SQL reader service is on and running."
	case FixRepairService:
		if in.Block != "" {
			return blockedResult(spec, in.Block)
		}
		var out RepairOutcome
		out, err = pc.RepairService(ctx)
		if out.StartChanged || out.RecoveryChanged {
			doneSay = "The service now starts by itself and restarts after a failure."
		} else {
			doneSay = "The service already was set up that way, so nothing was changed."
		}
	case FixRepairSQLService:
		if in.Block != "" {
			return blockedResult(spec, in.Block)
		}
		var out RepairOutcome
		out, err = pc.RepairSQLService(ctx)
		if out.StartChanged || out.RecoveryChanged {
			doneSay = "The service now starts by itself and restarts after a failure."
		} else {
			doneSay = "The service already was set up that way, so nothing was changed."
		}
	case FixSetSQLPort:
		if in.Port < 1 || in.Port > 65535 {
			return FixResult{
				Action:  spec.Action,
				Outcome: FixRefused,
				Reason:  "invalid-port",
				Say:     "The SQL Server port must be a whole number from 1 to 65535.",
				Next:    "Enter a valid port number and try again.",
				Manual:  slices.Clone(spec.Manual),
			}
		}
		if in.Settings == nil {
			return FixResult{
				Action:  spec.Action,
				Outcome: FixRefused,
				Reason:  "no-settings",
				Say:     "The current Blackbox settings could not be read, so the SQL port cannot be updated safely.",
				Next:    "Check that the Blackbox settings file is readable and try again.",
				Manual:  slices.Clone(spec.Manual),
			}
		}
		cfg := *in.Settings
		cfg.Probe.Port = in.Port
		cfg.Probe.Instance = "" // the port replaces the instance name; the consent line says so
		if verr := cfg.Validate(); verr != nil {
			return FixResult{
				Action:  spec.Action,
				Outcome: FixRefused,
				Reason:  ReasonInvalid,
				Say:     verr.Error(),
				Next:    "Check the Blackbox settings and try again.",
				Manual:  slices.Clone(spec.Manual),
			}
		}
		_, err = pc.Apply(ctx, cfg)
		doneSay = "The SQL port is saved."
	case FixUpdateRecorder:
		if in.Block != "" {
			return blockedResult(spec, in.Block)
		}
		var out UpdateOutcome
		out, err = pc.Update(ctx)
		if out.Updated {
			doneSay = "The recorder program was replaced with the one that came with Unravis."
		} else {
			doneSay = "The recorder already is the one that came with Unravis, so nothing was changed."
		}
	case FixApplySettings:
		if in.Block != "" {
			return blockedResult(spec, in.Block)
		}
		if in.Settings == nil {
			return FixResult{
				Action:  spec.Action,
				Outcome: FixRefused,
				Reason:  "no-settings",
				Say:     "The current Blackbox settings could not be read, so the settings cannot be saved safely.",
				Next:    "Check that the Blackbox settings file is readable and try again.",
				Manual:  slices.Clone(spec.Manual),
			}
		}
		cfg := *in.Settings
		if verr := cfg.Validate(); verr != nil {
			return FixResult{
				Action:  spec.Action,
				Outcome: FixRefused,
				Reason:  ReasonInvalid,
				Say:     verr.Error(),
				Next:    "Check the Blackbox settings and try again.",
				Manual:  slices.Clone(spec.Manual),
			}
		}
		var out ApplyOutcome
		out, err = pc.ApplyKeep(ctx, cfg)
		if err == nil && out.SQLSettingsUnlocked {
			return FixResult{
				Action:  spec.Action,
				Outcome: FixPartial,
				Reason:  "sql-settings-unlocked",
				Say:     "The settings were saved, but the lock on the SQL reader's settings could not be put back.",
				Next:    "Run the command below as administrator, or check the folder rights.",
				Manual:  slices.Clone(spec.Manual),
			}
		}
		if out.Restarted {
			doneSay = "The settings were saved again and the recorder was restarted."
		} else {
			doneSay = "The settings were saved again. The recorder is stopped, so it uses them at its next start."
		}
	}

	if err == nil {
		return FixResult{
			Action:  spec.Action,
			Outcome: FixDone,
			Reason:  "ok",
			Say:     doneSay,
		}
	}

	res := mapFixError(spec.Action, err)
	res.Manual = slices.Clone(spec.Manual)
	return res
}

func mapFixError(action FixAction, err error) FixResult {
	var te *ThisPCError
	hasTE := errors.As(err, &te)

	if errors.Is(err, ErrDeclined) || (hasTE && te.Reason == ReasonDeclined) {
		return FixResult{
			Action:  action,
			Outcome: FixCancelled,
			Reason:  ReasonDeclined,
			Say:     "The Windows approval box was closed, so nothing was changed. Press the button again and choose Yes.",
			Next:    "Press the button again and choose Yes when Windows asks.",
		}
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return FixResult{
			Action:  action,
			Outcome: FixTimedOut,
			Reason:  "timed-out",
			Say:     "The change did not finish in time. The change may or may not have happened; the check below shows which.",
			Next:    "Wait a moment and check the status below before trying again.",
		}
	}
	if hasTE {
		reason := te.Reason
		if reason == "" {
			reason = string(ReasonOther)
		}
		// elevate_windows.go cannot distinguish a non-admin UAC failure from other
		// ShellExecute errors, so FixNotPermitted is detected from the helper's
		// ReasonNoAdmin / "denied" / "access-denied" reasons.
		if reason == string(ReasonNoAdmin) || reason == "denied" || reason == "access-denied" {
			what, next := FailureWords(reason)
			if what == GenericFailure {
				what = "This Windows account is not permitted to make this administrator change."
				next = "Sign in as an administrator, or run the command below as administrator."
			}
			return FixResult{
				Action:  action,
				Outcome: FixNotPermitted,
				Reason:  reason,
				Say:     what,
				Next:    next,
			}
		}
		what, next := FailureWords(reason)
		if what == GenericFailure && te.Message != "" && te.Message != GenericFailure {
			what = te.Message
		}
		return FixResult{
			Action:  action,
			Outcome: FixFailed,
			Reason:  reason,
			Say:     what,
			Next:    next,
		}
	}

	what, next := FailureWords(string(ReasonOther))
	return FixResult{
		Action:  action,
		Outcome: FixFailed,
		Reason:  string(ReasonOther),
		Say:     what,
		Next:    next,
	}
}

// sqlBlockedResult is the refusal for install-sql over something that already exists or cannot be read. The helper stops a running SQL
// service and removes a saved login when it switches to Windows sign-in, so the fix only ever runs on a PC with no SQL service yet.
func sqlBlockedResult(spec FixSpec, reason string) FixResult {
	r := FixResult{Action: spec.Action, Outcome: FixRefused, Reason: reason, Manual: slices.Clone(spec.Manual)}
	switch reason {
	case "sql-login-saved":
		r.Say = "A SQL login is already saved, so Unravis will not switch the sign-in for you."
		r.Next = "Clear the saved SQL login first if you want to switch to Windows sign-in."
	case "sql-already-installed":
		r.Say = "The SQL reader service is already installed here, so Unravis will not touch it. Changing its sign-in would stop collection that may be working."
		r.Next = "Use the SQL steps on this screen to fix its sign-in or start it."
	case "sql-not-installed":
		r.Say = "The SQL reader service is not installed on this PC, so there is nothing to turn on."
		r.Next = "Add the SQL reader service first."
	case "sql-already-running":
		r.Say = "The SQL reader service is already running, so Unravis will not touch it."
		r.Next = "Check the SQL reader status below."
	case "marked-for-delete":
		r.Say = "Windows is still removing the SQL reader service. Stop it first before changing it."
		r.Next = "Stop the service with sc.exe stop " + SQLServiceName + " as administrator, then install it again."
	default:
		r.Reason = "sql-state-unknown"
		r.Say = "Unravis could not read the current SQL reader state, so it will not change it."
		r.Next = "Check the recorder is running and try again."
	}
	return r
}

// blockedResult is the refusal for update-recorder, apply-settings, repair-service or repair-sql-service when the service is not installed, already fine, or its state cannot be read.
func blockedResult(spec FixSpec, reason string) FixResult {
	r := FixResult{Action: spec.Action, Outcome: FixRefused, Reason: reason, Manual: slices.Clone(spec.Manual)}
	switch reason {
	case "not-installed":
		switch spec.Action {
		case FixUpdateRecorder:
			r.Say = "The Blackbox recorder is not installed on this PC, so there is nothing to update."
			r.Next = "Install the Blackbox recorder first, then try again."
		case FixRepairService:
			r.Say = "The Blackbox recorder service is not installed on this PC, so there is nothing to repair."
			r.Next = "Install the Blackbox recorder first, then try again."
		case FixRepairSQLService:
			r.Say = "The SQL reader service is not installed on this PC, so there is nothing to repair."
			r.Next = "Install the SQL reader service first, then try again."
		default:
			r.Say = "The Blackbox recorder is not installed on this PC, so there is nothing to save settings for."
			r.Next = "Install the Blackbox recorder first, then try again."
		}
	case "already-fine":
		r.Say = "That service already looks right, so Unravis will not touch it."
		r.Next = "Check the service status below."
	case "settings-unreadable":
		r.Say = "The installed settings are missing or cannot be read, so Unravis will not save them again."
		r.Next = "Restore the settings file (or reinstall the recorder), then try again."
	case "marked-for-delete":
		if spec.Action == FixRepairSQLService {
			r.Say = "Windows is still removing the SQL reader service. Stop it first before changing it."
			r.Next = "Stop the service with sc.exe stop " + SQLServiceName + " as administrator, then install it again."
		} else {
			r.Say = "Windows is still removing the Blackbox recorder service. Stop it first before changing it."
			r.Next = "Stop the service with sc.exe stop " + ServiceName + " as administrator, then install it again."
		}
	default:
		r.Reason = "state-unknown"
		r.Say = "Unravis could not read the recorder state, so it will not change anything."
		r.Next = "Check that the recorder is reachable and try again."
	}
	return r
}
