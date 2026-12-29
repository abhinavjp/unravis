package setup

import (
	"api-audit-explorer/internal/update"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/keeper"
)

// An uninstall is not journalled: removing is what it is for, and a half-done uninstall is finished by running it again. It goes on
// past a failed step and lists what it could not remove. Data is removed only when the person asked for it and typed the confirmation;
// shared data is never removed without that.

type uninstallState struct {
	left []string
	kept []string
	// recordings is the folder of Blackbox recordings that stay, "" when there are none (BL-1596).
	recordings string
}

func uninstallSteps(p *Plan) []Step {
	steps := []Step{{ID: "close-app", Title: "Close Unravis", Do: p.closeApp}}
	if p.Opts.Blackbox != nil || p.blackboxPresent() {
		steps = append(steps, Step{ID: "blackbox", Title: "Remove the Blackbox recorder", Do: p.removeBlackbox})
	}
	if p.Opts.Scope == ScopeMachine {
		steps = append(steps,
			Step{ID: "keeper-service", Title: "Remove the key keeper service", Do: p.removeKeeper},
			Step{ID: "reader-pin", Title: "Remove the AI reader record", Do: p.removeReaderPinAtUninstall},
		)
	}
	steps = append(steps,
		Step{ID: "shortcuts", Title: "Remove the shortcuts", Do: p.removeShortcuts},
		Step{ID: "arp", Title: "Remove Unravis from Installed apps", Do: p.removeARP},
	)
	if p.cliPresent() {
		steps = append(steps, Step{ID: "cli-path", Title: "Remove the unravis command from the path", Do: p.removeCLIPath})
	}
	steps = append(steps,
		Step{ID: "program-files", Title: "Remove the program files", Do: p.removeProgramFiles},
		Step{ID: "data", Title: "Cases and saved connections", Do: p.removeData},
	)
	return steps
}

func (p *Plan) un() *uninstallState {
	if p.unState == nil {
		p.unState = &uninstallState{}
	}
	return p.unState
}

func (p *Plan) leftf(format string, a ...any) {
	p.un().left = append(p.un().left, fmt.Sprintf(format, a...))
}

func (p *Plan) blackboxPresent() bool {
	for _, name := range []string{blackbox.ServiceName, blackbox.SQLServiceName} {
		if st, err := p.r.Sys.Svc.State(name); err == nil && st != blackbox.SvcNotInstalled {
			return true
		}
	}
	_, cfg, _ := p.Layout.BlackboxPaths()
	_, err := os.Stat(cfg)
	return err == nil
}

// checkUninstallConfirmations refuses a deletion without its typed confirmation, before anything is removed.
func checkUninstallConfirmations(p *Plan) error {
	u := p.Uninst
	if u.DeleteCases && u.ConfirmCases != ConfirmDeleteWord {
		return problem("confirmCases", "To delete the cases and saved connections, type %s.", ConfirmDeleteWord)
	}
	if u.DeleteRecordings {
		name := p.blackboxName()
		if name == "" {
			return problem("confirmRecordings", "No Blackbox recordings were found to delete.")
		}
		if u.ConfirmRecordings != name {
			return problem("confirmRecordings", "To delete the Blackbox recordings, type the Blackbox name exactly: %s.", name)
		}
	}
	return nil
}

// blackboxConfig is the installed Blackbox's settings: blackbox.json, else what setup-state.json says.
func (p *Plan) blackboxConfig() (blackbox.Config, bool) {
	_, cfgPath, _ := p.Layout.BlackboxPaths()
	if c, err := blackbox.LoadConfig(cfgPath); err == nil {
		return c, true
	}
	return p.Opts.BlackboxConfig()
}

func (p *Plan) blackboxName() string {
	c, ok := p.blackboxConfig()
	if !ok {
		return ""
	}
	return c.Name
}

