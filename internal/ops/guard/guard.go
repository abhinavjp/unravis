// Package guard is the load and safety guard of one `unravis ops` reader run.
//
// A reader is started by Salt as SYSTEM on a production server, so it must
// never compete with the software it reads about. Enter applies, in order:
// a reader slot (at most MaxReaders at once per host), a job object with a
// commit limit, a Go GC limit below that wall, low CPU and I/O priority, and a
// watch on the parent process. OpenShared opens files without ever blocking
// their writer. Nothing in this package writes anywhere.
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
			l.GCSoftBytes = int64(l.MemoryBytes / 4 * 3)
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
