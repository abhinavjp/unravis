// Package state is the one shared vocabulary for Blackbox answers.
//
// Every door (ops reader, MCP, UI, doctor, coverage) used to invent its own
// state words, so "nothing happened" could be mistaken for "nothing was
// collected", "not allowed" or "recording failed". Here there are eight
// states, and each one carries the evidence that proves it. A zero-activity
// answer is never "observed".
//
// Build an Answer only with the constructors in this package (Observed,
// NoIncident, NoData, Disabled, ServiceUnavailable, InsufficientPermissions,
// RecordedNotExposed, StaleOrFailed). No other package may build an Answer by
// struct literal: the fields are exported only because encoding/json needs
// them. A hand-built or decoded Answer must pass Validate; UnmarshalJSON
// enforces this, so {"state":"observed"} with no evidence is rejected.
//
// # Legacy mapping
//
// FromCoverage and FromSQLVerdict are the only place old words are turned
// into new states. Each choice and the reason for it:
//
//	old word        new state                  why
//	recording       observed                   records were seen (hasRecords)
//	recording       no_incident                heartbeat fresh, nothing in window
//	behind          stale_or_failed / partial  this data lags the rest of the recording
//	quiet           no_incident                collector is alive; sparse data had no new record
//	stopped         stale_or_failed / stale    the heartbeat stopped, so the recording is old
//	not-recorded    no_data                    collector fine, no record of this kind in window
//	not-allowed     insufficient_permissions   the login lacks a right (see SQL verdicts)
//	cannot-tell     stale_or_failed / partial  the window was cut short, so the answer is incomplete
//
//	too-many-rights insufficient_permissions   the grant is wrong, so the reader is not allowed
//	needs-grant     insufficient_permissions   a grant is missing
//	denied          insufficient_permissions   the server refused
//	not-installed   service_unavailable / not_installed
//	not-recording   disabled                   SQL collection is switched off
//	not-reported    service_unavailable / unknown  the SQL side said nothing
//
// When a SQL verdict is given and the coverage word is one the judge derives
// from it (not-allowed, not-recorded, cannot-tell), the verdict wins because
// it is more specific.
package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// State is the closed set of answer states. The strings are part of the JSON
// contract; never rename them.
type State string

const StateObserved State = "observed"
const StateNoIncident State = "no_incident"
const StateNoData State = "no_data"
const StateDisabled State = "disabled"
const StateServiceUnavailable State = "service_unavailable"
const StateInsufficientPermissions State = "insufficient_permissions"
const StateRecordedNotExposed State = "recorded_not_exposed"
const StateStaleOrFailed State = "stale_or_failed"

// All lists every state, in a stable order, for tests and docs.
var All = []State{
	StateObserved,
	StateNoIncident,
	StateNoData,
	StateDisabled,
	StateServiceUnavailable,
	StateInsufficientPermissions,
	StateRecordedNotExposed,
	StateStaleOrFailed,
}

// ReasonStale and ReasonPartial are the stale_or_failed reasons a reader outside this package may give by name (the suspects answer
// uses them for a suspect it cannot tell): the recording stops before the window ends, or part of the window was not read.
const (
	ReasonStale   = "stale"
	ReasonPartial = "partial"
)

// Closed word sets.
var (
	unavailableReasons = []string{"not_installed", "stopped", "cannot_connect", "unknown"}
	staleReasons       = []string{ReasonStale, ReasonPartial, "error"}
	doors              = []string{"cli", "mcp", "codemode", "ui", "opsReader", "salt"}
)

// maxNameLen caps free-text names (settings, grants) so a secret or a log line
// cannot ride along in an answer.
const maxNameLen = 64

// SayFor returns the plain sentence for a state, or "" for an unknown state.
func SayFor(s State) string {
	switch s {
	case StateObserved:
		return "Records were found in this window."
	case StateNoIncident:
		return "The recorder was running and saw nothing wrong in this window."
	case StateNoData:
		return "The recorder is on, but no record of this kind exists in this window."
	case StateDisabled:
		return "This kind of recording is switched off, so there is nothing to look at."
	case StateServiceUnavailable:
		return "The service that records this data is not available."
	case StateInsufficientPermissions:
		return "The recorder is not allowed to read this data yet."
	case StateRecordedNotExposed:
		return "This data was recorded, but this door cannot show it."
	case StateStaleOrFailed:
		return "The recording is old, incomplete or failed, so this answer may be missing data."
	}
	return ""
}

// Answer is the shared answer shape. Build it with the constructors only.
type Answer struct {
	State  State  `json:"state"`
	Reason string `json:"reason,omitempty"`
	Say    string `json:"say"`

	// Evidence. Which fields apply depends on the state; see Validate.
	NewestAt   *time.Time `json:"newestAt,omitempty"`
	Count      int        `json:"count,omitempty"`
	Samples    int        `json:"samples,omitempty"`
	LastOKAt   *time.Time `json:"lastOkAt,omitempty"`
	Setting    string     `json:"setting,omitempty"`
	Missing    string     `json:"missing,omitempty"`
	Door       string     `json:"door,omitempty"`
	AgeSeconds *int64     `json:"ageSeconds,omitempty"`
}

func in(set []string, v string) bool {
	for _, s := range set {
		if s == v {
			return true
		}
	}
	return false
}

func isUTC(t time.Time) bool {
	_, off := t.Zone()
	return off == 0
}

