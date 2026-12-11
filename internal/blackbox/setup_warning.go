package blackbox

import (
	"errors"
	"slices"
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

type permissionFinding struct {
	Path, Trustee, Kind string
	Folder              bool
}

func settingsPermissionFindings(path, owner string, present bool, aces []fileACE, folder bool) ([]permissionFinding, error) {
	if !present {
		return nil, errors.New("blackbox: the settings object has no access list")
	}
	var findings []permissionFinding
	if owner != "" && !trustedChainOwner(owner) {
		findings = append(findings, permissionFinding{path, owner, "owner", folder})
	}
	mask := adminOnlyWriteMask
	if folder {
		mask = adminOnlyDirChangeMask
	}
	for _, ace := range aces {
		switch ace.Type {
		case 0x0, 0x5, 0x9, 0xB:
			if ace.Flags&aceInheritOnly == 0 && ace.Mask&mask != 0 && !trustedChainTrustee(ace.Trustee) {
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

func settingsWarnings(findings []permissionFinding, resolve func(string) (string, bool)) []SetupWarning {
	var warnings []SetupWarning
	for _, finding := range findings {
		name, admin := resolve(finding.Trustee)
		warning := SetupWarning{Code: "sql-settings-access", Path: finding.Path, Account: name, Kind: "warning"}
		warning.Text = name + " can change the program the SQL service runs; only administrators should be able to. (" + finding.Path + ")"
		if admin {
			warning.Kind = "administrator"
			warning.Text = name + " can change this folder; it is an administrator, so this changes nothing. (" + finding.Path + ")"
			if !finding.Folder {
				warning.Text = name + " can change this settings file; it is an administrator, so this changes nothing. (" + finding.Path + ")"
			}
		}
		if !slices.Contains(warnings, warning) {
			warnings = append(warnings, warning)
		}
	}
	return warnings
}

func preservedPermissionWarnings(path, owner string, aces []fileACE, serviceSID string, resolve func(string) (string, bool)) []SetupWarning {
	var warnings []SetupWarning
	report := func(trustee string) {
		hostSID, _ := sqlServiceSID(ServiceName)
		sqlSID, _ := sqlServiceSID(SQLServiceName)
		if trustee == "" || trustedChainTrustee(trustee) || strings.EqualFold(trustee, serviceSID) || strings.EqualFold(trustee, hostSID) || strings.EqualFold(trustee, sqlSID) {
			return
		}
		name, _ := resolve(trustee)
		warning := SetupWarning{Code: "permissions-left-as-is", Text: "Existing permissions for " + name + " were left as they were. (" + path + ")", Path: path, Account: name, Kind: "notice"}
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
