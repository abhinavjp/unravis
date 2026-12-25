package blackbox

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func writeCfgFile(t *testing.T, path, folder string) {
	t.Helper()
	c := Default()
	c.Name = "LocalPC"
	c.Folder = folder
	c.LogPaths = []string{t.TempDir()} // the default log folder is a Windows path, which is not a full path on Linux
	if err := SaveConfig(path, c, false); err != nil {
		t.Fatal(err)
	}
}

func pointPublicDir(t *testing.T, dir string) {
	t.Helper()
	old := PublicConfigDir
	PublicConfigDir = func() string { return dir }
	t.Cleanup(func() { PublicConfigDir = old })
	trustPublicFolderForTest(t)
}

func TestLoadConfigForRead(t *testing.T) {
	base := t.TempDir()
	pub := filepath.Join(base, "pub")
	if err := os.MkdirAll(pub, 0o750); err != nil {
		t.Fatal(err)
	}
	pointPublicDir(t, pub)
	copyFolder := filepath.Join(base, "rec-copy")
	writeCfgFile(t, filepath.Join(pub, PublicConfigName), copyFolder)

	t.Run("missing primary falls back to the copy", func(t *testing.T) {
		cfg, err := LoadConfigForRead(filepath.Join(base, "none.json"))
		if err != nil || cfg.Folder != copyFolder {
			t.Fatalf("%v %q", err, cfg.Folder)
		}
	})
	t.Run("unreadable primary (a directory is not a permission error, so use a denied read) falls back", func(t *testing.T) {
		if os.Geteuid() == 0 || os.PathSeparator == '\\' {
			t.Skip("cannot make a file unreadable here")
		}
		p := filepath.Join(base, "locked.json")
		writeCfgFile(t, p, filepath.Join(base, "primary"))
		if err := os.Chmod(p, 0); err != nil { // winok: the test skips on Windows above (os.PathSeparator check), so this chmod never runs there
			t.Fatal(err)
		}
		cfg, err := LoadConfigForRead(p)
		if err != nil || cfg.Folder != copyFolder {
			t.Fatalf("%v %q", err, cfg.Folder)
		}
	})
	t.Run("readable primary wins", func(t *testing.T) {
		p := filepath.Join(base, "ok.json")
		want := filepath.Join(base, "primary")
		writeCfgFile(t, p, want)
		cfg, err := LoadConfigForRead(p)
		if err != nil || cfg.Folder != want {
			t.Fatalf("%v %q", err, cfg.Folder)
		}
	})
	t.Run("both bad returns the original error", func(t *testing.T) {
		pointPublicDir(t, filepath.Join(base, "empty"))
		_, err := LoadConfigForRead(filepath.Join(base, "none.json"))
		if !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("%v", err)
		}
		if _, ok := err.(*os.PathError); !ok || err.(*os.PathError).Path != filepath.Join(base, "none.json") {
			t.Fatalf("not the original error: %v", err)
		}
	})
	t.Run("corrupt primary does not fall back", func(t *testing.T) {
		p := filepath.Join(base, "bad.json")
		if err := os.WriteFile(p, []byte("{not json"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadConfigForRead(p); err == nil {
			t.Fatal("corrupt primary must fail")
		}
	})
}
