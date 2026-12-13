package blackbox

import (
	"encoding/json"
	"strconv"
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

// warningTextWithoutPath is the warning text with its path taken out (the " (path)" tail, then any other mention of the path). A
// temp directory name such as TestXResecure... must not trip the scan for forbidden words.
func warningTextWithoutPath(w SetupWarning) string {
	text := w.Text
	if w.Path != "" {
		text = strings.ReplaceAll(text, " ("+w.Path+")", "")
		text = strings.ReplaceAll(text, w.Path, "")
	}
	return text
}

func requireWarningsClean(t *testing.T, warnings []SetupWarning) {
	t.Helper()
	for i, w := range warnings {
		requireNoStripAdvice(t, "warning text", warningTextWithoutPath(w))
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
			wantFindings: 1, wantKind: "administrator", wantFinding: "change", wantInText: "can change this; any program",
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
			if !strings.Contains(w.Text, "Nothing was changed.") {
				t.Fatalf("a warning must say nothing was changed: %q", w.Text)
			}
			if tc.wantKind == "administrator" && !strings.Contains(w.Text, "is an administrator and can change this; any program that account starts without elevation can too.") {
				t.Fatalf("an administrator warning must say the elevation risk: %q", w.Text)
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

// Existing permissions are reported as left alone, in words that never advise
// removing anything. An outside trustee with change rights is a warning; a
// read-only trustee and a deny entry stay notices. CREATOR OWNER gets nothing.
func TestPreservedPermissionWarningsSplitByChangeRights(t *testing.T) {
	const creatorOwner = "S-1-3-0"
	aces := []fileACE{
		fullControlACE(sidSystemSID, 0x03),
		fullControlACE(sidAdministratorsSID, 0x03),
		fullControlACE(sidBtlSupport, 0x03),
		{Type: 0x0, Flags: 0x03, Mask: 0x001200A9, Trustee: sidBuiltinUsers},
		fullControlACE(creatorOwner, 0x03),
		{Type: 0x1, Flags: 0x03, Mask: 0x001F01FF, Trustee: sidPlainUser},
	}
	warnings := preservedPermissionWarnings(warnTestFolder, sidAdministratorsSID, aces, "S-1-5-80-1-2-3-4-5",
		func(sid string) (string, bool) {
			if sid == sidBtlSupport {
				return nameBtlSupport, true
			}
			return sid, false
		})
	kinds := map[string]string{}
	for _, w := range warnings {
		if w.Code != "permissions-left-as-is" {
			t.Fatalf("unexpected code in %+v", w)
		}
		if _, dup := kinds[w.Account]; dup {
			t.Fatalf("%s reported twice: %+v", w.Account, warnings)
		}
		kinds[w.Account] = w.Kind
	}
	// CREATOR OWNER is an inheritance placeholder, not an account: it yields no finding at all.
	want := map[string]string{nameBtlSupport: "administrator", sidBuiltinUsers: "notice", sidPlainUser: "notice"}
	if _, found := kinds[creatorOwner]; found {
		t.Fatalf("CREATOR OWNER produced a finding: %v", warnings)
	}
	for _, w := range warnings {
		if strings.Contains(w.Text, creatorOwner) || strings.Contains(w.Text, "CREATOR OWNER") {
			t.Fatalf("CREATOR OWNER mentioned in %+v", w)
		}
	}
	if len(kinds) != len(want) {
		t.Fatalf("kinds = %v, want %v", kinds, want)
	}
	for k, v := range want {
		if kinds[k] != v {
			t.Fatalf("kinds = %v, want %v", kinds, want)
		}
	}
	for _, w := range warnings {
		if w.Kind == "administrator" && w.Text != administratorRiskText(nameBtlSupport) {
			t.Fatalf("administrator wording = %q", w.Text)
		}
	}
	requireWarningsClean(t, warnings)
}

// A trustee that is not an administrator and can change the program folder is a warning
// that names the risk; one that can only add files or subfolders is a warning in its own
// words; an administrator that can only add files stays a notice.
func TestPreservedPermissionWarningsNameTheRiskForNonAdministrators(t *testing.T) {
	const (
		fileAdd = 0x00000002 // FILE_ADD_FILE
		dirAdd  = 0x00000004 // FILE_ADD_SUBDIRECTORY
	)
	resolve := func(admin bool) func(string) (string, bool) {
		return func(string) (string, bool) { return nameBtlSupport, admin }
	}
	for _, tc := range []struct {
		name     string
		mask     uint32
		admin    bool
		wantKind string
		wantText string
	}{
		{"change, not admin", 0x001F01FF, false, "warning", nameBtlSupport + " can replace the program that the recorder runs as SYSTEM. Nothing was changed."},
		{"change, admin", 0x001F01FF, true, "administrator", administratorRiskText(nameBtlSupport)},
		{"add file, not admin", fileAdd | 0x00120000, false, "warning", nameBtlSupport + " can add files next to the program the recorder runs as SYSTEM. Nothing was changed."},
		{"add subfolder, not admin", dirAdd | 0x00120000, false, "warning", nameBtlSupport + " can add files next to the program the recorder runs as SYSTEM. Nothing was changed."},
		{"add file, admin", fileAdd, true, "notice", "Existing permissions for " + nameBtlSupport + " were left as they were. (" + warnTestFolder + ")"},
		{"read only", 0x001200A9, false, "notice", "Existing permissions for " + nameBtlSupport + " were left as they were. (" + warnTestFolder + ")"},
	} {
		aces := []fileACE{{Type: 0x0, Flags: 0x03, Mask: tc.mask, Trustee: sidBtlSupport}}
		warnings := preservedPermissionWarnings(warnTestFolder, sidAdministratorsSID, aces, "S-1-5-80-1-2-3-4-5", resolve(tc.admin))
		if len(warnings) != 1 || warnings[0].Kind != tc.wantKind || warnings[0].Text != tc.wantText {
			t.Fatalf("%s: %+v, want kind %q text %q", tc.name, warnings, tc.wantKind, tc.wantText)
		}
		requireWarningsClean(t, warnings)
	}
	// An add right on an inherit-only entry does not apply to the folder.
	aces := []fileACE{{Type: 0x0, Flags: 0x03 | aceInheritOnly, Mask: fileAdd, Trustee: sidBtlSupport}}
	warnings := preservedPermissionWarnings(warnTestFolder, sidAdministratorsSID, aces, "S-1-5-80-1-2-3-4-5", resolve(false))
	if len(warnings) != 1 || warnings[0].Kind != "notice" {
		t.Fatalf("inherit-only add entry: %+v, want a notice", warnings)
	}
}

func TestEveryoneCanChangeWording(t *testing.T) {
	if everyoneCanChangeText != "Everyone can change this folder, including the program that runs as SYSTEM. Nothing was changed." {
		t.Fatalf("wording = %q", everyoneCanChangeText)
	}
	requireNoStripAdvice(t, "everyone warning", everyoneCanChangeText)
}

// A trustee listed first read-only and then with change rights is one warning.
func TestPreservedPermissionWarningsOneEntryPerTrustee(t *testing.T) {
	aces := []fileACE{
		{Type: 0x0, Flags: 0x03, Mask: 0x001200A9, Trustee: sidBtlSupport},
		fullControlACE(sidBtlSupport, 0x03),
	}
	warnings := preservedPermissionWarnings(warnTestFolder, sidAdministratorsSID, aces, "S-1-5-80-1-2-3-4-5",
		func(string) (string, bool) { return nameBtlSupport, false })
	if len(warnings) != 1 || warnings[0].Kind != "warning" {
		t.Fatalf("warnings = %+v, want one warning", warnings)
	}
}

func TestSettingsWarningWording(t *testing.T) {
	resolve := func(admin bool) func(string) (string, bool) {
		return func(string) (string, bool) { return nameBtlSupport, admin }
	}
	ace := []fileACE{fullControlACE(sidBtlSupport, 0)}
	for _, tc := range []struct {
		folder, admin bool
		want          string
	}{
		{false, false, nameBtlSupport + " can change the settings the SQL service reads. They could point its recordings and its saved SQL sign-in somewhere they can read. Nothing was changed."},
		{true, false, nameBtlSupport + " can replace or edit what the recorder runs. Nothing was changed."},
		{true, true, nameBtlSupport + " is an administrator and can change this; any program that account starts without elevation can too. Nothing was changed."},
		{false, true, nameBtlSupport + " is an administrator and can change this; any program that account starts without elevation can too. Nothing was changed."},
	} {
		findings, err := settingsPermissionFindings(warnTestFolder, sidAdministratorsSID, true, ace, tc.folder)
		if err != nil {
			t.Fatal(err)
		}
		warnings := settingsWarnings(findings, resolve(tc.admin))
		if len(warnings) != 1 || warnings[0].Text != tc.want {
			t.Fatalf("folder=%v admin=%v: %+v, want %q", tc.folder, tc.admin, warnings, tc.want)
		}
		requireWarningsClean(t, warnings)
	}
}

// An owner that could not be read is a warning, never silence.
func TestUnreadableOwnerIsAWarning(t *testing.T) {
	for _, owner := range []string{""} {
		findings, err := settingsPermissionFindings(warnTestSettings, owner, true, nil, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(findings) != 1 || findings[0].Kind != "unchecked" {
			t.Fatalf("findings = %+v, want one unchecked", findings)
		}
		warnings := settingsWarnings(findings, func(s string) (string, bool) { return s, false })
		if len(warnings) != 1 || warnings[0].Kind != "warning" ||
			warnings[0].Text != "Unravis could not check who owns "+warnTestSettings+". Nothing was changed." {
			t.Fatalf("warnings = %+v", warnings)
		}
		requireWarningsClean(t, warnings)
	}
}

func TestCapSetupWarnings(t *testing.T) {
	var many []SetupWarning
	for i := 0; i < 500; i++ {
		many = append(many, SetupWarning{Code: "sql-settings-access", Kind: "warning", Text: strings.Repeat("x", 200) + strconv.Itoa(i), Path: warnTestFolder})
	}
	got := CapSetupWarnings(many, 20)
	if len(got) != 21 {
		t.Fatalf("len = %d, want 21", len(got))
	}
	last := got[20]
	if last.Code != "more-warnings" || last.Kind != "notice" || last.Text != "and 480 more similar entries" {
		t.Fatalf("last = %+v", last)
	}
	if len(many) != 500 {
		t.Fatal("the input list was changed")
	}
	raw, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) >= 16<<10 {
		t.Fatalf("capped list is %d bytes, want under 16 KiB", len(raw))
	}
	if short := CapSetupWarnings(many[:3], 20); len(short) != 3 {
		t.Fatalf("a short list was changed: %+v", short)
	}
	if none := CapSetupWarnings(nil, 20); len(none) != 0 {
		t.Fatalf("nil became %+v", none)
	}
}

// A missing resolver must not panic; the account is named as unknown.
func TestWarningsWithANilResolverDoNotPanic(t *testing.T) {
	aces := []fileACE{{Type: 0x0, Flags: 0x03, Mask: 0x001F01FF, Trustee: sidBtlSupport}}
	got := preservedPermissionWarnings(warnTestFolder, sidBtlSupport, aces, "S-1-5-80-1-2-3-4-5", nil)
	if len(got) == 0 {
		t.Fatal("no warning for an untrusted account that can change the folder")
	}
	requireWarningsClean(t, got)
	findings := []permissionFinding{{warnTestSettings, sidBtlSupport, "change", false}, {warnTestSettings, sidBtlSupport, "owner", false}}
	got = settingsWarnings(findings, nil)
	if len(got) == 0 {
		t.Fatal("no settings warning")
	}
	requireWarningsClean(t, got)
}

// CREATOR OWNER is an inheritance placeholder: it never produces a notice or a warning, whatever its rights or the entry flags.
func TestCreatorOwnerNeverProducesANotice(t *testing.T) {
	resolve := func(string) (string, bool) { return "CREATOR OWNER", false }
	for _, mask := range []uint32{0x001F01FF, 0x00000002, 0x001200A9} {
		for _, flags := range []byte{0x00, 0x03, 0x03 | aceInheritOnly} {
			aces := []fileACE{{Type: 0x0, Flags: flags, Mask: mask, Trustee: sidCreatorOwner}}
			if got := preservedPermissionWarnings(warnTestFolder, sidAdministratorsSID, aces, "S-1-5-80-1-2-3-4-5", resolve); len(got) != 0 {
				t.Fatalf("mask %#x flags %#x: %+v", mask, flags, got)
			}
			findings, err := settingsPermissionFindings(warnTestFolder, sidAdministratorsSID, true, aces, true)
			if err != nil || len(findings) != 0 {
				t.Fatalf("findings = %+v, %v", findings, err)
			}
		}
	}
	// As the owner it is skipped too, and a finding that names it gives no warning.
	if got := preservedPermissionWarnings(warnTestFolder, sidCreatorOwner, nil, "S-1-5-80-1-2-3-4-5", resolve); len(got) != 0 {
		t.Fatalf("owner: %+v", got)
	}
	if got := settingsWarnings([]permissionFinding{{warnTestSettings, sidCreatorOwner, "change", false}}, resolve); len(got) != 0 {
		t.Fatalf("finding: %+v", got)
	}
}

func TestDataFolderOwnerRiskText(t *testing.T) {
	got := dataFolderOwnerRiskText(nameBtlSupport, `D:\`)
	if got == "" || !strings.Contains(got, nameBtlSupport) || !strings.Contains(got, `D:\`) || !strings.HasSuffix(got, "Nothing was changed.") {
		t.Fatalf("risk text = %q", got)
	}
}
