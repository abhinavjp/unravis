package trustspike

import (
	"crypto/sha256"
	"crypto/x509"
	"debug/pe"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"unsafe"

	"api-audit-explorer/tools/ops-spike/spiketest"
	"golang.org/x/sys/windows"
)

const (
	trustNoSignature = 0x800B0100
	trustBadDigest   = 0x80096010
)

var wintrust = windows.NewLazySystemDLL("wintrust.dll")
var providerData = wintrust.NewProc("WTHelperProvDataFromStateData")
var providerSigner = wintrust.NewProc("WTHelperGetProvSignerFromChain")
var providerCert = wintrust.NewProc("WTHelperGetProvCertFromChain")

// providerCertHeader is the prefix of CRYPT_PROVIDER_CERT in wintrust.h.
type providerCertHeader struct {
	size uint32
	cert *windows.CertContext
}

type signature struct {
	status     uint32
	subject    string
	thumbprint [sha256.Size]byte
}

func openLocked(path string) (*os.File, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	handle, err := windows.CreateFile(p, windows.GENERIC_READ, windows.FILE_SHARE_READ,
		nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(handle), path), nil
}

func verify(f *os.File) (signature, error) {
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return signature{}, err
	}
	path, err := windows.UTF16PtrFromString(f.Name())
	if err != nil {
		return signature{}, err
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
		if code, ok := err.(windows.Errno); ok {
			return signature{status: uint32(code)}, nil //nolint:gosec // G115: Win32 error codes are 32-bit values
		}
		return signature{}, err
	}
	// Get the leaf of the verified primary signer, not the timestamp signer.
	state, _, _ := providerData.Call(uintptr(data.StateData))
	if state == 0 {
		return signature{}, fmt.Errorf("WinVerifyTrust returned no provider data")
	}
	signer, _, _ := providerSigner.Call(state, 0, 0, 0)
	if signer == 0 {
		return signature{}, fmt.Errorf("WinVerifyTrust returned no primary signer")
	}
	leaf, _, _ := providerCert.Call(signer, 0)
	if leaf == 0 {
		return signature{}, fmt.Errorf("WinVerifyTrust returned no leaf certificate")
	}
	// Call returns a native pointer as a machine word. It remains owned by
	// WinVerifyTrust and valid until WTD_STATEACTION_CLOSE.
	header := *(**providerCertHeader)(unsafe.Pointer(&leaf)) //nolint:gosec // G103: reads the Win32 certificate provider structure, which needs unsafe
	if header.cert == nil || header.cert.EncodedCert == nil || header.cert.Length == 0 {
		return signature{}, fmt.Errorf("invalid leaf certificate context")
	}
	der := unsafe.Slice(header.cert.EncodedCert, header.cert.Length) //nolint:gosec // G103: reads the Win32 certificate provider structure, which needs unsafe
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return signature{}, err
	}
	return signature{subject: cert.Subject.String(), thumbprint: sha256.Sum256(der)}, nil
}

func (sig signature) allowed(pins [][sha256.Size]byte) bool {
	return sig.status == 0 && sig.subject != "" && slices.Contains(pins, sig.thumbprint)
}

func fileHash(f *os.File) (string, error) {
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	sum := sha256.New()
	if _, err := io.Copy(sum, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(sum.Sum(nil)), nil
}

type manifest struct {
	SHA256 string `json:"sha256"`
}

func matchesManifest(f *os.File, path string) (bool, error) {
	raw, err := os.ReadFile(path) //nolint:gosec // G304: test-only path under a temp directory
	if err != nil {
		return false, err
	}
	var m manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return false, err
	}
	got, err := fileHash(f)
	return got == m.SHA256, err
}

