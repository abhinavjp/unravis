package setup

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"api-audit-explorer/internal/datadir"
)

// These tests send what setup wrote through datadir.ReaderPin.Validate, the check the key keeper makes, over the fake registry. Nothing
// here touches the real registry. The program paths are Windows paths (the record names a Windows program), so they run on Windows only.

const (
	signerOne = "aa11aa11aa11aa11aa11aa11aa11aa11aa11aa11aa11aa11aa11aa11aa11aa11"
	signerTwo = "bb22bb22bb22bb22bb22bb22bb22bb22bb22bb22bb22bb22bb22bb22bb22bb22"
)

func newPinEnv(t *testing.T, version string) *testEnv {
	t.Helper()
	if runtime.GOOS != "windows" {
		t.Skip("the AI reader record names a Windows program path")
	}
	e := newEnv(t, version)
	e.r.Payload = testPayload(t, version, true, CLIExeName)
	return e
}

// signed marks the installed command line program of the layout as signed with thumbprint.
func (e *testEnv) signed(o Options, thumbprint string) string {
	exe := NewLayout(o, e.dirs).CLIExe
	if e.f.Signers == nil {
		e.f.Signers = map[string]string{}
	}
	e.f.Signers[strings.ToLower(exe)] = thumbprint
	return exe
}

func pinValuesPresent(e *testEnv) []string {
	var left []string
	if _, err := e.f.Reg.GetString(HKLM, AnchorKey, datadir.ReaderPathValue); err == nil {
		left = append(left, datadir.ReaderPathValue)
	}
	if _, err := e.f.Reg.GetString(HKLM, AnchorKey, datadir.ReaderSHA256Value); err == nil {
		left = append(left, datadir.ReaderSHA256Value)
	}
	if _, err := e.f.Reg.GetStrings(HKLM, AnchorKey, datadir.ReaderSignersValue); err == nil {
		left = append(left, datadir.ReaderSignersValue)
	}
	return left
}

