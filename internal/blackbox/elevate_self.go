package blackbox

// What the guard of a program that elevates itself decides, and the shape of the answer location (BL-1007). Pure, so tested on every OS.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ErrUnsafeProgram is why this program may not be started as administrator.
var ErrUnsafeProgram = errors.New("unravis may not be started as administrator from here")

// The answer location OSElevator makes: <temp>\<prefix><random>\<name>.
const (
	answerDirPrefix = "unravis-bb-out-"
	answerFileName  = "answer.json"
)

// CheckAnswerSlot refuses every answer path but the one the app makes before the prompt: its own file name in its own folder, a plain
// folder and a plain, still empty file. It changes nothing.
func CheckAnswerSlot(path string) error {
	dir := filepath.Dir(path)
	bad := errors.New("the answer location is not the one Unravis made")
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || filepath.Base(path) != answerFileName {
		return bad
	}
	suffix, ok := strings.CutPrefix(filepath.Base(dir), answerDirPrefix)
	if !ok || suffix == "" || strings.Trim(suffix, "0123456789") != "" {
		return bad
	}
	if d, err := os.Lstat(dir); err != nil || !d.IsDir() {
		return bad
	}
	if f, err := os.Lstat(path); err != nil || !f.Mode().IsRegular() || f.Size() != 0 {
		return bad
	}
	return nil
}

// selfDecision is helperDecision for this program: a signature that is present must be valid AND the file must be the one that started.
func selfDecision(startSum, sum string, trust uint32) error {
	if startSum == "" {
		return fmt.Errorf("%w: its starting state is not known", errHelperRefused)
	}
	if err := helperDecision("", sum, trust); err != nil {
		return err
	}
	return helperDecision(startSum, sum, trust)
}

// adminOnlyProgram proves that only SYSTEM, Administrators and TrustedInstaller can change the program or its folder (adding a file
// included: a DLL placed there would run elevated), or delete or rename anything above it. read gives the owner and list of one path.
func adminOnlyProgram(program string, read func(string) (string, bool, []fileACE, error)) error {
	for p, depth := program, 0; ; p, depth = filepath.Dir(p), depth+1 {
		owner, present, aces, err := read(p)
		if err != nil {
			return err
		}
		if !trustedChainOwner(owner) || !present {
			return fmt.Errorf("%s can be changed by a non-administrator", p)
		}
		if depth > 1 {
			err = adminOnlyDirDACL(present, aces)
		} else {
			for _, a := range aces {
				// Deny, audit and label entries grant nothing; an inherit-only entry does not apply to this item.
				switch a.Type {
				case 0x0, 0x5, 0x9, 0xB:
					if a.Flags&aceInheritOnly == 0 && a.Mask&(adminOnlyWriteMask|adminOnlyDirChangeMask) != 0 && !trustedChainTrustee(a.Trustee) {
						err = fmt.Errorf("%s can be changed by a non-administrator", p)
					}
				case 0x1, 0x2, 0x3, 0x6, 0x7, 0x8, 0xA, 0xC, 0xD, 0xE, 0xF, 0x10, 0x11, 0x12, 0x13:
				default:
					err = fmt.Errorf("an unrecognized access entry on %s", p)
				}
			}
		}
		if err != nil {
			return err
		}
		if filepath.Dir(p) == p {
			return nil
		}
	}
}
