//go:build windows

package winsandbox

import (
	"errors"
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	userenv                       = windows.NewLazySystemDLL("userenv.dll")
	procCreateAppContainerProfile = userenv.NewProc("CreateAppContainerProfile")
	procDeriveAppContainerSid     = userenv.NewProc("DeriveAppContainerSidFromAppContainerName")
	kernel32                      = windows.NewLazySystemDLL("kernel32.dll")
	procGetMitigationPolicy       = kernel32.NewProc("GetProcessMitigationPolicy")
	procIsProcessInJob            = kernel32.NewProc("IsProcessInJob")
)

const (
	// minBuild is Windows 10 1809 and Server 2019 (spec D6).
	minBuild = 17763

	hresultAlreadyExists = 0x800700B7

	// restrictedPackages is ALL RESTRICTED APPLICATION PACKAGES: the only group an LPAC process is in when files are checked.
	restrictedPackages = "S-1-15-2-2"

	tokenCapabilities   = 30
	tokenAppContainerID = 31
	tokenIsAppContainer = 29
	tokenIsLPAC         = 46
)

// containerSID makes sure the AppContainer profile exists and returns its SID. The caller frees it with windows.FreeSid.
func containerSID() (*windows.SID, error) {
	name, err := windows.UTF16PtrFromString(ProfileName)
	if err != nil {
		return nil, err
	}
	title, err := windows.UTF16PtrFromString("Unravis code mode sandbox")
	if err != nil {
		return nil, err
	}
	if err := errors.Join(procCreateAppContainerProfile.Find(), procDeriveAppContainerSid.Find()); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnsupported, err)
	}
	var sid *windows.SID
	hr, _, _ := procCreateAppContainerProfile.Call(uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(title)), uintptr(unsafe.Pointer(title)), 0, 0, uintptr(unsafe.Pointer(&sid))) //nolint:gosec // the documented call shape
	if uint32(hr) == hresultAlreadyExists {                                                                                                                                            //nolint:gosec // an HRESULT is 32 bits
		hr, _, _ = procDeriveAppContainerSid.Call(uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&sid))) //nolint:gosec // the documented call shape
	}
	if uint32(hr) != 0 || sid == nil { //nolint:gosec // an HRESULT is 32 bits
		return nil, fmt.Errorf("%w: app container profile: 0x%08x", ErrUnsupported, uint32(hr)) //nolint:gosec // an HRESULT is 32 bits
	}
	return sid, nil
}

// readConfinement asks Windows what the suspended worker really is. An answer that cannot be read counts as a missing layer.
func readConfinement(proc, job windows.Handle, sid *windows.SID) confinement {
	var c confinement
	var tok windows.Token
	if windows.OpenProcessToken(proc, windows.TOKEN_QUERY, &tok) == nil {
		defer tok.Close() //nolint:errcheck // a query handle
		c.appContainer = tokenFlag(tok, tokenIsAppContainer)
		c.lpac = tokenFlag(tok, tokenIsLPAC)
		c.capabilities = -1 // not read: not zero, so the check refuses
		if buf, err := tokenInfo(tok, tokenCapabilities); err == nil {
			c.capabilities = int((*windows.Tokengroups)(unsafe.Pointer(&buf[0])).GroupCount) //nolint:gosec // the documented layout
		}
		if buf, err := tokenInfo(tok, tokenAppContainerID); err == nil {
			got := *(**windows.SID)(unsafe.Pointer(&buf[0])) //nolint:gosec // TOKEN_APPCONTAINER_INFORMATION is one pointer into buf
			c.profileSID = got != nil && got.Equals(sid)
		}
	} else {
		c.capabilities = -1
	}
	var in int32
	if r, _, _ := procIsProcessInJob.Call(uintptr(proc), uintptr(job), uintptr(unsafe.Pointer(&in))); r != 0 { //nolint:gosec // the documented call shape
		c.inJob = in != 0
	}
	const ( // PROCESS_MITIGATION_POLICY
		dynamicCode    = 2
		strictHandles  = 3
		systemCalls    = 4
		extensionPoint = 6
		fonts          = 9
		imageLoad      = 10
		childProcess   = 13
	)
	has := func(policy, bits uint32) bool { return mitigation(proc, policy)&bits == bits }
	c.noDynamic = has(dynamicCode, 1)
	c.strictHandle = has(strictHandles, 1|2) // raise on an invalid handle, and that cannot be switched off
	c.noWin32k = has(systemCalls, 1)
	c.noExtensions = has(extensionPoint, 1)
	c.noFonts = has(fonts, 1)
	c.imageLoad = has(imageLoad, 1|2|4)
	c.noChildren = has(childProcess, 1)
	return c
}

func mitigation(proc windows.Handle, policy uint32) uint32 {
	var flags uint32
	if r, _, _ := procGetMitigationPolicy.Call(uintptr(proc), uintptr(policy), uintptr(unsafe.Pointer(&flags)), unsafe.Sizeof(flags)); r == 0 { //nolint:gosec // the documented call shape
		return 0
	}
	return flags
}

func tokenFlag(tok windows.Token, class uint32) bool {
	var v, n uint32
	err := windows.GetTokenInformation(tok, class, (*byte)(unsafe.Pointer(&v)), uint32(unsafe.Sizeof(v)), &n) //nolint:gosec // the documented call shape
	return err == nil && v != 0
}

func tokenInfo(tok windows.Token, class uint32) ([]byte, error) {
	buf := make([]byte, 1024)
	var n uint32
	if err := windows.GetTokenInformation(tok, class, &buf[0], uint32(len(buf)), &n); err != nil { //nolint:gosec // 1024
		return nil, err
	}
	return buf, nil
}

// GrantWorkerAccess lets restricted app packages read and run what is in dir (and nothing else changes in its access list). An LPAC
// process can open no file without such an entry, its own program included. dir must hold the worker alone.
func GrantWorkerAccess(dir string) error {
	sid, err := windows.StringToSid(restrictedPackages)
	if err != nil {
		return err
	}
	sd, err := windows.GetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return fmt.Errorf("reading the access list of the sandbox folder: %w", err)
	}
	old, _, err := sd.DACL()
	if err != nil {
		return fmt.Errorf("reading the access list of the sandbox folder: %w", err)
	}
	acl, err := windows.ACLFromEntries([]windows.EXPLICIT_ACCESS{{
		AccessPermissions: windows.GENERIC_READ | windows.GENERIC_EXECUTE,
		AccessMode:        windows.GRANT_ACCESS,
		Inheritance:       windows.SUB_CONTAINERS_AND_OBJECTS_INHERIT,
		Trustee: windows.TRUSTEE{TrusteeForm: windows.TRUSTEE_IS_SID, TrusteeType: windows.TRUSTEE_IS_WELL_KNOWN_GROUP,
			TrusteeValue: windows.TrusteeValueFromSID(sid)},
	}}, old)
	if err != nil {
		return fmt.Errorf("building the access list of the sandbox folder: %w", err)
	}
	return windows.SetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION, nil, nil, acl, nil)
}
