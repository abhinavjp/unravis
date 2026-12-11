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

const doctorMaxOutput = 128 << 10 // 128 KiB

// DoctorAsker asks the installed recorder program for `doctor --json`: a read-only verb that needs no elevation and changes nothing.
type DoctorAsker struct {
	Elev    Elevator
	Program string
	Guard   func(program string) (release func(), err error)
}

type exitCoder interface {
	ExitCode() int
}

// Doctor runs `doctor --json` without elevation and returns the raw JSON object bytes.
// Exit code 1 means a degraded or failing verdict and is not an error; the JSON bytes are still returned.
func (a *DoctorAsker) Doctor(ctx context.Context) ([]byte, error) {
	if a.Elev == nil {
		return nil, errors.New("blackbox doctor: no runner")
	}
	out, err := askStatusVerb(ctx, a.Elev, a.Program, a.Guard, "doctor")
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return nil, err
	}
	if len(out) > doctorMaxOutput {
		return nil, errors.New("blackbox doctor output exceeded size limit")
	}
	if isDoctorUnsupported(out, err) {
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

func isDoctorUnsupported(out []byte, err error) bool {
	if isJSONObject(out) {
		return false
	}
	lower := strings.ToLower(string(out))
	for _, marker := range []string{
		"unknown command",
		"unknown subcommand",
		"unrecognized command",
		"usage:",
		"available commands",
	} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	var ec exitCoder
	if err != nil && errors.As(err, &ec) && ec.ExitCode() != 1 && ec.ExitCode() != 0 {
		return true
	}
	return false
}

func isJSONObject(out []byte) bool {
	trimmed := bytes.TrimSpace(out)
	return len(trimmed) >= 2 && trimmed[0] == '{' && trimmed[len(trimmed)-1] == '}' && json.Valid(trimmed)
}
