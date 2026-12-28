//go:build windows

package localci

import (
	"fmt"
	"os"
	"testing"

	"golang.org/x/sys/windows"
)

func TestPipeServedByAnotherAccountIsRefused(t *testing.T) {
	name := fmt.Sprintf(`\\.\pipe\localci-test-%d`, os.Getpid())
	path, err := windows.UTF16PtrFromString(name)
	if err != nil {
		t.Fatal(err)
	}
	me, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	if err := checkPipeOwner(name, me.User.Sid); err == nil {
		t.Fatal("a pipe nobody serves must be refused")
	}
	for i := 0; i < 2; i++ {
		h, err := windows.CreateNamedPipe(path, windows.PIPE_ACCESS_DUPLEX, windows.PIPE_TYPE_BYTE, 2, 512, 512, 0, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = windows.CloseHandle(h) }()
	}
	if err := checkPipeOwner(name, me.User.Sid); err != nil {
		t.Fatalf("this account's own pipe was refused: %v", err)
	}
	system, err := windows.CreateWellKnownSid(windows.WinLocalSystemSid)
	if err != nil {
		t.Fatal(err)
	}
	if err := checkPipeOwner(name, system); err == nil {
		t.Fatal("a pipe served by an account other than the wanted one must be refused")
	}
}
