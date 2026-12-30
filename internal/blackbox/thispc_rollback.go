package blackbox

import (
	"context"
	"strconv"
)

// BL-1073: the settings changes of the Blackbox on this PC and the roll-back of the newest one. The change folder is
// readable by administrators only, so both go through the elevated helper (one Windows prompt each).

const (
	OpConfigHistory  Op = "changes-list"
	OpConfigRollback Op = "changes-undo"
)

// configHelperArgs are the helper's words for the two calls.
func configHelperArgs(req HelperRequest) []string {
	if req.Op == OpConfigHistory {
		return []string{"changes-list", "--json"}
	}
	args := []string{"changes-undo", "--json", "--expect-seq", strconv.Itoa(req.RollbackSeq)}
	if req.ConfirmQueryText {
		args = append(args, "--confirm-query-text")
	}
	return args
}

// ConfigHistory reads the recorder's list of settings changes.
func (t *ThisPC) ConfigHistory(ctx context.Context) (ConfigHistory, error) {
	a, err := t.do(ctx, HelperRequest{Op: OpConfigHistory})
	if err != nil {
		return ConfigHistory{}, err
	}
	if a.History == nil {
		return ConfigHistory{}, &ThisPCError{Reason: string(ReasonOther), Message: "The Blackbox program gave no list of changes."}
	}
	return *a.History, nil
}

// RollbackOutcome is what a finished roll-back says.
type RollbackOutcome struct {
	Restarted bool
	// SQLNote is set when the SQL service could not take the settings back.
	SQLNote string
}

// ConfigRollback undoes change number seq. The helper checks seq and the query text rule again, under the lock.
func (t *ThisPC) ConfigRollback(ctx context.Context, seq int, confirmQueryText bool) (RollbackOutcome, error) {
	if seq < 1 {
		return RollbackOutcome{}, &ThisPCError{Reason: ReasonInvalid, Message: "Say which change to undo."}
	}
	a, err := t.do(ctx, HelperRequest{Op: OpConfigRollback, RollbackSeq: seq, ConfirmQueryText: confirmQueryText})
	if err != nil {
		return RollbackOutcome{}, err
	}
	return RollbackOutcome{Restarted: a.Restarted, SQLNote: a.SQLNote}, nil
}
