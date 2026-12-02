package blackbox

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// SWP-1126-4: the audit file used to stop the whole change feature at 100000 lines. It now rolls over to an archive
// file and carries on the numbers and the hashes, so nothing is lost and recording never stops. The roll is its own
// step that runs before a change touches any setting (ensureAuditRoom), and appendAudit never rolls.

func lowerRoll(t *testing.T, n int) {
	t.Helper()
	old := auditRollLines
	auditRollLines = n
	t.Cleanup(func() { auditRollLines = old })
}

// appendAuditN adds n lines the way a change does: room is made first, then the line is appended.
func appendAuditN(t *testing.T, dir string, n int) []AuditLine {
	t.Helper()
	var out []AuditLine
	for range n {
		if err := ensureAuditRoom(dir); err != nil {
			t.Fatal(err)
		}
		l, err := appendAudit(dir, AuditLine{Who: "test", Verb: OpCollector, Detail: "d"})
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, l)
	}
	return out
}

func readVerified(t *testing.T, path string) []AuditLine {
	t.Helper()
	f, err := os.Open(path) //nolint:gosec // test file in a temp directory
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	lines, problem, err := VerifyAudit(f)
	if err != nil || problem != "" {
		t.Fatalf("%s: %q %v", path, problem, err)
	}
	return lines
}

func waitless(t *testing.T) {
	t.Helper()
	old := auditRetryWait
	auditRetryWait = 0
	t.Cleanup(func() { auditRetryWait = old })
}

func failRenames(t *testing.T, err error) {
	t.Helper()
	auditRename = func(string, string) error { return err }
	t.Cleanup(func() { auditRename = os.Rename })
}

func TestAuditRollsOverAndKeepsTheChain(t *testing.T) {
	lowerRoll(t, 5)
	dir := t.TempDir()
	all := appendAuditN(t, dir, 12)
	for i := 1; i < len(all); i++ {
		if d := all[i].Seq - all[i-1].Seq; d != 1 && d != 2 { // 2 where a roll line took a number
			t.Fatalf("numbers jump from %d to %d", all[i-1].Seq, all[i].Seq)
		}
	}
	// Files of 5 lines: 1-5, then a roll line and four changes (6-10), then 11-14. Archives end on 5 and 10.
	a1 := readVerified(t, filepath.Join(dir, AuditArchiveName(5)))
	a2 := readVerified(t, filepath.Join(dir, AuditArchiveName(10)))
	cur := readVerified(t, filepath.Join(dir, auditFileName))
	if len(a1) != 5 || len(a2) != 5 || len(cur) != 4 || cur[0].Seq != 11 || a2[0].Seq != 6 {
		t.Fatalf("segments: %d %d %d", len(a1), len(a2), len(cur))
	}
	if a2[0].Verb != "roll" || cur[0].Verb != "roll" || a2[0].Result != "rolled" {
		t.Fatalf("the first line of a new file is not the roll line: %+v %+v", a2[0], cur[0])
	}
	if a2[0].Prev != a1[4].Hash || cur[0].Prev != a2[4].Hash {
		t.Fatal("the hash chain does not run across the archives")
	}
	if _, err := os.Stat(filepath.Join(dir, auditNewName)); !os.IsNotExist(err) {
		t.Fatalf("the temporary file was left behind: %v", err)
	}
	lines, problem, err := ReadAudit(dir)
	if err != nil || problem != "" || len(lines) != 4 || lines[3].Seq != 14 {
		t.Fatalf("ReadAudit = %v, %q, %v", lines, problem, err)
	}
	h := HistoryFromAudit(lines, problem, false)
	if !h.Verified || len(h.Lines) != 4 {
		t.Fatalf("history = %+v", h)
	}
}

func TestAuditRolloverIsNotAFalseAlarmAtTheEdge(t *testing.T) {
	lowerRoll(t, 3)
	dir := t.TempDir()
	appendAuditN(t, dir, 3) // exactly full: nothing rolled yet
	if _, err := os.Stat(filepath.Join(dir, AuditArchiveName(3))); !os.IsNotExist(err) {
		t.Fatal("rolled too early")
	}
	appendAuditN(t, dir, 1)
	if len(readVerified(t, filepath.Join(dir, AuditArchiveName(3)))) != 3 {
		t.Fatal("the archive is not the full file")
	}
}

