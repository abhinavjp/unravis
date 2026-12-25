package blackbox

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// SWP-1213-1: every reader of the public settings copy (this-pc.json) asks whether its folder is one only administrators control before
// it believes the file. A person can create %ProgramData%\Unravis Blackbox before the first install; then the recorder's last fallback,
// the scan of this PC (and so the doctor fixes that write its settings through the elevated helper), the read-only settings reader and
// the doctor must all ignore the planted file.

// plantPublicCopy writes a copy named "planted" into a temporary public folder and makes the folder check answer with verdict.
func plantPublicCopy(t *testing.T, verdict error) (dir string, checked *[]string) {
	t.Helper()
	dir = t.TempDir()
	withPublicConfigDir(t, dir)
	planted := testFallbackConfig(t, "planted", 7799)
	writeTestConfigFile(t, filepath.Join(dir, PublicConfigName), planted)
	var calls []string
	prev := PublicConfigTrustCheck
	PublicConfigTrustCheck = func(p string) error {
		calls = append(calls, p)
		return verdict
	}
	t.Cleanup(func() { PublicConfigTrustCheck = prev })
	return dir, &calls
}

// trustPublicFolderForTest makes the trust check pass: the temporary folder stands for the administrator-only folder the installer makes (SWP-1213-1 checks it on Windows).
func trustPublicFolderForTest(t *testing.T) {
	t.Helper()
	prev := PublicConfigTrustCheck
	PublicConfigTrustCheck = func(string) error { return nil }
	t.Cleanup(func() { PublicConfigTrustCheck = prev })
}

func corruptPrimary(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), ConfigFileName)
	if err := os.WriteFile(p, []byte("{corrupt"), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestPublicCopyIsReadOnlyFromAnAdministratorOnlyFolder(t *testing.T) {
	prevPause := startRetryPause
	t.Cleanup(func() { startRetryPause = prevPause })
	startRetryPause = time.Millisecond
	notAdminOnly := errors.New("the folder is owned by a person")

	for _, tc := range []struct {
		name    string
		verdict error
		believe bool
	}{
		{"trusted folder: the copy is read", nil, true},
		{"folder a person controls: the copy is ignored", notAdminOnly, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir, checked := plantPublicCopy(t, tc.verdict)

			// The SYSTEM service's last fallback.
			cfg, fellBackTo, loadErr, err := LoadConfigWithFallback(corruptPrimary(t))
			if loadErr == nil {
				t.Fatal("a corrupt primary must report its own error")
			}
			if got := fellBackTo == "this-pc" && err == nil && cfg.Name == "planted"; got != tc.believe {
				t.Fatalf("fallback took the copy = %v, want %v (fellBackTo %q, err %v)", got, tc.believe, fellBackTo, err)
			}

			// The scan of this PC, whose settings the doctor fixes write into blackbox.json.
			denied := func(path string) (Config, error) {
				if filepath.Base(path) == ConfigFileName {
					return Config{}, os.ErrPermission
				}
				return LoadConfig(path)
			}
			f, err := ScanThisPC(scanSvc{st: SvcRunning}, scanEnv{dir: t.TempDir()}, denied)
			if err != nil {
				t.Fatal(err)
			}
			if got := !f.ConfigUnreadable && f.Name == "planted"; got != tc.believe {
				t.Fatalf("scan took the copy = %v, want %v (%+v)", got, tc.believe, f)
			}

			// The read-only reader that runs as the signed-in person.
			rc, rerr := LoadConfigForRead(filepath.Join(t.TempDir(), "missing.json"))
			if got := rerr == nil && rc.Name == "planted"; got != tc.believe {
				t.Fatalf("read took the copy = %v, want %v (%v)", got, tc.believe, rerr)
			}
			if !tc.believe && !errors.Is(rerr, os.ErrNotExist) {
				t.Fatalf("an ignored copy must leave the primary's own error, got %v", rerr)
			}

			// The doctor, for a person who is not an administrator.
			env := &OSDoctorEnv{ConfigPath: corruptPrimary(t)}
			if !env.IsAdmin() {
				res := env.LoadSettings()
				if got := res.FromPublic && res.Config.Name == "planted"; got != tc.believe {
					t.Fatalf("doctor took the copy = %v, want %v (%+v)", got, tc.believe, res)
				}
			}

			if len(*checked) == 0 {
				t.Fatal("the folder was never checked")
			}
			for _, p := range *checked {
				if want := filepath.Join(dir, PublicConfigName); p != want {
					t.Fatalf("checked %q, want the copy %q", p, want)
				}
			}
		})
	}
}

func TestTrustedPublicConfigPath(t *testing.T) {
	if publicConfigCheck(filepath.Join(t.TempDir(), PublicConfigName)) == nil {
		t.Fatal("a copy in a temporary folder must never pass the real check")
	}
	withPublicConfigDir(t, "")
	if got := TrustedPublicConfigPath(); got != "" {
		t.Fatalf("no ProgramData must mean no copy, got %q", got)
	}
	dir := t.TempDir()
	withPublicConfigDir(t, dir)
	prev := PublicConfigTrustCheck
	t.Cleanup(func() { PublicConfigTrustCheck = prev })
	PublicConfigTrustCheck = nil
	if got := TrustedPublicConfigPath(); got != "" {
		t.Fatalf("with no check the copy must not be believed, got %q", got)
	}
	PublicConfigTrustCheck = func(string) error { return nil }
	if got, want := TrustedPublicConfigPath(), filepath.Join(dir, PublicConfigName); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestPublishingTheCopyRemovesLeftoverTemporaryFiles(t *testing.T) {
	dir := t.TempDir()
	withPublicConfigDir(t, dir)
	left := filepath.Join(dir, PublicConfigName+".tmp-0011223344556677")
	if err := os.WriteFile(left, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	prev := writePublicCopyFn
	t.Cleanup(func() { writePublicCopyFn = prev })
	writePublicCopyFn = func(p string, data []byte) error { return writeFileAtomic(p, data, 0o644) }
	if err := PublishThisPC(secureDirOK{}, testFallbackConfig(t, "box", 7790)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(left); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a leftover temporary file must go: %v", err)
	}
	if err := os.WriteFile(left, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	RemovePublicThisPC()
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("remove must take the leftover and the folder: %v", err)
	}
}

type secureDirOK struct{}

func (secureDirOK) SecureDir(string, bool) error { return nil }
