package setup

import (
	"errors"
	"path/filepath"
	"time"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/datadir"
)

// Root is a registry hive.
type Root int

const (
	HKLM Root = 1 // HKEY_LOCAL_MACHINE (64-bit view)
	HKCU Root = 2 // HKEY_CURRENT_USER
)

func (r Root) String() string {
	switch r {
	case HKLM:
		return "HKLM"
	case HKCU:
		return "HKCU"
	}
	return "HK?"
}

// Errors the system interfaces return.
var (
	// ErrNotFound is a registry key or value, a service or a firewall rule that does not exist.
	ErrNotFound = errors.New("not found")
	// ErrWrongType is a registry value that is not plain text (REG_SZ).
	ErrWrongType = errors.New("the registry value is not plain text")
	// ErrAlreadyRunning is a second setup while one runs.
	ErrAlreadyRunning = errors.New("setup is already running")
	// ErrCancelled is the person saying No at the Windows approval prompt, or pressing Cancel.
	ErrCancelled = errors.New("cancelled")
	// ErrAccessDenied is a service change Windows refused because setup is not elevated (osServices.Stop and Start map their
	// ERROR_ACCESS_DENIED to it), so plan.go can tell "ask for the UAC prompt" apart from "try again later".
	ErrAccessDenied = errors.New("access denied")
)

// Registry is the Windows registry. HKLM is always the 64-bit view, the one datadir.ReadAnchor reads.
type Registry interface {
	// GetString returns a REG_SZ value; ErrNotFound when the key or value is missing, ErrWrongType for any other type.
	GetString(root Root, key, name string) (string, error)
	GetDWORD(root Root, key, name string) (uint32, error)
	// GetStrings returns a REG_MULTI_SZ value; ErrNotFound when the key or value is missing, ErrWrongType for any other type.
	GetStrings(root Root, key, name string) ([]string, error)
	SetString(root Root, key, name, value string) error
	// SetStrings sets a REG_MULTI_SZ value (the installer's list of signer thumbprints of the AI reader).
	SetStrings(root Root, key, name string, value []string) error
	SetDWORD(root Root, key, name string, value uint32) error
	DeleteValue(root Root, key, name string) error
	KeyExists(root Root, key string) (bool, error)
	// CreateKey creates key when missing. With sddl, the key's owner and access list are set to it (also when the key exists).
	CreateKey(root Root, key, sddl string) error
	// DeleteKey deletes a key that has no subkeys, with its values. A missing key is not an error.
	DeleteKey(root Root, key string) error
	// KeySecurity reads the key's owner and access list, the way datadir.ReadAnchor does.
	KeySecurity(root Root, key string) (datadir.FolderSecurity, error)
}

// Image is what the key keeper checks about the AI reader program: the SHA-256 of the file and the SHA-256 thumbprint of the leaf
// certificate of its primary Authenticode signer, both lower-case hex. Signer is "" when the file is unsigned or its signature does not verify.
type Image struct {
	SHA256 string
	Signer string
}

// Env is the PATH of this PC. REG_EXPAND_SZ values are read and written as they are (never expanded), and their type is kept.
type Env interface {
	HasPathEntry(root Root, entry string) (bool, error)
	// AddPathEntry adds entry (or removes its duplicates). added says the entry was not there before.
	AddPathEntry(root Root, entry string) (added bool, err error)
	// RemovePathEntry removes every copy of entry; removed says there was one. A missing key or value is not an error (removed false).
	RemovePathEntry(root Root, entry string) (removed bool, err error)
	// BroadcastEnvChange tells running programs the environment changed: SendMessageTimeout(HWND_BROADCAST, WM_SETTINGCHANGE, 0,
	// "Environment", SMTO_ABORTIFHUNG, 5000). Callers only log a failure.
	BroadcastEnvChange() error
}

// ServiceSpec is a Windows service setup registers.
type ServiceSpec struct {
	Name        string   `json:"name"`
	DisplayName string   `json:"displayName"`
	Description string   `json:"description"`
	ExePath     string   `json:"exePath"`
	Args        []string `json:"args,omitempty"`
	// Account is the account the service runs as: "" is LocalSystem, "NT SERVICE\<name>" the service's own virtual account. The keeper
	// seals saved passwords for its account, so setup never changes the account of an existing keeper service.
	Account string `json:"account,omitempty"`
	// SIDUnrestricted gives the service its own service SID in its token (the SID the keeper's folder grants).
	SIDUnrestricted bool `json:"sidUnrestricted,omitempty"`
	DelayedStart    bool `json:"delayedStart,omitempty"`
}

