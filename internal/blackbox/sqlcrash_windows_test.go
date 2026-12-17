//go:build windows

package blackbox

import (
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"api-audit-explorer/internal/bbsql"

	"golang.org/x/sys/windows"
)

// BL-630: the SQL crash folder is private to SYSTEM, Administrators and the pinned SQL service SID, and nothing the
// installer or the service adopts there may be a link, a foreign object or somebody else's. These tests are deliberately
// unmocked where it matters: the junction is real, the hard link is real, and the permission list is read back from the
// real descriptor. They need no installed service: sqlServiceSID is a pure function of the service name.
//
// The owner rule (trustedSQLFolderOwner) is reached through the sqlCrashOwner seam, so the rest of the guard can be
// exercised on a folder this account owns. The rule itself is never replaced: the untrusted-owner tests below feed it
// both a foreign SID and the real owner of a folder this account made, and prove it refuses.

// bl630TrustedOwner makes every object look like it belongs to Administrators, the owner install-sql writes.
func bl630TrustedOwner(t *testing.T) {
	t.Helper()
	old := sqlCrashOwner
	t.Cleanup(func() { sqlCrashOwner = old })
	sqlCrashOwner = func(windows.Handle) (string, error) { return bbsql.FolderOwnerSID(), nil }
}

// bl630ForeignOwner makes the named paths look like they belong to another account, everything else to Administrators.
func bl630ForeignOwner(t *testing.T, foreign map[string]string) {
	t.Helper()
	old := sqlCrashOwner
	t.Cleanup(func() { sqlCrashOwner = old })
	sqlCrashOwner = func(h windows.Handle) (string, error) {
		p, err := finalPath(h)
		if err != nil {
			return "", err
		}
		for path, sid := range foreign {
			if samePath(p, path) {
				return sid, nil
			}
		}
		return bbsql.FolderOwnerSID(), nil
	}
}

