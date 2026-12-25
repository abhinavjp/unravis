// Package winsandbox starts the code-mode worker (cmd/unravis-sandbox) inside the Windows sandbox of spec 04, section 3.7 (BL-366,
// BL-367): a job object with hard limits, only the two pipes and NUL inherited, process mitigation policies, and a Less Privileged
// AppContainer token with no capability, so the worker has no network, no files of the user and no other process to talk to.
//
// Everything fails closed. The worker file must have the SHA-256 this program was built with, the process is created suspended, its real
// token, job and mitigation policies are read back from Windows, and it is resumed only when each is what was asked for. Two things that are
// asked for are not read back: that a damaged heap ends the process (Windows has no question for it) and the list of inherited handles
// (TestWorkerHandleAudit looks at it).
// The worker's own words about itself are never used. There is no way in this package to start the worker with less than that: the
// restricted-token fallback of the spec (setting allowDegraded) is not built, and a PC without the LPAC sandbox is refused.
package winsandbox

import (
	"errors"
	"os"
	"path/filepath"

	"api-audit-explorer/internal/codemode"
)

const (
	// WorkerDirName is the folder next to the program that holds the worker, alone, so the access entry for app packages never reaches
	// another program of Unravis.
	WorkerDirName = "sandbox"
	// WorkerExeName is the worker file.
	WorkerExeName = "unravis-sandbox.exe"
	// containerPrefix starts the name of the container of a run; the rest is random, so no two runs are the same container and one
	// worker is a stranger to the next. Windows starts a container only with a profile (a folder and a registry key that the worker may
	// write), so each run has its own, and it is deleted with everything in it when the worker is gone.
	containerPrefix = "Unravis.CodeSandbox.v1."
)

// PinnedWorkerSHA256 is the SHA-256 (64 lower-case hex) of the worker this program may start. The build sets it with
// -ldflags "-X api-audit-explorer/internal/codemode/winsandbox.PinnedWorkerSHA256=...". Empty: no worker is ever started.
var PinnedWorkerSHA256 string

// Reasons a worker cannot be started. They are for the log; the person sees sandbox_unavailable.
var (
	ErrNotPinned   = errors.New("winsandbox: this build is not pinned to a sandbox worker")
	ErrWrongHash   = errors.New("winsandbox: the sandbox worker is not the file this build is pinned to")
	ErrUnsupported = errors.New("winsandbox: this system has no LPAC sandbox")
	ErrSession0    = errors.New("winsandbox: code mode does not run from a service")
	ErrNotConfined = errors.New("winsandbox: the worker did not start with the asked confinement")
)

// Spawner is the production codemode.Spawner.
type Spawner struct {
	exe string
	pin string
	// AllowSession0 lets a start be tried in session 0 (spec D6 refuses it: it is a service). Only tests set it, for a CI runner that
	// lives there; every layer of the confinement is still checked.
	AllowSession0 bool
	// tamper, in tests only, changes what was read back from the suspended worker, to prove that a mismatch is refused.
	tamper func(*confinement)
	testHooks
}

var _ codemode.Spawner = (*Spawner)(nil)

// New returns the spawner for one worker file and its pinned SHA-256.
func New(exe, pin string) *Spawner { return &Spawner{exe: exe, pin: pin} }

// Default returns the spawner for the worker that is installed next to this program, with the pin of this build.
func Default() (*Spawner, error) {
	self, err := os.Executable()
	if err != nil {
		return nil, err
	}
	return New(filepath.Join(filepath.Dir(self), WorkerDirName, WorkerExeName), PinnedWorkerSHA256), nil
}

// confinement is what Windows says about the suspended worker.
type confinement struct {
	appContainer bool // TokenIsAppContainer
	lpac         bool // a less privileged one: ALL APPLICATION PACKAGES does not count for it
	capabilities int  // number of capability SIDs in the token
	ownContainer bool // the container is the one made for this run
	image        bool // the program is the very file that was hashed
	inJob        bool
	jobLimits    bool // memory, one process, killed with this program
	jobUI        bool // all eight user interface limits
	noWin32k     bool
	noFsctl      bool // or a Windows that does not have this one (before build 22000)
	noChildren   bool
	noDynamic    bool // arbitrary code guard
	aslr         bool // bottom-up and high-entropy addresses
	strictHandle bool
	noExtensions bool
	noFonts      bool
	imageLoad    bool // no remote, no low label, System32 first
}

// check says whether every layer is on. The names of the missing ones are in the error.
func (c confinement) check() error {
	var missing []error
	for _, l := range []struct {
		name string
		on   bool
	}{
		{"app container", c.appContainer}, {"less privileged app container", c.lpac}, {"no capabilities", c.capabilities == 0},
		{"own container", c.ownContainer}, {"the pinned file", c.image}, {"job", c.inJob}, {"job limits", c.jobLimits},
		{"job ui limits", c.jobUI}, {"win32k off", c.noWin32k}, {"file system controls off", c.noFsctl}, {"no child processes", c.noChildren},
		{"no dynamic code", c.noDynamic}, {"random addresses", c.aslr},
		{"strict handles", c.strictHandle}, {"no extension points", c.noExtensions},
		{"no fonts", c.noFonts}, {"image load", c.imageLoad},
	} {
		if !l.on {
			missing = append(missing, errors.New(l.name))
		}
	}
	if len(missing) == 0 {
		return nil
	}
	return errors.Join(append([]error{ErrNotConfined}, missing...)...)
}