func TestAppendAuditNeverRolls(t *testing.T) {
	lowerRoll(t, 2)
	dir := t.TempDir()
	for range 5 {
		if _, err := appendAudit(dir, AuditLine{Who: "test", Verb: OpCollector}); err != nil {
			t.Fatal(err)
		}
	}
	if len(readVerified(t, filepath.Join(dir, auditFileName))) != 5 {
		t.Fatal("appendAudit rolled the file; only ensureAuditRoom may, before the settings change")
	}
}

func TestAuditMissingArchiveIsReportedNotHidden(t *testing.T) {
	lowerRoll(t, 2)
	dir := t.TempDir()
	appendAuditN(t, dir, 3)
	if err := os.Remove(filepath.Join(dir, AuditArchiveName(2))); err != nil {
		t.Fatal(err)
	}
	_, problem, err := ReadAudit(dir)
	if err != nil || problem == "" {
		t.Fatalf("a deleted archive went unnoticed: %q %v", problem, err)
	}
	if _, err := appendAudit(dir, AuditLine{Who: "test", Verb: OpCollector}); !isAuditBroken(err) {
		t.Fatalf("recording went on over a broken chain: %v", err)
	}
}

func TestAuditChangedArchiveIsReported(t *testing.T) {
	lowerRoll(t, 2)
	dir := t.TempDir()
	appendAuditN(t, dir, 3)
	path := filepath.Join(dir, AuditArchiveName(2))
	b, err := os.ReadFile(path) //nolint:gosec // test file in a temp directory
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(b), `"detail":"d"`, `"detail":"x"`, 1)), 0o600); err != nil { //nolint:gosec // test file in a temp directory
		t.Fatal(err)
	}
	if _, problem, _ := ReadAudit(dir); problem == "" {
		t.Fatal("a changed archive went unnoticed")
	}
}

