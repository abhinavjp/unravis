package blackbox

import (
	"errors"
	"os"
	"path/filepath"
)

// SQLSettingsFallbackFile is the marker the SQL service leaves in <folder>\sql while it runs on the last settings that worked
// (BL-1104). It is the one folder the service account may write, so the marker is visible to whoever can read the SQL status there.
// Only its presence counts: nothing is ever read out of it.
const SQLSettingsFallbackFile = "settings-fallback"

// PublishSQLSettingsFallback writes the marker when fellBack is true and removes it otherwise.
func PublishSQLSettingsFallback(folder string, fellBack bool) error {
	path := filepath.Join(SQLDataDir(folder), SQLSettingsFallbackFile)
	if !fellBack {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	return writeFileAtomic(path, []byte("lkg\n"), 0o644)
}

// SQLSettingsFellBack says whether the marker is there. A link or anything but a plain file does not count.
func SQLSettingsFellBack(folder string) bool {
	fi, err := os.Lstat(filepath.Join(SQLDataDir(folder), SQLSettingsFallbackFile))
	return err == nil && fi.Mode().IsRegular()
}
