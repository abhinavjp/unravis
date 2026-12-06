package keeper

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"api-audit-explorer/internal/datadir"
)

// The caller check of ops.read (OPS-R4b-3), spec section 6 steps 1 and 2. In this order, refusing on the first failure:
//
//  1. the pipe's SID is SYSTEM (S-1-5-18), read from the connection's token by Identify, never from an argument;
//  2. the process the pipe says is calling is held open for the whole check (a reused process id cannot take its place), and its own token's
//     SID is SYSTEM too;
//  3. only now is any file touched: the process's image path is the one the installer recorded under HKLM (a path pin), the file's SHA-256 is
//     the recorded one, and it is Authenticode-signed (WinVerifyTrust) by a certificate whose thumbprint the installer recorded. WinVerifyTrust
//     parses the file, so it never runs for a caller that failed 1 or 2.
//  4. the process is still running when the check ends.
//
// Without a valid installer record every caller is refused. The reason of a refusal is returned for the keeper's own log (R4b-4); the caller
// only ever gets a bare "refused".

const systemSIDString = "S-1-5-18"

// OpsDenied is a refused ops.read caller. Step names the failed check (1 to 4); Reason is for the keeper log only.
type OpsDenied struct {
	Step   int
	Reason string
}

func (e *OpsDenied) Error() string {
	return fmt.Sprintf("ops caller refused at step %d: %s", e.Step, e.Reason)
}

// OpsImage is what Inspect learned from one open of the program file.
type OpsImage struct {
	SHA256 string // lower-case hex
	// Signer is the lower-case hex SHA-256 thumbprint of the leaf certificate of a valid Authenticode signature. Empty when the file has no
	// valid signature.
	Signer string
}

// OpsProc is a process held open by the check.
type OpsProc interface {
	// SID is the SID of the process's own token.
	SID() (string, error)
	// Image is the full path of the process's program.
	Image() (string, error)
	// Inspect opens the program file for reading with writers locked out, and reports its SHA-256 and signer from that one handle.
	Inspect(path string) (OpsImage, error)
	// StartedAt is when the process was created. A process created after the pipe was connected is not the one that connected (its id was
	// reused), so it is refused.
	StartedAt() (time.Time, error)
	// Running reports whether the process has not ended.
	Running() bool
	Close()
}

// OpsOS is what the check asks of the operating system and the installer's record (fakes in tests).
type OpsOS interface {
	// Pin is the installer's validated record of the reader program (datadir.ReaderPin.Validate). Any error means nobody is served.
	Pin() (datadir.ReaderPin, error)
	// Hold opens the process pid and keeps it open until Close.
	Hold(pid uint32) (OpsProc, error)
}

// NewOpsCaller is the check as the Backend.OpsCaller hook.
func NewOpsCaller(osys OpsOS) func(*Call) error {
	return func(c *Call) error { return CheckOpsCaller(osys, c.Caller, c.at) }
}

// CheckOpsCaller runs the check for one caller; connectedAt is when its pipe connection was taken up (zero: not checked, tests). It returns nil, or an *OpsDenied.
func CheckOpsCaller(osys OpsOS, caller Caller, connectedAt time.Time) error {
	if osys == nil {
		return &OpsDenied{0, "no operating system probe"}
	}
	if caller.SID != systemSIDString {
		return &OpsDenied{1, "the pipe SID is not SYSTEM"}
	}
	proc, err := osys.Hold(caller.PID)
	if err != nil {
		return &OpsDenied{2, "the caller's process cannot be held: " + err.Error()}
	}
	defer proc.Close()
	sid, err := proc.SID()
	if err != nil {
		return &OpsDenied{2, "the caller's process token cannot be read: " + err.Error()}
	}
	if sid != systemSIDString {
		return &OpsDenied{2, "the process SID is not SYSTEM"}
	}
	if !connectedAt.IsZero() {
		started, err := proc.StartedAt()
		if err != nil {
			return &OpsDenied{2, "the caller's process start time cannot be read: " + err.Error()}
		}
		if started.After(connectedAt) {
			return &OpsDenied{2, "the process was created after the pipe connected (its id was reused)"}
		}
	}
	pin, err := osys.Pin()
	if err != nil {
		return &OpsDenied{3, "no valid installer record of the reader: " + err.Error()}
	}
	image, err := proc.Image()
	if err != nil {
		return &OpsDenied{3, "the caller's program path cannot be read: " + err.Error()}
	}
	if !samePathOrdinal(image, pin.Path) {
		return &OpsDenied{3, "the caller's program is " + image + ", not the installed reader"}
	}
	info, err := proc.Inspect(image)
	if err != nil {
		return &OpsDenied{3, "the caller's program cannot be inspected: " + err.Error()}
	}
	if info.SHA256 == "" || !strings.EqualFold(info.SHA256, pin.SHA256) {
		return &OpsDenied{3, "the caller's program hash is " + info.SHA256 + ", not the recorded one"}
	}
	if info.Signer == "" || !slices.Contains(pin.Signers, strings.ToLower(info.Signer)) {
		return &OpsDenied{3, "the caller's program is not signed by a recorded signer (" + info.Signer + ")"}
	}
	if !proc.Running() {
		return &OpsDenied{4, "the caller's process ended during the check"}
	}
	return nil
}

// samePathOrdinal compares two Windows paths: letters of the ASCII range ignore case, every other character must match exactly. Go's Unicode
// folding would treat the long s as s and the Kelvin sign as k, which the file system does not, so a look-alike folder could pass.
func samePathOrdinal(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	ascii := func(s string) bool {
		for i := 0; i < len(s); i++ {
			if s[i] >= 0x80 {
				return false
			}
		}
		return true
	}
	if ascii(a) && ascii(b) {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// IsOpsDenied tells a refused caller from a check that could not run.
func IsOpsDenied(err error) (*OpsDenied, bool) {
	var d *OpsDenied
	if errors.As(err, &d) {
		return d, true
	}
	return nil, false
}
