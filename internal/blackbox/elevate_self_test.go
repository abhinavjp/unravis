package blackbox

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAdminOnlyProgramRefusesAnyNonAdminChange(t *testing.T) {
	const users = "S-1-5-32-545"
	root := string(filepath.Separator)
	dir := filepath.Join(root, "pf", "Unravis")
	exe := filepath.Join(dir, "unravis.exe")
	acl := func(loose string, mask uint32, flags byte) func(string) (string, bool, []fileACE, error) {
		return func(p string) (string, bool, []fileACE, error) {
			aces := []fileACE{{Type: 0, Mask: 0x001200A9, Trustee: users}, {Type: 0, Mask: 0x10000000, Trustee: sidSystemSID}}
			if p == loose {
				aces = append(aces, fileACE{Type: 0, Mask: mask, Flags: flags, Trustee: users})
			}
			return sidAdministratorsSID, true, aces, nil
		}
	}
	if err := adminOnlyProgram(exe, acl("", 0, 0)); err != nil {
		t.Fatal(err)
	}
	// The stock volume root lets users add folders: that is above the program folder and replaces nothing.
	if err := adminOnlyProgram(exe, acl(root, 0x4, 0)); err != nil {
		t.Fatal(err)
	}
	if err := adminOnlyProgram(exe, acl(dir, 0x40000000, aceInheritOnly)); err != nil {
		t.Fatal(err)
	}
	for name, f := range map[string]func(string) (string, bool, []fileACE, error){
		"add a file beside it": acl(dir, 0x2, 0), "change it": acl(exe, 0x2, 0), "rename a folder above": acl(filepath.Join(root, "pf"), 0x00010000, 0),
		"owned by a person": func(string) (string, bool, []fileACE, error) { return "S-1-5-21-1-1001", true, nil, nil },
	} {
		if adminOnlyProgram(exe, f) == nil {
			t.Error(name, "was accepted")
		}
	}
}

func TestSelfDecisionWantsTheStartingFileAndNoBadSignature(t *testing.T) {
	if selfDecision("aa", "aa", trustNoSignature) != nil || selfDecision("aa", "aa", 0) != nil {
		t.Fatal("the starting file must pass")
	}
	if selfDecision("aa", "bb", 0) == nil || selfDecision("aa", "aa", 0x80096010) == nil || selfDecision("", "aa", 0) == nil {
		t.Fatal("a swapped file, a bad signature and an unknown start must be refused")
	}
}

func TestCheckAnswerSlotTakesOnlyTheAppsEmptyFile(t *testing.T) {
	tmp := t.TempDir()
	mk := func(dir, name, body string) string {
		p := filepath.Join(tmp, dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	if err := CheckAnswerSlot(mk(answerDirPrefix+"123", answerFileName, "")); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{
		mk(answerDirPrefix+"124", "hosts", ""), mk("other", answerFileName, ""), mk(answerDirPrefix+"125", answerFileName, "keep me"),
		mk(answerDirPrefix+"x", answerFileName, ""), answerFileName, filepath.Join(tmp, answerDirPrefix+"999", answerFileName),
	} {
		if CheckAnswerSlot(p) == nil {
			t.Error("accepted", p)
		}
	}
}