func TestAuditRolloverRefusesToOverwriteAnArchive(t *testing.T) {
	lowerRoll(t, 2)
	dir := t.TempDir()
	appendAuditN(t, dir, 2)
	if err := os.WriteFile(filepath.Join(dir, AuditArchiveName(2)), []byte("keep me"), 0o600); err != nil {
		t.Fatal(err)
	}
	// The existing archive is an error that refuses the change; it is not skipped and not overwritten.
	if err := ensureAuditRoom(dir); !isAuditBroken(err) {
		t.Fatalf("an existing archive was not respected: %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, AuditArchiveName(2))); string(b) != "keep me" { //nolint:gosec // test file
		t.Fatal("the archive was overwritten")
	}
	if len(readVerified(t, filepath.Join(dir, auditFileName))) != 2 {
		t.Fatal("the current file was touched")
	}
}

// A process that stopped after the new file was written but before it took the place of the current file.
func TestAuditRolloverRecoversFromAStopBetweenTheRenames(t *testing.T) {
	lowerRoll(t, 2)
	dir := t.TempDir()
	appendAuditN(t, dir, 3) // archive 2, current holds the roll line (3) and line 4
	cur := filepath.Join(dir, auditFileName)
	// Undo the last rename: the current file is gone and the new one sits under its temporary name.
	if err := os.Rename(cur, filepath.Join(dir, auditNewName)); err != nil {
		t.Fatal(err)
	}
	lines, problem, err := ReadAudit(dir)
	if err != nil || problem != "" || len(lines) != 2 || lines[0].Seq != 3 {
		t.Fatalf("ReadAudit = %v, %q, %v", lines, problem, err)
	}
	l, err := appendAudit(dir, AuditLine{Who: "test", Verb: OpCollector})
	if err != nil || l.Seq != 5 {
		t.Fatalf("append = %+v, %v", l, err)
	}
	if got := readVerified(t, cur); len(got) != 3 || got[0].Seq != 3 {
		t.Fatalf("current file = %v", got)
	}
	if _, err := os.Stat(filepath.Join(dir, auditNewName)); !os.IsNotExist(err) {
		t.Fatal("the temporary file was not promoted")
	}
}

// The same stop, but the second rename cannot be done now (the file is held open): the change is refused and no
// second audit file is started next to the complete temporary one.
func TestAuditFailedPromotionRefusesAndKeepsTheTemporaryFile(t *testing.T) {
	lowerRoll(t, 2)
	waitless(t)
	dir := t.TempDir()
	appendAuditN(t, dir, 3)
	cur := filepath.Join(dir, auditFileName)
	if err := os.Rename(cur, filepath.Join(dir, auditNewName)); err != nil {
		t.Fatal(err)
	}
	failRenames(t, errors.New("access denied"))
	if _, err := appendAudit(dir, AuditLine{Who: "test", Verb: OpCollector}); !reasonIs(err, ReasonSaveFailed) {
		t.Fatalf("append with a failed promotion = %v", err)
	}
	if err := ensureAuditRoom(dir); !reasonIs(err, ReasonSaveFailed) {
		t.Fatalf("ensureAuditRoom with a failed promotion = %v", err)
	}
	if _, err := os.Stat(cur); !os.IsNotExist(err) {
		t.Fatal("a second audit file was started next to the temporary one")
	}
	// Once the rename works the chain carries on unbroken from the temporary file.
	auditRename = os.Rename
	l, err := appendAudit(dir, AuditLine{Who: "test", Verb: OpCollector})
	if err != nil || l.Seq != 5 {
		t.Fatalf("append after the rename works again = %+v, %v", l, err)
	}
	if _, problem, err := ReadAudit(dir); err != nil || problem != "" {
		t.Fatalf("ReadAudit = %q, %v", problem, err)
	}
}

// A roll whose rename is refused for good leaves the current file untouched and refuses the change with a plain message.
func TestAuditFailedRollRefusesAndLeavesTheFileAlone(t *testing.T) {
	lowerRoll(t, 2)
	waitless(t)
	dir := t.TempDir()
	appendAuditN(t, dir, 2)
	failRenames(t, errors.New("access denied"))
	err := ensureAuditRoom(dir)
	if !reasonIs(err, ReasonSaveFailed) || !strings.Contains(err.Error(), "nothing was changed") {
		t.Fatalf("ensureAuditRoom = %v", err)
	}
	if len(readVerified(t, filepath.Join(dir, auditFileName))) != 2 {
		t.Fatal("the current file was touched")
	}
	if _, err := os.Stat(filepath.Join(dir, auditNewName)); !os.IsNotExist(err) {
		t.Fatal("the temporary file was left behind")
	}
}

// A rename that is refused for a moment (a scanner holds the file) is tried again and the roll goes through.
func TestAuditRollRetriesABusyRename(t *testing.T) {
	lowerRoll(t, 2)
	waitless(t)
	dir := t.TempDir()
	appendAuditN(t, dir, 2)
	busy := 2
	auditRename = func(from, to string) error {
		if busy > 0 {
			busy--
			return errors.New("the process cannot access the file because it is being used by another process")
		}
		return os.Rename(from, to) //nolint:gosec // test temp folder
	}
	t.Cleanup(func() { auditRename = os.Rename })
	if err := ensureAuditRoom(dir); err != nil {
		t.Fatalf("a short sharing violation refused the change: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, AuditArchiveName(2))); err != nil {
		t.Fatalf("no archive: %v", err)
	}
}

// A current file that is missing, empty or starts over while archives exist is tampering, not a fresh start.
func TestAuditMissingOrRestartedCurrentFileIsReported(t *testing.T) {
	lowerRoll(t, 2)
	for _, tc := range []struct {
		name     string
		damage   func(t *testing.T, dir string)
		wantWord string
	}{
		{"missing", func(t *testing.T, dir string) {
			if err := os.Remove(filepath.Join(dir, auditFileName)); err != nil {
				t.Fatal(err)
			}
		}, "missing"},
		{"empty", func(t *testing.T, dir string) {
			if err := os.WriteFile(filepath.Join(dir, auditFileName), nil, 0o600); err != nil {
				t.Fatal(err)
			}
		}, "missing"},
		{"starts at one", func(t *testing.T, dir string) {
			fresh := t.TempDir()
			appendAuditN(t, fresh, 1)
			b, err := os.ReadFile(filepath.Join(fresh, auditFileName)) //nolint:gosec // test file
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, auditFileName), b, 0o600); err != nil { //nolint:gosec // test temp folder
				t.Fatal(err)
			}
		}, "starts over"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			appendAuditN(t, dir, 3)
			tc.damage(t, dir)
			if _, problem, err := ReadAudit(dir); err != nil || !strings.Contains(problem, tc.wantWord) {
				t.Fatalf("not reported: %q %v", problem, err)
			}
			if err := ensureAuditRoom(dir); !isAuditBroken(err) {
				t.Fatalf("a change would have gone on: %v", err)
			}
			if _, err := appendAudit(dir, AuditLine{Who: "test"}); !isAuditBroken(err) {
				t.Fatalf("recording started a new chain: %v", err)
			}
		})
	}
}

