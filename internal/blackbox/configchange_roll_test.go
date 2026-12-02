package blackbox

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// SWP-1126-4: the audit file used to stop the whole change feature at 100000 lines. It now rolls over to an archive
// file and carries on the numbers and the hashes, so nothing is lost and recording never stops.

func lowerRoll(t *testing.T, n int) {
	t.Helper()
	old := auditRollLines
	auditRollLines = n
	t.Cleanup(func() { auditRollLines = old })
}

func appendAuditN(t *testing.T, dir string, n int) []AuditLine {
	t.Helper()
	var out []AuditLine
	for range n {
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

func TestAuditRollsOverAndKeepsTheChain(t *testing.T) {
	lowerRoll(t, 5)
	dir := t.TempDir()
	all := appendAuditN(t, dir, 12)
	for i, l := range all {
		if l.Seq != i+1 {
			t.Fatalf("line %d got number %d", i+1, l.Seq)
		}
	}
	// 12 lines with 5 per file: archives end on 5 and 10, the current file holds 11 and 12.
	a1 := readVerified(t, filepath.Join(dir, auditArchiveName(5)))
	a2 := readVerified(t, filepath.Join(dir, auditArchiveName(10)))
	cur := readVerified(t, filepath.Join(dir, auditFileName))
	if len(a1) != 5 || len(a2) != 5 || len(cur) != 2 || cur[0].Seq != 11 || a2[0].Seq != 6 {
		t.Fatalf("segments: %d %d %d", len(a1), len(a2), len(cur))
	}
	if a2[0].Prev != a1[4].Hash || cur[0].Prev != a2[4].Hash {
		t.Fatal("the hash chain does not run across the archives")
	}
	if _, err := os.Stat(filepath.Join(dir, auditNewName)); !os.IsNotExist(err) {
		t.Fatalf("the temporary file was left behind: %v", err)
	}
	lines, problem, err := ReadAudit(dir)
	if err != nil || problem != "" || len(lines) != 2 || lines[1].Seq != 12 {
		t.Fatalf("ReadAudit = %v, %q, %v", lines, problem, err)
	}
	h := HistoryFromAudit(lines, problem, false)
	if !h.Verified || len(h.Lines) != 2 {
		t.Fatalf("history = %+v", h)
	}
}

func TestAuditRolloverIsNotAFalseAlarmAtTheEdge(t *testing.T) {
	lowerRoll(t, 3)
	dir := t.TempDir()
	appendAuditN(t, dir, 3) // exactly full: nothing rolled yet
	if _, err := os.Stat(filepath.Join(dir, auditArchiveName(3))); !os.IsNotExist(err) {
		t.Fatal("rolled too early")
	}
	appendAuditN(t, dir, 1)
	if len(readVerified(t, filepath.Join(dir, auditArchiveName(3)))) != 3 {
		t.Fatal("the archive is not the full file")
	}
}

func TestAuditMissingArchiveIsReportedNotHidden(t *testing.T) {
	lowerRoll(t, 2)
	dir := t.TempDir()
	appendAuditN(t, dir, 3)
	if err := os.Remove(filepath.Join(dir, auditArchiveName(2))); err != nil {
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
	path := filepath.Join(dir, auditArchiveName(2))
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
	if err := os.WriteFile(filepath.Join(dir, auditArchiveName(2)), []byte("keep me"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := appendAudit(dir, AuditLine{Who: "test", Verb: OpCollector}); !isAuditBroken(err) {
		t.Fatalf("an existing archive was not respected: %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, auditArchiveName(2))); string(b) != "keep me" { //nolint:gosec // test file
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
	appendAuditN(t, dir, 3) // archive 2, current holds line 3
	cur := filepath.Join(dir, auditFileName)
	// Undo the last rename: the current file is gone and the new one sits under its temporary name.
	if err := os.Rename(cur, filepath.Join(dir, auditNewName)); err != nil {
		t.Fatal(err)
	}
	lines, problem, err := ReadAudit(dir)
	if err != nil || problem != "" || len(lines) != 1 || lines[0].Seq != 3 {
		t.Fatalf("ReadAudit = %v, %q, %v", lines, problem, err)
	}
	l, err := appendAudit(dir, AuditLine{Who: "test", Verb: OpCollector})
	if err != nil || l.Seq != 4 {
		t.Fatalf("append = %+v, %v", l, err)
	}
	if got := readVerified(t, cur); len(got) != 2 || got[0].Seq != 3 {
		t.Fatalf("current file = %v", got)
	}
	if _, err := os.Stat(filepath.Join(dir, auditNewName)); !os.IsNotExist(err) {
		t.Fatal("the temporary file was not promoted")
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
	h, err := g.m.History()
	if err != nil || !h.Verified || len(h.Lines) == 0 || h.Lines[len(h.Lines)-1].Seq != 5 {
		t.Fatalf("history = %+v, %v", h, err)
	}
	if _, err := os.Stat(filepath.Join(g.changeDir(), auditArchiveName(2))); err != nil {
		t.Fatalf("no archive: %v", err)
	}
	if _, err := g.m.RollbackConfig(); err != nil {
		t.Fatalf("rollback after a roll-over: %v", err)
	}
}
