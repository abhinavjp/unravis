//go:build windows

package blackbox

import (
	"os"
	"path/filepath"
	"testing"
)

// BL-630 review round 3 (finding 2), Windows wiring: secureSQLDirWithWarnings no longer fails the SQL setup because the
// crash folder holds something it does not adopt (desktop.ini) or belongs to somebody else. The SQL data folder is still
// locked and owned as before, the crash folder gets a setup warning and NO descriptor write, and a reparse point in the
// crash folder's place still refuses the whole setup.
func TestSecureSQLDirLeavesAnUnverifiedCrashFolderAndWarns(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(t *testing.T, crash string)
	}{
		{"an unexpected child", func(t *testing.T, crash string) {
			bl630TrustedOwner(t)
			if err := os.WriteFile(filepath.Join(crash, "desktop.ini"), []byte("[.ShellClassInfo]"), 0o600); err != nil {
				t.Fatal(err)
			}
		}},
		{"an owner it does not trust", func(t *testing.T, crash string) {
			bl630ForeignOwner(t, map[string]string{crash: "S-1-5-21-1-2-3-1001"})
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := filepath.Join(longTempDir(t), SQLDataSubdir)
			crash := filepath.Join(dir, CrashDirName)
			if err := os.MkdirAll(crash, 0o700); err != nil {
				t.Fatal(err)
			}
			tc.setup(t, crash)
			writes := watchWrites(t, nil)
			warnings, err := secureSQLDirWithWarnings(dir, mustSQLSID(t))
			if err != nil {
				t.Fatalf("the SQL setup failed on the crash folder: %v", err)
			}
			var found bool
			for _, w := range warnings {
				if w.Code == "sql-crash-folder-left" && w.Path == crash {
					found = true
				}
			}
			if !found {
				t.Fatalf("no crash-folder warning: %+v", warnings)
			}
			if len(*writes) != 1 || (*writes)[0].path != dir {
				t.Fatalf("descriptor writes = %+v, want the SQL data folder alone", *writes)
			}
		})
	}

	t.Run("a junction in its place still refuses", func(t *testing.T) {
		base := longTempDir(t)
		dir := filepath.Join(base, SQLDataSubdir)
		target := filepath.Join(base, "elsewhere")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(target, 0o700); err != nil {
			t.Fatal(err)
		}
		makeJunctionForSwapTest(t, filepath.Join(dir, CrashDirName), target)
		bl630TrustedOwner(t)
		writes := watchWrites(t, nil)
		if _, err := secureSQLDirWithWarnings(dir, mustSQLSID(t)); err == nil {
			t.Fatal("a junction in the crash folder's place was accepted")
		}
		if len(*writes) != 0 {
			t.Fatalf("a refused setup wrote descriptors: %+v", *writes)
		}
	})
}
