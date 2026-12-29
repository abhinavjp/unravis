package setup

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/datadir"
	"api-audit-explorer/internal/keeper"
	"api-audit-explorer/internal/update"
)

// Plan is the list of steps one run takes, worked out before anything changes.
type Plan struct {
	Op      Op
	Version string
	Opts    Options
	Uninst  UninstallOptions
	Layout  Layout
	Old     *Installed
	// Elevated says the run needs (and has) administrator rights.
	Elevated bool
	Steps    []Step

	r             *Runner
	stamp         string
	staged        map[string]string
	readKey       string
	appWasRunning bool
	// notes are things setup finished with that the person should hear about (the AI reader record could not be written).
	notes []string
	// svcWasRunning: the services that ran when an upgrade or repair began, so they are started again at the end.
	svcWasRunning    map[string]bool
	sqlRestoreFailed bool
	unState          *uninstallState
	// pathAdded is what cliPath found: see State.PathAdded.
	pathAdded *bool
	// homestretchFiles holds the IDs of the Homestretch programs placed in this run.
	homestretchFiles map[string]string
	// adoptBlackbox: a just-for-me install becomes the one for everyone; a Blackbox already on the PC is recorded as this install's.
	adoptBlackbox bool
}

func (p *Plan) backupDir() string {
	return filepath.Join(p.Layout.InstallDir, backupPrefix+p.stamp)
}