func (p *Plan) removeBlackbox(ctx context.Context, t *Txn) error {
	exe, cfgPath, keyPath := p.Layout.BlackboxPaths()
	cfg, haveCfg := p.blackboxConfig()
	cfgValid := haveCfg && cfg.Validate() == nil
	svc := bbSvc{s: p.r.Sys.Svc}
	env := bbEnv{p: p, exe: exe}
	sqlMgr := &blackbox.SQLManager{Svc: svc, Env: env}
	m := &blackbox.Manager{Svc: svc, Env: env, Disk: p.r.Sys.Disk}
	if cfgValid {
		m.SQL = sqlMgr
	}
	del := p.Uninst.DeleteRecordings && cfgValid
	keepHostFiles := false
	if res, err := m.Remove(cfg, keyPath, del, p.Uninst.ConfirmRecordings); err != nil && !errors.Is(err, blackbox.ErrNotInstalled) {
		if t != nil {
			t.log("Blackbox remove failed: " + err.Error())
		}
		if hostSt, hostErr := p.r.Sys.Svc.State(blackbox.ServiceName); hostErr != nil || hostSt != blackbox.SvcNotInstalled {
			keepHostFiles = true
			if sqlSt, sqlErr := p.r.Sys.Svc.State(blackbox.SQLServiceName); sqlErr != nil || sqlSt != blackbox.SvcNotInstalled {
				p.leftf("Blackbox service %s (not removed because the SQL service %s could not be removed; the settings and program files were kept so it still starts; from an administrator command prompt run: sc.exe stop %s then sc.exe delete %s, then run uninstall again)", blackbox.ServiceName, blackbox.SQLServiceName, blackbox.SQLServiceName, blackbox.SQLServiceName)
			} else {
				p.leftf("Blackbox service %s (could not be removed; its settings and program files were kept so it can still start)", blackbox.ServiceName)
			}
		} else {
			p.leftf("Blackbox service %s (removal did not complete)", blackbox.ServiceName)
		}
	} else {
		if hostSt, hostErr := p.r.Sys.Svc.State(blackbox.ServiceName); hostErr == nil && hostSt != blackbox.SvcNotInstalled {
			keepHostFiles = true
		}
		if res.SQLNote != "" {
			if t != nil {
				t.log(res.SQLNote)
			}
			p.leftf("%s", sqlCleanupLeftover(res.SQLNoteStage, res.SQLNote))
		} else if sqlSt, sqlErr := p.r.Sys.Svc.State(blackbox.SQLServiceName); sqlErr != nil {
			if t != nil {
				t.log("could not check " + blackbox.SQLServiceName + " state: " + sqlErr.Error())
			}
			p.leftf("SQL service %s (could not check whether it is installed; from an administrator command prompt run: sc.exe stop %s then sc.exe delete %s)", blackbox.SQLServiceName, blackbox.SQLServiceName, blackbox.SQLServiceName)
		} else if sqlSt != blackbox.SvcNotInstalled {
			if cfgValid {
				sql := *sqlMgr
				sql.DeleteData = del
				if serr := sql.RemoveSQL(cfg, cfg.Name); serr != nil && !errors.Is(serr, blackbox.ErrNotSQLInstalled) {
					if t != nil {
						t.log("could not remove " + blackbox.SQLServiceName + ": " + serr.Error())
					}
					var ie *blackbox.InstallError
					stage := ""
					if errors.As(serr, &ie) {
						stage = ie.Stage
					}
					p.leftf("%s", sqlCleanupLeftover(stage, ""))
				}
			} else {
				if _, stopErr := p.r.Sys.stopService(blackbox.SQLServiceName); stopErr != nil {
					if t != nil {
						t.log("could not stop " + blackbox.SQLServiceName + ": " + stopErr.Error())
					}
					p.leftf("SQL service %s (could not be stopped; from an administrator command prompt run: sc.exe stop %s then sc.exe delete %s)", blackbox.SQLServiceName, blackbox.SQLServiceName, blackbox.SQLServiceName)
				} else if delErr := p.r.Sys.Svc.Delete(blackbox.SQLServiceName); delErr != nil && !errors.Is(delErr, ErrNotFound) {
					if t != nil {
						t.log("could not delete " + blackbox.SQLServiceName + ": " + delErr.Error())
					}
					p.leftf("SQL service %s (could not be deleted; from an administrator command prompt run: sc.exe delete %s)", blackbox.SQLServiceName, blackbox.SQLServiceName)
				} else {
					// BL-1105: even when blackbox.json is missing or invalid, take back
					// the SQL service's launch entries before the files are removed.
					p.takeBackSQLLaunch(t, env)
				}
			}
		} else {
			// BL-1105: the service was deleted outside this product (sc.exe), so nothing has taken its entries back yet. The
			// install record that remove-sql would have deleted is the sign of that.
			if _, serr := os.Stat(filepath.Join(p.Layout.BlackboxDir, "sql-install.json")); !errors.Is(serr, os.ErrNotExist) {
				p.takeBackSQLLaunch(t, env)
			}
		}
	}
	if !keepHostFiles {
		for _, f := range []string{keyPath, cfgPath, cfgPath + ".bak", cfgPath + blackbox.LastKnownGoodSuffix, exe, filepath.Join(p.Layout.BlackboxDir, blackbox.ManagedMarkerName), filepath.Join(p.Layout.BlackboxDir, blackbox.StoppedByUserMarkerName)} {
			if err := p.removeInUse(f); err != nil {
				if t != nil {
					t.log("could not remove " + f + ": " + err.Error())
				}
				p.leftf("File %s (could not be removed)", f)
			}
		}
		blackbox.RemoveProgramCopies(p.Layout.BlackboxDir)
		removeIfEmpty(p.Layout.BlackboxDir)
	}
	if haveCfg && !del {
		if _, err := os.Stat(cfg.Folder); err == nil {
			p.un().kept = append(p.un().kept, "Blackbox recordings in "+cfg.Folder)
			p.un().recordings = cfg.Folder
		}
	}
	// The firewall rule belongs to the Blackbox.
	name := p.Old.State.FirewallRule
	if name == "" && haveCfg {
		name = FirewallRuleName(cfg.Port)
	}
	if name != "" {
		if _, err := p.r.Sys.FW.Get(name); err == nil {
			if err := p.r.Sys.FW.Remove(name); err != nil {
				p.leftf("Firewall rule %s (%v)", name, err)
			}
		}
	}
	return nil
}

