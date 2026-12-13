//go:build windows

package blackbox

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// securityDescriptorText reads the owner and the access list of path and
// returns them as SDDL, so two reads can be compared byte for byte.
func securityDescriptorText(t *testing.T, path string) string {
	t.Helper()
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT,
		windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatalf("this test cannot read the security descriptor of %s: %v", path, err)
	}
	text := sd.String()
	if strings.TrimSpace(text) == "" {
		t.Fatalf("this test read an empty security descriptor for %s", path)
	}
	return text
}

// Real ACLs: an extra, non-administrator entry with change rights on the
// folder is reported as a warning, and the inspection changes nothing.
func TestInspectSettingsPermissionsWarnsAndChangesNothing(t *testing.T) {
	dir := t.TempDir()
	settings := filepath.Join(dir, "blackbox.json")
	if err := os.WriteFile(settings, []byte(`{"name":"acl-test"}`), 0o600); err != nil {
		t.Fatalf("could not create the settings-like file: %v", err)
	}

	// The test's own temp folder gets one extra entry: BUILTIN\Users, modify,
	// inherited to children. Modify carries DELETE, so it is a change right.
	out, err := exec.Command("icacls", dir, "/grant", "*S-1-5-32-545:(OI)(CI)(M)").CombinedOutput()
	if err != nil {
		t.Fatalf("the test could not add its extra permission with icacls: %v\n%s", err, out)
	}

	usersSID, err := windows.StringToSid("S-1-5-32-545")
	if err != nil {
		t.Fatalf("could not build the Users SID: %v", err)
	}
	account, domain, _, err := usersSID.LookupAccount("")
	if err != nil {
		t.Fatalf("could not look up the Users group name: %v", err)
	}
	usersName := account
	if domain != "" {
		usersName = domain + `\` + account
	}

	folderBefore := securityDescriptorText(t, dir)
	fileBefore := securityDescriptorText(t, settings)
	if !strings.Contains(folderBefore, ";;;BU)") {
		t.Fatalf("the test's own extra entry is not on the folder, so the test proves nothing: %s", folderBefore)
	}

	warnings, err := inspectSettingsPermissions(dir, true)
	if err != nil {
		t.Fatalf("an extra permission must not be an error: %v", err)
	}
	var users *SetupWarning
	for i := range warnings {
		w := warnings[i]
		// Match on the account only: the text carries the temp path, which sits
		// under C:\Users and would match every warning.
		if w.Account == usersName || strings.EqualFold(w.Account, `BUILTIN\Users`) {
			users = &warnings[i]
			break
		}
	}
	if users == nil {
		t.Fatalf("no warning names the account %s: %+v", usersName, warnings)
	}
	if users.Code != "sql-settings-access" || users.Kind != "warning" {
		t.Fatalf("the Users entry must be a loud warning, got %+v", *users)
	}

	// The wording never tells anyone to strip a permission. The temp path holds
	// the test's name, so it is taken out before the words are checked.
	for _, w := range warnings {
		requireNoStripAdvice(t, "warning text", strings.ReplaceAll(w.Text, dir, ""))
		requireNoStripAdvice(t, "warning account", w.Account)
	}

	// The same call on the settings-like file and a second call on the folder
	// must not error either, and nothing on disk may have moved.
	if _, err := inspectSettingsPermissions(settings, false); err != nil {
		t.Fatalf("inspecting the settings-like file failed: %v", err)
	}
	if _, err := inspectSettingsPermissions(dir, true); err != nil {
		t.Fatalf("a second inspection failed: %v", err)
	}
	if after := securityDescriptorText(t, dir); after != folderBefore {
		t.Fatalf("the inspection changed the folder's permissions:\nbefore: %s\nafter:  %s", folderBefore, after)
	}
	if after := securityDescriptorText(t, settings); after != fileBefore {
		t.Fatalf("the inspection changed the file's permissions:\nbefore: %s\nafter:  %s", fileBefore, after)
	}
}