// KeeperAccount is the keeper service's own virtual account. Its saved passwords are sealed for this account (DPAPI), so setup never
// gives an existing keeper service a different one.
var KeeperAccount = `NT SERVICE\` + keeper.ServiceName

// KeeperSpec is the keeper service setup registers.
func KeeperSpec(exe string) ServiceSpec {
	return ServiceSpec{Name: keeper.ServiceName, DisplayName: "Unravis Key Keeper",
		Description: "Keeps the passwords and read keys Unravis saves, and does the checks that need them, for everyone on this PC. It never hands a secret back.",
		ExePath:     exe, Account: KeeperAccount, SIDUnrestricted: true, DelayedStart: false}
}

// FirewallRuleName is the name of the Blackbox firewall rule for a port.
func FirewallRuleName(port int) string { return fmt.Sprintf("Unravis Blackbox (TCP %d)", port) }

// NewPlan works out the steps of op. For an upgrade or a repair the choices come from the install found (old); only the answer about
// closing a running Unravis comes from opts.
func (r *Runner) NewPlan(op Op, opts Options, un UninstallOptions, old *Installed) (*Plan, error) {
	if r.Payload == nil && op != OpUninstall {
		return nil, errors.New("this setup program has no program files inside. Download it again")
	}
	p := &Plan{Op: op, Uninst: un, Old: old, r: r, stamp: r.Sys.now().UTC().Format("20060102-150405"), staged: map[string]string{}}
	if r.Payload != nil {
		p.Version = r.Payload.Manifest.Version
	}
	switch op {
	case OpInstall:
		canon, err := opts.Validated(r.Dirs, r.Sys.paths())
		if err != nil {
			return nil, err
		}
		p.Opts = canon
	case OpUpgrade, OpRepair, OpUninstall:
		if old == nil {
			return nil, errors.New("Unravis is not installed on this PC")
		}
		p.Opts = old.State.Options()
		p.Opts.CloseRunningApp = opts.CloseRunningApp
		p.Opts.Releases = opts.Releases
		if op == OpUninstall {
			p.Opts.CloseRunningApp = un.CloseRunningApp
			p.Version = old.Version
		}
		if p.Opts.Location == "" {
			p.Opts.Location = old.Location
		}
	default:
		return nil, fmt.Errorf("unknown operation %q", op)
	}
	if opts.ReadKeyFile != "" {
		p.Opts.ReadKeyFile = opts.ReadKeyFile
		if op != OpInstall {
			if c, err := r.Sys.paths().Canonical(opts.ReadKeyFile); err == nil {
				p.Opts.ReadKeyFile = c
			}
		}
	}
	p.Layout = NewLayout(p.Opts, r.Dirs)
	if op == OpUpgrade || op == OpRepair {
		// The tray toggle can change start at sign-in between installs, so the Startup folder is the truth, not the saved option. The
		// elevated worker never reads the user's Startup folder: it takes the value the window or silent mode already derived.
		if r.NoProfileLinks {
			p.Opts.StartAtSignIn = opts.StartAtSignIn
		} else if _, _, err := linkTarget(p.Layout.StartupLink); err == nil {
			_, ours := linkIsOurs(p.Layout.StartupLink, p.Layout.AppExe)
			p.Opts.StartAtSignIn = ours
		}
	}
	p.Elevated = NeedsAdminFor(r.Sys.Svc, p.Opts)
	if op == OpUninstall {
		p.Steps = uninstallSteps(p)
	} else {
		p.Steps = installSteps(p)
	}
	return p, nil
}

func installSteps(p *Plan) []Step {
	steps := []Step{{ID: "close-app", Title: "Close Unravis", Do: p.closeApp}}
	if p.Op != OpInstall {
		steps = append(steps, Step{ID: "stop-services", Title: "Stop the Unravis services", Do: p.stopServices})
	}
	steps = append(steps,
		Step{ID: "program-folder", Title: "Make the program folder", Do: p.programFolder},
		Step{ID: "copy-files", Title: "Copy the program files", Do: p.copyFiles},
	)
	if payload := p.r.Payload; payload != nil {
		for _, name := range cliPayloadNames {
			if payload.Has(name) {
				steps = append(steps, Step{ID: "cli-path", Title: "Add the unravis command to the path", Do: p.cliPath})
				break
			}
		}
	}
	if p.Opts.Scope == ScopeMachine {
		steps = append(steps,
			Step{ID: "shared-folder", Title: "Make the shared data folder", Do: p.sharedFolder},
			Step{ID: "anchor", Title: "Record the shared folder for Unravis", Do: p.anchor},
			Step{ID: "keeper-service", Title: "Set up the key keeper service", Do: p.keeperService},
			Step{ID: "reader-pin", Title: "Record the AI reader for the key keeper", Do: p.readerPin},
		)
	}
	if p.Opts.Blackbox != nil {
		steps = append(steps, Step{ID: "blackbox", Title: "Set up the Blackbox recorder", Do: p.blackbox})
		if p.Opts.Firewall != nil {
			steps = append(steps, Step{ID: "firewall", Title: "Open the Blackbox port to the listed PCs", Do: p.firewall})
		}
	}
	if p.Op != OpInstall {
		steps = append(steps, Step{ID: "restart-services", Title: "Start the Unravis services again", Do: p.restartServices})
	}
	steps = append(steps,
		Step{ID: "shortcuts", Title: "Add the Start menu shortcut", Do: p.shortcuts},
		Step{ID: "arp", Title: "Add Unravis to Installed apps", Do: p.arp},
		Step{ID: "state", Title: "Save the setup choices", Do: p.saveState},
		Step{ID: "verify", Title: "Check that Unravis starts", Do: p.verify},
	)
	if (p.Op == OpUpgrade || p.Op == OpRepair) && p.Old != nil {
		steps = append(steps, Step{ID: "keep-previous", Title: "Keep the old version in case it is needed", Do: p.keepPrevious})
	}
	return steps
}

// ---- install steps ----

// runningApps lists Unravis programs running from the program folder.
func (p *Plan) runningApps() ([]Process, error) {
	list, err := p.r.Sys.Proc.List()
	if err != nil {
		return nil, err
	}
	var out []Process
	for _, q := range list {
		if strings.EqualFold(filepath.Base(q.Exe), AppExeName) && (insideFolder(q.Exe, p.Layout.InstallDir) || samePath(q.Exe, p.Layout.AppExe)) {
			out = append(out, q)
		}
	}
	return out, nil
}

// ErrAppRunning is Unravis open while setup needs to replace or remove it, without the person's yes to closing it.
var ErrAppRunning = &StepError{Msg: "Unravis is open.", Fix: "Close Unravis (or tick “Close Unravis for me”), then try again."}

// closeReleases ends this install's releases window (if it is open and the person's own). It is a read-only viewer with nothing to
// save, so it needs no question; an open copy would otherwise keep its old file in a backup folder and block the folder's removal.
func (p *Plan) closeReleases(t *Txn) {
	list, err := p.r.Sys.Proc.List()
	if err != nil {
		return
	}
	var found []Process
	for _, q := range list {
		if samePath(q.Exe, p.Layout.ReleasesExe) || samePath(q.Exe, p.Layout.legacyReleasesExe()) {
			found = append(found, q)
		}
	}
	mine, _ := p.r.splitApps(found)
	for _, q := range mine {
		t.Logf("close-app: closing Homestretch (process %d)", q.PID)
		if err := p.r.Sys.Proc.TerminateIf(q.PID, q.Exe); err != nil && !errors.Is(err, ErrNotFound) {
			t.Logf("close-app: could not close Homestretch (process %d): %v", q.PID, err)
		}
	}
}

func (p *Plan) closeApp(ctx context.Context, t *Txn) error {
	p.closeReleases(t)
	running, err := p.runningApps()
	if err != nil {
		return err
	}
	if len(running) == 0 {
		return nil
	}
	mine, others := p.r.splitApps(running)
	if len(others) > 0 {
		return ErrAppOpenForOther
	}
	if !p.Opts.CloseRunningApp {
		return ErrAppRunning
	}
	// After the person's yes the app is first asked to quit (it finishes its work and removes its tray icon). Whatever is still there
	// after a bounded wait is ended; if asking is not possible or fails, that is the whole story.
	left := mine
	if p.r.Sys.AskQuit != nil && len(mine) > 0 {
		if err := p.r.Sys.AskQuit(); err != nil {
			t.Logf("close-app: asking Unravis to quit failed (%v); ending it instead", err)
		} else {
			for round := 0; round < askQuitRounds; round++ {
				p.r.Sys.sleep(askQuitPause)
				now, err := p.runningApps()
				if err != nil {
					return err
				}
				latestMine, _ := p.r.splitApps(now)
				left = stillRunning(mine, latestMine)
				if len(left) == 0 {
					break
				}
			}
		}
	}
	// Only what is left is ended, and only if the program at that PID is still the one that was found (TerminateIf checks the path on
	// the opened process).
	for _, q := range left {
		t.Logf("close-app: closing Unravis (process %d)", q.PID)
		if err := p.r.Sys.Proc.TerminateIf(q.PID, q.Exe); err != nil && !errors.Is(err, ErrNotFound) {
			return &StepError{Msg: "Unravis could not be closed: " + err.Error() + ".", Fix: "Close Unravis yourself, then try again.", Err: err}
		}
	}
	p.appWasRunning = true
	return nil
}

// askQuitRounds and askQuitPause bound the wait for Unravis to go after it was asked to quit (5 seconds in all).
const (
	askQuitRounds = 20
	askQuitPause  = 250 * time.Millisecond
)

// stillRunning returns the entries of latest that are the same program as an entry of original: same PID and same program path. A PID
// that Windows has given to another program since is not in the result.
func stillRunning(original, latest []Process) []Process {
	var out []Process
	for _, l := range latest {
		for _, o := range original {
			if l.PID == o.PID && samePath(l.Exe, o.Exe) {
				out = append(out, l)
				break
			}
		}
	}
	return out
}

func (p *Plan) stopServices(ctx context.Context, t *Txn) error {
	for _, name := range []string{keeper.ServiceName, blackbox.ServiceName, blackbox.SQLServiceName} {
		// A service that is not installed or already stopped needs no rights at all to see that (Services.State is read-only); only
		// a real stop failure below needs administrator rights.
		was, err := t.StopService(name)
		if was {
			if p.svcWasRunning == nil {
				p.svcWasRunning = map[string]bool{}
			}
			p.svcWasRunning[name] = true
		}
		if err != nil {
			if name == blackbox.SQLServiceName {
				t.log("could not stop " + name + ": " + err.Error())
				if was {
					p.note(t, "The SQL service could not be stopped, so it is still running the old program until it is restarted: run as administrator: sc.exe stop UnravisBlackboxSql then sc.exe start UnravisBlackboxSql.")
				}
				continue
			}
			return stopServiceError(name, err)
		}
	}
	return nil
}

func sqlRepairFix(name string, noInstallRecord bool) string {
	if name == "" {
		name = "<name>"
	}
	first := "Run setup again once the cause is fixed to restore its launch permissions, then start it: run as administrator: unravis-blackbox enable-sql."
	if noInstallRecord {
		first = "Run unravis-blackbox install-sql again (run as administrator), run the grant it prints, then enable-sql."
	}
	return first + " If it still fails, run as administrator: unravis-blackbox remove-sql --confirm-name " + name + ", then install-sql, run the grant it prints, then enable-sql."
}

// restartServices starts again what stopServices stopped. An upgrade used to stop the Blackbox and leave it stopped (only an upgrade that
// also chose Blackbox settings started it), so a recorder could sit off for hours. Now a service that ran is started again, and the
// Blackbox also when it was already stopped, unless a person stopped it on purpose (the stopped-by-user marker). A start that fails is
// logged and never undoes the upgrade.
func (p *Plan) restartServices(ctx context.Context, t *Txn) error {
	for _, name := range []string{keeper.ServiceName, blackbox.ServiceName, blackbox.SQLServiceName} {
		// These steps already start the service they own.
		if name == blackbox.ServiceName && p.Opts.Blackbox != nil {
			continue
		}
		if name == keeper.ServiceName && p.Opts.Scope == ScopeMachine {
			continue
		}
		if name == blackbox.SQLServiceName && p.sqlRestoreFailed {
			continue
		}
		st, err := p.r.Sys.Svc.State(name)
		if err != nil || st == blackbox.SvcNotInstalled || st == blackbox.SvcRunning {
			continue
		}
		want := p.svcWasRunning[name]
		if name == blackbox.ServiceName && !want {
			_, merr := os.Stat(filepath.Join(p.Layout.BlackboxDir, blackbox.StoppedByUserMarkerName))
			want = merr != nil // no marker: nobody asked for it to stay off
		}
		if !want {
			continue
		}
		if err := t.StartService(name); err != nil {
			t.log("could not start " + name + " again: " + err.Error())
			if name == blackbox.SQLServiceName {
				p.note(t, "The SQL service %s did not come back after the upgrade and is not recording because Windows could not start it. %s", blackbox.SQLServiceName, sqlRepairFix(p.blackboxName(), false))
			}
		}
	}
	return nil
}

// stopServiceError turns a failed stop into the screen's message and fix. Windows answers access-denied when setup is not elevated
// even though the service is really there; the fix for that is the UAC prompt, not a restart.
func stopServiceError(name string, err error) *StepError {
	if errors.Is(err, ErrAccessDenied) {
		return &StepError{Msg: "The service " + name + " did not stop: Windows refused access.",
			Fix: "Run setup again and choose Yes on the administrator prompt.", Err: err}
	}
	return &StepError{Msg: "The service " + name + " did not stop: " + strings.TrimSuffix(err.Error(), ".") + ".",
		Fix: "Close other programs using the service, or restart the PC, then run setup again.", Err: err}
}

func (p *Plan) programFolder(ctx context.Context, t *Txn) error {
	dir := p.Layout.InstallDir
	if err := p.r.refuseLink(dir); err != nil {
		return err
	}
	if p.Opts.Scope == ScopeMachine {
		why, err := p.r.programFolderProblem(dir, p.Old)
		if err != nil {
			return err
		}
		if why != "" {
			return &StepError{Msg: why, Fix: "Choose a new or empty folder, then run setup again."}
		}
	}
	if _, err := os.Lstat(dir); errors.Is(err, os.ErrNotExist) {
		if err := t.MkdirAll(filepath.Dir(dir)); err != nil {
			return err
		}
		if p.Opts.Scope == ScopeMachine {
			// Made with its access list in one go: there is no moment when someone else could put a file in it.
			return t.MkdirSDDL(dir, ProgramFolderSDDL)
		}
		return t.MkdirAll(dir)
	} else if err != nil {
		return err
	}
	if p.Opts.Scope == ScopeMachine {
		return t.SetSDDL(dir, ProgramFolderSDDL)
	}
	return nil
}

// stageFile copies a payload file into the staging folder and checks its SHA-256 there, so what is placed is exactly what was built.
func (p *Plan) stageFile(ctx context.Context, staging, name string) (string, error) {
	pf, ok := p.r.Payload.file(name)
	if !ok {
		return "", &StepError{Msg: "This setup program does not carry " + name + ".", Fix: "Download the setup program again."}
	}
	dst := filepath.Join(staging, name)
	src, err := p.r.Payload.FS.Open(path.Clean(name))
	if err != nil {
		return "", err
	}
	defer src.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o755)
	if err != nil {
		return "", err
	}
	if err := copyCtx(ctx, out, src.(fs.File)); err != nil {
		out.Close()
		return "", err
	}
	if err := out.Close(); err != nil {
		return "", err
	}
	got, err := fileSHA256(dst)
	if err != nil || !strings.EqualFold(got, pf.SHA256) {
		return "", &StepError{Msg: name + " changed or vanished while it was copied.",
			Fix: "Security software may have quarantined it. Allow the setup program in your antivirus, then run setup again.", Err: err}
	}
	return dst, nil
}

// wantReleases: the releases window is installed on request (--with-releases or "releases": true), and kept updated once it is there.
func (p *Plan) wantReleases() bool {
	if p.Opts.Releases {
		return true
	}
	if p.dashboardInstalled() {
		return true
	}
	id, err := programFileID(p.Layout.legacyReleasesExe())
	return err == nil && id != "" && p.legacyDashboardOwned()
}

func (p *Plan) dashboardInstalled() bool {
	id, err := programFileID(p.Layout.ReleasesExe)
	return err == nil && id != "" && (p.homestretchFiles[ReleasesExeName] == id || p.ownsHomestretchFile(ReleasesExeName, id))
}

func (p *Plan) legacyDashboardOwned() bool {
	// Older state files recorded the installation location but no program IDs.
	if p.Old != nil && samePath(p.Old.Location, p.Layout.InstallDir) {
		return true
	}
	link := p.Layout.legacyReleasesLink()
	if p.r.NoProfileLinks && p.r.isProfileLink(link) {
		return false
	}
	if err := p.r.refuseLink(filepath.Dir(link)); err != nil {
		return false
	}
	_, ours := linkIsOurs(link, p.Layout.legacyReleasesExe())
	return ours
}

// programFileID reports the ID of a plain program file, or an empty ID when the path is absent.
func programFileID(path string) (string, error) {
	fi, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if !fi.Mode().IsRegular() {
		return "", fmt.Errorf("%s is not a regular file", path)
	}
	id, reparse, err := osFileID(path)
	if reparse {
		return "", linkError(path)
	}
	return id, err
}

func (p *Plan) ownsHomestretchFile(name, id string) bool {
	return p.Old != nil && id != "" && p.Old.State.HomestretchFiles[name] == id
}

// Names of the working folders a setup makes inside the program folder. A run that is cut off (killed, power loss) can leave them.
const (
	stagingPrefix = ".setup-staging-"
	backupPrefix  = ".setup-backup-"
)

// stampName is the exact form of a working folder's name: the prefix and the UTC stamp (20060102-150405). A folder of the person's own
// that merely starts with the prefix is not one of ours and is never removed.
var stampName = regexp.MustCompile(`^\.setup-(staging|backup)-\d{8}-\d{6}$`)

// clearStaleStaging removes the staging folders of earlier setups that never finished. They hold only copies of the programs, and
// nothing reads them again. Backup folders are left: they may hold the files of an earlier version. A failure is only logged.
func (p *Plan) clearStaleStaging() {
	ents, err := os.ReadDir(p.Layout.InstallDir)
	if err != nil {
		return
	}
	now := stagingPrefix + p.stamp
	for _, e := range ents {
		// A real folder only: a link or junction is skipped, so nothing outside the program folder is ever walked into.
		if e.Type() != fs.ModeDir || !strings.HasPrefix(e.Name(), stagingPrefix) || !stampName.MatchString(e.Name()) || e.Name() == now {
			continue
		}
		// Only when what is inside is ours too: a folder of the person's with such a name that holds their files is left alone.
		if rerr := removeWorkFolder(p.Layout.InstallDir, e.Name()); rerr != nil {
			p.r.logf("staging: could not remove the old %s: %v", e.Name(), rerr)
		}
	}
}

func (p *Plan) copyFiles(ctx context.Context, t *Txn) error {
	p.clearStaleStaging()
	staging := filepath.Join(p.Layout.InstallDir, stagingPrefix+p.stamp)
	if err := t.WorkDir(staging); err != nil {
		return err
	}
	names := []string{AppExeName}
	if p.Opts.Scope == ScopeMachine {
		names = append(names, KeeperExeName)
	}
	// The Blackbox program is always staged: it is placed beside the app (the app looks for it there) and, when a
	// Blackbox is being installed, the same staged copy goes to the Blackbox folder.
	names = append(names, BlackboxExeName)
	// The releases window is an optional companion: staged only when this setup program carries it and the person asked for it (or it
	// is already installed, so an update keeps it current).
	releasesName := ReleasesExeName
	if !p.r.Payload.Has(releasesName) {
		releasesName = LegacyReleasesExeName
	}
	if p.r.Payload.Has(releasesName) && p.wantReleases() {
		names = append(names, releasesName)
	}
	for _, name := range cliPayloadNames {
		if p.r.Payload.Has(name) {
			names = append(names, name)
		}
	}
	if p.r.Payload.Has(SandboxExeName) {
		names = append(names, SandboxExeName)
	}
	for _, n := range names {
		dst, err := p.stageFile(ctx, staging, n)
		if err != nil {
			return err
		}
		p.staged[n] = dst
	}
	if p.r.SetupExe != "" && !samePath(p.r.SetupExe, p.Layout.SetupExe) {
		dst := filepath.Join(staging, SetupExeName)
		if err := copyFile(ctx, p.r.SetupExe, dst); err != nil {
			return err
		}
		p.staged[SetupExeName] = dst
	}
	// Placing moves the staged file. The Blackbox step still needs its own staged copy, so the copy that goes
	// beside the app is a second file when a Blackbox is being installed.
	companion := BlackboxExeName
	if p.Opts.Blackbox != nil {
		companion = "beside-app-" + BlackboxExeName
		dst := filepath.Join(staging, companion)
		if err := copyFile(ctx, p.staged[BlackboxExeName], dst); err != nil {
			return err
		}
		p.staged[companion] = dst
	}
	place := []struct{ name, to string }{{AppExeName, p.Layout.AppExe}, {companion, p.Layout.BlackboxExe}, {SetupExeName, p.Layout.SetupExe}}
	if p.Opts.Scope == ScopeMachine {
		place = append(place, struct{ name, to string }{KeeperExeName, p.Layout.KeeperExe})
	}
	place = append(place, []struct{ name, to string }{
		{releasesName, p.Layout.ReleasesExe},
		{CLIExeName, p.Layout.CLIExe},
		{HomestretchExeName, p.Layout.HomestretchExe},
		{HSExeName, p.Layout.HSExe},
		{SandboxExeName, p.Layout.SandboxExe},
	}...)
	if p.staged[SandboxExeName] != "" {
		if err := p.r.refuseLink(p.Layout.SandboxDir); err != nil {
			return err
		}
		if err := t.MkdirAll(p.Layout.SandboxDir); err != nil {
			return &StepError{Msg: "Could not make the folder " + p.Layout.SandboxDir + ": " + err.Error() + ".", Fix: "Close any program using the Unravis folder, then run setup again.", Err: err}
		}
	}
	if p.staged[CLIExeName] != "" || p.staged[HomestretchExeName] != "" || p.staged[HSExeName] != "" {
		if err := p.r.refuseLink(p.Layout.CLIDir); err != nil {
			return err
		}
		if err := t.MkdirAll(p.Layout.CLIDir); err != nil {
			return &StepError{Msg: "Could not make the folder " + p.Layout.CLIDir + ": " + err.Error() + ".", Fix: "Close any program using the Unravis folder, then run setup again.", Err: err}
		}
	}
	p.homestretchFiles = make(map[string]string)
	for _, f := range place {
		if err := ctx.Err(); err != nil {
			return err
		}
		staged, ok := p.staged[f.name]
		if !ok {
			continue
		}
		name := filepath.Base(f.to)
		homestretch := name == ReleasesExeName || name == HomestretchExeName || name == HSExeName
		if homestretch {
			id, err := programFileID(f.to)
			if err != nil {
				return err
			}
			if id != "" && !p.ownsHomestretchFile(name, id) {
				return &StepError{Msg: f.to + " already exists and was not placed by setup.", Fix: "Move that file to another folder, then run setup again."}
			}
		}
		if err := t.PlaceFile(staged, f.to); err != nil {
			return &StepError{Msg: "Could not put " + f.to + " in place: " + err.Error() + ".", Fix: "Close any program using the Unravis folder, then run setup again.", Err: err}
		}
		if homestretch {
			id, err := programFileID(f.to)
			if err != nil {
				return err
			}
			if id == "" {
				return fmt.Errorf("%s went missing after setup placed it", f.to)
			}
			p.homestretchFiles[name] = id
		}
	}
	// After the worker is in place: a file moved here keeps the list it had, and setting the folder's list hands the entry down to it.
	if p.staged[SandboxExeName] != "" {
		if err := p.openSandboxFolder(t); err != nil {
			p.note(t, "The permissions of %s could not be set (%s). Unravis works, but its code mode may not start.", p.Layout.SandboxDir, plainError(err))
		}
	}
	// Leave the legacy dashboard usable until its replacement is in place.
	if p.dashboardInstalled() {
		legacy := p.Layout.legacyReleasesExe()
		if id, err := programFileID(legacy); err != nil {
			t.Logf("legacy dashboard kept: %v", err)
		} else if id != "" && p.legacyDashboardOwned() {
			return t.RemoveFile(legacy, "legacy dashboard")
		}
	}
	return nil
}

// openSandboxFolder lets the code-mode worker, and only it, start in its container. It runs on every install, update and repair, and it
// never fails one: the entry takes nothing away from anybody, and Unravis itself does not need it.
func (p *Plan) openSandboxFolder(t *Txn) error {
	now, err := p.r.Sys.Sec.SDDL(p.Layout.SandboxDir)
	if err != nil {
		return err
	}
	want, err := SandboxFolderSDDL(now)
	if errors.Is(err, errNoAccessList) {
		return nil // open to everybody already
	}
	if err != nil {
		return err
	}
	return t.SetSDDL(p.Layout.SandboxDir, want)
}

// cliPath puts the bin folder on the PATH of this person (just for me) or of every person (for everyone). Only the bin folder goes
// there, never the program folder.
func (p *Plan) cliPath(ctx context.Context, t *Txn) error {
	root := HKCU
	if p.Opts.Scope == ScopeMachine {
		root = HKLM
	}
	p.notePathAdded(root)
	if err := t.AddPathEntry(root, p.Layout.CLIDir); err != nil {
		if errors.Is(err, ErrPathTooLong) {
			return &StepError{Msg: "The PATH of this PC is too long to add the unravis command.",
				Fix: "Remove entries you no longer need from the PATH (Windows Settings > System > About > Advanced system settings > Environment Variables), then run setup again.", Err: err}
		}
		return &StepError{Msg: "Could not add the unravis command to the PATH: " + plainError(err) + ".",
			Fix: "Run setup again. If it keeps failing, ask your IT support to check that the PATH can be changed.", Err: err}
	}
	if err := p.r.Sys.Env.BroadcastEnvChange(); err != nil {
		t.Logf("cli-path: could not tell running programs about the new PATH: %v", err)
	}
	return nil
}

// anchorMatches reports whether the record names the shared folder and the IDs of the folder and its cases folder as they are now:
// the folder is the one an earlier setup made, even if its permissions were loosened since.
func (p *Plan) anchorMatches() bool {
	a, err := AnchorReader(p.r.Sys.Reg)()
	if err != nil || !samePath(a.Root, p.Layout.SharedRoot) {
		return false
	}
	root, err := p.r.Sys.Sec.Read(p.Layout.SharedRoot)
	if err != nil || root.ID != a.RootID {
		return false
	}
	cases, err := p.r.Sys.Sec.Read(p.Layout.SharedCases)
	return err == nil && cases.ID == a.CasesID
}

func (p *Plan) sharedFolder(ctx context.Context, t *Txn) error {
	l := p.Layout
	shared := SharedFolderSDDL()
	for _, d := range []string{l.SharedRoot, l.SharedCases} {
		if err := p.r.refuseLink(d); err != nil {
			return err
		}
	}
	if _, err := os.Lstat(l.SharedRoot); err == nil {
		if terr := p.r.Sys.Trust(l.SharedRoot); terr == nil {
			t.Logf("shared-folder: %s is the one setup made; kept as it is", l.SharedRoot)
			return p.ensureKeeperDir(t)
		} else if !p.anchorMatches() {
			return &StepError{Msg: l.SharedRoot + " was not made by the Unravis installer (" + terr.Error() + ").",
				Fix: "Move that folder somewhere else (it may hold someone's files), then run setup again.", Err: terr}
		}
		// The folder is the recorded one but its permissions were changed: put the list from security.md back.
		t.Logf("shared-folder: %s has looser permissions than setup gave it; putting them back", l.SharedRoot)
		if err := t.SetSDDL(l.SharedRoot, shared); err != nil {
			return err
		}
		if err := t.SetSDDL(l.SharedCases, shared); err != nil {
			return err
		}
		return p.ensureKeeperDir(t)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := t.MkdirSDDL(l.SharedRoot, shared); err != nil {
		return err
	}
	if err := t.MkdirSDDL(l.SharedCases, shared); err != nil {
		return err
	}
	return p.ensureKeeperDir(t)
}

// ensureKeeperDir makes the keeper's folder, or puts its permissions back. Its files are never touched: they are sealed for the keeper's
// account and setup has no business opening them.
func (p *Plan) ensureKeeperDir(t *Txn) error {
	dir := p.Layout.KeeperDir
	if err := p.r.refuseLink(dir); err != nil {
		return err
	}
	if _, err := os.Lstat(dir); errors.Is(err, os.ErrNotExist) {
		return t.MkdirSDDL(dir, KeeperFolderSDDL())
	} else if err != nil {
		return err
	}
	// Exactly the list of security.md (SY, BA and the keeper, nothing inherited); anything else, such as an extra reader or a missing
	// keeper entry, is put back.
	fs, err := p.r.Sys.Sec.Read(dir)
	if err == nil && sameAccess(fs, KeeperFolderSDDL()) {
		return nil
	}
	return t.SetSDDL(dir, KeeperFolderSDDL())
}

// withoutKeeper drops the keeper's own entry before the administrators-only check of its folder.
func withoutKeeper(fs datadir.FolderSecurity) datadir.FolderSecurity {
	k := keeper.ServiceSID(keeper.ServiceName)
	out := fs
	out.ACEs = nil
	for _, a := range fs.ACEs {
		if a.SID != k {
			out.ACEs = append(out.ACEs, a)
		}
	}
	return out
}

func (p *Plan) anchor(ctx context.Context, t *Txn) error {
	l := p.Layout
	root, err := p.r.Sys.Sec.Read(l.SharedRoot)
	if err != nil {
		return err
	}
	cases, err := p.r.Sys.Sec.Read(l.SharedCases)
	if err != nil {
		return err
	}
	if err := t.CreateKey(HKLM, AnchorKey, AnchorKeySDDL); err != nil {
		return err
	}
	for _, v := range []struct{ name, value string }{{AnchorRootValue, l.SharedRoot}, {AnchorRootIDValue, root.ID}, {AnchorCasesIDValue, cases.ID}} {
		if err := t.SetString(HKLM, AnchorKey, v.name, v.value); err != nil {
			return err
		}
	}
	// Read it back the way Unravis and the keeper will.
	if err := p.r.Sys.Trust(l.SharedRoot); err != nil {
		return &StepError{Msg: "The shared folder record does not check out: " + err.Error() + ".", Fix: "Run setup again; if it fails the same way, send the setup log to support.", Err: err}
	}
	return nil
}

func (p *Plan) keeperService(ctx context.Context, t *Txn) error {
	spec := KeeperSpec(p.Layout.KeeperExe)
	st, err := p.r.Sys.Svc.State(spec.Name)
	if err != nil {
		return err
	}
	if st == blackbox.SvcNotInstalled {
		if err := t.CreateService(spec); err != nil {
			return &StepError{Msg: "Windows would not create the key keeper service: " + err.Error() + ".", Fix: "Restart the PC, then run setup again.", Err: err}
		}
		logRecoveryError(p.r.Sys.Svc, spec.Name, t.log)
	} else {
		old, err := p.r.Sys.Svc.Config(spec.Name)
		if err != nil {
			return err
		}
		if !strings.EqualFold(old.Account, KeeperAccount) {
			// Its saved passwords are sealed for the account it runs as. Changing the account would lock them away for good.
			return &StepError{Msg: "The key keeper service runs as " + old.Account + ", not as " + KeeperAccount + ".",
				Fix: "Uninstall Unravis keeping your data, then install again."}
		}
		if !samePath(old.ExePath, spec.ExePath) || len(old.Args) != 0 {
			if err := t.SetServiceConfig(spec); err != nil {
				return err
			}
		}
	}
	return t.StartService(spec.Name)
}

// bbEnv lets blackbox.Manager install through the System.
type bbEnv struct {
	p   *Plan
	t   *Txn
	exe string
	// progExisted says the program folder was already on this PC before setup began. Such a folder is the owner's: it is only added to,
	// never replaced. A folder setup makes itself keeps the strict, journalled lock.
	progExisted bool
}

// secureExistingProgramDir is the additive securing of an existing program folder (blackbox.OSEnv.SecureExistingDir). It is a variable so
// a test can stand in for the Windows call; off Windows OSEnv has no such method and the answer is an error.
var secureExistingProgramDir = func(dir string) ([]blackbox.SetupWarning, error) {
	env, ok := any(blackbox.OSEnv{}).(interface {
		SecureExistingDir(string, bool) ([]blackbox.SetupWarning, error)
	})
	if !ok {
		return nil, errors.New("the program folder cannot be checked on this system")
	}
	return env.SecureExistingDir(dir, false)
}

// SecureExistingDir is what blackbox.Manager.Install uses for the program folder. A program folder that was already there gets the
// additive path: nothing is replaced and no existing permission is narrowed; what it finds is returned as warnings and kept as notes on
// the result. A folder setup made itself (or the recordings folder) keeps the strict journalled lock of SecureDir.
func (e bbEnv) SecureExistingDir(dir string, usersRead bool) ([]blackbox.SetupWarning, error) {
	if usersRead || !e.progExisted {
		return nil, e.SecureDir(dir, usersRead)
	}
	warnings, err := secureExistingProgramDir(dir)
	if err != nil {
		return nil, err
	}
	for _, w := range blackbox.CapSetupWarningsDefault(warnings) {
		if w.Kind == "warning" || w.Kind == "administrator" {
			e.p.note(e.t, "%s", w.Text)
		} else {
			e.t.Logf("blackbox: %s", w.Text)
		}
	}
	return warnings, nil
}

func (e bbEnv) IsAdmin() bool               { return e.p.r.Sys.Mach.IsAdmin() }
func (e bbEnv) ExePath() (string, error)    { return e.exe, nil }
func (e bbEnv) ProgramDir() (string, error) { return e.p.Layout.BlackboxDir, nil }
func (e bbEnv) SecureDir(dir string, usersRead bool) error {
	// Journalled: a recordings folder that was there before gets its old permissions back on a rollback.
	if usersRead {
		return e.t.SetSDDL(dir, BlackboxRecordingsSDDL)
	}
	return e.t.SetSDDL(dir, BlackboxProgramSDDL)
}
func (e bbEnv) PortFree(bind string, port int) error { return e.p.r.Sys.Mach.PortFree(bind, port) }
func (e bbEnv) FolderWritable(dir string) error {
	f, err := os.CreateTemp(dir, ".unravis-setup-*")
	if err != nil {
		return err
	}
	name := f.Name()
	f.Close()
	return os.Remove(name)
}
func (e bbEnv) FileSHA256(p string) (string, error) { return fileSHA256(p) }
func (e bbEnv) ProbeStatus(host string, port int, key string) error {
	if e.p.r.Sys.Probe == nil {
		return nil
	}
	return e.p.r.Sys.Probe(host, port, key)
}
func (e bbEnv) Sleep(d time.Duration) { e.p.r.Sys.sleep(d) }
func (e bbEnv) GrantSQLLaunchAccess(exePath, configPath, sid string) error {
	if e.p.r.Sys.GrantSQLLaunchAccess != nil {
		return e.p.r.Sys.GrantSQLLaunchAccess(exePath, configPath, sid)
	}
	return blackbox.OSEnv{}.GrantSQLLaunchAccess(exePath, configPath, sid)
}
func (e bbEnv) RevokeSQLLaunchAccess(exePath, configPath, sid string) error {
	if e.p.r.Sys.RevokeSQLLaunchAccess != nil {
		return e.p.r.Sys.RevokeSQLLaunchAccess(exePath, configPath, sid)
	}
	return blackbox.OSEnv{}.RevokeSQLLaunchAccess(exePath, configPath, sid)
}

// Compile-time check (BL-1105): bbEnv must implement blackbox.SQLLaunchRevoker
// so the installer uninstall path never silently drops the SQL launch revoke.
var _ blackbox.SQLLaunchRevoker = bbEnv{}

// bbSvc lets blackbox.Manager use the System's services.
type bbSvc struct {
	s   Services
	log func(string)
}

func (b bbSvc) State(name string) (blackbox.SvcState, error) { return b.s.State(name) }
func (b bbSvc) Create(spec blackbox.ServiceSpec) error {
	err := b.s.Create(ServiceSpec{Name: spec.Name, DisplayName: spec.DisplayName, Description: spec.Description, ExePath: spec.ExePath, Args: spec.Args})
	if err == nil {
		logRecoveryError(b.s, spec.Name, b.log)
	}
	return err
}
func (b bbSvc) Start(name string) error  { return b.s.Start(name) }
func (b bbSvc) Stop(name string) error   { return b.s.Stop(name) }
func (b bbSvc) Delete(name string) error { return b.s.Delete(name) }

// Repair is not part of the installer: only the recorder's own helper repairs a service.
func (b bbSvc) Repair(string) (blackbox.RepairResult, error) {
	return blackbox.RepairResult{}, errors.New("the installer does not repair services")
}

func logRecoveryError(s Services, name string, log func(string)) {
	if log == nil {
		return
	}
	if rc, ok := s.(interface{ TakeRecoveryError(string) error }); ok {
		if err := rc.TakeRecoveryError(name); err != nil {
			log(fmt.Sprintf("service %s: could not set recovery actions: %v", name, err))
		}
	}
}

func (p *Plan) blackbox(ctx context.Context, t *Txn) error {
	cfg, _ := p.Opts.BlackboxConfig()
	exe, cfgPath, keyPath := p.Layout.BlackboxPaths()
	st, err := p.r.Sys.Svc.State(blackbox.ServiceName)
	if err != nil {
		return err
	}
	_, cfgErr := os.Stat(cfgPath)
	if p.Op != OpInstall && cfgErr == nil {
		return p.blackboxKeep(t, exe, cfgPath, keyPath, st)
	}
	if st != blackbox.SvcNotInstalled {
		return &StepError{Msg: "A service named " + blackbox.ServiceName + " already exists on this PC.",
			Fix: "Remove that Blackbox first (unravis-blackbox remove), or install Unravis without the Blackbox."}
	}
	_, dirErr := os.Lstat(p.Layout.BlackboxDir)
	_, recErr := os.Lstat(cfg.Folder)
	u := Undo{Kind: UndoBlackbox, Path: cfg.Folder, Existed: recErr == nil, Dir: p.Layout.BlackboxDir, DirCreated: errors.Is(dirErr, os.ErrNotExist),
		Note: "Blackbox installed: remove its service, settings and new recordings"}
	if err := t.record(u); err != nil {
		return err
	}
	m := &blackbox.Manager{Svc: bbSvc{s: p.r.Sys.Svc, log: t.log}, Env: bbEnv{p: p, t: t, exe: p.staged[BlackboxExeName], progExisted: !errors.Is(dirErr, os.ErrNotExist)}, Disk: p.r.Sys.Disk}
	res, err := m.Install(cfg)
	if err != nil {
		var ie *blackbox.InstallError
		if errors.As(err, &ie) {
			return &StepError{Msg: ie.Message, Fix: "Change the Blackbox choices, or untick the Blackbox, then run setup again.", Err: err}
		}
		return err
	}
	p.markManaged(t)
	p.readKey = res.ReadKey
	if p.Opts.ReadKeyFile != "" {
		return p.writeReadKeyFile(t, res.ReadKey)
	}
	return nil
}

// blackboxKeep is the Blackbox on an upgrade or a repair: its program is replaced, its settings kept (with a backup next to them), its
// service registered again if it went missing, and it is started.
func (p *Plan) blackboxKeep(t *Txn, exe, cfgPath, keyPath string, st blackbox.SvcState) error {
	cfg, err := blackbox.LoadConfig(cfgPath)
	if err != nil {
		return &StepError{Msg: "The Blackbox settings cannot be read: " + blackbox.PlainReason(err), Fix: "Fix blackbox.json (its backup is blackbox.json.bak), then run setup again.", Err: err}
	}
	data, err := os.ReadFile(cfgPath)
	if err != nil {
		return err
	}
	if err := t.WriteFile(cfgPath+".bak", data, "Blackbox settings backup"); err != nil {
		return err
	}
	if staged, ok := p.staged[BlackboxExeName]; ok {
		if err := t.PlaceFile(staged, exe); err != nil {
			return &StepError{Msg: "Could not replace the Blackbox program: " + err.Error() + ".", Fix: "Restart the PC, then run setup again.", Err: err}
		}
		sqlSt, sqlErr := p.r.Sys.Svc.State(blackbox.SQLServiceName)
		if sqlErr != nil {
			p.sqlRestoreFailed = true
			t.log("could not check " + blackbox.SQLServiceName + " state: " + sqlErr.Error())
			if p.svcWasRunning[blackbox.SQLServiceName] {
				p.note(t, "The SQL service %s did not come back after the upgrade and is not recording because its launch permissions could not be restored. %s", blackbox.SQLServiceName, sqlRepairFix(cfg.Name, false))
			}
		} else if sqlSt != blackbox.SvcNotInstalled {
			m := &blackbox.Manager{Svc: bbSvc{s: p.r.Sys.Svc, log: t.log}, Env: bbEnv{p: p, t: t, exe: exe}, Disk: p.r.Sys.Disk}
			granted, rerr := m.RestoreSQLLaunchAfterReplace(p.Layout.BlackboxDir)
			if rerr != nil || !granted {
				p.sqlRestoreFailed = true
				if rerr != nil {
					t.log("could not restore launch permissions for " + blackbox.SQLServiceName + ": " + rerr.Error())
				} else {
					t.log("could not restore launch permissions for " + blackbox.SQLServiceName + ": no matching install record")
				}
				if p.svcWasRunning[blackbox.SQLServiceName] {
					if rerr != nil {
						p.note(t, "The SQL service %s did not come back after the upgrade and is not recording because its launch permissions could not be restored. %s", blackbox.SQLServiceName, sqlRepairFix(cfg.Name, false))
					} else {
						p.note(t, "The SQL service %s did not come back after the upgrade and is not recording because there is no SQL install record to restore its launch permissions. %s", blackbox.SQLServiceName, sqlRepairFix(cfg.Name, true))
					}
				}
			}
		}
	}
	if st == blackbox.SvcNotInstalled {
		if _, err := os.Stat(keyPath); err != nil {
			return &StepError{Msg: "The Blackbox service is missing and so is its read key.", Fix: "Uninstall the Blackbox (keep the recordings), then add it again."}
		}
		spec := ServiceSpec{Name: blackbox.ServiceName, DisplayName: "Unravis Blackbox",
			Description: "Records CPU, memory, disk, network and process load every few seconds so the evidence exists when something goes wrong. Read only.",
			ExePath:     exe, Args: []string{"service", "--config", cfgPath, "--key-file", keyPath}}
		if err := t.CreateService(spec); err != nil {
			return err
		}
		logRecoveryError(p.r.Sys.Svc, spec.Name, t.log)
	}
	_ = cfg
	p.markManaged(t)
	// A person stopped it on purpose and it was not running when setup began: leave it off.
	if !p.svcWasRunning[blackbox.ServiceName] {
		if _, merr := os.Stat(filepath.Join(p.Layout.BlackboxDir, blackbox.StoppedByUserMarkerName)); merr == nil {
			return nil
		}
	}
	return t.StartService(blackbox.ServiceName)
}

// markManaged leaves the marker that tells the Blackbox service Unravis updates it together with itself, so it does not update itself
// to a program the pinned Unravis would refuse. A failure is only logged: the install must not fail for it.
func (p *Plan) markManaged(t *Txn) {
	path := filepath.Join(p.Layout.BlackboxDir, blackbox.ManagedMarkerName)
	if err := t.WriteFile(path, []byte("Unravis updates this Blackbox together with itself.\r\n"), "Blackbox marker"); err != nil {
		t.log("Blackbox marker: " + err.Error())
	}
}

// writeReadKeyFile writes the silent-mode read key to the file the config names, readable by the person and the system only. The key
// itself is never logged.
func (p *Plan) writeReadKeyFile(t *Txn, key string) error {
	f := p.Opts.ReadKeyFile
	if err := t.MkdirAll(filepath.Dir(f)); err != nil {
		return err
	}
	if p.r.UserSID == "" {
		return errors.New("the person's account is not known, so the read key file cannot be locked to them")
	}
	if _, err := os.Lstat(f); err == nil {
		return readKeyFileExists(f)
	}
	// Made new, with its list in the create call: there is no moment when the key sits under the folder's inherited permissions.
	if err := t.CreateFileSDDL(f, ReadKeyFileSDDL(p.r.UserSID), []byte(key+"\r\n")); err != nil {
		if errors.Is(err, os.ErrExist) {
			return readKeyFileExists(f)
		}
		return err
	}
	return nil
}

func readKeyFileExists(f string) error {
	return &StepError{Msg: "The read key file " + f + " is already there. Setup does not replace a file.",
		Fix: "Choose a file name that does not exist yet, then run setup again."}
}

func (p *Plan) firewall(ctx context.Context, t *Txn) error {
	cfg, _ := p.Opts.BlackboxConfig()
	exe, _, _ := p.Layout.BlackboxPaths()
	rule := FirewallRule{Name: FirewallRuleName(cfg.Port), Port: cfg.Port, RemoteAddresses: p.Opts.Firewall.RemoteAddresses, Program: exe}
	if old, err := p.r.Sys.FW.Get(rule.Name); err == nil && sameRule(old, rule) {
		return nil
	}
	return t.AddFirewallRule(rule)
}

func sameRule(a, b FirewallRule) bool {
	if a.Port != b.Port || !samePath(a.Program, b.Program) || len(a.RemoteAddresses) != len(b.RemoteAddresses) {
		return false
	}
	for i := range a.RemoteAddresses {
		if a.RemoteAddresses[i] != b.RemoteAddresses[i] {
			return false
		}
	}
	return true
}

func (p *Plan) shortcuts(ctx context.Context, t *Txn) error {
	l := p.Layout
	open := Shortcut{Target: l.AppExe, WorkDir: l.InstallDir, Description: "Unravis: read-only audit investigations", Icon: l.AppExe}
	quit := Shortcut{Target: l.AppExe, Args: quitLinkArg, WorkDir: l.InstallDir, Description: "Quit Unravis", Icon: l.AppExe}
	startup := open
	startup.Args = startupLinkArg
	// write puts one link in place. A link inside a folder that is itself a junction or link (guard) is skipped with a log line; it
	// never fails the install and never touches the other links.
	write := func(link string, s Shortcut, guard bool) error {
		if guard {
			if err := p.r.refuseLink(filepath.Dir(link)); err != nil {
				t.Logf("shortcut skipped: %v", err)
				return nil
			}
		}
		data, err := shortcutBytes(s)
		if err != nil {
			return err
		}
		if err := t.MkdirAll(filepath.Dir(link)); err != nil {
			return err
		}
		return t.WriteFile(link, data, "shortcut")
	}
	// The elevated worker leaves every link inside the user's profile to the setup window (WP-74i).
	for _, c := range []struct {
		link string
		s    Shortcut
	}{{l.StartMenuLink, open}, {l.QuitLink, quit}} {
		if c.link == "" || (p.r.NoProfileLinks && p.r.isProfileLink(c.link)) {
			continue
		}
		if err := write(c.link, c.s, false); err != nil {
			return err
		}
	}
	if l.ReleasesLink != "" && (!p.r.NoProfileLinks || !p.r.isProfileLink(l.ReleasesLink)) && p.dashboardInstalled() {
		if err := p.r.refuseLink(filepath.Dir(l.ReleasesLink)); err != nil {
			t.Logf("shortcut skipped: %v", err)
		} else {
			if mayWriteLink(l.ReleasesLink, l.ReleasesExe) {
				if err := write(l.ReleasesLink, l.releasesShortcut(), false); err != nil {
					return err
				}
			}
			if _, ours := linkIsOurs(l.legacyReleasesLink(), l.legacyReleasesExe()); ours {
				if err := t.RemoveFile(l.legacyReleasesLink(), "legacy dashboard shortcut"); err != nil {
					return err
				}
			}
		}
	}
	if p.r.NoProfileLinks {
		return nil
	}
	// A Desktop link that points to another program is left alone.
	if l.DesktopLink != "" && mayWriteLink(l.DesktopLink, l.AppExe) {
		if err := write(l.DesktopLink, open, true); err != nil {
			return err
		}
	}
	// On an upgrade or a reinstall with "Start at sign-in" still on, this also replaces an older Startup link that lacks
	// --background with the current one.
	// A Startup link that points to another program is left alone too.
	if p.Opts.StartAtSignIn && l.StartupLink != "" {
		if !mayWriteLink(l.StartupLink, l.AppExe) {
			t.Logf("shortcut skipped: %s belongs to something else", l.StartupLink)
			return nil
		}
		return write(l.StartupLink, startup, true)
	}
	return nil
}

func (p *Plan) arp(ctx context.Context, t *Txn) error {
	root, key := p.Layout.ARPRoot, ARPKey
	if err := t.CreateKey(root, key, ""); err != nil {
		return err
	}
	setup := `"` + p.Layout.SetupExe + `"`
	values := []struct{ name, value string }{
		{"DisplayName", ProductName},
		{"DisplayVersion", p.Version},
		{"Publisher", ProductName},
		{"InstallLocation", p.Layout.InstallDir},
		{"DisplayIcon", p.Layout.AppExe},
		{"UninstallString", setup + " --uninstall"},
		{"QuietUninstallString", setup + " --uninstall --silent"},
		{"ModifyPath", setup + " --repair"},
	}
	for _, v := range values {
		if err := t.SetString(root, key, v.name, v.value); err != nil {
			return err
		}
	}
	size := uint32((p.r.Payload.Size() + 1023) / 1024)
	if err := t.SetDWORD(root, key, "EstimatedSize", size); err != nil {
		return err
	}
	return t.SetDWORD(root, key, "NoModify", 0)
}

func (p *Plan) saveState(ctx context.Context, t *Txn) error {
	s := State{Version: p.Version, Scope: p.Opts.Scope, Location: p.Layout.InstallDir, StartAtSignIn: p.Opts.StartAtSignIn,
		Blackbox: p.Opts.Blackbox, Firewall: p.Opts.Firewall, SharedRoot: p.Layout.SharedRoot, Installed: p.r.Sys.now().UTC()}
	if p.Old != nil && p.Op != OpInstall && !p.Old.State.Installed.IsZero() {
		s.Installed = p.Old.State.Installed
	}
	if p.Opts.Firewall != nil && p.Opts.Blackbox != nil {
		s.FirewallRule = FirewallRuleName(p.Opts.Blackbox.Port)
	}
	s.PathAdded = p.pathAdded
	if s.PathAdded == nil && p.Old != nil {
		s.PathAdded = p.Old.State.PathAdded
	}
	s.HomestretchFiles = make(map[string]string)
	if p.Old != nil {
		for name, id := range p.Old.State.HomestretchFiles {
			s.HomestretchFiles[name] = id
		}
	}
	for name, id := range p.homestretchFiles {
		s.HomestretchFiles[name] = id
	}
	if p.adoptBlackbox {
		p.adoptInstalledBlackbox(&s)
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return t.WriteFile(p.Layout.StateFile, data, "setup choices")
}

// verify runs the placed program with --version: proof it starts before the old files (kept in the backup folder) are let go.
func (p *Plan) verify(ctx context.Context, t *Txn) error {
	if p.r.Sys.RunVersion == nil {
		return nil
	}
	out, err := p.r.Sys.RunVersion(p.Layout.AppExe)
	if err != nil {
		return &StepError{Msg: "The new unravis.exe did not start: " + err.Error() + ".",
			Fix: "Security software may be blocking it. Allow the Unravis folder in your antivirus, then run setup again.", Err: err}
	}
	if !strings.Contains(out, strings.TrimPrefix(p.Version, "v")) {
		return &StepError{Msg: "The program in place reports “" + strings.TrimSpace(out) + "”, not version " + p.Version + ".",
			Fix: "Run setup again; if it fails the same way, download the setup program again."}
	}
	return nil
}

// keepPrevious keeps the setup program the upgrade just replaced, with a marker, so a new version that cannot start can be taken
// back (internal/update/health.go). The old setup carries the old program files, so going back is this same installer run with
// --allow-downgrade. Nothing here is fatal to the install: a run that cannot keep the old setup still upgrades, and says so in its log.
// Going back (a downgrade) or reinstalling the same version keeps nothing and clears an earlier copy.
func (p *Plan) keepPrevious(ctx context.Context, t *Txn) error {
	dir := filepath.Join(p.Layout.InstallDir, update.PreviousDir)
	from, errFrom := update.ParseVersion(p.Old.Version)
	to, errTo := update.ParseVersion(p.Version)
	if errFrom != nil || errTo != nil || update.Compare(to, from) <= 0 {
		// Removed only when everything in it is ours: the name ".previous" alone does not make a folder the installer's.
		if err := removeWorkFolder(p.Layout.InstallDir, update.PreviousDir); err != nil {
			t.log("previous version: could not remove " + dir + ": " + err.Error())
		}
		return nil
	}
	var old string
	for _, u := range t.j.Undos() {
		if u.Kind == UndoRestoreFile && samePath(u.Path, p.Layout.SetupExe) {
			old = u.Backup
		}
	}
	if old == "" {
		t.log("previous version: the old setup program was not in the folder, so nothing is kept to go back to")
		return nil
	}
	// A setup from before the hand-over checks cannot be started the way a rollback starts it (it would refuse the flags), so
	// keeping it would only make a rollback that cannot work.
	if !setupCanBeRolledBackTo(old) {
		t.log("previous version: the old setup program is too old to be started for a rollback, so nothing is kept")
		if err := removeWorkFolder(p.Layout.InstallDir, update.PreviousDir); err != nil {
			t.log("previous version: could not remove " + dir + ": " + err.Error())
		}
		return nil
	}
	// A folder that is not ours (the person's own files under that name) is left as it is: nothing is kept, and the rollback never
	// gets a record that could delete it.
	if err := removeWorkFolder(p.Layout.InstallDir, update.PreviousDir); err != nil {
		t.log("previous version: could not clear the earlier copy: " + err.Error())
		return nil
	}
	// A rollback removes the folder again if the run fails after this point. It is not in the list the commit removes.
	if err := t.record(Undo{Kind: UndoRemoveTree, Path: dir, Note: "kept-version folder created: remove " + dir}); err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.log("previous version: could not make " + dir + ": " + err.Error())
		return nil
	}
	dst := filepath.Join(dir, update.PreviousSetupName)
	if err := copyFile(ctx, old, dst); err != nil {
		t.log("previous version: could not keep the old setup: " + err.Error())
		_ = os.RemoveAll(dir)
		return nil
	}
	sum, err := fileSHA256(dst)
	if err != nil {
		_ = os.RemoveAll(dir)
		t.log("previous version: could not hash the old setup: " + err.Error())
		return nil
	}
	m := update.Marker{From: from.String(), To: to.String(), SetupSHA256: sum, At: p.r.Sys.now().UTC()}
	if err := update.WriteMarker(dir, m); err != nil {
		_ = os.RemoveAll(dir)
		t.log("previous version: could not write the marker: " + err.Error())
		return nil
	}
	t.log("previous version " + m.From + " kept in " + dir)
	return nil
}

// setupCanBeRolledBackTo says the setup program at path knows the flags a rollback passes to it. The flag names are plain strings in the
// program, so this reads them from the file; a setup that lacks one is from before the hand-over checks.
func setupCanBeRolledBackTo(path string) bool {
	return update.FileHasAll(path, "expect-sha256", "expect-version", "allow-downgrade")
}

// checkAdminOnly refuses a folder that someone other than administrators, the system or a service may change: its owner must be the
// system or the administrators, and checkNoOthersWrite must pass.
func checkAdminOnly(name string, fs datadir.FolderSecurity) error {
	switch fs.Owner {
	case "S-1-5-18", "S-1-5-32-544":
	default:
		return fmt.Errorf("%s is owned by %s", name, fs.Owner)
	}
	return checkNoOthersWrite(name, fs)
}

// checkNoOthersWrite is the access-list half of checkAdminOnly: the list must exist and give nobody but the system and the
// administrators a right to write or change (or take ownership of) the item.
func checkNoOthersWrite(name string, fs datadir.FolderSecurity) error {
	const write = 0x2 | 0x4 | 0x10 | 0x40 | 0x100 | 0x10000 | 0x40000 | 0x80000 | 0x10000000 | 0x40000000
	if fs.NullDACL {
		return fmt.Errorf("%s has no access list", name)
	}
	for _, a := range fs.ACEs {
		if a.Type != 0 {
			continue
		}
		switch a.SID {
		case "S-1-5-18", "S-1-5-32-544":
			continue
		}
		if a.Mask&write != 0 {
			return fmt.Errorf("%s lets %s change it", name, a.SID)
		}
	}
	return nil
}

// notePathAdded works out, once, whether this install is the one that puts the bin folder on the PATH. A repair or upgrade keeps what
// the first install found; a first install checks the PATH before it adds the entry. A PATH that cannot be read leaves it unknown (nil),
// which uninstall treats as "ours" (the old behaviour).
func (p *Plan) notePathAdded(root Root) {
	if p.Old != nil {
		p.pathAdded = p.Old.State.PathAdded
		return
	}
	has, err := p.r.Sys.Env.HasPathEntry(root, p.Layout.CLIDir)
	if err != nil {
		return
	}
	added := !has
	p.pathAdded = &added
}