// takeBackSQLLaunch removes the launch entries install-sql added for the SQL service account (BL-1105). Without a readable install
// record only the program entries are known. A failure is listed as left behind and never stops the uninstall.
func (p *Plan) takeBackSQLLaunch(t *Txn, env blackbox.Env) {
	marker := filepath.Join(p.Layout.BlackboxDir, "sql-install.json")
	if _, serr := os.Stat(marker); serr != nil && !errors.Is(serr, os.ErrNotExist) {
		if t != nil {
			t.log("could not stat SQL install record " + marker + ": " + serr.Error())
		}
		p.leftf("SQL service %s install record could not be read (continuing and revoking only the program launch entries)", blackbox.SQLServiceName)
	} else if serr == nil && !blackbox.SQLInstallRecordReadable(p.Layout.BlackboxDir) {
		if t != nil {
			t.log("SQL install record could not be read: " + marker)
		}
		p.leftf("SQL service %s install record could not be read (continuing and revoking only the program launch entries)", blackbox.SQLServiceName)
	}
	if rerr := blackbox.RevokeSQLServiceAccountReads(env, p.Layout.BlackboxDir); rerr != nil {
		if t != nil {
			t.log("could not revoke SQL launch permissions: " + rerr.Error())
		}
		p.leftf("SQL service %s launch permissions could not all be taken back (this does not block uninstall)", blackbox.SQLServiceName)
	}
	// The install record belonged to the removed service; remove it best effort so the Blackbox folder can be removed.
	if rmErr := os.Remove(marker); rmErr != nil && !errors.Is(rmErr, os.ErrNotExist) {
		if t != nil {
			t.log("could not remove SQL install record " + marker + ": " + rmErr.Error())
		}
	}
}

// removeInUse removes a program file; a file that is already gone is fine. Windows reports a service as stopped before its process has
// exited, and a program cannot be deleted until it has (security software can hold it for a moment too), so a refused delete is tried
// again for a while before it is listed as left behind.
func (p *Plan) removeInUse(f string) error {
	const step, within = 250 * time.Millisecond, 15 * time.Second
	for waited := time.Duration(0); ; waited += step {
		err := os.Remove(f)
		if err == nil || errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if waited >= within {
			return err
		}
		p.r.Sys.sleep(step)
	}
}

