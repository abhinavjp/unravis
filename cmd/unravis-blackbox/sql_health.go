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

	sqlSampleWaitWindow = 30 * time.Second
	sqlSampleWaitPoll   = 1 * time.Second
	sqlSampleWaitSleep  = time.Sleep
)

const (
	sqlReasonServiceExited   = "service-exited"
	sqlSentenceServiceExited = "The SQL service started and then stopped again, so no SQL is being recorded. Run unravis-blackbox doctor and read the SQL checks; the Windows Application log (source UnravisBlackboxSql) has the reason."

	sqlReasonServiceUnreadable   = "service-unreadable"
	sqlSentenceServiceUnreadable = "The SQL service was started but its state could not be read afterwards. Run unravis-blackbox doctor to see whether it is running."

	sqlReasonSampleWait = "sample-wait"
)

// sqlStaysUp polls the SQL service state across sqlHealthWindow to confirm
// the service stays running after enable-sql starts it.
func sqlStaysUp(svc blackbox.ServiceControl) (reason string, ok bool) {
	if svc == nil || sqlHealthPoll <= 0 {
		return "", true
	}
	errStreak := 0
	poll := 0
	for elapsed := time.Duration(0); elapsed < sqlHealthWindow; elapsed += sqlHealthPoll {
		poll++
		isLast := elapsed+sqlHealthPoll >= sqlHealthWindow
		sqlHealthSleep(sqlHealthPoll)
		st, err := svc.State(blackbox.SQLServiceName)
		if err != nil {
			errStreak++
			if errStreak >= 2 || isLast {
				return sqlReasonServiceUnreadable, false
			}
			continue
		}
		errStreak = 0
		if st == blackbox.SvcRunning {
			continue
		}
		if st == blackbox.SvcStartPending && poll <= 2 && !isLast {
			continue
		}
		return sqlReasonServiceExited, false
	}
	return "", true
}

func enableSQLChecked(d deps, cfg blackbox.Config, configPath string, warnings ...*[]blackbox.SetupWarning) (healthReason string, err error) {
	if err := d.sqlMgr.EnableSQL(cfg, configPath, warnings...); err != nil {
		return "", err
	}
	if reason, ok := sqlStaysUp(d.sqlMgr.Svc); !ok {
		return reason, nil
	}
	return "", nil
}

func sqlHasSample(folder string, now time.Time) bool {
	run, _ := blackbox.ReadSQLStatusFacts(folder, now)
	return run.Enabled && run.State == "on" && run.LastOK != nil
}

// sqlWaitsForSample polls until the SQL service has written a good reading,
// exits, or the bounded wait expires.
func sqlWaitsForSample(svc blackbox.ServiceControl, folder string, now func() time.Time, check func(string, time.Time) bool) (reason string, ok bool) {
	if check == nil {
		check = sqlHasSample
	}
	if now == nil {
		now = time.Now
	}
	if check(folder, now()) {
		return "", true
	}
	if sqlSampleWaitPoll <= 0 || sqlSampleWaitWindow <= 0 {
		return sqlReasonSampleWait, false
	}
	for elapsed := time.Duration(0); elapsed < sqlSampleWaitWindow; elapsed += sqlSampleWaitPoll {
		sqlSampleWaitSleep(sqlSampleWaitPoll)
		if svc != nil {
			if st, err := svc.State(blackbox.SQLServiceName); err == nil && st != blackbox.SvcRunning && st != blackbox.SvcStartPending {
				return sqlReasonServiceExited, false
			}
		}
		if check(folder, now()) {
			return "", true
		}
	}
	return sqlReasonSampleWait, false
}

func sqlHealthFailure(reason string) (string, bool) {
	switch reason {
	case sqlReasonServiceExited:
		return sqlSentenceServiceExited, true
	case sqlReasonServiceUnreadable:
		return sqlSentenceServiceUnreadable, true
	case sqlReasonSampleWait:
		return blackbox.SQLStageWords(sqlReasonSampleWait)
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