// Services is the Windows service manager.
type Services interface {
	State(name string) (blackbox.SvcState, error)
	Create(spec ServiceSpec) error
	// Config returns the registered program, arguments and account; ErrNotFound when the service does not exist.
	Config(name string) (ServiceSpec, error)
	// SetConfig changes the program path, arguments, names and description. It never changes the account.
	SetConfig(spec ServiceSpec) error
	Start(name string) error
	Stop(name string) error
	Delete(name string) error
}

// FirewallRule is an inbound allow rule for one TCP port from listed addresses.
type FirewallRule struct {
	Name            string   `json:"name"`
	Port            int      `json:"port"`
	RemoteAddresses []string `json:"remoteAddresses"`
	Program         string   `json:"program,omitempty"`
}

// Firewall is Windows Defender Firewall.
type Firewall interface {
	// Get returns the rule; ErrNotFound when there is none.
	Get(name string) (FirewallRule, error)
	Add(rule FirewallRule) error
	Remove(name string) error
}

// FileSecurity reads and sets the owner and access list of folders and files.
type FileSecurity interface {
	// Read returns the folder's file ID, owner and access list (datadir.ReadFolderSecurity on Windows); datadir.ErrNotShared when it
	// does not exist.
	Read(path string) (datadir.FolderSecurity, error)
	// SDDL returns the owner and access list as text, so an undo can put them back.
	SDDL(path string) (string, error)
	// SetSDDL sets the owner and access list; a "P" in the DACL flags stops inheritance from the parent.
	SetSDDL(path, sddl string) error
	// MkdirSDDL creates one folder with the owner and access list already set (CreateDirectory with a security descriptor), so there
	// is no moment when it has the parent's permissions.
	MkdirSDDL(path, sddl string) error
	// CreateFileSDDL creates a new file holding data with the owner and access list already set in the create call, so there is no
	// moment when it has the parent's permissions. It fails with os.ErrExist when the file is already there.
	CreateFileSDDL(path, sddl string, data []byte) error
	// ReadFileProven opens path once without following a link, proves it on that handle (a plain disk file, no link, one name, the
	// path is the real path, owned by the system or the administrators group, and nobody else may write it or change its list) and
	// returns at most max bytes read from the same handle; it never reopens the path. path must be the full long (canonical) path:
	// an 8.3 short name or a mapped drive is refused. The folders above the file are NOT proven here (the open follows a link in
	// them, and the final-path check then refuses it); the caller proves them. os.ErrNotExist: the file is not there (the folder
	// above it is, or Windows said so). errors.Is(err, ErrNotProven): refused (the text says why), which includes a missing folder
	// above it. Any other error is a refusal too. The file is never changed.
	ReadFileProven(path string, max int64) ([]byte, error)
}

// ErrNotProven is what FileSecurity.ReadFileProven wraps when the file is not one only administrators made.
var ErrNotProven = errors.New("the file is not one only administrators made")

// Paths turns a path into the one Windows would really use.
type Paths interface {
	// Canonical returns the full path with 8.3 short names written out, trailing dots and spaces dropped and dot parts resolved
	// (GetFullPathName and GetLongPathName on Windows). The path need not exist: the part that does is expanded.
	Canonical(path string) (string, error)
}

// cleanPaths is the Paths of tests: a clean of the path.
type cleanPaths struct{}

func (cleanPaths) Canonical(p string) (string, error) { return filepath.Clean(p), nil }

// Process is a running program.
type Process struct {
	PID uint32 `json:"pid"`
	Exe string `json:"exe"`
	// SID is the account the program runs as. "" means the list did not say; UnknownOwner means it could not be read.
	SID string `json:"sid,omitempty"`
}

// UnknownOwner is the SID of a program whose owner could not be read (it belongs to someone setup cannot look at).
const UnknownOwner = "unknown"

// Processes lists and ends running programs.
type Processes interface {
	List() ([]Process, error)
	Terminate(pid uint32) error
	// TerminateIf ends the process only when its program image path is exe (a reused PID is never ended by mistake); ErrNotFound
	// otherwise.
	TerminateIf(pid uint32, exe string) error
}

// WindowsVersion is the version of Windows.
type WindowsVersion struct {
	Major, Minor, Build uint32
	Is64                bool
	Server              bool
}

