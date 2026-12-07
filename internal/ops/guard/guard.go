// Package guard is the load and safety guard of one `unravis ops` reader run.
//
// A reader is started by Salt as SYSTEM on a production server, so it must
// never compete with the software it reads about. Enter applies, in order:
// a reader slot (at most MaxReaders at once per host), a job object with a
// commit limit, a Go GC limit below that wall, low CPU and I/O priority, and a
// watch on the parent process. OpenShared opens files without ever blocking
// their writer. Nothing in this package writes anywhere.
//
// Who may use the reader slots. The slot mutexes are `Global\` named objects with a protected DACL: SYSTEM and Administrators have
// full access, and so has the account that runs the tool (its own user SID, nothing else is granted). Any other account can neither wait
// on nor own a slot, so a signed-in user cannot take the slots away from Salt. An open that is refused (ACCESS_DENIED) fails closed
// with ErrSlotsDenied; it is never read as "free".
//
// Residual risk (said plainly, not fixed here): a hostile local user can still PRE-CREATE the `Global\` names, before the first reader
// runs, with a DACL that denies the reader. Creating a `Global\` object needs no SeCreateGlobalPrivilege for a plain mutex, so this
// needs no special right. The effect is a denial of service of the reader (every call is refused with ErrSlotsDenied), never a wrong
// answer. The full fix is a private namespace or an object the installer creates with the right DACL; both are follow-ups.
package guard

import (
	"errors"
	"fmt"
	"time"
)

// Defaults for Limits. They are fixed in code; there is no flag or
// environment variable that moves a cap up.
const (
	DefaultMemoryBytes uint64        = 256 << 20
	DefaultGCSoftBytes int64         = 192 << 20
	DefaultMaxReaders  int           = 2
	DefaultBusyWait    time.Duration = 10 * time.Second
	DefaultSlotPrefix                = `Global\unravis-ops-slot`

	maxReadersCeiling = 16
)

// Limits are the load limits of one run. Zero fields take the defaults.
type Limits struct {
	MemoryBytes uint64        // hard wall: job commit limit. default 256 MiB (DefaultMemoryBytes)
	GCSoftBytes int64         // debug.SetMemoryLimit; default 192 MiB (DefaultGCSoftBytes); must be < MemoryBytes
	MaxReaders  int           // default 2 (DefaultMaxReaders)
	BusyWait    time.Duration // default 10s (DefaultBusyWait)
	SlotPrefix  string        // named-object prefix; default `Global\unravis-ops-slot`; tests set a unique one
}

// Report is what was actually applied; it goes to the audit line.
type Report struct {
	Slot           int      // 0..MaxReaders-1, -1 on non-Windows
	Job            bool     // process is in a job with the commit limit
	BackgroundIO   bool     // PROCESS_MODE_BACKGROUND_BEGIN took effect
	BelowNormalCPU bool     // CPU priority class is below normal
	ParentWatched  bool     // the parent process is being watched
	Abandoned      bool     // the slot was taken over from a killed reader (WAIT_ABANDONED)
	Degraded       []string // fixed words, one per control that could not be applied and is allowed to fail
}

// ErrBusy means every reader slot stayed taken for the whole BusyWait.
var ErrBusy = errors.New("guard: all reader slots are taken")

// ErrSlotsDenied means a slot object exists and this account may not use it. The reader fails closed: no slot, no read.
var ErrSlotsDenied = errors.New("guard: reader slots are not accessible")

// slotSDDL is the DACL of a slot mutex: SYSTEM and Administrators full control, and the given user (the SID string of the account that
// runs the tool, "" to leave it out) the right to wait on it and release it (SYNCHRONIZE 0x100000 plus MUTEX_MODIFY_STATE 0x1). Nobody
// else, in particular not Authenticated Users.
func slotSDDL(userSID string) string {
	s := "D:P(A;;GA;;;SY)(A;;GA;;;BA)"
	if userSID != "" && userSID != "S-1-5-18" && userSID != "S-1-5-32-544" {
		s += "(A;;0x100001;;;" + userSID + ")"
	}
	return s
}

// WithDefaults returns l with every zero field replaced by its default. When
// only MemoryBytes is given and is not above the default GC limit, the GC
// limit becomes three quarters of it so that GCSoftBytes < MemoryBytes holds.
func (l Limits) WithDefaults() Limits {
	if l.MemoryBytes == 0 {
		l.MemoryBytes = DefaultMemoryBytes
	}
	if l.GCSoftBytes == 0 {
		l.GCSoftBytes = DefaultGCSoftBytes
		if uint64(l.GCSoftBytes) >= l.MemoryBytes {
			l.GCSoftBytes = int64(l.MemoryBytes / 4 * 3) //nolint:gosec // G115: a quarter of a small byte limit always fits in int64
		}
	}
	if l.MaxReaders == 0 {
		l.MaxReaders = DefaultMaxReaders
	}
	if l.BusyWait == 0 {
		l.BusyWait = DefaultBusyWait
	}
	if l.SlotPrefix == "" {
		l.SlotPrefix = DefaultSlotPrefix
	}
	return l
}

// validate checks limits that already went through WithDefaults.
func (l Limits) validate() error {
	switch {
	case l.GCSoftBytes <= 0 || uint64(l.GCSoftBytes) >= l.MemoryBytes:
		return fmt.Errorf("guard: GCSoftBytes (%d) must be above 0 and below MemoryBytes (%d)", l.GCSoftBytes, l.MemoryBytes)
	case l.MaxReaders < 1 || l.MaxReaders > maxReadersCeiling:
		return fmt.Errorf("guard: MaxReaders (%d) must be 1 to %d", l.MaxReaders, maxReadersCeiling)
	case l.BusyWait < 0:
		return errors.New("guard: BusyWait must not be negative")
	}
	return nil
}
