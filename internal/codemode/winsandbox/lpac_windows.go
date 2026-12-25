//go:build windows

package winsandbox

import (
	"crypto/rand"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	userenv                       = windows.NewLazySystemDLL("userenv.dll")
	procCreateAppContainerProfile = userenv.NewProc("CreateAppContainerProfile")
	procDeleteAppContainerProfile = userenv.NewProc("DeleteAppContainerProfile")
	kernel32                      = windows.NewLazySystemDLL("kernel32.dll")
	procGetMitigationPolicy       = kernel32.NewProc("GetProcessMitigationPolicy")
	procIsProcessInJob            = kernel32.NewProc("IsProcessInJob")
	procNtQueryInformationToken   = windows.NewLazySystemDLL("ntdll.dll").NewProc("NtQueryInformationToken")
)

const (
	// minBuild is Windows 10 1809 and Server 2019 (spec D6).
	minBuild = 17763

	// fsctlBuild is the first Windows that can switch file system controls off for a process.
	fsctlBuild = 22000

	// restrictedPackages is ALL RESTRICTED APPLICATION PACKAGES: the only group an LPAC process is in when files are checked.
	restrictedPackages = "S-1-15-2-2"

	tokenCapabilities   = 30
	tokenAppContainerID = 31
	tokenIsAppContainer = 29
	tokenSecurityAttrs  = 39
	tokenIsLPAC         = 46
)

// newContainer makes the container of one run and returns its name, for deleteContainer, and its SID, which the caller frees with
// windows.FreeSid.
func newContainer() (string, *windows.SID, error) {
	name := containerPrefix + rand.Text()
	n, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return "", nil, err
	}
	title, err := windows.UTF16PtrFromString("Unravis code mode sandbox")
	if err != nil {
		return "", nil, err
	}
	if err := procCreateAppContainerProfile.Find(); err != nil {
		return "", nil, fmt.Errorf("%w: %w", ErrUnsupported, err)
	}
	var sid *windows.SID
	hr, _, _ := procCreateAppContainerProfile.Call(uintptr(unsafe.Pointer(n)), uintptr(unsafe.Pointer(title)), uintptr(unsafe.Pointer(title)), 0, 0, uintptr(unsafe.Pointer(&sid))) //nolint:gosec // the documented call shape
	if uint32(hr) != 0 || sid == nil {                                                                                                                                              //nolint:gosec // an HRESULT is 32 bits
		return "", nil, fmt.Errorf("winsandbox: app container: 0x%08x", uint32(hr)) //nolint:gosec // an HRESULT is 32 bits
	}
	return name, sid, nil
}

// deleteContainer removes the profile of a container, its folder and all a worker left there. The worker must be gone. Windows says to ask
// again when it fails, because the profile may be half gone (a virus scanner that has a file open is enough); what is left after that is
// for sweepContainers.
func deleteContainer(name string) {
	n, err := windows.UTF16PtrFromString(name)
	if err != nil || procDeleteAppContainerProfile.Find() != nil {
		return
	}
	for try := range 3 {
		if try > 0 {
			time.Sleep(100 * time.Millisecond)
		}
		if hr, _, _ := procDeleteAppContainerProfile.Call(uintptr(unsafe.Pointer(n))); uint32(hr) == 0 { //nolint:gosec // the documented call shape; an HRESULT is 32 bits
			return
		}
	}
}

// containerAge is older than any run can be, so a container of that age belongs to a program that was killed before it could clean up.
// A PC that slept for that long in the middle of a run is the exception: another Unravis may then delete the folder of that run. The worker
// keeps its token, so it stays as confined as before, and it does not use the folder.
const containerAge = time.Hour

var lastSweep struct {
	sync.Mutex
	at time.Time
}

// sweepNow sweeps at the first start and then at most once in every containerAge.
func sweepNow() {
	lastSweep.Lock()
	defer lastSweep.Unlock()
	if lastSweep.at.IsZero() || time.Since(lastSweep.at) > containerAge {
		sweepContainers()
		lastSweep.at = time.Now()
	}
}

// sweepContainers removes the containers that a killed Unravis left behind.
func sweepContainers() {
	base, err := windows.KnownFolderPath(windows.FOLDERID_LocalAppData, 0)
	if err != nil {
		return
	}
	entries, err := os.ReadDir(filepath.Join(base, "Packages"))
	if err != nil {
		return
	}
	for _, e := range entries {
		if len(e.Name()) <= len(containerPrefix) || !strings.EqualFold(e.Name()[:len(containerPrefix)], containerPrefix) {
			continue
		}
		if fi, err := e.Info(); err == nil && time.Since(fi.ModTime()) > containerAge {
			deleteContainer(e.Name())
		}
	}
}

