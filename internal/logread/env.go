package logread

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"api-audit-explorer/internal/appdirs"
	"api-audit-explorer/internal/applog"
	"api-audit-explorer/internal/datadir"
	"api-audit-explorer/internal/ops/auditlog"
)

// Env is everything the reader takes from the machine. DefaultEnv fills it from the real one; a test replaces what it needs.
type Env struct {
	// Getenv reads the per-user overrides the app already honours (UNRAVIS_DATA_DIR, AUDIT_CONFIG_DIR, UNRAVIS_CRASH_DIR). The shared
	// folders (ops audit, key keeper, recorder pointer) never read it: they come from the system.
	Getenv func(string) string
	// ProgramData is the system's shared data folder ("" when there is none).
	ProgramData string
	// LocalAppData is the person's local data folder (the setup logs live below it).
	LocalAppData string
	// CallerSystem says the caller is SYSTEM or runs in session 0 (a Salt call): the per-user logs of an account are not its to read.
	CallerSystem bool
	// Dirs replaces the folder of a kind (tests only). A kind in it skips every other resolution and every folder check.
	Dirs map[Kind]string
	// FolderCheck decides whether a shared folder is safe to read on the ops route (nil: the real check).
	FolderCheck func(kind Kind, dir string) error
	// Layout resolves the shared data layout (nil: datadir.Resolve with an empty environment and the real trust check).
	Layout func() datadir.Layout
	// Now is the clock.
	Now func() time.Time
}

// DefaultEnv is the real machine.
func DefaultEnv() Env {
	local, _ := os.UserCacheDir() // %LOCALAPPDATA% on Windows
	return Env{Getenv: os.Getenv, ProgramData: systemProgramData(), LocalAppData: local, Now: time.Now}
}

func (e Env) now() time.Time {
	if e.Now != nil {
		return e.Now()
	}
	return time.Now()
}

func (e Env) getenv(k string) string {
	if e.Getenv == nil {
		return ""
	}
	return e.Getenv(k)
}

// thisPCName and thisPCFolder read the recorder's public pointer: %ProgramData%\Unravis Blackbox\this-pc.json, which only
// administrators and SYSTEM can write and anyone can read. Only its "folder" field is used.
const thisPCName = "this-pc.json"

// folderOf resolves the folder of a kind for a route. It returns ErrNoSuchLog for a kind that does not exist on the route, ErrDenied for a
// kind the caller may not read, and ErrNotFound when the folder is not set up on this PC. Every shared folder passes a safety check on
// the ops route.
func (e Env) folderOf(s spec, route Route) (string, error) {
	if s.admin && route != RouteOps {
		return "", ErrNoSuchLog
	}
	if s.perUser && e.CallerSystem {
		return "", ErrDenied
	}
	if d, ok := e.Dirs[s.kind]; ok {
		if d == "" {
			return "", ErrNotFound
		}
		return d, nil
	}
	var dir string
	switch s.kind {
	case KindApp:
		dir = applog.DefaultDir(e.Getenv)
	case KindCrash:
		d, err := appdirs.CrashDir(e.getenvFn())
		if err != nil {
			return "", ErrNotFound
		}
		dir = d
	case KindSetup:
		if e.LocalAppData == "" {
			return "", ErrNotFound
		}
		dir = filepath.Join(e.LocalAppData, "Unravis", "setup-logs")
	case KindFactory:
		if e.LocalAppData == "" {
			return "", ErrNotFound
		}
		dir = filepath.Join(e.LocalAppData, "Unravis", "factory", "logs") // where tools/factory/tasklog writes
	case KindBlackbox:
		d, err := e.recorderFolder()
		if err != nil {
			return "", err
		}
		dir = d
	case KindOpsAudit:
		dir = auditlog.DefaultDir()
	case KindKeeperAudit:
		l := e.layout()
		if l.Mode != datadir.ModeShared {
			if l.SharedRefused != "" {
				return "", ErrDenied
			}
			return "", ErrNotFound
		}
		dir = l.KeeperDir
	}
	if dir == "" {
		return "", ErrNotFound
	}
	if s.admin || (route == RouteOps && s.kind == KindBlackbox) {
		if err := e.checkShared(s.kind, dir); err != nil {
			return "", err
		}
	}
	return dir, nil
}

func (e Env) getenvFn() func(string) string {
	if e.Getenv == nil {
		return func(string) string { return "" }
	}
	return e.Getenv
}

func (e Env) layout() datadir.Layout {
	if e.Layout != nil {
		return e.Layout()
	}
	// The shared layout comes from the system, never from the caller's environment (as `ops case` does).
	return datadir.Resolve(func(string) string { return "" }, e.ProgramData, "", datadir.TrustInstalled)
}

func (e Env) checkShared(k Kind, dir string) error {
	if e.FolderCheck != nil {
		return e.FolderCheck(k, dir)
	}
	switch k {
	case KindOpsAudit:
		if err := auditlog.CheckDir(dir); err != nil {
			if os.IsNotExist(err) {
				return ErrNotFound
			}
			return ErrDenied
		}
		return nil
	default:
		fs, err := datadir.ReadFolderSecurity(dir)
		if err != nil {
			if err == datadir.ErrNotShared {
				return ErrNotFound
			}
			return ErrDenied
		}
		if datadir.CheckFolder("log folder", fs) != nil {
			return ErrDenied
		}
		return nil
	}
}

// recorderFolder reads the folder of the recorder from its public pointer. A pointer that is missing, unreadable or not an absolute local
// path is "not found"; the reader never guesses a folder.
func (e Env) recorderFolder() (string, error) {
	if e.ProgramData == "" {
		return "", ErrNotFound
	}
	// The pointer is only believed when the folder it lives in is one only administrators can write (the same check as every shared
	// folder): a folder that any user could create under ProgramData must not steer the reader to another place (BL-1022 review F2).
	pointerDir := filepath.Join(e.ProgramData, "Unravis Blackbox")
	if err := e.checkShared(KindBlackbox, pointerDir); err != nil {
		return "", err
	}
	p := filepath.Join(pointerDir, thisPCName)
	f, err := os.Open(p) //nolint:gosec // G304: p is the fixed pointer file below a folder that passed the shared-folder check
	if err != nil {
		return "", ErrNotFound
	}
	defer func() { _ = f.Close() }()
	var v struct {
		Folder string `json:"folder"`
	}
	if json.NewDecoder(io.LimitReader(f, 256<<10)).Decode(&v) != nil {
		return "", ErrNotFound
	}
	if !filepath.IsAbs(v.Folder) || strings.HasPrefix(v.Folder, `\\`) || strings.HasPrefix(v.Folder, "//") {
		return "", ErrNotFound
	}
	if runtime.GOOS == "windows" && strings.ContainsAny(v.Folder[min(len(v.Folder), 2):], "?*<>|\"") {
		return "", ErrNotFound
	}
	return filepath.Clean(v.Folder), nil
}