// printableName accepts 1..maxNameLen printable ASCII characters.
func printableName(v string) bool {
	if v == "" || len(v) > maxNameLen {
		return false
	}
	for i := 0; i < len(v); i++ {
		if v[i] < 0x20 || v[i] > 0x7e {
			return false
		}
	}
	return true
}

// Validate checks that the answer carries the evidence its state needs.
func Validate(a Answer) error {
	if !in(stateStrings(), string(a.State)) {
		return fmt.Errorf("state: unknown state %q", a.State)
	}
	switch a.State {
	case StateObserved, StateNoIncident, StateNoData, StateDisabled, StateInsufficientPermissions, StateRecordedNotExposed:
		if a.Reason != "" {
			return fmt.Errorf("state: %s takes no reason, got %q", a.State, a.Reason)
		}
	}
	switch a.State {
	case StateObserved:
		if a.NewestAt == nil || a.NewestAt.IsZero() || !isUTC(*a.NewestAt) {
			return errors.New("state: observed needs newestAt in UTC")
		}
		if a.Count <= 0 {
			return errors.New("state: observed needs count > 0; zero activity is not observed")
		}
	case StateNoIncident:
		if a.Samples <= 0 {
			return errors.New("state: no_incident needs samples > 0 to prove the collector ran")
		}
		if a.LastOKAt == nil || a.LastOKAt.IsZero() || !isUTC(*a.LastOKAt) {
			return errors.New("state: no_incident needs lastOkAt in UTC")
		}
	case StateNoData:
		if a.Setting != "" && !printableName(a.Setting) {
			return errors.New("state: no_data setting must be short printable ASCII")
		}
	case StateDisabled:
		if !printableName(a.Setting) {
			return errors.New("state: disabled needs the setting that is off (short printable ASCII)")
		}
	case StateServiceUnavailable:
		if !in(unavailableReasons, a.Reason) {
			return fmt.Errorf("state: service_unavailable needs reason in %v, got %q", unavailableReasons, a.Reason)
		}
	case StateInsufficientPermissions:
		if !printableName(a.Missing) {
			return errors.New("state: insufficient_permissions needs the missing permission name (short printable ASCII)")
		}
	case StateRecordedNotExposed:
		if !in(doors, a.Door) {
			return fmt.Errorf("state: recorded_not_exposed needs door in %v, got %q", doors, a.Door)
		}
	case StateStaleOrFailed:
		if a.AgeSeconds == nil && a.Reason == "" {
			return errors.New("state: stale_or_failed needs ageSeconds or a reason")
		}
		if a.AgeSeconds != nil && *a.AgeSeconds < 0 {
			return errors.New("state: ageSeconds must not be negative")
		}
		if a.Reason != "" && !in(staleReasons, a.Reason) {
			return fmt.Errorf("state: stale_or_failed reason must be in %v, got %q", staleReasons, a.Reason)
		}
	}
	return nil
}

func stateStrings() []string {
	out := make([]string, len(All))
	for i, s := range All {
		out[i] = string(s)
	}
	return out
}

// UnmarshalJSON decodes and then validates, so evidence-free answers from the
// wire are refused. An empty say is filled from the table.
func (a *Answer) UnmarshalJSON(b []byte) error {
	type plain Answer // no methods, so no recursion
	var p plain
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	got := Answer(p)
	if err := Validate(got); err != nil {
		return err
	}
	if got.Say == "" {
		got.Say = SayFor(got.State)
	}
	*a = got
	return nil
}

func build(a Answer) (Answer, error) {
	a.Say = SayFor(a.State)
	if err := Validate(a); err != nil {
		return Answer{}, err
	}
	return a, nil
}

func utc(t time.Time) *time.Time { u := t.UTC(); return &u }

// Observed: records exist in the window. count must be above zero.
func Observed(newest time.Time, count int) (Answer, error) {
	return build(Answer{State: StateObserved, NewestAt: utc(newest), Count: count})
}

// NoIncident: the collector ran (samples > 0) and nothing was found.
func NoIncident(samples int, lastOK time.Time) (Answer, error) {
	return build(Answer{State: StateNoIncident, Samples: samples, LastOKAt: utc(lastOK)})
}

// NoData: collector on, no record in the window, not stale. setting is optional.
func NoData(setting string) (Answer, error) {
	return build(Answer{State: StateNoData, Setting: setting})
}

// Disabled: the named setting or profile is off.
func Disabled(setting string) (Answer, error) {
	return build(Answer{State: StateDisabled, Setting: setting})
}

// ServiceUnavailable: reason is not_installed, stopped, cannot_connect or unknown.
func ServiceUnavailable(reason string) (Answer, error) {
	return build(Answer{State: StateServiceUnavailable, Reason: reason})
}

// InsufficientPermissions: missing names the grant, never a secret.
func InsufficientPermissions(missing string) (Answer, error) {
	return build(Answer{State: StateInsufficientPermissions, Missing: missing})
}

// RecordedNotExposed: the data exists but the named door has no reader.
func RecordedNotExposed(door string) (Answer, error) {
	return build(Answer{State: StateRecordedNotExposed, Door: door})
}

// StaleOrFailed needs an age, a reason (stale, partial, error), or both.
// Pass age < 0 for "no age".
func StaleOrFailed(ageSeconds int64, reason string) (Answer, error) {
	a := Answer{State: StateStaleOrFailed, Reason: reason}
	if ageSeconds >= 0 {
		a.AgeSeconds = &ageSeconds
	}
	return build(a)
}