// sqlCleanupLeftover returns the fixed user-facing leftover sentence for a
// post-delete SQL service cleanup stage, never embedding raw error text or
// paths (BL-1105).
func sqlCleanupLeftover(stage, note string) string {
	switch stage {
	case "launch-cleanup":
		return fmt.Sprintf("SQL service %s launch permissions could not all be taken back (this does not block uninstall)", blackbox.SQLServiceName)
	case "login-cleanup":
		return fmt.Sprintf("SQL service %s was removed, but its saved SQL sign-in could not be deleted (this does not block uninstall)", blackbox.SQLServiceName)
	case "text-cleanup":
		return fmt.Sprintf("SQL service %s was removed, but its kept query text could not all be deleted (this does not block uninstall)", blackbox.SQLServiceName)
	case "":
		switch {
		case strings.Contains(note, "launch permissions"):
			return fmt.Sprintf("SQL service %s launch permissions could not all be taken back (this does not block uninstall)", blackbox.SQLServiceName)
		case strings.Contains(note, "saved SQL login"):
			return fmt.Sprintf("SQL service %s was removed, but its saved SQL sign-in could not be deleted (this does not block uninstall)", blackbox.SQLServiceName)
		case strings.Contains(note, "query text"):
			return fmt.Sprintf("SQL service %s was removed, but its kept query text could not all be deleted (this does not block uninstall)", blackbox.SQLServiceName)
		}
	}
	return fmt.Sprintf("SQL service %s (could not be removed; from an administrator command prompt run: sc.exe stop %s then sc.exe delete %s)", blackbox.SQLServiceName, blackbox.SQLServiceName, blackbox.SQLServiceName)
}

func (p *Plan) removeKeeper(ctx context.Context, t *Txn) error {
	name := keeper.ServiceName
	st, err := p.r.Sys.Svc.State(name)
	if err != nil {
		p.leftf("Service %s (%v)", name, err)
		return nil
	}
	if st == blackbox.SvcNotInstalled {
		return nil
	}
	if _, err := p.r.Sys.stopService(name); err != nil {
		p.leftf("Service %s (%v)", name, err)
		return nil
	}
	if err := p.r.Sys.Svc.Delete(name); err != nil {
		p.leftf("Service %s (%v)", name, err)
	}
	return nil
}

func (p *Plan) removeShortcuts(ctx context.Context, t *Txn) error {
	// Only a link whose target is this installation's program is removed; any other is kept and listed. In the elevated worker no link
	// inside the user's profile is touched (the setup window or silent mode removes those afterwards, WP-74j).
	l := p.Layout
	type shortcut struct{ path, target string }
	links := []shortcut{{l.StartMenuLink, l.AppExe}, {l.QuitLink, l.AppExe}}
	if !p.r.NoProfileLinks {
		links = append(links, shortcut{l.StartupLink, l.AppExe}, shortcut{l.DesktopLink, l.AppExe})
	}
	if l.ReleasesLink != "" && (!p.r.NoProfileLinks || !p.r.isProfileLink(l.ReleasesLink)) {
		if err := p.r.refuseLink(filepath.Dir(l.ReleasesLink)); err != nil {
			p.leftf("Shortcuts in %s (%v)", filepath.Dir(l.ReleasesLink), err)
		} else {
			links = append(links, shortcut{l.ReleasesLink, l.ReleasesExe}, shortcut{l.legacyReleasesLink(), l.legacyReleasesExe()})
		}
	}
	for _, link := range links {
		if link.path == "" || (p.r.NoProfileLinks && p.r.isProfileLink(link.path)) {
			continue
		}
		exists, ours := linkIsOurs(link.path, link.target)
		if !exists {
			continue
		}
		if !ours {
			p.leftf("Shortcut %s (kept: it points to another program)", link.path)
			continue
		}
		if err := os.Remove(link.path); err != nil && !errors.Is(err, os.ErrNotExist) {
			p.leftf("Shortcut %s (%v)", link.path, err)
		}
	}
	return nil
}

func (p *Plan) removeARP(ctx context.Context, t *Txn) error {
	if err := p.r.Sys.Reg.DeleteKey(p.Layout.ARPRoot, ARPKey); err != nil {
		p.leftf("Registry key %s\\%s (%v)", p.Layout.ARPRoot, ARPKey, err)
	}
	return nil
}