// bl630CrashFolder makes <temp>/sql/crash, the only shape SecureSQLCrashDir accepts.
func bl630CrashFolder(t *testing.T, files ...string) string {
	t.Helper()
	dir := filepath.Join(longTempDir(t), SQLDataSubdir, CrashDirName)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("scrubbed"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// bl630Trustees lists the trustees of a real descriptor, normalised, so two lists compare as sets.
func bl630Trustees(t *testing.T, path string) string {
	t.Helper()
	var out []string
	for _, sid := range sddlTrustees(t, daclText(t, path)) {
		parsed, err := windows.StringToSid(sid)
		if err != nil {
			t.Fatalf("the descriptor of %s names an unreadable trustee %q: %v", path, sid, err)
		}
		out = append(out, parsed.String())
	}
	sort.Strings(out)
	return strings.Join(out, " ")
}

func bl630WantTrustees(t *testing.T) string {
	t.Helper()
	sid, err := windows.StringToSid(mustSQLSID(t))
	if err != nil {
		t.Fatal(err)
	}
	return sortedSIDSet([]string{"S-1-5-18", "S-1-5-32-544", sid.String()})
}

// setLooseDACLForCrashTest gives path an extra entry for ordinary users, so a later "nobody else" assertion has teeth.
func setLooseDACLForCrashTest(path string) error {
	sd, err := windows.SecurityDescriptorFromString("D:PAI(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;FA;;;BU)")
	if err != nil {
		return err
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	return windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil)
}

// knownSQLCrashFile is the narrow name rule: only what the Go capture in internal/crashlog writes is ever adopted.
func TestKnownSQLCrashFileAcceptsOnlyTheGoCaptureNames(t *testing.T) {
	for _, name := range []string{
		"crash-20261201T120000Z-101-go.txt",
		"crash-20261201T120000Z-101-go.pending",
		"crash-20261201T120000Z-101-go.reported.txt",
	} {
		if !knownSQLCrashFile(name) {
			t.Errorf("%s is the capture's own name and was refused", name)
		}
	}
	for _, name := range []string{
		"crash-20261201T120000Z-101-go.dmp",     // a Rust or WER dump
		"crash-20261201T120000Z-101.txt",        // no -go marker
		"crash-go.txt",                          // a loose crash-* name
		"crash-20261201T120000Z-go.txt",         // no pid
		"crash-20261201T120000Z-0-go.txt",       // pid zero
		"crash-20261201T120000Z-10a-go.txt",     // pid not a number
		"crash-20261201120000Z-101-go.txt",      // no T/Z separators
		"crash-20261201T120000Z-101-102-go.txt", // two pid parts
		"crash-20261201T120000Z-101-go.txt.bak",
		"subfolder",
		"status.json",
		"",
	} {
		if knownSQLCrashFile(name) {
			t.Errorf("%q was adopted as a crash file", name)
		}
	}
}

// The folder ends up with the protected list for SYSTEM, Administrators and the pinned SQL service SID alone - and no
// entry for ordinary users, however loose it was before.
func TestSecureSQLCrashDirLocksTheFolderToTheThreeTrustees(t *testing.T) {
	dir := bl630CrashFolder(t)
	giveBack(t, dir)
	bl630TrustedOwner(t)
	if err := setLooseDACLForCrashTest(dir); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(daclText(t, dir), ";;;BU)") {
		t.Fatal("the fixture is not loose, so the lock proves nothing")
	}

	if err := SecureSQLCrashDir(dir); err != nil {
		t.Fatalf("an empty crash folder was refused: %v", err)
	}
	if got := bl630Trustees(t, dir); got != bl630WantTrustees(t) {
		t.Fatalf("folder trustees = %s, want %s", got, bl630WantTrustees(t))
	}
	if s := daclText(t, dir); !strings.HasPrefix(s, "D:P") || strings.Contains(s, ";;;BU)") {
		t.Fatalf("the folder list is not the protected one: %s", s)
	}
}

// Every file the capture writes ends up with the same three trustees and nobody else.
//
// The two calls are made on separate folders on purpose. This account is not a trustee of the list it writes, and Windows
// adds SYNCHRONIZE to every CreateFile, so once SecureSQLCrashDir has locked a folder the test account can no longer open
// anything inside it - the folder lock above and the file locks here are therefore proven one at a time. The production
// callers are trustees of that list (the SQL service SID, and an elevated installer through BUILTIN\Administrators), so
// they do both in one folder; what is proven here is the exact list each call writes.
func TestSecureSQLCrashFileLocksEachCaptureFileToTheThreeTrustees(t *testing.T) {
	files := []string{
		"crash-20261201T120000Z-101-go.txt",
		"crash-20261201T120100Z-102-go.pending",
		"crash-20261201T120200Z-103-go.reported.txt",
	}
	dir := bl630CrashFolder(t, files...)
	bl630TrustedOwner(t)
	for _, name := range files {
		p := filepath.Join(dir, name)
		if err := setLooseDACLForCrashTest(p); err != nil {
			t.Fatal(err)
		}
		if err := SecureSQLCrashFile(p); err != nil {
			t.Fatalf("%s was refused: %v", name, err)
		}
		if got := bl630Trustees(t, p); got != bl630WantTrustees(t) {
			t.Fatalf("%s trustees = %s, want %s", name, got, bl630WantTrustees(t))
		}
		if s := daclText(t, p); !strings.HasPrefix(s, "D:P") || strings.Contains(s, ";;;BU)") {
			t.Fatalf("%s list is not the protected one: %s", name, s)
		}
	}
}

// A junction anywhere in the chain - above the crash folder, or in place of the crash folder - is refused before anything
// is written, and the folder the link points at is left exactly as it was.
func TestSecureSQLCrashDirRefusesAReparsePointInTheChain(t *testing.T) {
	base := longTempDir(t)
	target := filepath.Join(base, "target", SQLDataSubdir, CrashDirName)
	if err := os.MkdirAll(target, 0o700); err != nil {
		t.Fatal(err)
	}
	before := daclText(t, target)
	bl630TrustedOwner(t)

	link := filepath.Join(base, "link")
	makeJunctionForSwapTest(t, link, filepath.Join(base, "target"))
	err := SecureSQLCrashDir(filepath.Join(link, SQLDataSubdir, CrashDirName))
	if err == nil {
		t.Fatal("a crash folder reached through a junction was adopted")
	}
	if !errors.Is(err, ErrFolderChanged) {
		t.Fatalf("err = %v, want the folder-changed refusal of the reparse point itself", err)
	}
	if after := daclText(t, target); after != before {
		t.Fatalf("the junction target was secured even though the call refused:\n%s\n%s", before, after)
	}

	// The crash folder itself is a junction: refused the same way, before any write.
	self := filepath.Join(base, "self", SQLDataSubdir)
	if err := os.MkdirAll(self, 0o700); err != nil {
		t.Fatal(err)
	}
	makeJunctionForSwapTest(t, filepath.Join(self, CrashDirName), target)
	if err := SecureSQLCrashDir(filepath.Join(self, CrashDirName)); !errors.Is(err, ErrFolderChanged) {
		t.Fatalf("a junction in place of the crash folder: err = %v, want the folder-changed refusal", err)
	}
	if after := daclText(t, target); after != before {
		t.Fatalf("the junction target was secured through the link itself:\n%s\n%s", before, after)
	}
}

// A file with a second name is refused before anything is read or written.
func TestSecureSQLCrashDirRefusesAHardLinkedFile(t *testing.T) {
	const name = "crash-20261201T120000Z-101-go.txt"
	dir := bl630CrashFolder(t, name)
	// The second name sits outside the crash folder, so the refusal can only come from the link count.
	if err := os.Link(filepath.Join(dir, name), filepath.Join(filepath.Dir(dir), "second-name.txt")); err != nil {
		t.Fatalf("this volume cannot make a hard link: %v", err)
	}
	bl630TrustedOwner(t)
	before := daclText(t, dir)
	if err := SecureSQLCrashDir(dir); !errors.Is(err, ErrFolderChanged) {
		t.Fatalf("a hard-linked crash file: err = %v, want the folder-changed refusal", err)
	}
	if after := daclText(t, dir); after != before {
		t.Fatalf("a refused folder was still written to:\n%s\n%s", before, after)
	}
}

// Anything the Go capture never writes refuses the WHOLE folder: a subfolder, a .dmp, a loose crash-* name, a foreign file.
func TestSecureSQLCrashDirRefusesAnUnexpectedChild(t *testing.T) {
	const good = "crash-20261201T120000Z-101-go.txt"
	for _, tc := range []struct {
		name   string
		child  string
		folder bool
	}{
		{"a subfolder", "nested", true},
		{"a Rust dump", "crash-20261201T120000Z-101-go.dmp", false},
		{"a loose crash name", "crash-anything.txt", false},
		{"a foreign file", "notes.txt", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := bl630CrashFolder(t, good)
			child := filepath.Join(dir, tc.child)
			if tc.folder {
				if err := os.Mkdir(child, 0o700); err != nil {
					t.Fatal(err)
				}
			} else if err := os.WriteFile(child, []byte("x"), 0o600); err != nil {
				t.Fatal(err)
			}
			bl630TrustedOwner(t)
			before := daclText(t, dir)
			if err := SecureSQLCrashDir(dir); !errors.Is(err, errSQLCrashUnsafe) {
				t.Fatalf("err = %v, want the unsafe-storage refusal", err)
			}
			if after := daclText(t, dir); after != before {
				t.Fatalf("the refused folder was still secured:\n%s\n%s", before, after)
			}
		})
	}
}

// Untrusted adoption: the folder, a file inside it, and the real owner of a folder this account created are all refused,
// and nothing is written.
func TestSecureSQLCrashDirRefusesAnOwnerItDoesNotTrust(t *testing.T) {
	const name = "crash-20261201T120000Z-101-go.txt"

	t.Run("the folder owned by another account", func(t *testing.T) {
		dir := bl630CrashFolder(t, name)
		bl630ForeignOwner(t, map[string]string{dir: sidOtherAccount})
		before := daclText(t, dir)
		if err := SecureSQLCrashDir(dir); !errors.Is(err, errSQLCrashUnsafe) {
			t.Fatalf("err = %v, want the unsafe-storage refusal", err)
		}
		if after := daclText(t, dir); after != before {
			t.Fatalf("a refused folder was secured:\n%s\n%s", before, after)
		}
	})

	t.Run("a file inside owned by another account", func(t *testing.T) {
		dir := bl630CrashFolder(t, name)
		bl630ForeignOwner(t, map[string]string{filepath.Join(dir, name): sidOtherAccount})
		before := daclText(t, filepath.Join(dir, name))
		if err := SecureSQLCrashDir(dir); !errors.Is(err, errSQLCrashUnsafe) {
			t.Fatalf("err = %v, want the unsafe-storage refusal", err)
		}
		if after := daclText(t, filepath.Join(dir, name)); after != before {
			t.Fatalf("a refused file was secured:\n%s\n%s", before, after)
		}
	})

	t.Run("the real owner of a folder this account made", func(t *testing.T) {
		// No seam at all: the real owner is the account running the test, which is neither SYSTEM, nor Administrators, nor
		// the SQL service SID, so the folder must not be adopted.
		dir := bl630CrashFolder(t, name)
		owner, err := ownerSIDFromWindows(dir)
		if err != nil {
			t.Fatal(err)
		}
		if trustedSQLFolderOwner(owner, mustSQLSID(t)) {
			t.Skipf("this account owns a folder as a trusted trustee (%s), so the refusal cannot be shown here", owner)
		}
		before := daclText(t, dir)
		if err := SecureSQLCrashDir(dir); !errors.Is(err, errSQLCrashUnsafe) {
			t.Fatalf("err = %v, want the unsafe-storage refusal", err)
		}
		if after := daclText(t, dir); after != before {
			t.Fatalf("a refused folder was secured:\n%s\n%s", before, after)
		}
	})
}

// SecureSQLCrashFile only ever touches a known name that sits directly in a folder called crash.
func TestSecureSQLCrashFileRefusesANameOrAFolderItDoesNotOwn(t *testing.T) {
	dir := bl630CrashFolder(t)
	bl630TrustedOwner(t)
	for _, p := range []string{
		filepath.Join(dir, "crash-anything.txt"),
		filepath.Join(dir, "crash-20261201T120000Z-101-go.dmp"),
		filepath.Join(filepath.Dir(dir), "crash-20261201T120000Z-101-go.txt"), // not in a crash folder
		filepath.Join(dir, "nested", "crash-20261201T120000Z-101-go.txt"),     // one folder too deep
	} {
		if err := SecureSQLCrashFile(p); !errors.Is(err, errSQLCrashUnsafe) {
			t.Fatalf("%s: err = %v, want the unsafe-storage refusal", p, err)
		}
	}
}

// BL-630 (adversarial review, SHOULD): every other test in this file reaches the owner rule through the sqlCrashOwner seam,
// and the one test that uses the real read proves the REFUSAL direction. A defect in the real owner read would therefore
// fail closed - these tests would stay green while capture is permanently off in production. This one exercises the real
// read in the SUCCESS direction, with no seam installed at all.
//
// Deterministic half: on a folder this account owns, the real handle read must equal the independent Win32 named read, and
// the value must be a real SID in the canonical string form the rule accepts for a trustee.
// Opportunistic half: when this machine has a folder a trustee really owns that this account can open, the real adoption
// path (openSQLCrashObject) must ACCEPT it. A machine without one still runs the deterministic half.
func TestSQLCrashRealOwnerReadAcceptsATrusteeOwnedObject(t *testing.T) {
	sid := mustSQLSID(t)

	// The canonical string form the read returns (sid.String()) is exactly what trustedSQLFolderOwner compares with
	// EqualFold, so a trustee's SID must survive that round trip and be accepted.
	for _, trustee := range []string{bbsql.FolderOwnerSID(), sidSystemSID, sid} {
		parsed, err := windows.StringToSid(trustee)
		if err != nil {
			t.Fatalf("a trustee SID does not parse: %s (%v)", trustee, err)
		}
		if !trustedSQLFolderOwner(parsed.String(), sid) {
			t.Fatalf("the rule refuses the trustee %s in the form the real read returns (%s)", trustee, parsed.String())
		}
	}

	// The real read on a handle this account owns: the same answer as the independent named read, and a real SID.
	dir := bl630CrashFolder(t)
	h, err := openDirNoFollow(dir, windows.READ_CONTROL)
	if err != nil {
		t.Fatal(err)
	}
	got, err := sqlCrashOwner(h)
	_ = windows.CloseHandle(h)
	if err != nil {
		t.Fatalf("the real owner read failed on a folder this account owns: %v", err)
	}
	want, err := ownerSIDFromWindows(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got == "" || !strings.EqualFold(got, want) {
		t.Fatalf("the handle read says %q, the named read says %q: the real owner read is not the Windows one", got, want)
	}
	parsed, err := windows.StringToSid(got)
	if err != nil || !strings.EqualFold(parsed.String(), got) {
		t.Fatalf("the real owner read returned %q, which is not a canonical SID string: %v", got, err)
	}

	// The success direction through the real read, on an object a trustee really owns.
	found := false
	for _, p := range []string{os.Getenv("ProgramData"), os.Getenv("ProgramFiles"), os.Getenv("SystemRoot"), filepath.VolumeName(dir) + `\`} {
		if p == "" {
			continue
		}
		owner, err := ownerSIDFromWindows(p)
		if err != nil || !trustedSQLFolderOwner(owner, sid) {
			continue
		}
		probe, err := openDirNoFollow(p, windows.READ_CONTROL)
		if err != nil {
			continue // this account cannot open it; that says nothing about the read
		}
		read, readErr := sqlCrashOwner(probe)
		_ = windows.CloseHandle(probe)
		if readErr != nil {
			t.Fatalf("the real owner read failed on %s, which the trustee %s owns: %v", p, owner, readErr)
		}
		adopted, err := openSQLCrashObject(p, true, sid, windows.READ_CONTROL)
		if err != nil {
			t.Fatalf("the real adoption path refused %s, which the trustee %s owns: %v", p, owner, err)
		}
		_ = windows.CloseHandle(adopted)
		if !trustedSQLFolderOwner(read, sid) || !strings.EqualFold(read, owner) {
			t.Fatalf("on %s the real read returned %q, the named read %q", p, read, owner)
		}
		found = true
		break
	}
	if !found {
		t.Log("no trustee-owned folder this account can open was found on this machine; the deterministic half above still ran")
	}
}
