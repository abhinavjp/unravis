package blackbox

import (
	"strings"
	"testing"
)

// The incident these tests lock in: install-sql was REFUSED because the program
// folder carried an extra explicit allow entry for a local administrator
// (BG-SRV-UK-01\btlsupport1, full control, inherited). The owner's ruling is
// that install-sql warns and still installs, and never tells anyone to strip a
// permission. These tests pin the pure rules that decide the warning.

const (
	warnTestFolder   = `C:\Program Files\Unravis Blackbox`
	warnTestSettings = `C:\Program Files\Unravis Blackbox\blackbox.json`
	// sidBtlSupport is an unknown machine-account SID, as btlsupport1 is to the
	// trusted-chain rule.
	sidBtlSupport  = "S-1-5-21-1-2-3-1003"
	nameBtlSupport = `BG-SRV-UK-01\btlsupport1`
	// sidPlainUser is an ordinary user SID.
	sidPlainUser = "S-1-5-21-1-2-3-1100"
	// sidBuiltinUsers is BUILTIN\Users.
	sidBuiltinUsers = "S-1-5-32-545"
)

// permWarnForbiddenWords are the words a warning must never contain: the product
// never tells the user to remove, revoke, reset or deny a permission, and never
// prints a command that does.
var permWarnForbiddenWords = []string{"icacls", "remove", "revoke", "delete", "reset", "/grant", "/deny"}

// requireNoStripAdvice fails when text contains any forbidden word, whatever
// the case.
func requireNoStripAdvice(t *testing.T, what, text string) {
	t.Helper()
	lower := strings.ToLower(text)
	for _, word := range permWarnForbiddenWords {
		if strings.Contains(lower, word) {
			t.Fatalf("%s tells the user to strip a permission (%q found): %s", what, word, text)
		}
	}
}

func requireWarningsClean(t *testing.T, warnings []SetupWarning) {
	t.Helper()
	for i, w := range warnings {
		requireNoStripAdvice(t, "warning text", w.Text)
		requireNoStripAdvice(t, "warning code", w.Code)
		requireNoStripAdvice(t, "warning account", w.Account)
		requireNoStripAdvice(t, "warning kind", w.Kind)
		if strings.TrimSpace(w.Text) == "" || w.Code == "" || w.Kind == "" {
			t.Fatalf("warning %d is missing text, code or kind: %+v", i, w)
		}
	}
}

func fullControlACE(trustee string, flags byte) fileACE {
	return fileACE{Type: 0x0, Flags: flags, Mask: 0x001F01FF, Trustee: trustee}
}