// cliRoot is the PATH hive setup used for this scope.
func (p *Plan) cliRoot() Root {
	if p.Opts.Scope == ScopeMachine {
		return HKLM
	}
	return HKCU
}

// cliPresent: the command line program or its PATH entry is there to remove.
func (p *Plan) cliPresent() bool {
	if p.Layout.CLIDir == "" {
		return false
	}
	for _, path := range []string{p.Layout.CLIExe, p.Layout.HomestretchExe, p.Layout.HSExe} {
		if _, err := os.Lstat(path); err == nil {
			return true
		}
	}
	has, err := p.r.Sys.Env.HasPathEntry(p.cliRoot(), p.Layout.CLIDir)
	return err != nil || has // a PATH that cannot be read is tried again by the step, which lists what it could not do
}

// removeCLIPath takes only our entry off the PATH; every other entry stays. An entry that was on the PATH before setup (the state says
// this install did not add it) is left alone.
func (p *Plan) removeCLIPath(ctx context.Context, t *Txn) error {
	if p.Old != nil && p.Old.State.PathAdded != nil && !*p.Old.State.PathAdded {
		p.un().kept = append(p.un().kept, "The PATH entry "+p.Layout.CLIDir+" (it was there before Unravis)")
		return nil
	}
	if _, err := p.r.Sys.Env.RemovePathEntry(p.cliRoot(), p.Layout.CLIDir); err != nil {
		p.leftf("PATH entry %s (%v)", p.Layout.CLIDir, err)
		return nil
	}
	if err := p.r.Sys.Env.BroadcastEnvChange(); err != nil {
		t.Logf("cli-path: could not tell running programs about the new PATH: %v", err)
	}
	return nil
}

func (p *Plan) removeProgramFiles(ctx context.Context, t *Txn) error {
	dir := p.Layout.InstallDir
	if err := p.r.refuseLink(dir); err != nil {
		return err
	}
	remove := func(f string) {
		if f == "" {
			return
		}
		if err := p.removeInUse(f); err != nil {
			p.leftf("File %s (%v)", f, err)
		}
	}
	removeProgram := func(f string) {
		id, err := programFileID(f)
		if err != nil {
			p.leftf("File %s (%v)", f, err)
		} else if name := filepath.Base(f); id != "" && (p.ownsHomestretchFile(name, id) || name == LegacyReleasesExeName && p.legacyDashboardOwned()) {
			remove(f)
		}
	}
	for _, f := range []string{p.Layout.AppExe, p.Layout.KeeperExe, p.Layout.BlackboxExe, p.Layout.StateFile} {
		remove(f)
	}
	removeProgram(p.Layout.ReleasesExe)
	removeProgram(p.Layout.legacyReleasesExe())
	// The bin folder goes only when it is empty after removing the command line programs.
	if p.Layout.CLIDir != "" {
		if err := p.r.refuseLink(p.Layout.CLIDir); err != nil {
			p.leftf("Folder %s (%v)", p.Layout.CLIDir, err)
		} else {
			remove(p.Layout.CLIExe)
			removeProgram(p.Layout.HomestretchExe)
			removeProgram(p.Layout.HSExe)
			if err := os.Remove(p.Layout.CLIDir); err != nil && !errors.Is(err, os.ErrNotExist) {
				if ents, rerr := os.ReadDir(p.Layout.CLIDir); rerr == nil && len(ents) > 0 {
					p.un().kept = append(p.un().kept, "Files you added to "+p.Layout.CLIDir)
				}
			}
		}
	}
	// The sandbox folder holds the code-mode worker alone; a file somebody else put there stays, and so does the folder then.
	if p.Layout.SandboxDir != "" {
		if err := p.r.refuseLink(p.Layout.SandboxDir); err != nil {
			p.leftf("Folder %s (%v)", p.Layout.SandboxDir, err)
		} else {
			remove(p.Layout.SandboxExe)
			if err := os.Remove(p.Layout.SandboxDir); err != nil && !errors.Is(err, os.ErrNotExist) {
				if ents, rerr := os.ReadDir(p.Layout.SandboxDir); rerr == nil && len(ents) > 0 {
					p.un().kept = append(p.un().kept, "Files you added to "+p.Layout.SandboxDir)
				}
			}
		}
	}
	// The setup program removes its own copy at the next restart when it runs from there (it normally runs from a temporary copy).
	if err := os.Remove(p.Layout.SetupExe); err != nil && !errors.Is(err, os.ErrNotExist) {
		if p.r.Sys.DeleteLater != nil && p.r.Sys.DeleteLater(p.Layout.SetupExe) == nil {
			if p.r.Sys.DeleteLater(dir) != nil {
				p.leftf("Folder %s (removed at the next restart)", dir)
			}
		} else {
			p.leftf("File %s (%v)", p.Layout.SetupExe, err)
		}
	}
	if ents, err := os.ReadDir(dir); err == nil {
		for _, e := range ents {
			if e.IsDir() && (stampName.MatchString(e.Name()) || strings.EqualFold(e.Name(), update.PreviousDir)) {
				// Removed only when what is inside is ours; a folder holding the person's own files stays, and the "Files you added" line below says so.
				if rerr := removeWorkFolder(dir, e.Name()); rerr != nil && !errors.Is(rerr, errNotOurWorkFolder) {
					p.leftf("Folder %s (%v)", filepath.Join(dir, e.Name()), rerr)
				}
			}
		}
	}
	if err := os.Remove(dir); err != nil && !errors.Is(err, os.ErrNotExist) {
		if ents, rerr := os.ReadDir(dir); rerr == nil && len(ents) > 0 && !onlySetupExe(ents) {
			p.un().kept = append(p.un().kept, "Files you added to "+dir)
		}
	}
	removeIfEmpty(MachineJournalDir(p.r.Dirs))
	return nil
}

