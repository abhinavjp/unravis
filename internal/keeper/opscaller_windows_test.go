//go:build windows

package keeper

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// The real probe, on this test process and on files made here. It cannot show SYSTEM or a service account; that is the elevated spike.
func TestWindowsOpsProbeOnOwnProcess(t *testing.T) {
	proc, err := NewWindowsOpsOS().Hold(uint32(os.Getpid()))
	if err != nil {
		t.Fatal(err)
	}
	defer proc.Close()
	if !proc.Running() {
		t.Fatal("this process is running")
	}
	sid, err := proc.SID()
	if err != nil || sid == "" || sid == systemSIDString {
		t.Fatalf("own SID = %q %v (a test run is a person, not SYSTEM)", sid, err)
	}
	image, err := proc.Image()
	if err != nil || filepath.Ext(image) != ".exe" {
		t.Fatalf("image = %q %v", image, err)
	}
	// A person's process is refused at step 2 whatever else is true of it.
	if err := CheckOpsCaller(NewWindowsOpsOS(), Caller{SID: systemSIDString, PID: uint32(os.Getpid())}, time.Time{}); err == nil {
		t.Fatal("a non-SYSTEM process passed the check")
	} else if d, ok := IsOpsDenied(err); !ok || d.Step != 2 {
		t.Fatalf("want step 2, got %v", err)
	}
}

func TestWindowsOpsInspectHashesAndFindsNoSignatureOnAPlainFile(t *testing.T) {
	proc, err := NewWindowsOpsOS().Hold(uint32(os.Getpid()))
	if err != nil {
		t.Fatal(err)
	}
	defer proc.Close()
	path := filepath.Join(t.TempDir(), "plain.exe")
	if err := os.WriteFile(path, []byte("MZ not a real program"), 0o600); err != nil {
		t.Fatal(err)
	}
	info, err := proc.Inspect(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.SHA256 == "" || info.Signer != "" {
		t.Fatalf("a plain file: hash %q signer %q", info.SHA256, info.Signer)
	}
	if _, err := proc.Inspect(filepath.Join(t.TempDir(), "missing.exe")); err == nil {
		t.Fatal("a missing file must be an error")
	}
}
