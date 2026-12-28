package blackbox

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"api-audit-explorer/internal/update"
)

// Refresh of Unravis Lite beside the Blackbox (BL-617, docs/auto-updater/SPEC.md D11).
//
// Lite is only refreshed where a person already put it: unravis-lite.exe in the recorder's own program folder. The running recorder
// brings it to its own version, from the signed release's "lite" package, so the two stay in step. It runs on every check, so a Lite
// that is open (Windows keeps the file locked) is tried again later. Nothing here touches the recorder or its update status.

const (
	liteProgramName = "unravis-lite.exe"
	liteStateName   = "lite.json"
	liteTempPattern = ".lite-*.tmp"
	liteZipPrefix   = "unravis-lite-v"
)

// liteState is what was last put beside the recorder, so a Lite that is already current is not downloaded again.
type liteState struct {
	Version string `json:"version"`
	Package string `json:"package"` // SHA-256 of the signed zip
	Program string `json:"program"` // SHA-256 of the program that came out of it
}

// liteRefresher keeps progDir\unravis-lite.exe in step with the release m.
type liteRefresher struct {
	progDir, stateDir string
	download          func(ctx context.Context, m *update.Manifest) (zipPath string, err error)
	// replace moves the new program over the old one in one step; it fails while the old one is running.
	replace func(from, to string) error
}

// newLiteRefresher keeps the Lite in progDir in step, with dl (whose folder is the updater's own) fetching and checking the package.
func newLiteRefresher(progDir string, dl *update.Downloader) *liteRefresher {
	return &liteRefresher{progDir: progDir, stateDir: dl.Dir, replace: os.Rename, download: func(ctx context.Context, m *update.Manifest) (string, error) {
		got, err := dl.Download(ctx, m, update.AssetLite, nil)
		return got.Path, err
	}}
}

// run returns true when the file was replaced. An absent Lite, a release without one and an already current one are all (false, nil).
func (l *liteRefresher) run(ctx context.Context, m *update.Manifest) (bool, error) {
	target := filepath.Join(l.progDir, liteProgramName)
	if !regularFile(target) {
		return false, nil // no Lite here (or a link, which is left alone): nothing to do, and nothing is ever created
	}
	a, ok := m.Assets[update.AssetLite]
	if !ok {
		return false, nil
	}
	if !strings.HasPrefix(a.Name, liteZipPrefix) || !strings.HasSuffix(a.Name, ".zip") {
		return false, errors.New("the release names an odd Lite package")
	}
	old, err := fileSHA256Hex(target)
	if err != nil {
		return false, errors.New("the Lite program could not be read")
	}
	statePath := filepath.Join(l.stateDir, liteStateName)
	var st liteState
	if b, err := os.ReadFile(statePath); err == nil && len(b) <= 1024 && json.Unmarshal(b, &st) == nil && //nolint:gosec // the state file sits in our own update folder
		st == (liteState{Version: m.Version, Package: a.SHA256, Program: old}) {
		return false, nil
	}
	l.cleanTemps()
	zipPath, err := l.download(ctx, m) // checked against the signed size and hash
	if err != nil {
		return false, err
	}
	tmp, got, err := extractLite(zipPath, l.progDir)
	if err != nil {
		_ = os.Remove(zipPath)
		return false, err
	}
	defer func() { _ = os.Remove(tmp) }()
	replaced := false
	if got != old {
		if !regularFile(target) {
			return false, nil // removed while the package was fetched: it stays removed
		}
		if err := l.replace(tmp, target); err != nil {
			return false, errors.New("the Lite program is in use or cannot be replaced; it is tried again at the next check")
		}
		replaced = true
	}
	b, _ := json.Marshal(liteState{Version: m.Version, Package: a.SHA256, Program: got})
	if err := writeFileAtomic(statePath, b, 0o600); err != nil {
		return replaced, errors.New("could not note which Lite is installed")
	}
	_ = os.Remove(zipPath)
	return replaced, nil
}

func (l *liteRefresher) cleanTemps() {
	left, _ := filepath.Glob(filepath.Join(l.progDir, liteTempPattern))
	for _, p := range left {
		_ = os.Remove(p)
	}
}

func regularFile(path string) bool {
	fi, err := os.Lstat(path) //nolint:gosec // a fixed name beside our own program
	return err == nil && fi.Mode().IsRegular()
}

// extractLite writes the one Lite program of the verified zip to a new file in dir and returns its path and SHA-256.
func extractLite(zipPath, dir string) (string, string, error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return "", "", errors.New("the Lite package cannot be opened")
	}
	defer func() { _ = zr.Close() }()
	found, ok := oneInZip(&zr.Reader, liteProgramName)
	if !ok {
		return "", "", errors.New("the Lite package does not hold exactly one program")
	}
	rc, err := found.Open()
	if err != nil {
		return "", "", errors.New("the program in the Lite package cannot be read")
	}
	defer func() { _ = rc.Close() }()
	out, err := os.CreateTemp(dir, liteTempPattern)
	if err != nil {
		return "", "", errors.New("could not write the new Lite program")
	}
	n, cerr := io.Copy(out, io.LimitReader(rc, maxProgramSize+1))
	if err := out.Close(); cerr == nil {
		cerr = err
	}
	var sum string
	if cerr == nil && n <= maxProgramSize {
		cerr = os.Chmod(out.Name(), 0o755) //nolint:gosec // a program file must be runnable
		if cerr == nil {
			sum, cerr = fileSHA256Hex(out.Name())
		}
	}
	if cerr != nil || sum == "" {
		_ = os.Remove(out.Name())
		return "", "", errors.New("could not write the new Lite program")
	}
	return out.Name(), sum, nil
}

// oneInZip returns the single entry called name (any letter case) with a plausible size; none or two is a refusal.
func oneInZip(zr *zip.Reader, name string) (*zip.File, bool) {
	var found *zip.File
	for _, f := range zr.File {
		if strings.EqualFold(f.Name, name) {
			if found != nil {
				return nil, false
			}
			found = f
		}
	}
	if found == nil || found.UncompressedSize64 == 0 || found.UncompressedSize64 > maxProgramSize {
		return nil, false
	}
	return found, true
}