func onlySetupExe(ents []os.DirEntry) bool {
	return len(ents) == 1 && strings.EqualFold(ents[0].Name(), SetupExeName)
}

// removeData deletes the cases and saved connections only on the person's typed yes. For everyone on this PC that is the shared folder
// with every person's cases, and its record in the registry; without the yes both stay, so a later install finds them as they were.
func (p *Plan) removeData(ctx context.Context, t *Txn) error {
	u := p.Uninst
	del := u.DeleteCases && u.ConfirmCases == ConfirmDeleteWord
	if p.Opts.Scope == ScopeMachine {
		root := p.Layout.SharedRoot
		if root == "" {
			return nil
		}
		_, statErr := os.Stat(root)
		if !del {
			if statErr == nil {
				p.un().kept = append(p.un().kept, "Cases and saved connections of everyone on this PC in "+root)
			}
		} else {
			holdsRecordings := false
			if statErr == nil {
				var err error
				if holdsRecordings, err = p.removeDataFolder(root, p.Layout.SharedCases); err != nil {
					p.leftf("Folder %s (%v)", root, err)
				}
			}
			if holdsRecordings {
				// The shared folder stays for the recordings, so its record and its emptied cases folder stay too: a later install trusts it again.
			} else if err := p.r.Sys.Reg.DeleteKey(HKLM, AnchorKey); err != nil {
				p.leftf("Registry key HKLM\\%s (%v)", AnchorKey, err)
			}
		}
		// Cases from before the shared setup stay in the person's own folder; they are never removed by an uninstall for everyone.
		if older := filepath.Join(p.r.Dirs.LocalAppData, "APIAuditExplorer"); p.r.Dirs.LocalAppData != "" {
			if _, err := os.Stat(older); err == nil {
				p.un().kept = append(p.un().kept, "Older cases in your own folder "+older)
			}
		}
		return nil
	}
	for _, d := range p.Layout.UserData {
		if _, err := os.Stat(d); err != nil {
			continue
		}
		if !del {
			p.un().kept = append(p.un().kept, "Your cases and saved connections in "+d)
			continue
		}
		if _, err := p.removeDataFolder(d, ""); err != nil {
			p.leftf("Folder %s (%v)", d, err)
		}
	}
	return nil
}

