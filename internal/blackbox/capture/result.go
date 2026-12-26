// Package capture holds the on-demand captures of the Blackbox (BL-823 Defender scan cost, BL-824 network bytes per program).
// A capture runs only when a person starts it from an administrator console, for a bounded number of seconds, and never on the
// recorder's sampling path. It writes one small JSON result; the doors (CLI, MCP, Code mode) only read results.
//
// What a result may hold is fixed here: program names (the file name of the executable, never its folder or command line), file
// extensions, scan type words, counts, bytes and durations. Never an address, a port, a file path or a user name.
package capture

import (
	"errors"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"
)

// The two kinds of capture.
const (
	KindNetwork  = "network"
	KindDefender = "defender"
)

// Bounds of one capture, in seconds.
const (
	MinSeconds     = 5
	MaxSeconds     = 300
	DefaultSeconds = 30
)

// States of a result. A result is saved for every state but the three refusals (StateNoAdmin, StateBusy, StateUnsupported), which
// happen before anything ran.
const (
	StateOK          = "ok"          // ran for its time and nothing is known to be missing
	StateIncomplete  = "incomplete"  // ran, but the totals are a lower bound: see Incomplete
	StateFailed      = "failed"      // could not run: see Reason
	StateNoAdmin     = "no-admin"    // the console is not an administrator console
	StateBusy        = "busy"        // another capture is running on this PC
	StateUnsupported = "unsupported" // not Windows, or a Windows this capture does not support
	StateAbsent      = "absent"      // Defender is not installed on this PC
	StateOff         = "off"         // Defender is installed and turned off
)

// Reasons a total is a lower bound (SavedCapture.Incomplete). A closed list: no free text.
const (
	WhyLostEvents    = "lost-events"      // Windows dropped events because the reader was too slow
	WhyUnknownLayout = "unknown-layout"   // an event did not have the layout this capture reads, so it was not counted
	WhyMalformed     = "malformed"        // an event was too short to hold its two numbers
	WhyStoppedEarly  = "stopped-early"    // the capture was stopped before its time
	WhyProgramCap    = "program-cap"      // more programs than a result holds: the rest are in one row
	WhyScanCap       = "scan-cap"         // more scans than the report lists: scan type totals are a lower bound
	WhyScansUnread   = "scans-unread"     // the list of scans could not be read: there are no scan type totals
	WhyRowsCut       = "rows-cut"         // a list had more rows than a result holds: only the most costly are shown
	WhyLossUnknown   = "loss-unknown"     // Windows did not say how many events were lost
	WhyReaderCut     = "reader-cut"       // the reader was still behind when it was ended: the last events are missing
	WhyDurationUnit  = "duration-unknown" // this Defender version gave durations in a form with no known unit: left out
	WhyPassive       = "defender-passive" // Defender runs in passive mode: another antivirus product is the active one
	WhyRealtimeOff   = "realtime-off"     // Defender's real-time protection is off
)

// SavedCapture is one saved capture.
type SavedCapture struct {
	Schema     int      `json:"schema"`
	Kind       string   `json:"kind"`
	ID         string   `json:"id"`
	StartedUTC string   `json:"startedUtc"`
	Seconds    int      `json:"seconds"`              // what was asked for
	MeasuredMs int64    `json:"measuredMs,omitempty"` // network: how long events were recorded, without setup and drain; absent when not known
	State      string   `json:"state"`
	Reason     string   `json:"reason,omitempty"` // one word, for state failed
	Say        string   `json:"say"`              // one plain sentence
	Incomplete []string `json:"incomplete,omitempty"`

	Network  *NetworkBytes `json:"network,omitempty"`
	Defender *DefenderCost `json:"defender,omitempty"`
}

