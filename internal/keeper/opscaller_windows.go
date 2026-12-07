//go:build windows

package keeper

import (
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"api-audit-explorer/internal/datadir"
)

// The Windows side of the ops.read caller check. UNVERIFIED on a real service account until the elevated SYSTEM spike has run (the keeper's
// virtual service account may not be allowed to open a SYSTEM process, or its token: then every call is refused, which is the safe failure).

type winOpsOS struct{}

// NewWindowsOpsOS is the real probe.
func NewWindowsOpsOS() OpsOS { return winOpsOS{} }

func (winOpsOS) Pin() (datadir.ReaderPin, error) {
	p, err := datadir.ReadReaderPin()
	if err != nil {
		return datadir.ReaderPin{}, err
	}
	return p.Validate()
}

func (winOpsOS) Hold(pid uint32) (OpsProc, error) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE, false, pid)
	if err != nil {
		return nil, err
	}
	return &winProc{h: h}, nil
}

type winProc struct{ h windows.Handle }

func (p *winProc) Close() { _ = windows.CloseHandle(p.h) }

func (p *winProc) StartedAt() (time.Time, error) {
	var created, exited, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(p.h, &created, &exited, &kernel, &user); err != nil {
		return time.Time{}, err
	}
	return time.Unix(0, created.Nanoseconds()), nil
}

func (p *winProc) Running() bool {
	ev, err := windows.WaitForSingleObject(p.h, 0)
	return err == nil && ev == uint32(windows.WAIT_TIMEOUT)
}

func (p *winProc) SID() (string, error) {
	var tok windows.Token
	if err := windows.OpenProcessToken(p.h, windows.TOKEN_QUERY, &tok); err != nil {
		return "", err
	}
	defer func() { _ = tok.Close() }()
	u, err := tok.GetTokenUser()
	if err != nil {
		return "", err
	}
	return u.User.Sid.String(), nil
}

func (p *winProc) Image() (string, error) {
	var image [windows.MAX_LONG_PATH]uint16
	n := uint32(len(image))
	if err := windows.QueryFullProcessImageName(p.h, 0, &image[0], &n); err != nil {
		return "", err
	}
	return windows.UTF16ToString(image[:n]), nil
}

func (p *winProc) Inspect(path string) (OpsImage, error) {
	f, err := openLocked(path)
	if err != nil {
		return OpsImage{}, err
	}
	defer f.Close()
	sum := sha256.New()
	if _, err := io.Copy(sum, f); err != nil {
		return OpsImage{}, err
	}
	signer, err := authenticodeSigner(f)
	if err != nil {
		return OpsImage{}, err
	}
	return OpsImage{SHA256: hex.EncodeToString(sum.Sum(nil)), Signer: signer}, nil
}

// openLocked opens the program for reading and lets nobody write it while it is open.
func openLocked(path string) (*os.File, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(p, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(h), path), nil
}

var (
	wintrust       = windows.NewLazySystemDLL("wintrust.dll")
	providerData   = wintrust.NewProc("WTHelperProvDataFromStateData")
	providerSigner = wintrust.NewProc("WTHelperGetProvSignerFromChain")
	providerCert   = wintrust.NewProc("WTHelperGetProvCertFromChain")
)

// providerCertHeader is the prefix of CRYPT_PROVIDER_CERT in wintrust.h.
type providerCertHeader struct {
	size uint32
	cert *windows.CertContext
}

// authenticodeSigner verifies the file's signature offline (no revocation, no network) and returns the hex SHA-256 thumbprint of the leaf
// certificate of the primary signer. An unsigned or invalid file gives "" and no error.
func authenticodeSigner(f *os.File) (string, error) {
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	path, err := windows.UTF16PtrFromString(f.Name())
	if err != nil {
		return "", err
	}
	file := windows.WinTrustFileInfo{FilePath: path, File: windows.Handle(f.Fd())}
	file.Size = uint32(unsafe.Sizeof(file))
	data := windows.WinTrustData{
		UIChoice:                        windows.WTD_UI_NONE,
		RevocationChecks:                windows.WTD_REVOKE_NONE,
		UnionChoice:                     windows.WTD_CHOICE_FILE,
		FileOrCatalogOrBlobOrSgnrOrCert: unsafe.Pointer(&file), //nolint:gosec // G103: Win32 WinVerifyTrust union field needs unsafe.Pointer
		StateAction:                     windows.WTD_STATEACTION_VERIFY,
		ProvFlags:                       windows.WTD_CACHE_ONLY_URL_RETRIEVAL | windows.WTD_REVOCATION_CHECK_NONE,
	}
	data.Size = uint32(unsafe.Sizeof(data))
	action := windows.WINTRUST_ACTION_GENERIC_VERIFY_V2
	defer func() {
		data.StateAction = windows.WTD_STATEACTION_CLOSE
		_ = windows.WinVerifyTrustEx(windows.InvalidHWND, &action, &data)
	}()
	if err := windows.WinVerifyTrustEx(windows.InvalidHWND, &action, &data); err != nil {
		if _, ok := err.(windows.Errno); ok {
			return "", nil // not signed, or the signature does not verify
		}
		return "", err
	}
	state, _, _ := providerData.Call(uintptr(data.StateData))
	if state == 0 {
		return "", fmt.Errorf("WinVerifyTrust returned no provider data")
	}
	signer, _, _ := providerSigner.Call(state, 0, 0, 0)
	if signer == 0 {
		return "", fmt.Errorf("WinVerifyTrust returned no primary signer")
	}
	leaf, _, _ := providerCert.Call(signer, 0)
	if leaf == 0 {
		return "", fmt.Errorf("WinVerifyTrust returned no leaf certificate")
	}
	header := *(**providerCertHeader)(unsafe.Pointer(&leaf)) //nolint:gosec // G103: reads the Win32 certificate provider structure, which needs unsafe
	if header.cert == nil || header.cert.EncodedCert == nil || header.cert.Length == 0 {
		return "", fmt.Errorf("invalid leaf certificate context")
	}
	der := unsafe.Slice(header.cert.EncodedCert, header.cert.Length) //nolint:gosec // G103: reads the Win32 certificate provider structure, which needs unsafe
	if _, err := x509.ParseCertificate(der); err != nil {
		return "", err
	}
	sum := sha256.Sum256(der)
	return hex.EncodeToString(sum[:]), nil
}
