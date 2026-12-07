//go:build windows

package setup

import (
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The installer's side of the AI reader record: it hashes the installed program and reads the thumbprint of the leaf certificate that
// signed it, with the same steps the key keeper takes before it answers (internal/keeper/opscaller_windows.go: Inspect, openLocked,
// authenticodeSigner), so the two always agree on what a file is. The keeper's copy is unexported; keep the two in step, or move both to
// one shared package. UNVERIFIED on a really signed build: see docs/ops/OPS-READER-SPEC.md section 6a.

// inspectImage opens the file for reading with writers locked out, hashes it and reads its Authenticode signer from the same handle.
func inspectImage(path string) (Image, error) {
	f, err := openLocked(path)
	if err != nil {
		return Image{}, err
	}
	defer func() { _ = f.Close() }()
	sum := sha256.New()
	if _, err := io.Copy(sum, f); err != nil {
		return Image{}, err
	}
	signer, err := authenticodeSigner(f)
	if err != nil {
		return Image{}, err
	}
	return Image{SHA256: hex.EncodeToString(sum.Sum(nil)), Signer: signer}, nil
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
