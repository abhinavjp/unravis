package blackbox

import (
	"errors"
	"slices"
	"strconv"
	"strings"
)

// SetupWarning is a non-blocking finding returned by recorder setup.
type SetupWarning struct {
	Code    string `json:"code"`
	Text    string `json:"text"`
	Path    string `json:"path,omitempty"`
	Account string `json:"account,omitempty"`
	Kind    string `json:"kind,omitempty"`
}

// errNoAccessList is a NULL access list: it grants every right to everyone. It is its own error so a folder above the settings can be
// reported as the loud warning it is, instead of being folded into "could not check".
var errNoAccessList = errors.New("blackbox: the settings object has no access list")

// ancestorProblemWarning is the warning for a folder above the settings whose permissions could not be listed. A NULL list is a loud
// warning in its own words (Everyone can change the folder); any other failure (an entry of a kind this program does not know, an
// unreadable list) stays "could not check". It only describes; nothing is changed.
func ancestorProblemWarning(path string, err error) SetupWarning {
	if errors.Is(err, errNoAccessList) {
		return SetupWarning{Code: "sql-settings-access", Path: path, Account: "Everyone", Kind: "warning",
			Text: "Everyone can change this folder, and so anything the recorder keeps in it. Nothing was changed. (" + path + ")"}
	}
	return SetupWarning{Code: "sql-settings-access-unverified", Path: path, Kind: "warning",
		Text: "Unravis could not check who can change this folder. Nothing was changed. (" + path + ")"}
}

type permissionFinding struct {
	Path, Trustee, Kind string
	Folder              bool
}

func settingsPermissionFindings(path, owner string, present bool, aces []fileACE, folder bool) ([]permissionFinding, error) {
	if !present {
		return nil, errNoAccessList
	}
	var findings []permissionFinding
	if owner == "" {
		// An owner that could not be read is never silently fine.
		findings = append(findings, permissionFinding{path, "", "unchecked", folder})
	} else if !trustedChainOwner(owner) {
		findings = append(findings, permissionFinding{path, owner, "owner", folder})
	}
	mask := adminOnlyWriteMask
	if folder {
		mask = adminOnlyDirChangeMask
	}
	for _, ace := range aces {
		switch ace.Type {
		case 0x0, 0x5, 0x9, 0xB:
			if ace.Flags&aceInheritOnly == 0 && ace.Mask&mask != 0 && !trustedChainTrustee(ace.Trustee) && !strings.EqualFold(ace.Trustee, sidCreatorOwner) {
				finding := permissionFinding{path, ace.Trustee, "change", folder}
				if !slices.Contains(findings, finding) {
					findings = append(findings, finding)
				}
			}
		case 0x1, 0x6, 0xA, 0xC, 0x2, 0x3, 0x7, 0x8, 0xD, 0xE, 0xF, 0x10, 0x11, 0x12, 0x13:
			// These entries do not grant change rights.
		default:
			return nil, errors.New("blackbox: the settings object has an unrecognized access entry")
		}
	}
	return findings, nil
}

// Warning wording. It says what the risk is and that nothing was changed; it
// never tells anyone to remove a permission, and it carries no secret, role or
// typed host.
func settingsFileRiskText(name string) string {
	return name + " can change the settings the SQL service reads. They could point its recordings and its saved SQL sign-in somewhere they can read. Nothing was changed."
}

// dataFolderOwnerRiskText is for an untrusted owner of a folder above the SQL data folder.
func dataFolderOwnerRiskText(name, path string) string {
	return name + " owns " + path + ", a folder above the SQL data folder, so it could change who can use what is kept inside. Nothing was changed."
}

func programFolderRiskText(name string) string {
	return name + " can replace or edit what the recorder runs. Nothing was changed."
}

// programReplaceRiskText is for a trustee that is not an administrator and can change the program folder.
func programReplaceRiskText(name string) string {
	return name + " can replace the program that the recorder runs as SYSTEM. Nothing was changed."
}

// programAddRiskText is for a trustee that is not an administrator and can only add files or subfolders to the program folder.
func programAddRiskText(name string) string {
	return name + " can add files next to the program the recorder runs as SYSTEM. Nothing was changed."
}

// everyoneCanChangeText is the warning for a folder with no access list at all.
const everyoneCanChangeText = "Everyone can change this folder, including the program that runs as SYSTEM. Nothing was changed."

// fileAddMask is FILE_ADD_FILE (FILE_WRITE_DATA) and FILE_ADD_SUBDIRECTORY (FILE_APPEND_DATA) on a folder. It is not part of
// adminOnlyDirChangeMask (other checks use that); only the program folder warnings look at it.
const fileAddMask uint32 = 0x00000002 | 0x00000004

func administratorRiskText(name string) string {
	return name + " is an administrator and can change this; any program that account starts without elevation can too. Nothing was changed."
}

