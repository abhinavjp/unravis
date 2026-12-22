//go:build windows

package authenticode

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

// An unsigned file has no signer and no error, and its hash is the file's.
func TestOPSR4BI1aUnsignedFileHasNoSigner(t *testing.T) {
	path := filepath.Join(t.TempDir(), "plain.exe")
	data := []byte("MZ not a real program")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	sum, signer, err := Inspect(path)
	if err != nil {
		t.Fatal(err)
	}
	want := sha256.Sum256(data)
	if sum != hex.EncodeToString(want[:]) || signer != "" {
		t.Fatalf("sum %s signer %q, want the file's hash and no signer", sum, signer)
	}
}

// signedPrograms are programs with an embedded Authenticode signature that a Windows PC or CI runner usually has.
func signedPrograms() []string {
	var out []string
	for _, env := range []string{"ProgramFiles", "ProgramFiles(x86)"} {
		if dir := os.Getenv(env); dir != "" {
			out = append(out,
				filepath.Join(dir, "PowerShell", "7", "pwsh.exe"),
				filepath.Join(dir, "Git", "cmd", "git.exe"),
				filepath.Join(dir, "Microsoft", "Edge", "Application", "msedge.exe"),
			)
		}
	}
	return out
}

// OPS-R4B-I1a (T1): a signed program with one byte changed has no signer: the record and the keeper never take a changed file for the
// signed one.
func TestOPSR4BI1aOneFlippedByteLosesTheSigner(t *testing.T) {
	for _, src := range signedPrograms() {
		data, err := os.ReadFile(src) //nolint:gosec // G304: a fixed list of installed programs
		if err != nil {
			continue
		}
		copyPath := filepath.Join(t.TempDir(), filepath.Base(src))
		if err := os.WriteFile(copyPath, data, 0o600); err != nil {
			t.Fatal(err)
		}
		_, original, err := Inspect(src)
		if err != nil || original == "" {
			continue // not signed with an embedded signature on this PC (a catalog-signed program reads as unsigned)
		}
		_, signer, err := Inspect(copyPath)
		if err != nil {
			t.Fatalf("the unchanged copy of %s: %v", src, err)
		}
		if signer != original {
			t.Fatalf("the unchanged copy of %s has signer %q, the program %q", src, signer, original)
		}
		t.Logf("signed copy of %s: signer %s", src, signer)
		// These programs are megabytes of code with the signature appended at the end (the certificate table is a few KB), so a byte a
		// third of the way in is inside the hashed sections.
		data[len(data)/3] ^= 0xFF
		if err := os.WriteFile(copyPath, data, 0o600); err != nil {
			t.Fatal(err)
		}
		_, changed, err := Inspect(copyPath)
		if err != nil {
			t.Fatal(err)
		}
		if changed != "" {
			t.Fatalf("a changed copy of %s still has signer %s", src, changed)
		}
		return
	}
	if os.Getenv("CI") != "" {
		t.Fatalf("no program with an embedded signature found among %v on the CI runner", signedPrograms())
	}
	t.Skipf("no program with an embedded signature found among %v", signedPrograms())
}