func TestOfflineAuthenticode(t *testing.T) {
	unsigned := spiketest.BuildHelper(t)
	t.Run("unsigned", func(t *testing.T) {
		f := locked(t, unsigned)
		if got := verifyTimed(t, f); got.status != trustNoSignature {
			t.Fatalf("unsigned status=0x%08x, want TRUST_E_NOSIGNATURE", got.status)
		}
	})

	t.Run("embedded", func(t *testing.T) {
		f, sig, offset := signedFixture(t)
		// The vendor certificate is a test fixture. Build an allow-list
		// from its baseline certificate and ensure a different pin fails.
		pins := [][sha256.Size]byte{sig.thumbprint}
		wrongPin := sig.thumbprint
		wrongPin[0] ^= 1
		if !sig.allowed(pins) || sig.allowed([][sha256.Size]byte{wrongPin}) {
			t.Fatal("allow-list did not distinguish the leaf pins")
		}
		t.Log("matching leaf pin accepted, mismatching leaf pin rejected")

		dir := t.TempDir()
		manifestPath := filepath.Join(dir, "install.json")
		sum, err := fileHash(f)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(manifest{SHA256: sum})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(manifestPath, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		checkManifest(t, f, manifestPath, true)
		t.Run("flipped-signed-byte", func(t *testing.T) {
			copied := filepath.Join(dir, "tampered.exe")
			flipCopy(t, f, copied, offset)
			tampered := locked(t, copied)
			if got := verifyTimed(t, tampered); got.status != trustBadDigest || got.allowed(pins) {
				t.Fatalf("flipped byte status=0x%08x, want TRUST_E_BAD_DIGEST and denial", got.status)
			}
			checkManifest(t, tampered, manifestPath, false)
		})
	})
}

func verifyTimed(t *testing.T, f *os.File) signature {
	t.Helper()
	start := time.Now()
	got, err := verify(f)
	elapsed := time.Since(start)
	t.Logf("%s status=0x%08x cache-only=%s subject=%q leafSHA256=%x",
		filepath.Base(f.Name()), got.status, elapsed, got.subject, got.thumbprint)
	if err != nil {
		t.Fatal(err)
	}
	if elapsed >= time.Second {
		t.Errorf("cache-only verification exceeded 1 second")
	}
	return got
}

func locked(t *testing.T, path string) *os.File {
	t.Helper()
	f, err := openLocked(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return f
}

func signedFixture(t *testing.T) (*os.File, signature, int64) {
	t.Helper()
	pf := os.Getenv("ProgramFiles")
	pfx86 := os.Getenv("ProgramFiles(x86)")
	for _, path := range []string{
		filepath.Join(pf, "Unravis", "unravis.exe"),
		filepath.Join(pf, "Unravis", "bin", "unravis.exe"),
		filepath.Join(pf, "Unravis Blackbox", "unravis.exe"),
		`D:\Projects\api-audit-explorer\dist\unravis.exe`,
		filepath.Join(pf, "PuTTY", "putty.exe"),
		filepath.Join(pf, "Google", "Chrome", "Application", "chrome.exe"),
		filepath.Join(pfx86, "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(pfx86, "AnyDesk", "AnyDesk.exe"),
	} {
		if !filepath.IsAbs(path) {
			continue
		}
		f, err := openLocked(path)
		if err != nil {
			continue
		}
		offset, embedded := embeddedTextOffset(f)
		if embedded {
			got := verifyTimed(t, f)
			if got.status == 0 {
				t.Cleanup(func() { _ = f.Close() })
				t.Logf("embedded fixture %s", path)
				return f, got, offset
			}
		}
		_ = f.Close()
	}
	t.Skip("no local Authenticode-embedded executable verified with cache-only chain retrieval")
	return nil, signature{}, 0
}

// The security directory must point to an on-disk certificate table. Flip
// a byte in .text, which is part of the Authenticode digest.
func embeddedTextOffset(f *os.File) (int64, bool) {
	image, err := pe.NewFile(f)
	if err != nil {
		return 0, false
	}
	defer func() { _ = image.Close() }()
	var security pe.DataDirectory
	switch hdr := image.OptionalHeader.(type) {
	case *pe.OptionalHeader32:
		security = hdr.DataDirectory[pe.IMAGE_DIRECTORY_ENTRY_SECURITY]
	case *pe.OptionalHeader64:
		security = hdr.DataDirectory[pe.IMAGE_DIRECTORY_ENTRY_SECURITY]
	}
	text := image.Section(".text")
	if security.VirtualAddress == 0 || security.Size < 8 || text == nil || text.Size == 0 {
		return 0, false
	}
	return int64(text.Offset) + int64(text.Size)/2, true
}

func flipCopy(t *testing.T, src *os.File, path string, offset int64) {
	t.Helper()
	dst, err := os.Create(path) //nolint:gosec // G304: test-only path under a temp directory
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = dst.Close() }()
	if _, err := src.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(dst, src); err != nil {
		t.Fatal(err)
	}
	var b [1]byte
	if _, err := src.ReadAt(b[:], offset); err != nil {
		t.Fatal(err)
	}
	b[0] ^= 1
	if _, err := dst.WriteAt(b[:], offset); err != nil {
		t.Fatal(err)
	}
	if err := dst.Close(); err != nil {
		t.Fatal(err)
	}
	t.Logf("flipped one bit at .text file offset %d", offset)
}

func checkManifest(t *testing.T, f *os.File, path string, want bool) {
	t.Helper()
	start := time.Now()
	match, err := matchesManifest(f, path)
	t.Logf("manifest hash match=%t elapsed=%s", match, time.Since(start))
	if err != nil || match != want {
		t.Fatalf("manifest check on %s: match=%t err=%v, want %t", strings.ToLower(filepath.Base(f.Name())), match, err, want)
	}
}
