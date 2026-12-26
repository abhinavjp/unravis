package blackbox

import (
	"errors"
	"path/filepath"

	"api-audit-explorer/internal/blackbox/capture"
)

// The results of the on-demand captures (BL-823, BL-824) live beside the settings copy in the public folder, %ProgramData%\Unravis
// Blackbox: only administrators and the system write there and every account reads, so a capture started from an administrator
// console can be read by the Unravis app and the CLI without elevation. A result is written the way the copy is (owned by the
// administrators) and a reader believes it only when the same trust check passes.

// CaptureStore is the store for reading results. It never creates or changes the folder.
func CaptureStore() capture.Store {
	return capture.Store{
		Dir:   PublicConfigDir(),
		Write: func(path string, data []byte) error { return writePublicCopyFn(path, data) },
		Trust: func(path string) error {
			if PublicConfigTrustCheck == nil {
				return errors.New("no trust check")
			}
			return PublicConfigTrustCheck(path)
		},
	}
}

// PrepareCaptureStore makes and locks the folder, then returns the store for writing. It needs administrator rights.
func PrepareCaptureStore(env interface {
	SecureDir(dir string, usersRead bool) error
}) (capture.Store, error) {
	if _, err := ensurePublicDir(env); err != nil {
		return capture.Store{}, err
	}
	return CaptureStore(), nil
}

// capturePrivateName is the folder of a running capture, inside the public folder.
const capturePrivateName = "capture-private"

// PrepareCapturePrivateDir makes and locks the folder a running capture works in: only administrators and the system may open it, since
// Defender's recording names files. Its place comes from Windows (captureProgramData), not from an environment variable, and its parent
// is locked first, so nobody else can put a folder or a link in its place. It needs administrator rights.
func PrepareCapturePrivateDir(env interface {
	SecureDir(dir string, usersRead bool) error
}) (string, error) {
	pd, err := captureProgramData()
	if err != nil {
		return "", err
	}
	parent, err := ensureSecureDir(env, filepath.Join(pd, "Unravis Blackbox"), true)
	if err != nil {
		return "", err
	}
	return ensureSecureDir(env, filepath.Join(parent, capturePrivateName), false)
}
