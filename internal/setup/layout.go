package setup

import (
	"errors"
	"path/filepath"
	"strings"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/keeper"
)

// Dirs are the folders of this PC that setup works with. The real ones come from Windows (Known Folders); tests point them at a
// temporary folder.
type Dirs struct {
	Windows        string `json:"windows"`
	ProgramFiles   string `json:"programFiles"`
	ProgramData    string `json:"programData"`
	CommonPrograms string `json:"commonPrograms"` // the all-users Start menu
	Temp           string `json:"temp"`
	// The person's own folders. The worker gets them from the setup window (an administrator approving over the shoulder has folders
	// of their own) and checks each one with CheckUserDirs.
	UserProfile  string `json:"userProfile"`
	LocalAppData string `json:"localAppData"`
	AppData      string `json:"appData"`
	Programs     string `json:"programs"` // the person's Start menu
	Startup      string `json:"startup"`  // the person's start-at-sign-in folder
	Desktop      string `json:"desktop"`  // the person's Desktop folder ("" on a PC without one)
}

// UserDirs are the person's own folders in Dirs.
type UserDirs struct {
	UserProfile  string `json:"userProfile"`
	LocalAppData string `json:"localAppData"`
	AppData      string `json:"appData"`
	Programs     string `json:"programs"`
	Startup      string `json:"startup"`
	Desktop      string `json:"desktop"`
}

// User returns the person's folders.
func (d Dirs) User() UserDirs {
	return UserDirs{UserProfile: d.UserProfile, LocalAppData: d.LocalAppData, AppData: d.AppData, Programs: d.Programs, Startup: d.Startup, Desktop: d.Desktop}
}

// WithUser replaces the person's folders.
func (d Dirs) WithUser(u UserDirs) Dirs {
	d.UserProfile, d.LocalAppData, d.AppData, d.Programs, d.Startup, d.Desktop = u.UserProfile, u.LocalAppData, u.AppData, u.Programs, u.Startup, u.Desktop
	return d
}

// CheckUserDirs makes sure the folders the window sent are the usual Windows folders of one profile, so the elevated worker never
// writes a shortcut or deletes data anywhere else.
func CheckUserDirs(u UserDirs) error {
	check := func(p, suffix string) error {
		if p == "" || !filepath.IsAbs(p) || strings.Contains(p, "..") || strings.HasPrefix(p, `\\`) {
			return errors.New("a folder of the person's profile is not a full path")
		}
		if !strings.HasSuffix(strings.ToLower(filepath.Clean(p)), strings.ToLower(suffix)) {
			return errors.New(p + " is not a usual profile folder")
		}
		if !insideFolder(p, u.UserProfile) {
			return errors.New(p + " is not inside the person's profile")
		}
		return nil
	}
	if u.UserProfile == "" || !filepath.IsAbs(u.UserProfile) || strings.Contains(u.UserProfile, "..") {
		return errors.New("the person's profile folder is missing")
	}
	for _, c := range []struct{ p, s string }{
		{u.LocalAppData, `\AppData\Local`}, {u.AppData, `\AppData\Roaming`},
		{u.Programs, `\Microsoft\Windows\Start Menu\Programs`}, {u.Startup, `\Microsoft\Windows\Start Menu\Programs\Startup`},
	} {
		if err := check(c.p, c.s); err != nil {
			return err
		}
	}
	// The Desktop folder may be missing (an older record, a PC without one); when it is there it has to be a usual one.
	if u.Desktop != "" {
		if err := check(u.Desktop, `\Desktop`); err != nil {
			return err
		}
	}
	return nil
}

