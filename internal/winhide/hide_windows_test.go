//go:build windows

package winhide

import (
	"os/exec"
	"syscall"
	"testing"
)

func TestHideSetsFlags(t *testing.T) {
	cmd := exec.Command("git", "version")
	Hide(cmd)
	if cmd.SysProcAttr == nil || !cmd.SysProcAttr.HideWindow {
		t.Fatal("HideWindow not set")
	}
	if cmd.SysProcAttr.CreationFlags&createNoWindow == 0 {
		t.Fatal("CREATE_NO_WINDOW not set")
	}
}

func TestHideKeepsOtherFields(t *testing.T) {
	cmd := exec.Command("git", "version")
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x200, CmdLine: "x"}
	Hide(cmd)
	if cmd.SysProcAttr.CreationFlags != 0x200|createNoWindow || cmd.SysProcAttr.CmdLine != "x" || !cmd.SysProcAttr.HideWindow {
		t.Fatalf("unexpected attr %+v", *cmd.SysProcAttr)
	}
}

func TestHideDetachedKeepsFlags(t *testing.T) {
	cmd := exec.Command("git", "version")
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: detachedProcess | 0x200}
	Hide(cmd)
	if cmd.SysProcAttr.CreationFlags != detachedProcess|0x200 {
		t.Fatalf("flags changed: %#x", cmd.SysProcAttr.CreationFlags)
	}
	if !cmd.SysProcAttr.HideWindow {
		t.Fatal("HideWindow not set")
	}
}
