// backoff.go implements the C7 SQL failure back-off state machine with a
// persisted auto-off that service restarts cannot clear (owner-only re-enable,
// except a connection-trouble latch an older build saved, BL-1104).
package bbsql

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// Fixed intervals and thresholds (C7).
const (
	BaseInterval    = 15 * time.Second
	MaxInterval     = 15 * time.Minute
	DemotedInterval = 60 * time.Second
	// AutoOffFailures is the number of consecutive failures after which the
	// status reports the trouble as long-lasting (FM-007).
	AutoOffFailures = 10
	SlowStrikeLimit = 3
	maxFailures     = 1000000
	// RearmAfter is how long a connection-trouble latch saved by an older
	// build waits after its last failure before the reader tries again (BL-1104).
	RearmAfter = time.Hour
)

// Fixed states: the only strings ever persisted. No error text, instance
// names, or driver messages are stored.
const (
	StateOn         = "on"
	StateBackingOff = "backing-off"
	StateAutoOff    = "auto-off"
	StateDenied     = "denied"
)

// State is the persisted back-off state (fixed fields only).
type State struct {
	Interval    time.Duration `json:"interval"`
	Failures    int           `json:"failures"`
	AutoOff     bool          `json:"autoOff"`
	SlowStrikes int           `json:"slowStrikes"`
	State       string        `json:"state"`
	// BL-692. WaitDeadline and WaitLastTry (unix seconds) exist only in the waiting-grant state. AutoStarted keeps the service on the
	// Standard checks until the owner runs enable-sql. A build without these keys refuses the file and stays off.
	WaitDeadline int64 `json:"waitDeadline,omitempty"`
	WaitLastTry  int64 `json:"waitLastTry,omitempty"`
	AutoStarted  bool  `json:"autoStarted,omitempty"`
}

// NewState returns the initial on state at the base interval.
func NewState() State { return State{Interval: BaseInterval, State: StateOn} }

// OnSuccess recovers back-off one step toward the base interval and clears the
// failure count. It never clears AutoOff: auto-off is owner-only. BL-812: the
// floor is always BaseInterval; slow demotion by duration is removed.
func (s *State) OnSuccess() {
	if s.AutoOff {
		return
	}
	s.Failures = 0
	s.Interval /= 2
	if s.Interval < BaseInterval {
		s.Interval = BaseInterval
	}
	s.State = StateOn
}

// LongTrouble reports whether connection trouble has persisted for at least
// AutoOffFailures consecutive failures while still retrying at MaxInterval
// (not latched off).
func (s State) LongTrouble() bool {
	return !s.AutoOff && s.Failures >= AutoOffFailures
}

// OnFailure doubles the interval (15 s base, 15 min cap) and increments
// Failures (capped at maxFailures). Any permission error or C8 ceiling
// failure latches AutoOff with StateDenied; connection and other transient
// failures stay in StateBackingOff so the reader keeps retrying at MaxInterval.
func (s *State) OnFailure(permission, ceiling bool) {
	if s.Failures < maxFailures {
		s.Failures++
	}
	if s.Failures > maxFailures {
		s.Failures = maxFailures
	}
	if s.Interval < BaseInterval {
		s.Interval = BaseInterval
	}
	s.Interval *= 2
	if s.Interval > MaxInterval {
		s.Interval = MaxInterval
	}
	if permission || ceiling {
		s.AutoOff = true
		s.State = StateDenied
		return
	}
	if s.AutoOff {
		return
	}
	s.State = StateBackingOff
}

// OnSlow is a no-op for BL-812: slow demotion by duration is removed. The
// SlowStrikes field is kept for backward compatibility with persisted state,
// but is no longer incremented or used.
func (s *State) OnSlow(used, limit time.Duration) {
	// BL-812: a slow answer is not a failure and does not demote the interval.
	// SlowStrikes is kept only so old state.json files still load.
	_ = used
	_ = limit
}

// tenFailureLatch reports the shape of the latch builds before this rule saved
// after ten failures in a row: auto-off (not denied) with the count reached.
// The switched-off state that install, UnarmSQL and an unreadable file give has
// no failures, so it never matches.
func (s State) tenFailureLatch() bool {
	return s.AutoOff && s.State == StateAutoOff && s.Failures >= AutoOffFailures
}

// connectionFailure reports whether the last saved failure was a server that was
// down, unreachable or silent while connecting. A refused login, a missing
// permission, a rights ceiling, a certificate, a query or budget failure and an
// unknown cause are all false: those stay owner-only.
func connectionFailure(reason, code string) bool {
	return (reason == ReasonConnect && (code == CodeConnect || code == CodeNetwork)) ||
		(reason == ReasonTimeout && code == CodeConnectTimeout)
}

// rearmConnection lifts a connection latch into ordinary back-off (BL-1104):
// one try every MaxInterval, with the failure count kept so status still says
// the trouble is long.
func (s *State) rearmConnection() {
	s.AutoOff = false
	s.State = StateBackingOff
	s.Interval = MaxInterval
}

// OwnerEnable is the only owner action that clears AutoOff. The one other path
// is rearmConnection, for a connection latch alone.
func OwnerEnable(s *State) { *s = NewState() }