// Names of the files setup places and of the registry entries it writes.
const (
	AppExeName    = "unravis.exe"
	KeeperExeName = "unravis-keeper.exe"
	// ReleasesExeName is the optional Homestretch dashboard.
	ReleasesExeName            = "homestretch-app.exe"
	ReleasesShortcutName       = "Homestretch.lnk"
	LegacyReleasesExeName      = "unravis-releases.exe"
	LegacyReleasesShortcutName = "Unravis Releases.lnk"
	// CLIInstalledName is the command line program as installed, in the CLIDirName folder (the one folder that goes on the PATH).
	CLIInstalledName   = "unravis.exe"
	HomestretchExeName = "homestretch.exe"
	HSExeName          = "hs.exe"
	CLIDirName         = "bin"
	// SandboxExeName is the code-mode worker (BL-368), alone in the SandboxDirName folder: that folder is open to restricted app
	// packages, and nothing else of Unravis may be. The names are the ones internal/codemode/winsandbox looks for.
	SandboxExeName = "unravis-sandbox.exe"
	SandboxDirName = "sandbox"
	SetupExeName   = "unravis-setup.exe"
	StateFileName  = "setup-state.json"
	ShortcutName   = "Unravis.lnk"
	// QuitShortcutName is the Start-menu entry that asks the running Unravis to quit.
	QuitShortcutName = "Quit Unravis.lnk"
	ProductName      = "Unravis"
	// ARPKey is the Add/Remove Programs entry, under HKLM (for everyone) or HKCU (just for me).
	ARPKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\Unravis`
	// BlackboxProgramFolder is the folder under Program Files that holds the Blackbox program and its settings.
	BlackboxProgramFolder = "Unravis Blackbox"
	// SharedFolderName is the shared data folder under ProgramData (datadir.Default looks for the same name).
	SharedFolderName = "Unravis"
	// MachineJournalFolder holds the journal of an elevated run, under ProgramData, locked to administrators.
	MachineJournalFolder = "Unravis Setup"
)

// DefaultLocation is the program folder a new install offers.
func DefaultLocation(scope Scope, d Dirs) string {
	if scope == ScopeUser {
		return filepath.Join(d.LocalAppData, "Programs", "Unravis")
	}
	return filepath.Join(d.ProgramFiles, "Unravis")
}

// Layout is where everything goes for one set of options.
type Layout struct {
	Scope      Scope
	InstallDir string
	AppExe     string
	KeeperExe  string
	// ReleasesExe is the releases window kept beside the app; ReleasesLink is its Start-menu entry (next to StartMenuLink).
	ReleasesExe  string
	ReleasesLink string
	// CLIDir is the folder added to the PATH for the command line programs.
	CLIDir         string
	CLIExe         string
	HomestretchExe string
	HSExe          string
	// SandboxDir holds the code-mode worker and nothing else.
	SandboxDir string
	SandboxExe string
	// BlackboxExe is the Blackbox program kept beside the app, which is where the app looks for it when it
	// installs a Blackbox on this PC or builds a pack. It is always placed, whatever the Blackbox options are.
	BlackboxExe string
	SetupExe    string
	StateFile   string
	// The shared data folder, its cases and keeper folders (machine scope only).
	SharedRoot  string
	SharedCases string
	KeeperDir   string
	// The person's own data folders (just-for-me scope; datadir's per-user layout).
	UserData []string
	// BlackboxDir is %ProgramFiles%\Unravis Blackbox.
	BlackboxDir   string
	StartMenuLink string
	StartupLink   string
	// DesktopLink is the Desktop shortcut ("" when the person has no Desktop folder); QuitLink sits next to StartMenuLink.
	DesktopLink string
	QuitLink    string
	ARPRoot     Root
}

// NewLayout works out the layout for the options.
func NewLayout(o Options, d Dirs) Layout {
	l := Layout{Scope: o.Scope, InstallDir: filepath.Clean(o.Location)}
	l.AppExe = filepath.Join(l.InstallDir, AppExeName)
	l.BlackboxExe = filepath.Join(l.InstallDir, BlackboxExeName)
	l.ReleasesExe = filepath.Join(l.InstallDir, ReleasesExeName)
	l.CLIDir = filepath.Join(l.InstallDir, CLIDirName)
	l.CLIExe = filepath.Join(l.CLIDir, CLIInstalledName)
	l.HomestretchExe = filepath.Join(l.CLIDir, HomestretchExeName)
	l.HSExe = filepath.Join(l.CLIDir, HSExeName)
	l.SandboxDir = filepath.Join(l.InstallDir, SandboxDirName)
	l.SandboxExe = filepath.Join(l.SandboxDir, SandboxExeName)
	l.SetupExe = filepath.Join(l.InstallDir, SetupExeName)
	l.StateFile = filepath.Join(l.InstallDir, StateFileName)
	l.BlackboxDir = filepath.Join(d.ProgramFiles, BlackboxProgramFolder)
	l.StartupLink = filepath.Join(d.Startup, ShortcutName)
	if o.Scope == ScopeMachine {
		l.KeeperExe = filepath.Join(l.InstallDir, KeeperExeName)
		l.SharedRoot = filepath.Join(d.ProgramData, SharedFolderName)
		l.SharedCases = filepath.Join(l.SharedRoot, "cases")
		l.KeeperDir = filepath.Join(l.SharedRoot, "keeper")
		l.StartMenuLink = filepath.Join(d.CommonPrograms, ShortcutName)
		l.ARPRoot = HKLM
	} else {
		l.StartMenuLink = filepath.Join(d.Programs, ShortcutName)
		l.ARPRoot = HKCU
		// The same folders datadir uses in per-user mode: the config folder and the cases folder.
		l.UserData = []string{filepath.Join(d.AppData, "APIAuditExplorer"), filepath.Join(d.LocalAppData, "APIAuditExplorer")}
	}
	if d.Desktop != "" {
		l.DesktopLink = filepath.Join(d.Desktop, ShortcutName)
	}
	l.QuitLink = filepath.Join(filepath.Dir(l.StartMenuLink), QuitShortcutName)
	l.ReleasesLink = filepath.Join(filepath.Dir(l.StartMenuLink), ReleasesShortcutName)
	return l
}

func (l Layout) legacyReleasesExe() string {
	return filepath.Join(l.InstallDir, LegacyReleasesExeName)
}

func (l Layout) legacyReleasesLink() string {
	return filepath.Join(filepath.Dir(l.StartMenuLink), LegacyReleasesShortcutName)
}

// BlackboxPaths are the settings and read key hash of an installed Blackbox.
func (l Layout) BlackboxPaths() (exe, config, key string) {
	return filepath.Join(l.BlackboxDir, blackbox.InstalledExeName), filepath.Join(l.BlackboxDir, blackbox.ConfigFileName),
		filepath.Join(l.BlackboxDir, blackbox.KeyFileName)
}

// NeedsAdmin reports whether the options need administrator approval.
func NeedsAdmin(o Options) bool { return o.Scope == ScopeMachine || o.Blackbox != nil }

// NeedsAdminFor is NeedsAdmin plus one more case: a Unravis service from an earlier machine-scope install is still on this PC. That
// matters when what setup can read about the PC (a missing or just-for-me state) says otherwise - the service can still only be
// stopped as an administrator, so the approval must be asked for up front, not discovered as an "Access is denied" mid-run. svc.State
// is read-only and works without administrator rights, so this check is safe to make before anything is elevated.
func NeedsAdminFor(svc Services, o Options) bool {
	if NeedsAdmin(o) {
		return true
	}
	for _, name := range []string{keeper.ServiceName, blackbox.ServiceName, blackbox.SQLServiceName} {
		if st, err := svc.State(name); err == nil && st != blackbox.SvcNotInstalled {
			return true
		}
	}
	return false
}
