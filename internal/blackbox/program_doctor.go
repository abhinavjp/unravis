package blackbox

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
)

// ErrDoctorUnsupported is returned when the installed recorder binary is too old to support `doctor`.
var ErrDoctorUnsupported = errors.New("blackbox doctor is not supported by this recorder version")

// ErrDoctorOnlyUnsupported is returned when the installed recorder binary knows `doctor` but not `--only`.
var ErrDoctorOnlyUnsupported = errors.New("blackbox doctor --only is not supported by this recorder version")

// ErrDoctorGuard is returned when the program guard refuses to run the recorder.
type ErrDoctorGuard struct {
	Err error
}

func (e *ErrDoctorGuard) Error() string {
	if e == nil || e.Err == nil {
		return "blackbox doctor: program guard refused"
	}
	return "blackbox doctor: program guard refused: " + e.Err.Error()
}

func (e *ErrDoctorGuard) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

const doctorMaxOutput = 128 << 10 // 128 KiB

// DoctorAsker asks the installed recorder program for `doctor --json`: a read-only verb that needs no elevation and changes nothing.
type DoctorAsker struct {
	Elev    Elevator
	Program string
	Guard   func(program string) (release func(), err error)

	cache statusCache
}

type exitCoder interface {
	ExitCode() int
}

// Doctor runs `doctor --json` without elevation and returns the raw JSON object bytes.
// Exit code 1 means a degraded or failing verdict and is not an error; the JSON bytes are still returned.
// Recent valid answers are reused for statusFreshFor unless FreshSQLStatus(ctx) is set.
func (a *DoctorAsker) Doctor(ctx context.Context) ([]byte, error) {
	if a.Elev == nil {
		return nil, errors.New("blackbox doctor: no runner")
	}
	return a.cache.get(ctx, func(ctx context.Context) ([]byte, error) {
		guard := wrapDoctorGuard(a.Guard)
		out, err := askStatusVerb(ctx, a.Elev, a.Program, guard, "doctor")
		return validateDoctorOutput(ctx, out, err, false)
	})
}

// DoctorOnly runs `doctor --json --only <ids>` without elevation for a validated subset of checks.
// It never uses the full-pass cache and returns ErrDoctorOnlyUnsupported if the installed recorder
// rejects `--only` with a usage error so the caller can fall back to Doctor.
func (a *DoctorAsker) DoctorOnly(ctx context.Context, ids []string) ([]byte, error) {
	if a.Elev == nil {
		return nil, errors.New("blackbox doctor: no runner")
	}
	clean, err := validateDoctorOnlyIDs(ids)
	if err != nil {
		return nil, err
	}
	guard := wrapDoctorGuard(a.Guard)
	out, err := askStatusVerb(ctx, a.Elev, a.Program, guard, "doctor", "--only", strings.Join(clean, ","))
	return validateDoctorOutput(ctx, out, err, true)
}

func validateDoctorOnlyIDs(ids []string) ([]string, error) {
	if len(ids) == 0 {
		return nil, errors.New("blackbox doctor: at least one check id is required")
	}
	if len(ids) > len(DoctorCheckIDs()) {
		return nil, errors.New("blackbox doctor: too many check ids")
	}
	seen := make(map[string]bool, len(ids))
	clean := make([]string, 0, len(ids))
	for _, raw := range ids {
		id := strings.TrimSpace(raw)
		if !IsValidDoctorCheckID(id) {
			return nil, errors.New("blackbox doctor: unknown check id")
		}
		if !seen[id] {
			seen[id] = true
			clean = append(clean, id)
		}
	}
	return clean, nil
}

func wrapDoctorGuard(guard func(program string) (release func(), err error)) func(program string) (release func(), err error) {
	if guard == nil {
		return nil
	}
	return func(program string) (func(), error) {
		release, err := guard(program)
		if err != nil {
			return nil, &ErrDoctorGuard{Err: err}
		}
		return release, nil
	}
}

func validateDoctorOutput(ctx context.Context, out []byte, err error, onlyMode bool) ([]byte, error) {
	var guardErr *ErrDoctorGuard
	if errors.As(err, &guardErr) {
		return nil, err
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return nil, err
	}
	// On Windows a killed child can exit with code 1 and empty stdout; treat that as a timeout/cancel when ctx is done.
	if len(out) == 0 && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if len(out) > doctorMaxOutput {
		return nil, errors.New("blackbox doctor output exceeded size limit")
	}
	if onlyMode && isDoctorOnlyUnsupported(out, err) {
		return nil, ErrDoctorOnlyUnsupported
	}
	if isDoctorUnsupported(out) {
		return nil, ErrDoctorUnsupported
	}
	if err != nil {
		var ec exitCoder
		if !errors.As(err, &ec) || ec.ExitCode() != 1 {
			return nil, err
		}
	}
	if !isJSONObject(out) {
		return nil, errors.New("blackbox doctor did not return a JSON object")
	}
	return out, nil
}

func isDoctorOnlyUnsupported(out []byte, err error) bool {
	if isJSONObject(out) {
		return false
	}
	lower := strings.ToLower(string(out))
	if strings.Contains(lower, "unknown command") {
		return false
	}
	if strings.Contains(lower, "usage: unravis-blackbox") ||
		strings.Contains(lower, "unknown flag") ||
		strings.Contains(lower, "flag provided but not defined") {
		return true
	}
	var ec exitCoder
	return errors.As(err, &ec) && ec.ExitCode() == 2
}

func isDoctorUnsupported(out []byte) bool {
	if isJSONObject(out) {
		return false
	}
	lower := strings.ToLower(string(out))
	return strings.Contains(lower, "unknown command") ||
		strings.Contains(lower, "usage: unravis-blackbox")
}

func isJSONObject(out []byte) bool {
	trimmed := bytes.TrimSpace(out)
	return len(trimmed) >= 2 && trimmed[0] == '{' && trimmed[len(trimmed)-1] == '}' && json.Valid(trimmed)
}
