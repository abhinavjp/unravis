//go:build windows

package blackbox

import winreg "golang.org/x/sys/windows/registry"

// platformIISAbsent is true only when this PC positively has no IIS: the InetStp setup key IIS writes on install is not there. A read that
// cannot be told apart from "not installed" is never reached for this key (any user may read it), so a PC that has IIS is never called absent.
func platformIISAbsent() bool {
	_, ok := regDWord(winreg.LOCAL_MACHINE, `SOFTWARE\Microsoft\InetStp`, "MajorVersion")
	return !ok
}
