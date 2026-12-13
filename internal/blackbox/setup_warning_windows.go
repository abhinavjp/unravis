//go:build windows

package blackbox

import (
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	netapi32           = windows.NewLazySystemDLL("netapi32.dll")
	getLocalUserGroups = netapi32.NewProc("NetUserGetLocalGroups")
	freeNetBuffer      = netapi32.NewProc("NetApiBufferFree")
)

func windowsAccount(trustee string) (string, bool) {
	sid, err := windows.StringToSid(trustee)
	if err != nil {
		return trustee, false
	}
	name, domain, accountType, err := sid.LookupAccount("")
	if err != nil {
		return trustee, false
	}
	if domain != "" {
		name = domain + "\\" + name
	}
	return name, accountType == windows.SidTypeUser && localAdministrator(name)
}

func localAdministrator(name string) bool {
	admins, err := windows.CreateWellKnownSid(windows.WinBuiltinAdministratorsSid)
	if err != nil {
		return false
	}
	group, _, _, err := admins.LookupAccount("")
	if err != nil {
		return false
	}
	user, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return false
	}
	var buffer unsafe.Pointer
	var count, total uint32
	const includeIndirect = 1
	status, _, _ := getLocalUserGroups.Call(0, uintptr(unsafe.Pointer(user)), 0, includeIndirect,
		uintptr(unsafe.Pointer(&buffer)), 0xffffffff, uintptr(unsafe.Pointer(&count)), uintptr(unsafe.Pointer(&total)))
	if buffer == nil {
		return false
	}
	defer freeNetBuffer.Call(uintptr(buffer))
	if status != 0 {
		return false
	}
	for _, entry := range unsafe.Slice((**uint16)(buffer), count) {
		if strings.EqualFold(windows.UTF16PtrToString(entry), group) {
			return true
		}
	}
	return false
}
