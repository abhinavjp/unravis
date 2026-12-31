//go:build windows

package update

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The test binary stands in for the setup program: started with this variable it records its own path and stays up for a moment.
const fakeSetupEnv = "UNRAVIS_TEST_FAKE_SETUP"

func init() {
	if out := os.Getenv(fakeSetupEnv); out != "" {
		exe, _ := os.Executable()
		_ = os.WriteFile(out, []byte(exe), 0o600)
		time.Sleep(3 * time.Second)
		os.Exit(0)
	}
}

// BL-1007 review HIGH-1: the setup of "turn on for this PC" asks for an administrator by path while this program waits for it, so the file
// must not be renamed or replaced until it ends, and the path it starts from must not go through a link the person can point elsewhere.
func TestForThisPCSetupCannotBeSwappedWhileItRuns(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	payload, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(payload)
	base := t.TempDir()
	real := filepath.Join(base, "real")
	link := filepath.Join(base, "link")
	if err := os.Mkdir(real, 0o700); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, real).CombinedOutput(); err != nil {
		t.Skipf("no junction: %s", out)
	}
	setup := filepath.Join(link, "unravis-setup.exe")
	if err := os.WriteFile(setup, payload, 0o700); err != nil {
		t.Fatal(err)
	}
	record := filepath.Join(base, "started")
	t.Setenv(fakeSetupEnv, record)
	done := make(chan error, 1)
	go func() {
		_, err := RunForThisPC(setup, hex.EncodeToString(sum[:]), "0.1.0-rc.48")
		done <- err
	}()
	var started []byte
	for range 200 {
		if started, _ = os.ReadFile(record); len(started) > 0 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if len(started) == 0 {
		t.Fatal("the setup did not start")
	}
	if strings.Contains(strings.ToLower(string(started)), strings.ToLower(link+string(os.PathSeparator))) {
		t.Errorf("started through the link: %s", started)
	}
	if err := os.Rename(string(started), string(started)+".moved"); err == nil {
		t.Error("the running setup program could be renamed")
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