// StatePath is the state file inside the SQL service's DACL-protected folder.
func StatePath(folder string) string { return filepath.Join(folder, "sql", "state.json") }

// Persistence seam: injectable so tests need no real disk.
var (
	readFile = os.ReadFile
	// writeFile replaces the state atomically: a temp file in the same folder,
	// flushed, then renamed. An in-place overwrite could leave a torn state file
	// after a power loss, which Load would then refuse - turning a healthy
	// service permanently auto-off (W10-04).
	writeFile = func(path string, data []byte) error {
		dir := filepath.Dir(path)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
		tmp, err := os.CreateTemp(dir, ".state-*.tmp")
		if err != nil {
			return err
		}
		name := tmp.Name()
		defer os.Remove(name)
		if _, err := tmp.Write(data); err != nil {
			tmp.Close()
			return err
		}
		if err := tmp.Sync(); err != nil {
			tmp.Close()
			return err
		}
		if err := tmp.Close(); err != nil {
			return err
		}
		return os.Rename(name, path)
	}
)

// errStateCorrupt is the fixed reason for a state file that cannot be trusted.
// It carries no path and no parser text (C10).
var errStateCorrupt = errors.New("sql state is not a complete, consistent record")

// persistedState mirrors State with pointers so a MISSING field is detectable:
// json.Unmarshal into State would silently default it, and a missing autoOff
// would re-enable a service that had latched itself off (W7-04).
type persistedState struct {
	Interval    *int64  `json:"interval"`
	Failures    *int    `json:"failures"`
	AutoOff     *bool   `json:"autoOff"`
	SlowStrikes *int    `json:"slowStrikes"`
	State       *string `json:"state"`

	WaitDeadline int64 `json:"waitDeadline"`
	WaitLastTry  int64 `json:"waitLastTry"`
	AutoStarted  bool  `json:"autoStarted"`
}

// parseState accepts only a complete, consistent, single JSON record. null, {},
// an unknown key, trailing data, a missing field, a negative count, an unknown
// state label, or a latch that disagrees with its label are all refused.
func parseState(data []byte) (State, error) {
	var p persistedState
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		return State{}, errStateCorrupt
	}
	if err := dec.Decode(new(json.RawMessage)); err != io.EOF {
		return State{}, errStateCorrupt
	}
	if p.Interval == nil || p.Failures == nil || p.AutoOff == nil || p.SlowStrikes == nil || p.State == nil {
		return State{}, errStateCorrupt
	}
	s := State{
		Interval:    time.Duration(*p.Interval),
		Failures:    *p.Failures,
		AutoOff:     *p.AutoOff,
		SlowStrikes: *p.SlowStrikes,
		State:       *p.State,

		WaitDeadline: p.WaitDeadline,
		WaitLastTry:  p.WaitLastTry,
		AutoStarted:  p.AutoStarted,
	}
	if s.Interval <= 0 || s.Failures < 0 || s.SlowStrikes < 0 {
		return State{}, errStateCorrupt
	}
	switch s.State {
	case StateOn, StateBackingOff, StateAutoOff, StateDenied, StateWaitingGrant:
	default:
		return State{}, errStateCorrupt
	}
	// The wait times belong to waiting-grant only, and waiting-grant never exists without its deadline.
	if (s.State == StateWaitingGrant) != (s.WaitDeadline > 0) || (s.State != StateWaitingGrant && s.WaitLastTry != 0) {
		return State{}, errStateCorrupt
	}
	// The latch and its label must agree: neither may be relabelled into an
	// enabled state.
	if s.AutoOff != (s.State == StateAutoOff || s.State == StateDenied || s.State == StateWaitingGrant) {
		return State{}, errStateCorrupt
	}
	s.normalize()
	return s, nil
}

// Save persists s as JSON (fixed fields only; no error text).
func Save(path string, s State) error {
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	return writeFile(path, data)
}

// Load reads the persisted state. A persisted AutoOff STAYS auto-off across
// restarts. Unreadable, incomplete or inconsistent state fails closed (auto-off)
// rather than silently re-enabling. A missing file means first start: on at base.
func Load(path string) (State, error) {
	closed := State{Interval: BaseInterval, AutoOff: true, State: StateAutoOff}
	data, err := readFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return NewState(), nil
	}
	if err != nil {
		return closed, err
	}
	s, err := parseState(data)
	if err != nil {
		return closed, err
	}
	return s, nil
}

// normalize clamps values and keeps the state string within the fixed set;
// a persisted AutoOff can never be relabeled into an enabled state.
func (s *State) normalize() {
	if s.Interval < BaseInterval {
		s.Interval = BaseInterval
	}
	if s.Interval > MaxInterval {
		s.Interval = MaxInterval
	}
	if s.Failures < 0 {
		s.Failures = 0
	}
	if s.Failures > maxFailures {
		s.Failures = maxFailures
	}
	if s.SlowStrikes < 0 {
		s.SlowStrikes = 0
	}
	if s.AutoOff {
		if s.State != StateDenied && s.State != StateWaitingGrant {
			s.State = StateAutoOff
		}
		return
	}
	switch s.State {
	case StateOn, StateBackingOff:
	default:
		if s.Interval > BaseInterval {
			s.State = StateBackingOff
		} else {
			s.State = StateOn
		}
	}
}
