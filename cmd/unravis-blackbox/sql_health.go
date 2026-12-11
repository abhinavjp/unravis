package main

import (
	"encoding/json"
	"fmt"
	"time"

	"api-audit-explorer/internal/blackbox"
)

var (
	sqlHealthWindow = 4 * time.Second
	sqlHealthPoll   = 500 * time.Millisecond
	sqlHealthSleep  = time.Sleep
)

const (
	sqlReasonServiceExited   = "service-exited"
	sqlSentenceServiceExited = "The SQL service started and then stopped again, so no SQL is being recorded. Run unravis-blackbox doctor and read the SQL checks; the Windows Application log (source UnravisBlackboxSql) has the reason."

	sqlReasonServiceUnreadable   = "service-unreadable"
	sqlSentenceServiceUnreadable = "The SQL service was started but its state could not be read afterwards. Run unravis-blackbox doctor to see whether it is running."
)

// sqlStaysUp polls the SQL service state across sqlHealthWindow to confirm
// the service stays running after enable-sql starts it.
func sqlStaysUp(svc blackbox.ServiceControl) (reason string, ok bool) {
	if svc == nil || sqlHealthPoll <= 0 {
		return "", true
	}
	for elapsed := time.Duration(0); elapsed < sqlHealthWindow; elapsed += sqlHealthPoll {
		sqlHealthSleep(sqlHealthPoll)
		st, err := svc.State(blackbox.SQLServiceName)
		if err != nil {
			return sqlReasonServiceUnreadable, false
		}
		if st != blackbox.SvcRunning && st != blackbox.SvcStartPending {
			return sqlReasonServiceExited, false
		}
	}
	return "", true
}

func sqlHealthFailure(reason string) (string, bool) {
	switch reason {
	case sqlReasonServiceExited:
		return sqlSentenceServiceExited, true
	case sqlReasonServiceUnreadable:
		return sqlSentenceServiceUnreadable, true
	default:
		return "", false
	}
}

func (a answer) failSQLReason(reason, msg string) int {
	if a.asJSON {
		_ = json.NewEncoder(a.out).Encode(map[string]any{"ok": false, "reason": reason, "message": msg})
	} else {
		_, _ = fmt.Fprintln(a.err, msg)
	}
	return exitFail
}
