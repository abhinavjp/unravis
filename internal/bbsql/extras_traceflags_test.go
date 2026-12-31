package bbsql

import (
	"strings"
	"testing"
)

// The pinned DBCC statement is the only non-SELECT the lint admits: it must be the exact constant under the exact id.
// Written out by hand on purpose: comparing the constant with itself would pass after anything was appended to it.
func TestTraceFlagStatementIsUnchanged(t *testing.T) {
	want := setPrefix + "DBCC TRACESTATUS (-1) WITH NO_INFOMSGS /* unravis:bb:traceflags */"
	if stmtTraceFlags != want {
		t.Fatalf("the reviewed statement changed: %q", stmtTraceFlags)
	}
}

func TestLintAdmitsOnlyTheReviewedTraceFlagStatement(t *testing.T) {
	if err := lintStatement(lintTraceFlagsID, stmtTraceFlags); err != nil {
		t.Fatalf("reviewed statement refused: %v", err)
	}
	for _, text := range []string{
		strings.Replace(stmtTraceFlags, "TRACESTATUS (-1)", "TRACEON (3604, -1)", 1),
		strings.Replace(stmtTraceFlags, "TRACESTATUS (-1)", "TRACEOFF (3604, -1)", 1),
		strings.Replace(stmtTraceFlags, "(-1)", "(3604)", 1),
		strings.Replace(stmtTraceFlags, " WITH NO_INFOMSGS", " WITH NO_INFOMSGS; SHUTDOWN", 1),
		stmtTraceFlags + " ",
	} {
		if err := lintStatement(lintTraceFlagsID, text); err == nil {
			t.Errorf("admitted under the pinned id: %q", text)
		}
	}
	if err := lintStatement("bb:other", strings.Replace(stmtTraceFlags, "bb:traceflags", "bb:other", 1)); err == nil {
		t.Error("DBCC admitted under another id")
	}
}