// Machine answers questions about this PC.
type Machine interface {
	Windows() (WindowsVersion, error)
	FreeBytes(path string) (uint64, error)
	PortFree(bind string, port int) error
	// Browser is the path of Edge or Chrome, for the setup window and for Unravis ("" when neither is found).
	Browser() string
	WebView2() bool
	PendingReboot() bool
	IsAdmin() bool
	// CanElevate reports whether the person can approve administrator changes (a member of Administrators, or a PC that asks for an
	// administrator's password).
	CanElevate() bool
	DriveExists(root string) bool
}

// System is everything setup asks of the machine. Tests build one with NewFakeSystem.
type System struct {
	Reg  Registry
	Env  Env
	Svc  Services
	FW   Firewall
	Sec  FileSecurity
	Proc Processes
	Mach Machine
	Disk blackbox.DiskSpace
	// Paths canonicalises the paths the person typed before they are checked. Nil means a plain clean.
	Paths Paths
	// Trust checks the shared folder against the installer's record (datadir.TrustInstalled on Windows).
	Trust func(root string) error
	// ReadPin reads the installer's record of the AI reader the way the key keeper does (datadir.ReadReaderPin on Windows); the caller
	// still runs datadir.ReaderPin.Validate. Nil means the check is skipped.
	ReadPin func() (datadir.ReaderPin, error)
	// Image hashes an installed program and reads the thumbprint of the leaf certificate that signed it, the way the key keeper does
	// before it answers the AI reader (Signer is "" for a file with no valid signature). Nil means the AI reader record is not written.
	Image func(path string) (Image, error)
	// Probe asks the Blackbox status page with the read key (blackbox.OSEnv.ProbeStatus on Windows).
	Probe func(host string, port int, key string) error
	// GrantSQLLaunchAccess gives the SQL service SID the read access it needs on the recorder program and settings.
	// On Windows this is blackbox.OSEnv.GrantSQLLaunchAccess; tests set it on Fakes.
	GrantSQLLaunchAccess func(exePath, configPath, sid string) error
	// RevokeSQLLaunchAccess takes back the exact launch ALLOW entries install-sql added for the SQL service SID (BL-1105).
	// On Windows this is blackbox.OSEnv.RevokeSQLLaunchAccess; tests set it on Fakes.
	RevokeSQLLaunchAccess func(exePath, configPath, sid string) error
	// RunVersion runs "<exe> --version" and returns what it printed: proof the new program starts before the old files are let go.
	RunVersion func(exe string) (string, error)
	// DeleteLater removes a file at the next restart (a running setup cannot delete itself).
	DeleteLater func(path string) error
	// AskQuit asks the running app of the same user to quit; nil means unsupported. It takes no exe path on purpose: it never starts
	// a program.
	AskQuit func() error
	// Lock takes the one-setup-at-a-time lock; ErrAlreadyRunning when another setup holds it.
	Lock  func() (release func(), err error)
	Sleep func(time.Duration)
	Now   func() time.Time
}

func (s *System) paths() Paths {
	if s.Paths != nil {
		return s.Paths
	}
	return cleanPaths{}
}

func (s *System) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *System) sleep(d time.Duration) {
	if s.Sleep != nil {
		s.Sleep(d)
		return
	}
	time.Sleep(d)
}

// waitService polls a service until it reaches want or the time is up.
func (s *System) waitService(name string, want blackbox.SvcState, within time.Duration) error {
	const step = 250 * time.Millisecond
	for waited := time.Duration(0); ; waited += step {
		st, err := s.Svc.State(name)
		if err != nil {
			return err
		}
		if st == want {
			return nil
		}
		if waited >= within {
			return errors.New("the service " + name + " is " + st.String() + ", expected " + want.String())
		}
		s.sleep(step)
	}
}

// stopService stops a service that runs and waits for it. It reports whether the service was running.
func (s *System) stopService(name string) (bool, error) {
	st, err := s.Svc.State(name)
	if err != nil || st == blackbox.SvcNotInstalled || st == blackbox.SvcStopped {
		return false, err
	}
	if st != blackbox.SvcStopPending {
		if err := s.Svc.Stop(name); err != nil {
			return true, err
		}
	}
	return true, s.waitService(name, blackbox.SvcStopped, 30*time.Second)
}

// startService starts a service and waits until it runs.
func (s *System) startService(name string) error {
	st, err := s.Svc.State(name)
	if err != nil {
		return err
	}
	if st == blackbox.SvcRunning {
		return nil
	}
	if err := s.Svc.Start(name); err != nil {
		return err
	}
	return s.waitService(name, blackbox.SvcRunning, 20*time.Second)
}
