package main

import (
	"path/filepath"
	"strings"
	"testing"

	"api-audit-explorer/internal/setup"
)

// BL-1007: a No in Windows changes nothing; a yes installs for everyone, removes the person's own copy and keeps their data.
func TestForThisPC(t *testing.T) {
	requireWindows(t, "a full install needs Windows drive letters and .lnk shortcuts")
	rg := newRig(t)
	rg.f.Mach.Admin = false
	if code := run([]string{"--silent", "--config", rg.config(`{"scope":"user"}`)}, rg.env); code != 0 {
		t.Fatal(code, rg.out.String())
	}
	own := filepath.Join(rg.dirs.LocalAppData, "Programs", "Unravis", setup.AppExeName)
	opened := ""
	rg.env.startApp = func(exe string) error { opened = exe; return nil }
	rg.f.Proc.Run(own)

	rg.uacNo = true
	if code := run([]string{"--silent", "--for-this-pc"}, rg.env); code != 3 || !exists(own) || opened != "" {
		t.Fatal("a No must leave the person's copy as it was", code, opened, rg.out.String())
	}
	rg.uacNo = false
	if code := run([]string{"--silent", "--for-this-pc"}, rg.env); code != 0 {
		t.Fatal(code, rg.out.String())
	}
	installed := filepath.Join(rg.dirs.ProgramFiles, "Unravis", setup.AppExeName)
	if exists(own) || !exists(installed) || opened != installed {
		t.Fatal(exists(own), exists(installed), opened)
	}
}

func TestForThisPCRefusesWhenAlreadyElevated(t *testing.T) {
	rg := newRig(t)
	rg.f.Mach.Admin = true
	if code := run([]string{"--silent", "--for-this-pc"}, rg.env); code != 1 || rg.elevated != 0 || !strings.Contains(rg.out.String(), "running as administrator") {
		t.Fatal(code, rg.elevated, rg.out.String())
	}
}

func TestForThisPCTakesNoOtherChoice(t *testing.T) {
	rg := newRig(t)
	for _, args := range [][]string{{"--for-this-pc"}, {"--silent", "--for-this-pc", "--uninstall"}, {"--silent", "--for-this-pc", "--allow-downgrade"}, {"--silent", "--for-this-pc", "--config", "x"}} {
		if code := run(args, rg.env); code != 2 || rg.elevated != 0 {
			t.Fatal(args, code)
		}
	}
}