// removeDataFolder deletes a data folder. Recordings that stay and lie inside it are left where they are, with the folders that lead to
// them (BL-1596): deleting the cases is no yes to deleting the recordings. holds says that is so; emptied names a folder that is then
// kept without its contents. Folders are compared as Windows sees them, not by the text of the path.
func (p *Plan) removeDataFolder(root, emptied string) (holds bool, err error) {
	keep := p.un().recordings
	if keep == "" {
		return false, os.RemoveAll(root)
	}
	var way []os.FileInfo // the recordings folder, then every folder above it
	for cur := keep; ; cur = filepath.Dir(cur) {
		fi, serr := os.Stat(cur)
		if serr != nil {
			return true, fmt.Errorf("kept: could not check whether the Blackbox recordings are in it: %w", serr)
		}
		way = append(way, fi)
		if filepath.Dir(cur) == cur {
			break
		}
	}
	onWay := func(path string) int {
		fi, serr := os.Lstat(path)
		if serr != nil {
			return -1
		}
		return slices.IndexFunc(way, func(w os.FileInfo) bool { return os.SameFile(w, fi) })
	}
	switch onWay(root) {
	case -1:
		return false, os.RemoveAll(root)
	case 0:
		return true, errors.New("kept: the Blackbox records straight into it")
	}
	var clear func(dir string) error
	clear = func(dir string) error {
		ents, rerr := os.ReadDir(dir)
		errs := []error{rerr}
		for _, e := range ents {
			path := filepath.Join(dir, e.Name())
			switch at := onWay(path); {
			case at == 0:
			case at > 0 || emptied != "" && samePath(path, emptied):
				errs = append(errs, clear(path))
			default:
				errs = append(errs, os.RemoveAll(path))
			}
		}
		return errors.Join(errs...)
	}
	return true, clear(root)
}

func removeIfEmpty(dir string) {
	if dir != "" {
		_ = os.Remove(dir)
	}
}

// uninstall runs the uninstall steps. It stops before removing anything when Unravis is open without the person's yes to closing it,
// or a deletion lacks its typed confirmation.
func (r *Runner) uninstall(ctx context.Context, p *Plan, res Result) Result {
	if err := checkUninstallConfirmations(p); err != nil {
		res.Outcome = OutcomeInvalid
		res.Message = plainError(err) + " Nothing was removed."
		r.logf("uninstall: %v; nothing removed", err)
		return res
	}
	r.logf("start uninstall %s (scope %s, folder %s, delete cases %t, delete recordings %t)", p.Version, p.Opts.Scope, p.Layout.InstallDir,
		p.Uninst.DeleteCases, p.Uninst.DeleteRecordings)
	t := &Txn{sys: r.Sys, log: func(s string) { r.logf("%s", s) }}
	for _, s := range p.Steps {
		r.emit(StepEvent{ID: s.ID, Title: s.Title, State: StepWaiting})
	}
	for i, s := range p.Steps {
		if err := ctx.Err(); err != nil && i == 0 {
			res.Outcome = OutcomeCancelled
			res.Message = "Cancelled. Nothing was removed."
			return res
		}
		t.step = s.ID
		r.emit(StepEvent{ID: s.ID, Title: s.Title, State: StepRunning})
		before := len(p.un().left)
		err := s.Do(ctx, t)
		if err != nil && s.ID == "close-app" {
			r.emit(StepEvent{ID: s.ID, Title: s.Title, State: StepFailed, Detail: plainError(err)})
			res.Outcome = OutcomePreflightFailed
			res.Failed = s.Title
			res.Message = plainError(err) + " Nothing was removed."
			res.Fix = fixFor(err)
			r.logf("uninstall: %s: %v; nothing removed", s.ID, err)
			return res
		}
		if err != nil {
			p.leftf("%s (%v)", s.Title, err)
		}
		if len(p.un().left) > before {
			r.logf("%s: some items left: %s", s.ID, strings.Join(p.un().left[before:], "; "))
			r.emit(StepEvent{ID: s.ID, Title: s.Title, State: StepLeft})
			continue
		}
		r.logf("%s: ok", s.ID)
		r.emit(StepEvent{ID: s.ID, Title: s.Title, State: StepDone})
	}
	res.Left = p.un().left
	res.Kept = p.un().kept
	if len(res.Left) > 0 {
		res.Outcome = OutcomeLeftovers
		res.Message = "Unravis is uninstalled, but some items could not be removed."
		r.logf("uninstall done with %d item(s) left", len(res.Left))
	} else {
		res.Outcome = OutcomeDone
		res.Message = "Unravis is uninstalled."
		r.logf("uninstall done")
	}
	for _, k := range res.Kept {
		r.logf("kept: %s", k)
	}
	return res
}
