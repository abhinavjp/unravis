//go:build windows

package setup

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// The real hash and signature read, on files that are on this PC. No registry is touched. A signed program is looked for among a few
// well-known embedded-signature files and the test is skipped when none is there (a catalog-signed Windows file reads as unsigned
// here, as it does for the key keeper, which uses the same steps).

func TestInspectImageUnsignedFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "unravis.exe")
	writeFile(t, p, "MZ not a signed program")
	img, err := inspectImage(p)
	if err != nil {
		t.Fatal(err)
	}
	want, _ := hashFile(p)
	if img.SHA256 != want || img.Signer != "" {
		t.Fatalf("%+v, want hash %s and no signer", img, want)
	}
}

func TestInspectImageSignedFile(t *testing.T) {
	var signedFile string
	var img Image
	for _, base := range []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles")} {
		for _, rel := range []string{`Microsoft\Edge\Application\msedge.exe`, `Git\cmd\git.exe`, `nodejs\node.exe`} {
			p := filepath.Join(base, rel)
			if base == "" {
				continue
			}
			if got, err := inspectImage(p); err == nil && got.Signer != "" {
				signedFile, img = p, got
			}
			if signedFile != "" {
				break
			}
		}
		if signedFile != "" {
			break
		}
	}
	if signedFile == "" {
		t.Skip("no program with an embedded signature found on this PC")
	}
	if !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(img.Signer) || !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(img.SHA256) {
		t.Fatalf("%s: %+v is not lower-case hex", signedFile, img)
	}
	if want, _ := hashFile(signedFile); img.SHA256 != want {
		t.Fatalf("hash %s, want %s", img.SHA256, want)
	}
	t.Logf("read %s: signer %s", signedFile, img.Signer)
}

func TestInspectImageMissingFile(t *testing.T) {
	if _, err := inspectImage(filepath.Join(t.TempDir(), "none.exe")); err == nil {
		t.Fatal("a missing program was read")
	}
}
