package blackbox

import (
	"errors"
	"os"
)

// LoadConfigForRead reads the settings for a read-only caller that runs as the signed-in person. The program folder is
// administrator-only (BL-166), so the primary file may be unreadable for them; the recorder keeps a world-readable copy at
// TrustedPublicConfigPath() (same content, no secret; only when its folder is administrator-only). Only a permission-denied or not-exist failure of the primary falls back to
// the copy; a corrupt primary does not (it is the real answer). If both fail, the ORIGINAL error is returned. It never writes.
func LoadConfigForRead(path string) (Config, error) {
	cfg, err := LoadConfig(path)
	if err == nil {
		return cfg, nil
	}
	if !errors.Is(err, os.ErrPermission) && !errors.Is(err, os.ErrNotExist) {
		return cfg, err
	}
	p := TrustedPublicConfigPath()
	if p == "" || p == path {
		return cfg, err
	}
	if c, cerr := LoadConfig(p); cerr == nil {
		return c, nil
	}
	return cfg, err
}