func fileSHA(t *testing.T, p string) string {
	t.Helper()
	s, err := hashFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestReaderPinWrittenAtInstall(t *testing.T) {
	e := newPinEnv(t, "1.2.0")
	o := e.machineOpts()
	exe := e.signed(o, signerOne)
	res := e.mustRun(OpInstall, o, UninstallOptions{})
	if len(res.Notes) != 0 || strings.Contains(res.Message, "AI reader") {
		t.Fatalf("a good install said something about the AI reader: %+v", res)
	}
	got, err := ReaderPinReader(e.f.Reg)()
	if err != nil {
		t.Fatalf("the record cannot be read back: %v", err)
	}
	valid, err := got.Validate()
	if err != nil {
		t.Fatalf("the key keeper would refuse the record: %v", err)
	}
	if !samePath(valid.Path, exe) || valid.SHA256 != fileSHA(t, exe) || len(valid.Signers) != 1 || valid.Signers[0] != signerOne {
		t.Fatalf("record %+v, want %s %s %s", valid, exe, fileSHA(t, exe), signerOne)
	}
	if want := filepath.Join("bin", "unravis.exe"); !strings.HasSuffix(strings.ToLower(valid.Path), want) {
		t.Fatalf("the record names %s, not the installed command in bin", valid.Path)
	}
	// The same key still holds the shared folder record and its permissions.
	if err := e.sys.Trust(NewLayout(o, e.dirs).SharedRoot); err != nil {
		t.Fatalf("the shared folder record no longer checks out: %v", err)
	}
}

func TestReaderPinRewrittenAtUpdate(t *testing.T) {
	e := newPinEnv(t, "1.2.0")
	o := e.machineOpts()
	exe := e.signed(o, signerOne)
	e.mustRun(OpInstall, o, UninstallOptions{})
	before, err := ReaderPinReader(e.f.Reg)()
	if err != nil {
		t.Fatal(err)
	}
	// The next version carries another program and another certificate.
	e.r.Payload = testPayload(t, "1.3.0", true, CLIExeName)
	e.f.version = "1.3.0"
	e.signed(o, signerTwo)
	res := e.mustRun(ResolveOp(OpInstall, mustDetect(t, e), "1.3.0"), Options{CloseRunningApp: true}, UninstallOptions{})
	if res.Op != OpUpgrade {
		t.Fatalf("op %s", res.Op)
	}
	after, err := ReaderPinReader(e.f.Reg)()
	if err != nil {
		t.Fatal(err)
	}
	valid, err := after.Validate()
	if err != nil {
		t.Fatalf("the key keeper would refuse the record after the update: %v", err)
	}
	if valid.SHA256 == before.SHA256 {
		t.Fatal("the hash was not rewritten after the program was replaced")
	}
	if valid.SHA256 != fileSHA(t, exe) {
		t.Fatalf("the record holds %s, the installed program is %s", valid.SHA256, fileSHA(t, exe))
	}
	if len(valid.Signers) != 1 || valid.Signers[0] != signerTwo {
		t.Fatalf("signers %v", valid.Signers)
	}
}

func TestReaderPinRestoredWhenARunIsRolledBack(t *testing.T) {
	e := newPinEnv(t, "1.2.0")
	o := e.machineOpts()
	e.signed(o, signerOne)
	e.mustRun(OpInstall, o, UninstallOptions{})
	before, _ := ReaderPinReader(e.f.Reg)()
	e.r.Payload = testPayload(t, "1.3.0", true, CLIExeName)
	e.f.version = "1.3.0"
	e.signed(o, signerTwo)
	e.r.FailAfter = func(step string) error {
		if step == "verify" {
			return errors.New("the new program does not start")
		}
		return nil
	}
	res := e.run(ResolveOp(OpInstall, mustDetect(t, e), "1.3.0"), Options{CloseRunningApp: true}, UninstallOptions{})
	if res.Outcome == OutcomeDone {
		t.Fatalf("the run was meant to fail: %+v", res)
	}
	after, err := ReaderPinReader(e.f.Reg)()
	if err != nil {
		t.Fatal(err)
	}
	if after.Path != before.Path || after.SHA256 != before.SHA256 || len(after.Signers) != 1 || after.Signers[0] != signerOne {
		t.Fatalf("the old record was not put back: %+v, want %+v", after, before)
	}
}

func TestReaderPinRemovedAtUninstall(t *testing.T) {
	e := newPinEnv(t, "1.2.0")
	o := e.machineOpts()
	e.signed(o, signerOne)
	e.mustRun(OpInstall, o, UninstallOptions{})
	if got := pinValuesPresent(e); len(got) != 3 {
		t.Fatalf("the install wrote %v", got)
	}
	res := e.run(OpUninstall, Options{}, UninstallOptions{})
	if res.Outcome != OutcomeDone {
		t.Fatalf("%+v", res)
	}
	if got := pinValuesPresent(e); len(got) != 0 {
		t.Fatalf("the uninstall left %v", got)
	}
	// The shared folder record stays (the data was kept).
	if _, err := e.f.Reg.GetString(HKLM, AnchorKey, AnchorRootValue); err != nil {
		t.Fatalf("the uninstall took the shared folder record: %v", err)
	}
	if _, err := ReaderPinReader(e.f.Reg)(); !errors.Is(err, datadir.ErrNoReaderPin) {
		t.Fatalf("the key keeper would still find a record: %v", err)
	}
}

func TestReaderPinNotWrittenForJustForMe(t *testing.T) {
	e := newPinEnv(t, "1.2.0")
	e.f.Mach.Admin, e.f.Mach.Elevate = false, false
	o := e.userOpts()
	e.signed(o, signerOne)
	if ids := planIDs(t, e, OpInstall, o); strings.Contains(strings.Join(ids, " "), "reader-pin") {
		t.Fatalf("a just-for-me install has the step: %v", ids)
	}
	res := e.mustRun(OpInstall, o, UninstallOptions{})
	if len(res.Notes) != 0 || strings.Contains(strings.ToLower(res.Message), "reader") {
		t.Fatalf("a just-for-me install said something about the AI reader: %+v", res)
	}
	if ok, _ := e.f.Reg.KeyExists(HKLM, AnchorKey); ok {
		t.Fatal("a just-for-me install wrote under HKLM")
	}
}

func TestReaderPinNotWrittenForUnsignedBuildAndOlderOneRemoved(t *testing.T) {
	e := newPinEnv(t, "1.2.0")
	o := e.machineOpts()
	e.signed(o, signerOne)
	e.mustRun(OpInstall, o, UninstallOptions{})
	if len(pinValuesPresent(e)) != 3 {
		t.Fatal("no first record")
	}
	// An update to a build that is not signed.
	e.r.Payload = testPayload(t, "1.3.0", true, CLIExeName)
	e.f.version = "1.3.0"
	delete(e.f.Signers, strings.ToLower(NewLayout(o, e.dirs).CLIExe))
	e.logMu.Lock()
	e.log = nil
	e.logMu.Unlock()
	res := e.mustRun(ResolveOp(OpInstall, mustDetect(t, e), "1.3.0"), Options{CloseRunningApp: true}, UninstallOptions{})
	if got := pinValuesPresent(e); len(got) != 0 {
		t.Fatalf("an unsigned build left %v", got)
	}
	if len(res.Notes) != 1 || !strings.Contains(res.Notes[0], "not signed") || !strings.Contains(res.Notes[0], "refused") {
		t.Fatalf("notes %v", res.Notes)
	}
	if !strings.Contains(res.Message, res.Notes[0]) {
		t.Fatalf("the person is not told: %q", res.Message)
	}
	said := 0
	for _, l := range e.log {
		if strings.Contains(l, "not signed") {
			said++
		}
	}
	if said != 1 {
		t.Fatalf("the log says it %d times:\n%s", said, strings.Join(e.log, "\n"))
	}
	for _, l := range e.log {
		if strings.Contains(l, signerOne) {
			t.Fatalf("a thumbprint was invented or leaked into the log: %s", l)
		}
	}
}

func TestReaderPinRefusedWhenTheKeyIsOpenToUsers(t *testing.T) {
	e := newPinEnv(t, "1.2.0")
	o := e.machineOpts()
	e.signed(o, signerOne)
	e.r.BeforeStep = func(step string) {
		if step == "reader-pin" {
			// Users may write the key: whatever is put there could not be trusted.
			e.f.Reg.SetKeySDDL(HKLM, AnchorKey, "O:BAD:P(A;CI;KA;;;SY)(A;CI;KA;;;BA)(A;CI;KA;;;BU)")
		}
	}
	res := e.mustRun(OpInstall, o, UninstallOptions{})
	if got := pinValuesPresent(e); len(got) != 0 {
		t.Fatalf("a record was written into a key users can change: %v", got)
	}
	if len(res.Notes) != 1 || !strings.Contains(res.Notes[0], "refused") {
		t.Fatalf("notes %v", res.Notes)
	}
	// The key owned by an ordinary account is refused too.
	e2 := newPinEnv(t, "1.2.0")
	e2.signed(e2.machineOpts(), signerOne)
	e2.r.BeforeStep = func(step string) {
		if step == "reader-pin" {
			e2.f.Reg.SetKeySDDL(HKLM, AnchorKey, "O:S-1-5-21-1000D:P(A;CI;KA;;;SY)(A;CI;KA;;;BA)")
		}
	}
	res = e2.mustRun(OpInstall, e2.machineOpts(), UninstallOptions{})
	if got := pinValuesPresent(e2); len(got) != 0 || len(res.Notes) != 1 {
		t.Fatalf("written into a key owned by a person: %v, notes %v", got, res.Notes)
	}
}

func TestReaderPinFailuresAreReportedAndDoNotBreakTheInstall(t *testing.T) {
	cases := []struct {
		name  string
		fault func(e *testEnv)
		want  string
	}{
		{"a value cannot be written", func(e *testEnv) {
			e.f.Faults.Set(`reg.Set:HKLM\`+AnchorKey+`\`+datadir.ReaderSHA256Value, errors.New("registry is busy"))
		}, "Setup could not write the AI reader record"},
		{"the list cannot be written", func(e *testEnv) {
			e.f.Faults.Set(`reg.Set:HKLM\`+AnchorKey+`\`+datadir.ReaderSignersValue, errors.New("registry is busy"))
		}, "Setup could not write the AI reader record"},
		{"the program cannot be checked", func(e *testEnv) { e.f.ImageErr = errors.New("sharing violation") }, "could not read"},
		{"the record does not read back", func(e *testEnv) {
			e.sys.ReadPin = func() (datadir.ReaderPin, error) { return datadir.ReaderPin{}, datadir.ErrNoReaderPin }
		}, "does not check out when read back"},
		{"the record reads back as another", func(e *testEnv) {
			e.sys.ReadPin = func() (datadir.ReaderPin, error) {
				p, err := ReaderPinReader(e.f.Reg)()
				p.SHA256 = strings.Repeat("0", 64)
				return p, err
			}
		}, "does not check out when read back"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newPinEnv(t, "1.2.0")
			o := e.machineOpts()
			e.signed(o, signerOne)
			c.fault(e)
			res := e.mustRun(OpInstall, o, UninstallOptions{})
			if len(res.Notes) != 1 || !strings.Contains(res.Notes[0], c.want) {
				t.Fatalf("notes %v, want %q", res.Notes, c.want)
			}
			if !strings.Contains(res.Message, "installed") || !strings.Contains(res.Message, res.Notes[0]) {
				t.Fatalf("message %q", res.Message)
			}
			if !strings.Contains(res.Notes[0], "refused") {
				t.Fatalf("the note does not say what happens to the AI reader: %q", res.Notes[0])
			}
			if !exists(NewLayout(o, e.dirs).AppExe) {
				t.Fatal("the app was not installed")
			}
			if strings.Contains(c.name, "read back") || strings.Contains(c.name, "reads back") {
				if got := pinValuesPresent(e); len(got) != 0 {
					t.Fatalf("a record that does not read back as written was left in place: %v", got)
				}
			}
		})
	}
}

func TestReaderPinFailedWriteLeavesNoHalfRecord(t *testing.T) {
	e := newPinEnv(t, "1.2.0")
	o := e.machineOpts()
	e.signed(o, signerOne)
	e.f.Faults.Set(`reg.Set:HKLM\`+AnchorKey+`\`+datadir.ReaderSignersValue, errors.New("registry is busy"))
	e.mustRun(OpInstall, o, UninstallOptions{})
	if got := pinValuesPresent(e); len(got) != 0 {
		t.Fatalf("a half record is left: %v", got)
	}
}

func TestReaderPinNotWrittenWhenThereIsNoCommand(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("windows paths")
	}
	e := newEnv(t, "1.2.0") // the payload carries no command line program
	res := e.mustRun(OpInstall, e.machineOpts(), UninstallOptions{})
	if got := pinValuesPresent(e); len(got) != 0 {
		t.Fatalf("wrote %v for a program that is not installed", got)
	}
	if len(res.Notes) != 1 || !strings.Contains(res.Notes[0], "not part of this install") {
		t.Fatalf("notes %v", res.Notes)
	}
}

func TestReaderPinNeverWrittenWithoutASigner(t *testing.T) {
	// Whatever the checks above do, a record with no signer is not valid and setup must never produce one.
	if _, err := (datadir.ReaderPin{Path: `C:\Program Files\Unravis\bin\unravis.exe`, SHA256: strings.Repeat("a", 64)}).Validate(); err == nil {
		t.Fatal("the key keeper's check accepts a record with no signer")
	}
}

func TestUndoOfAListValueSurvivesTheJournalFile(t *testing.T) {
	old := []string{signerOne, signerTwo}
	raw, err := json.Marshal(Undo{Kind: UndoRegValue, Root: HKLM, Key: "K", Name: "N", OldMulti: &old})
	if err != nil {
		t.Fatal(err)
	}
	var back Undo
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	sys, f := NewFakeSystem("1.2.0")
	_ = f.Reg.CreateKey(HKLM, "K", "")
	if err := f.Reg.SetStrings(HKLM, "K", "N", []string{"new"}); err != nil {
		t.Fatal(err)
	}
	if left := Rollback(sys, []Undo{back}, func(Undo, error) {}); len(left) != 0 {
		t.Fatalf("left %v", left)
	}
	got, err := f.Reg.GetStrings(HKLM, "K", "N")
	if err != nil || len(got) != 2 || got[0] != signerOne || got[1] != signerTwo {
		t.Fatalf("restored %v %v", got, err)
	}
}