func TestIsAuditArchiveName(t *testing.T) {
	for name, want := range map[string]bool{"audit.jsonl.000000005": true, "audit.jsonl.5": true, "audit.jsonl": false, "audit.jsonl.new": false, "audit.jsonl.": false, "xaudit.jsonl.1": false} {
		if IsAuditArchiveName(name) != want {
			t.Fatalf("%q", name)
		}
	}
}

func TestAuditFullFileSaysFullNotBroken(t *testing.T) {
	err := auditBroken(auditTooLongProblem)
	if !isAuditBroken(err) || !strings.Contains(err.Error(), "is full") || strings.Contains(err.Error(), "does not verify") {
		t.Fatalf("%v", err)
	}
}

func TestAuditPendingChangeBeforeARolloverCountsAsFinished(t *testing.T) {
	lines := []AuditLine{{Seq: 11, Result: "applied"}, {Seq: 12, Result: "rollback-failed"}}
	if !auditSeqFinished(lines, 5) || !auditSeqFinished(lines, 11) || auditSeqFinished(lines, 12) || auditSeqFinished(lines, 13) {
		t.Fatal("auditSeqFinished is wrong")
	}
}

func TestAuditNumbersFollowTheLastLineNotTheCount(t *testing.T) {
	if nextAuditSeq(nil) != 1 || nextAuditSeq([]AuditLine{{Seq: 11}, {Seq: 12}}) != 13 {
		t.Fatal("nextAuditSeq is wrong")
	}
}

func isAuditBroken(err error) bool { return reasonIs(err, ReasonAuditBroken) }

// Real change commands across a roll-over: numbers keep climbing, snapshots follow the line number, and history verifies.
func TestChangeConfigKeepsRecordingAcrossARollover(t *testing.T) {
	lowerRoll(t, 2)
	g := changeRig(t)
	on, offv := true, false
	for i := range 5 {
		v := &offv
		if i%2 == 1 {
			v = &on
		}
		if _, err := g.m.ChangeConfig(ChangeOp{Verb: OpCollector, ID: "web.iis", On: v}); err != nil {
			t.Fatalf("change %d: %v", i+1, err)
		}
	}
	// Changes 1 and 2 fill the first file; each later change starts with a roll line (3, 5, 7), so the last is 8.
	h, err := g.m.History()
	if err != nil || !h.Verified || len(h.Lines) == 0 || h.Lines[len(h.Lines)-1].Seq != 8 {
		t.Fatalf("history = %+v, %v", h, err)
	}
	if _, err := os.Stat(filepath.Join(g.changeDir(), AuditArchiveName(2))); err != nil {
		t.Fatalf("no archive: %v", err)
	}
	if _, err := g.m.RollbackConfig(); err != nil {
		t.Fatalf("rollback after a roll-over: %v", err)
	}
}