// unknownAccountResolver is the answer used when no resolver is given: the account is named as unknown and is not an administrator.
func unknownAccountResolver(string) (string, bool) { return "An unknown account", false }

func settingsWarnings(findings []permissionFinding, resolve func(string) (string, bool)) []SetupWarning {
	if resolve == nil {
		resolve = unknownAccountResolver
	}
	var warnings []SetupWarning
	for _, finding := range findings {
		if strings.EqualFold(finding.Trustee, sidCreatorOwner) {
			continue // an inheritance placeholder, never a real account
		}
		var warning SetupWarning
		if finding.Kind == "unchecked" {
			warning = SetupWarning{Code: "sql-settings-access-unverified", Path: finding.Path, Kind: "warning",
				Text: "Unravis could not check who owns " + finding.Path + ". Nothing was changed."}
		} else {
			name, admin := resolve(finding.Trustee)
			warning = SetupWarning{Code: "sql-settings-access", Path: finding.Path, Account: name, Kind: "warning"}
			if finding.Folder {
				warning.Text = programFolderRiskText(name)
			} else {
				warning.Text = settingsFileRiskText(name)
			}
			if admin {
				warning.Kind = "administrator"
				warning.Text = administratorRiskText(name)
			}
		}
		if !slices.Contains(warnings, warning) {
			warnings = append(warnings, warning)
		}
	}
	return warnings
}

// sidCreatorOwner is CREATOR OWNER, a placeholder entry that never names a person.
const sidCreatorOwner = "S-1-3-0"

func preservedPermissionWarnings(path, owner string, aces []fileACE, serviceSID string, resolve func(string) (string, bool)) []SetupWarning {
	if resolve == nil {
		resolve = unknownAccountResolver
	}
	// A trustee with an allow entry that applies to this folder and carries
	// change rights is a warning; every other outside trustee is a notice.
	canChange := map[string]bool{}
	canAdd := map[string]bool{}
	for _, ace := range aces {
		switch ace.Type {
		case 0x0, 0x5, 0x9, 0xB:
			if ace.Flags&aceInheritOnly != 0 || strings.EqualFold(ace.Trustee, sidCreatorOwner) {
				continue
			}
			if ace.Mask&adminOnlyDirChangeMask != 0 {
				canChange[strings.ToUpper(ace.Trustee)] = true
			}
			if ace.Mask&fileAddMask != 0 {
				canAdd[strings.ToUpper(ace.Trustee)] = true
			}
		}
	}
	var warnings []SetupWarning
	report := func(trustee string) {
		hostSID, _ := sqlServiceSID(ServiceName)
		sqlSID, _ := sqlServiceSID(SQLServiceName)
		if trustee == "" || strings.EqualFold(trustee, sidCreatorOwner) || trustedChainTrustee(trustee) || strings.EqualFold(trustee, serviceSID) || strings.EqualFold(trustee, hostSID) || strings.EqualFold(trustee, sqlSID) {
			return
		}
		name, admin := resolve(trustee)
		warning := SetupWarning{Code: "permissions-left-as-is", Text: "Existing permissions for " + name + " were left as they were. (" + path + ")", Path: path, Account: name, Kind: "notice"}
		key := strings.ToUpper(trustee)
		switch {
		case canChange[key] && admin:
			warning.Kind = "administrator"
			warning.Text = administratorRiskText(name)
		case canChange[key]:
			warning.Kind = "warning"
			warning.Text = programReplaceRiskText(name)
		case canAdd[key] && !admin:
			warning.Kind = "warning"
			warning.Text = programAddRiskText(name)
		}
		if !slices.Contains(warnings, warning) {
			warnings = append(warnings, warning)
		}
	}
	report(owner)
	for _, ace := range aces {
		report(ace.Trustee)
	}
	return warnings
}

// maxSetupWarnings is the number of warnings every surface carries before the
// rest are folded into one "more-warnings" notice.
const maxSetupWarnings = 20

// CapSetupWarnings keeps the first max warnings and, when there were more, adds
// one notice that says how many were left out. It is the one place the list is
// cut, so the CLI answer and the web answer agree and a setup that already
// succeeded cannot be turned into an oversized answer. It never changes w.
func CapSetupWarnings(w []SetupWarning, max int) []SetupWarning {
	if max < 0 {
		max = 0
	}
	if len(w) <= max {
		return w
	}
	out := make([]SetupWarning, 0, max+1)
	out = append(out, w[:max]...)
	return append(out, SetupWarning{Code: "more-warnings", Kind: "notice", Text: "and " + strconv.Itoa(len(w)-max) + " more similar entries"})
}

// CapSetupWarningsDefault applies the shared limit of maxSetupWarnings.
func CapSetupWarningsDefault(w []SetupWarning) []SetupWarning {
	return CapSetupWarnings(w, maxSetupWarnings)
}