// readConfinement asks Windows what the suspended worker really is. An answer that cannot be read counts as a missing layer.
func readConfinement(proc, job, file windows.Handle, sid *windows.SID) confinement {
	var c confinement
	var tok windows.Token
	if windows.OpenProcessToken(proc, windows.TOKEN_QUERY, &tok) == nil {
		defer tok.Close() //nolint:errcheck // a query handle
		c.appContainer = tokenFlag(tok, tokenIsAppContainer)
		c.lpac = tokenFlag(tok, tokenIsLPAC) || noAllAppPackages(tok)
		c.capabilities = -1 // not read: not zero, so the check refuses
		if buf, err := tokenInfo(tok, tokenCapabilities); err == nil {
			c.capabilities = int((*windows.Tokengroups)(unsafe.Pointer(&buf[0])).GroupCount) //nolint:gosec // the documented layout
		}
		if buf, err := tokenInfo(tok, tokenAppContainerID); err == nil {
			got := *(**windows.SID)(unsafe.Pointer(&buf[0])) //nolint:gosec // TOKEN_APPCONTAINER_INFORMATION is one pointer into buf
			c.ownContainer = got != nil && got.Equals(sid)
		}
	} else {
		c.capabilities = -1
	}
	var in int32
	if r, _, _ := procIsProcessInJob.Call(uintptr(proc), uintptr(job), uintptr(unsafe.Pointer(&in))); r != 0 { //nolint:gosec // the documented call shape
		c.inJob = in != 0
	}
	c.jobLimits, c.jobUI = readJob(job)
	c.image = sameImage(proc, file)
	const ( // PROCESS_MITIGATION_POLICY
		addresses      = 1
		dynamicCode    = 2
		strictHandles  = 3
		systemCalls    = 4
		extensionPoint = 6
		fonts          = 9
		imageLoad      = 10
		childProcess   = 13
	)
	has := func(policy, bits uint32) bool { return mitigation(proc, policy)&bits == bits }
	// On, and neither a thread nor another process can take it off again.
	c.noDynamic = mitigation(proc, dynamicCode)&(1|2|4) == 1
	c.aslr = has(addresses, 1|4)
	c.strictHandle = has(strictHandles, 1|2) // raise on an invalid handle, and that cannot be switched off
	c.noWin32k = has(systemCalls, 1)
	c.noFsctl = has(systemCalls, 4) || windows.RtlGetVersion().BuildNumber < fsctlBuild
	c.noExtensions = has(extensionPoint, 1)
	c.noFonts = has(fonts, 1)
	c.imageLoad = has(imageLoad, 1|2|4)
	c.noChildren = has(childProcess, 1)
	return c
}

// sameImage says whether the program of the process is the open file. Nobody can rename or replace the file while it is open, so the same
// device path is the same file, whatever a drive letter or a link on the way was changed to in between.
func sameImage(proc, file windows.Handle) bool {
	const nativeName, volumeNameNT = 1, 2
	a, b := make([]uint16, windows.MAX_LONG_PATH), make([]uint16, windows.MAX_LONG_PATH)
	size := uint32(len(a)) //nolint:gosec // 32768
	if err := windows.QueryFullProcessImageName(proc, nativeName, &a[0], &size); err != nil || size == 0 {
		return false
	}
	n, err := windows.GetFinalPathNameByHandle(file, &b[0], uint32(len(b)), volumeNameNT) //nolint:gosec // 32768
	if err != nil || n == 0 || int(n) >= len(b) {
		return false
	}
	return strings.EqualFold(windows.UTF16ToString(a), windows.UTF16ToString(b))
}

func mitigation(proc windows.Handle, policy uint32) uint32 {
	var flags uint32
	if r, _, _ := procGetMitigationPolicy.Call(uintptr(proc), uintptr(policy), uintptr(unsafe.Pointer(&flags)), unsafe.Sizeof(flags)); r == 0 { //nolint:gosec // the documented call shape
		return 0
	}
	return flags
}

// noAllAppPackages reads the mark that makes a token an LPAC token: the security attribute WIN://NOALLAPPPKG, which the access check
// itself looks at to leave out ALL APPLICATION PACKAGES. The information class TokenIsLessPrivilegedAppContainer answers false or not at
// all for such a token on Windows builds in use (Server 2025 among them), so it cannot be the only question.
// TestLessPrivilegedContainerIsReal shows with a real file that the mark means what it says.
func noAllAppPackages(tok windows.Token) bool {
	type attribute struct { // TOKEN_SECURITY_ATTRIBUTE_V1
		Name       windows.NTUnicodeString
		ValueType  uint16
		Reserved   uint16
		Flags      uint32
		ValueCount uint32
		Values     *uint64
	}
	type information struct { // TOKEN_SECURITY_ATTRIBUTES_INFORMATION
		Version    uint16
		Reserved   uint16
		Count      uint32
		Attributes *attribute
	}
	const typeInt64, typeUint64 = 1, 2
	buf := make([]uint64, 1024)
	var n uint32
	if st, _, _ := procNtQueryInformationToken.Call(uintptr(tok), tokenSecurityAttrs, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)*8), uintptr(unsafe.Pointer(&n))); st != 0 { //nolint:gosec // the documented call shape
		return false
	}
	info := (*information)(unsafe.Pointer(&buf[0])) //nolint:gosec // the documented layout; the pointers in it point into buf
	if info.Count == 0 || info.Attributes == nil {
		return false
	}
	for _, a := range unsafe.Slice(info.Attributes, info.Count) { //nolint:gosec // the documented layout
		if a.Name.String() == "WIN://NOALLAPPPKG" && (a.ValueType == typeInt64 || a.ValueType == typeUint64) && a.ValueCount > 0 && a.Values != nil {
			return *a.Values != 0
		}
	}
	return false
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
// process can open no file without such an entry. Windows maps the program itself for the starter, so the worker may well start without
// it, as confined as with it (TestFolderWithoutTheAccessEntry); the entry is what spec BL-368 asks for, for the Windows versions that
// open the program again from the inside. dir must hold the worker alone.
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
	var pin runtime.Pinner // the entry holds the SID as a number, which does not keep it in place
	pin.Pin(sid)
	defer pin.Unpin()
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
