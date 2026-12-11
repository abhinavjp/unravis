package blackbox

import (
	"bytes"
	"os"
)

// LastKnownGoodSuffix is appended to the settings path for the last settings
// file that loaded cleanly.
const LastKnownGoodSuffix = ".lkg"

// LoadConfigWithFallback loads the settings file at path. If loading or
// validation fails, it keeps that error as loadErr and tries path+".lkg" then
// path+".bak" in order. It never writes or deletes any file.
func LoadConfigWithFallback(path string) (cfg Config, fellBackTo string, loadErr error, err error) {
	cfg, loadErr = LoadConfig(path)
	if loadErr == nil {
		return cfg, "", nil, nil
	}
	for _, cand := range []struct {
		kind   string
		suffix string
	}{
		{kind: "lkg", suffix: LastKnownGoodSuffix},
		{kind: "bak", suffix: ".bak"},
	} {
		if c, cerr := LoadConfig(path + cand.suffix); cerr == nil {
			return c, cand.kind, loadErr, nil
		}
	}
	return Config{}, "", loadErr, loadErr
}

// WriteLastKnownGood writes cfg atomically to path+LastKnownGoodSuffix with
// mode 0o644, skipping the write when the existing file already has identical
// bytes.
func WriteLastKnownGood(path string, cfg Config) error {
	data, err := cfg.Marshal()
	if err != nil {
		return err
	}
	lkgPath := path + LastKnownGoodSuffix
	if existing, err := os.ReadFile(lkgPath); err == nil && bytes.Equal(existing, data) { //nolint:gosec // our own settings copy beside the settings file
		return nil
	}
	return writeFileAtomic(lkgPath, data, 0o644)
}

// SettingsFallbackDetail returns the fixed event detail sentence for the given
// fallback kind ("lkg" or "bak").
func SettingsFallbackDetail(kind string) string {
	switch kind {
	case "lkg":
		return "The settings file could not be read, so the recorder started with the last settings that worked. Fix or restore blackbox.json, then restart the recorder."
	case "bak":
		return "The settings file could not be read, so the recorder started with the copy from before the last change (blackbox.json.bak). Fix or restore blackbox.json, then restart the recorder."
	default:
		return ""
	}
}
