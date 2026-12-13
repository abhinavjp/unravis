package blackbox

import (
	"context"
	"errors"
)

// ElevatedDoctorConsent is the plain-English consent sentence shown before
// asking Windows for administrator approval to run the full doctor check.
const ElevatedDoctorConsent = "Unravis will ask Windows for administrator approval, then run the full health check with administrator rights, so the two checks that were skipped can run. The check only reads; nothing is changed."

// ElevatedDoctorResult is the typed outcome for a failed, cancelled, refused,
// or timed-out elevated doctor check.
type ElevatedDoctorResult struct {
	Outcome FixOutcome
	Reason  string
	Say     string
	Next    string
}

// RunDoctorElevated runs `doctor --json` with administrator rights after
// checking the program guard, returning the validated raw JSON object.
func (t *ThisPC) RunDoctorElevated(ctx context.Context) ([]byte, error) {
	if err := t.check(); err != nil {
		return nil, err
	}
	if t.Guard != nil {
		release, gerr := t.Guard(t.Program)
		if gerr != nil {
			return nil, &ThisPCError{
				Reason:  ReasonHelperChanged,
				Message: "The Blackbox program is not the one that came with Unravis, so no permission prompt was shown and nothing was changed. Reinstall Unravis to restore it, then try again.",
				Cause:   gerr,
			}
		}
		if release != nil {
			defer release()
		}
	}

	// Fixed arguments only: never accept caller arguments, and always request
	// elevation so Windows prompts on every press without caching approval.
	out, err := t.Elev.Run(ctx, t.Program, []string{"doctor", "--json"}, true)
	if err != nil {
		if errors.Is(err, ErrDeclined) {
			return nil, &ThisPCError{Reason: ReasonDeclined, Message: ErrDeclined.Error(), Cause: err}
		}
		return nil, &ThisPCError{Reason: string(ReasonOther), Message: startFailureWords(err), Cause: err}
	}

	return validateDoctorOutput(ctx, out, nil, false)
}

// MapElevatedDoctorError maps a RunDoctorElevated error into a typed result
// using the same FixOutcome vocabulary and plain-English wording as RunFix.
func MapElevatedDoctorError(err error) ElevatedDoctorResult {
	r := mapFixError("", err)
	return ElevatedDoctorResult{
		Outcome: r.Outcome,
		Reason:  r.Reason,
		Say:     r.Say,
		Next:    r.Next,
	}
}