func TestSettingsPermissionFindingsAndWarnings(t *testing.T) {
	const (
		oi = 0x01
		ci = 0x02
	)
	resolver := func(name string, admin bool) func(string) (string, bool) {
		return func(sid string) (string, bool) {
			if sid == sidBtlSupport {
				return name, admin
			}
			return sid, false
		}
	}
	for _, tc := range []struct {
		name         string
		owner        string
		present      bool
		aces         []fileACE
		folder       bool
		resolve      func(string) (string, bool)
		wantErr      bool
		wantFindings int
		wantKind     string // Kind of the single warning, when wantFindings == 1
		wantFinding  string // permissionFinding.Kind of the single finding
		wantInText   string
	}{
		{
			name:  "btlsupport1 is an administrator: a notice, not a refusal",
			owner: sidAdministratorsSID, present: true, folder: true,
			aces:         []fileACE{fullControlACE(sidBtlSupport, oi|ci)},
			resolve:      resolver(nameBtlSupport, true),
			wantFindings: 1, wantKind: "administrator", wantFinding: "change", wantInText: nameBtlSupport,
		},
		{
			name:  "btlsupport1 is not an administrator: a loud warning that names the account",
			owner: sidAdministratorsSID, present: true, folder: true,
			aces:         []fileACE{fullControlACE(sidBtlSupport, oi|ci)},
			resolve:      resolver(nameBtlSupport, false),
			wantFindings: 1, wantKind: "warning", wantFinding: "change", wantInText: nameBtlSupport,
		},
		{
			name:  "an extra administrator on the settings file itself is a notice",
			owner: sidAdministratorsSID, present: true, folder: false,
			aces:         []fileACE{fullControlACE(sidBtlSupport, 0)},
			resolve:      resolver(nameBtlSupport, true),
			wantFindings: 1, wantKind: "administrator", wantFinding: "change", wantInText: "settings file",
		},
		{
			name:  "SYSTEM, Administrators and TrustedInstaller produce nothing",
			owner: sidTrustedInstallerSID, present: true, folder: true,
			aces: []fileACE{
				fullControlACE(sidSystemSID, oi|ci),
				fullControlACE(sidAdministratorsSID, oi|ci),
				fullControlACE(sidTrustedInstallerSID, oi|ci),
			},
			resolve: resolver(nameBtlSupport, true),
		},
		{
			name:  "an inherit-only entry does not apply to the folder",
			owner: sidAdministratorsSID, present: true, folder: true,
			aces:    []fileACE{fullControlACE(sidBtlSupport, oi|ci|aceInheritOnly)},
			resolve: resolver(nameBtlSupport, true),
		},
		{
			name:  "a deny entry grants nothing",
			owner: sidAdministratorsSID, present: true, folder: true,
			aces:    []fileACE{{Type: 0x1, Flags: oi | ci, Mask: 0x001F01FF, Trustee: sidBtlSupport}},
			resolve: resolver(nameBtlSupport, true),
		},
		{
			name:  "read-only access for an ordinary account is not a finding",
			owner: sidAdministratorsSID, present: true, folder: true,
			aces:    []fileACE{{Type: 0x0, Flags: oi | ci, Mask: 0x001200A9, Trustee: sidBuiltinUsers}},
			resolve: resolver(nameBtlSupport, false),
		},
		{
			name:  "an unrecognized entry type is an error (existing behaviour)",
			owner: sidAdministratorsSID, present: true, folder: true,
			aces:    []fileACE{{Type: 0x7F, Flags: 0, Mask: 0x001F01FF, Trustee: sidBtlSupport}},
			resolve: resolver(nameBtlSupport, true),
			wantErr: true,
		},
		{
			name:  "no access list at all is an error (existing behaviour)",
			owner: sidAdministratorsSID, present: false, folder: true,
			resolve: resolver(nameBtlSupport, true),
			wantErr: true,
		},
		{
			name:  "an untrusted owner is an owner finding that becomes a warning, not an error",
			owner: sidPlainUser, present: true, folder: true,
			aces:         []fileACE{fullControlACE(sidAdministratorsSID, oi|ci)},
			resolve:      resolver(nameBtlSupport, false),
			wantFindings: 1, wantKind: "warning", wantFinding: "owner", wantInText: sidPlainUser,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := warnTestFolder
			if !tc.folder {
				path = warnTestSettings
			}
			findings, err := settingsPermissionFindings(path, tc.owner, tc.present, tc.aces, tc.folder)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("want an error, got findings %+v", findings)
				}
				return
			}
			if err != nil {
				t.Fatalf("an extra permission must never be an error: %v", err)
			}
			if len(findings) != tc.wantFindings {
				t.Fatalf("findings = %+v, want %d", findings, tc.wantFindings)
			}
			warnings := settingsWarnings(findings, tc.resolve)
			if len(warnings) != tc.wantFindings {
				t.Fatalf("warnings = %+v, want %d", warnings, tc.wantFindings)
			}
			requireWarningsClean(t, warnings)
			if tc.wantFindings == 0 {
				return
			}
			if findings[0].Kind != tc.wantFinding {
				t.Fatalf("finding kind = %q, want %q", findings[0].Kind, tc.wantFinding)
			}
			w := warnings[0]
			if w.Kind != tc.wantKind {
				t.Fatalf("warning kind = %q, want %q: %+v", w.Kind, tc.wantKind, w)
			}
			if w.Code != "sql-settings-access" {
				t.Fatalf("warning code = %q", w.Code)
			}
			if w.Path != path {
				t.Fatalf("warning path = %q, want %q", w.Path, path)
			}
			if !strings.Contains(w.Text, tc.wantInText) {
				t.Fatalf("warning text %q does not contain %q", w.Text, tc.wantInText)
			}
			if tc.wantKind == "administrator" && !strings.Contains(w.Text, "changes nothing") {
				t.Fatalf("an administrator notice must say it changes nothing: %q", w.Text)
			}
		})
	}
}

// The same entry listed twice, or reached through two ACE types, is one warning.
func TestSettingsWarningsDeduplicate(t *testing.T) {
	aces := []fileACE{fullControlACE(sidBtlSupport, 0x03), fullControlACE(sidBtlSupport, 0x03), {Type: 0x5, Flags: 0x03, Mask: 0x001F01FF, Trustee: sidBtlSupport}}
	findings, err := settingsPermissionFindings(warnTestFolder, sidAdministratorsSID, true, aces, true)
	if err != nil {
		t.Fatal(err)
	}
	warnings := settingsWarnings(findings, func(string) (string, bool) { return nameBtlSupport, true })
	if len(findings) != 1 || len(warnings) != 1 {
		t.Fatalf("findings=%+v warnings=%+v, want one each", findings, warnings)
	}
}

// Existing permissions are reported as left alone, as a notice, in words that
// never advise removing anything.
func TestPreservedPermissionWarningsAreNoticesOnly(t *testing.T) {
	aces := []fileACE{
		fullControlACE(sidSystemSID, 0x03),
		fullControlACE(sidAdministratorsSID, 0x03),
		fullControlACE(sidBtlSupport, 0x03),
	}
	warnings := preservedPermissionWarnings(warnTestFolder, sidAdministratorsSID, aces, "S-1-5-80-1-2-3-4-5",
		func(sid string) (string, bool) {
			if sid == sidBtlSupport {
				return nameBtlSupport, true
			}
			return sid, false
		})
	if len(warnings) != 1 {
		t.Fatalf("warnings = %+v, want exactly one (only the unknown account)", warnings)
	}
	w := warnings[0]
	if w.Code != "permissions-left-as-is" || w.Kind != "notice" || w.Account != nameBtlSupport {
		t.Fatalf("unexpected warning %+v", w)
	}
	requireWarningsClean(t, warnings)
}
