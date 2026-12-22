package setup

import (
	"errors"
	"strings"
	"testing"
)

// OPS-R4B-I1a (L1): a value whose type setup cannot read (REG_BINARY, REG_EXPAND_SZ,
// REG_QWORD) is still removed by DeleteValue, and its journal line says it cannot be
// put back instead of promising a restore.
func TestOPSR4BI1aDeleteValueRemovesAValueOfAnUnreadableType(t *testing.T) {
	sys, f := NewFakeSystem("1.0.0")
	if err := sys.Reg.CreateKey(HKLM, AnchorKey, ""); err != nil {
		t.Fatal(err)
	}
	f.Reg.SetOtherType(HKLM, AnchorKey, "ReaderPath")
	tx := newTestTxn(t, sys)
	if err := tx.DeleteValue(HKLM, AnchorKey, "ReaderPath"); err != nil {
		t.Fatal(err)
	}
	if _, err := sys.Reg.GetString(HKLM, AnchorKey, "ReaderPath"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("the value is still there: %v", err)
	}
	undos := tx.j.Undos()
	if len(undos) != 1 {
		t.Fatalf("journal holds %d lines, want 1", len(undos))
	}
	if note := undos[0].Note; strings.Contains(note, "restore") || !strings.Contains(note, "cannot be put back") {
		t.Fatalf("journal note = %q, want it to say the value cannot be put back", note)
	}
	// Rolling back leaves the value removed and reports nothing as left over.
	if left := Rollback(sys, undos, nil); len(left) != 0 {
		t.Fatalf("rollback left %v", left)
	}
}

// A value of a type setup reads keeps its restore line, and a missing value writes
// no line at all, as before.
func TestOPSR4BI1aDeleteValueOfAKnownTypeOrNoValue(t *testing.T) {
	sys, _ := NewFakeSystem("1.0.0")
	if err := sys.Reg.CreateKey(HKLM, AnchorKey, ""); err != nil {
		t.Fatal(err)
	}
	if err := sys.Reg.SetString(HKLM, AnchorKey, "ReaderPath", `C:\x.exe`); err != nil {
		t.Fatal(err)
	}
	tx := newTestTxn(t, sys)
	if err := tx.DeleteValue(HKLM, AnchorKey, "ReaderPath"); err != nil {
		t.Fatal(err)
	}
	if err := tx.DeleteValue(HKLM, AnchorKey, "Missing"); err != nil {
		t.Fatal(err)
	}
	undos := tx.j.Undos()
	if len(undos) != 1 || !strings.Contains(undos[0].Note, "restore") {
		t.Fatalf("journal = %+v, want one restore line", undos)
	}
	if left := Rollback(sys, undos, nil); len(left) != 0 {
		t.Fatalf("rollback left %v", left)
	}
	if got, err := sys.Reg.GetString(HKLM, AnchorKey, "ReaderPath"); err != nil || got != `C:\x.exe` {
		t.Fatalf("rollback did not put the value back: %q %v", got, err)
	}
}

// deniedReadRegistry answers every GetString with access denied, as Windows does for a key setup may not read.
type deniedReadRegistry struct{ Registry }

func (deniedReadRegistry) GetString(Root, string, string) (string, error) {
	return "", errors.New("access denied")
}

// A value that cannot be read at all is not skipped in silence: DeleteValue says so, removes nothing and journals nothing.
func TestOPSR4BI1aDeleteValueReportsAValueItCannotRead(t *testing.T) {
	sys, _ := NewFakeSystem("1.0.0")
	if err := sys.Reg.CreateKey(HKLM, AnchorKey, ""); err != nil {
		t.Fatal(err)
	}
	if err := sys.Reg.SetString(HKLM, AnchorKey, "ReaderPath", `C:\x.exe`); err != nil {
		t.Fatal(err)
	}
	real := sys.Reg
	sys.Reg = deniedReadRegistry{real}
	tx := newTestTxn(t, sys)
	if err := tx.DeleteValue(HKLM, AnchorKey, "ReaderPath"); err == nil || !strings.Contains(err.Error(), "access denied") {
		t.Fatalf("err = %v, want the read error", err)
	}
	if len(tx.j.Undos()) != 0 {
		t.Fatal("a value that was not removed was journalled")
	}
	if got, err := real.GetString(HKLM, AnchorKey, "ReaderPath"); err != nil || got != `C:\x.exe` {
		t.Fatalf("the value changed: %q %v", got, err)
	}
}