// A roll that cannot be done refuses the change BEFORE any setting is touched: nothing applied, nothing unrecorded.
func TestChangeConfigRefusedWhenTheRollFailsAndAppliesNothing(t *testing.T) {
	lowerRoll(t, 2)
	waitless(t)
	g := changeRig(t)
	for _, op := range []ChangeOp{off("web.iis"), {Verb: OpCollector, ID: "web.iis", On: boolPtr(true)}} {
		if _, err := g.m.ChangeConfig(op); err != nil {
			t.Fatalf("%s: %v", op.Describe(), err)
		}
	}
	before := hashConfig(g.installedCfg(t))
	calls := len(g.svc.calls)
	failRenames(t, errors.New("access denied"))
	_, err := g.m.ChangeConfig(off("web.iis"))
	if !reasonIs(err, ReasonSaveFailed) || !strings.Contains(err.Error(), "nothing was changed") {
		t.Fatalf("change with a failed roll = %v", err)
	}
	if hashConfig(g.installedCfg(t)) != before || len(g.svc.calls) != calls {
		t.Fatal("the setting was applied although the change could not be recorded")
	}
	if _, statErr := os.Stat(filepath.Join(g.changeDir(), pendingFileName)); !os.IsNotExist(statErr) {
		t.Fatal("a pending marker was written for a refused change")
	}
	// Once the file can be moved the same change goes through and is recorded.
	auditRename = os.Rename
	if _, err := g.m.ChangeConfig(off("web.iis")); err != nil {
		t.Fatalf("change after the rename works: %v", err)
	}
	if h, err := g.m.History(); err != nil || !h.Verified {
		t.Fatalf("history = %+v, %v", h, err)
	}
}

// When the outcome line cannot be written after the settings were applied, the marker and the snapshot stay, so the
// next change command finds the unrecorded change and undoes it instead of leaving it silently in force.
func TestChangeConfigKeepsTheMarkerWhenTheOutcomeLineFails(t *testing.T) {
	g := changeRig(t)
	if _, err := g.m.ChangeConfig(off("web.iis")); err != nil {
		t.Fatal(err)
	}
	orig := hashConfig(g.installedCfg(t))
	audit := filepath.Join(g.changeDir(), auditFileName)
	// While the recorder restarts, the audit file is damaged, so the outcome line is refused.
	g.svc.onStart = func() {
		f, err := os.OpenFile(audit, os.O_APPEND|os.O_WRONLY, 0o600) //nolint:gosec // test file
		if err != nil {
			t.Error(err)
			return
		}
		_, _ = f.WriteString("not json\n")
		_ = f.Close()
		g.svc.onStart = nil
	}
	_, err := g.m.ChangeConfig(ChangeOp{Verb: OpCollector, ID: "web.iis", On: boolPtr(true)})
	if !isAuditBroken(err) {
		t.Fatalf("change with an unwritable outcome = %v", err)
	}
	if hashConfig(g.installedCfg(t)) == orig {
		t.Fatal("the change was not applied; the test did not reach the outcome line")
	}
	if _, statErr := os.Stat(filepath.Join(g.changeDir(), pendingFileName)); statErr != nil {
		t.Fatalf("the pending marker was removed although no outcome line was written: %v", statErr)
	}
	if h, _ := g.m.History(); !h.Pending {
		t.Fatal("history does not show the unfinished change")
	}
}

func boolPtr(b bool) *bool { return &b }

// Just after a roll-over `config history` still shows the newest lines of the archive before the short current file.
func TestHistoryAfterARolloverIncludesTheNewestArchiveLines(t *testing.T) {
	lowerRoll(t, 30)
	g := changeRig(t)
	dir := g.changeDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	appendAuditN(t, dir, 31) // 30 in the archive, then the roll line (31) and one change (32)
	h, err := g.m.History()
	if err != nil || !h.Verified || len(h.Lines) != historyKeep {
		t.Fatalf("history = %+v, %v", h, err)
	}
	if last := h.Lines[len(h.Lines)-1].Seq; last != 32 || h.Lines[0].Seq != 13 {
		t.Fatalf("history runs %d..%d", h.Lines[0].Seq, last)
	}
	for i := 1; i < len(h.Lines); i++ {
		if h.Lines[i].Seq != h.Lines[i-1].Seq+1 || h.Lines[i].Prev != h.Lines[i-1].Hash {
			t.Fatalf("the joined history does not chain at %d", h.Lines[i].Seq)
		}
	}
}