// NetworkBytes is the result of a network capture: bytes by program.
type NetworkBytes struct {
	// Layout says how the event layout was established: "verified" (read from the provider's manifest on this PC) or "documented"
	// (the manifest could not be read, the documented layout was used).
	Layout        string         `json:"layout"`
	Programs      []ProgramBytes `json:"programs"`
	SentBytes     uint64         `json:"sentBytes"`
	ReceivedBytes uint64         `json:"receivedBytes"`
	Events        uint64         `json:"events"`
	LostEvents    *uint64        `json:"lostEvents,omitempty"`  // absent when Windows did not say (loss-unknown)
	LostBuffers   *uint64        `json:"lostBuffers,omitempty"` // the same
	NotCounted    uint64         `json:"notCounted"`            // events left out for unknown-layout or malformed
	PidReuses     uint64         `json:"pidReuses"`             // times a process id was seen to belong to a new process
	// OrphanStopped is true when a capture session a crashed run had left behind was stopped first.
	OrphanStopped bool `json:"orphanStopped,omitempty"`
}

// ProgramBytes is one program's bytes. Name is the executable's file name only.
type ProgramBytes struct {
	Name          string `json:"name"`
	SentBytes     uint64 `json:"sentBytes"`
	ReceivedBytes uint64 `json:"receivedBytes"`
	TCPBytes      uint64 `json:"tcpBytes"`
	UDPBytes      uint64 `json:"udpBytes"`
	IPv6Bytes     uint64 `json:"ipv6Bytes"`
	Events        uint64 `json:"events"`
}

// DefenderCost is the result of a Defender capture: scan cost by program, by file extension and by scan type.
type DefenderCost struct {
	RunningMode string     `json:"runningMode,omitempty"` // Defender's own word: Normal, Passive Mode, ...
	Processes   []ScanCost `json:"processes"`
	Extensions  []ScanCost `json:"extensions"`
	ScanTypes   []ScanCost `json:"scanTypes"`
	Scans       *int       `json:"scans,omitempty"` // scans the report listed; absent when that list could not be read
}

// ScanCost is one row: how many scans and how long they took together. TotalMs is nil when the unit is not known.
type ScanCost struct {
	Name    string   `json:"name"`
	Count   int64    `json:"count"`
	TotalMs *float64 `json:"totalMs,omitempty"`
}

// Names of the rows that stand for more than one program.
const (
	NameOther  = "(other programs)"
	NameExited = "(ended before it could be named)"
	NameOtherX = "(other)"
)

var idPattern = regexp.MustCompile(`^(network|defender)-[0-9]{8}T[0-9]{6}Z$`)

// ValidID reports whether id has the form of a result id.
func ValidID(id string) bool { return idPattern.MatchString(id) }

// NewID is the id of a capture of kind that started at t.
func NewID(kind string, t time.Time) string { return kind + "-" + t.UTC().Format("20060102T150405Z") }

// ValidSeconds checks the one number a person gives.
func ValidSeconds(n int) error {
	if n < MinSeconds || n > MaxSeconds {
		return fmt.Errorf("--seconds must be from %d to %d", MinSeconds, MaxSeconds)
	}
	return nil
}

// ErrNoAdmin, ErrBusy and ErrUnsupported are the refusals of a capture that did not start.
var (
	ErrNoAdmin     = errors.New("a capture needs an administrator console")
	ErrBusy        = errors.New("another capture is running on this PC")
	ErrUnsupported = errors.New("captures run on 64-bit Windows only")
)

// ProgramName reduces whatever names a program to its file name: no folder, no control characters, at most 64 characters.
// "" when nothing usable is left.
func ProgramName(s string) string {
	s = strings.ReplaceAll(s, `\`, "/")
	s = path.Base(strings.TrimRight(s, "/"))
	if s == "." || s == "/" {
		return ""
	}
	var b strings.Builder
	for _, r := range s {
		if r < 0x20 || r == 0x7f || r == ':' {
			continue
		}
		if b.Len() >= 64 {
			break
		}
		b.WriteRune(r)
	}
	return strings.TrimSpace(b.String())
}

var (
	extPattern  = regexp.MustCompile(`^\.[A-Za-z0-9_-]{1,12}$`)
	wordPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 _-]{0,39}$`)
)

func sortCosts(rows []ScanCost) {
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if a.TotalMs != nil && b.TotalMs != nil && *a.TotalMs != *b.TotalMs {
			return *a.TotalMs > *b.TotalMs
		}
		if a.Count != b.Count {
			return a.Count > b.Count
		}
		return a.Name < b.Name
	})
}

func addWhy(list []string, why string) []string {
	for _, w := range list {
		if w == why {
			return list
		}
	}
	return append(list, why)
}
