package blackbox

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// BL-1105: portable test of checkNoReparseChain with a fake probe covering
// clean chains, reparse ancestors, dangling reparse ancestors, reparse targets,
// non-directory ancestors, missing targets, and relative paths.
func TestCheckNoReparseChainBL1105(t *testing.T) {
	dir := t.TempDir()
	parent := filepath.Join(dir, "a", "b")
	target := filepath.Join(parent, "settings.json")

	type node struct {
		reparse bool
		isDir   bool
		err     error
	}

	makeProbe := func(overrides map[string]node) func(string) (bool, bool, error) {
		return func(p string) (bool, bool, error) {
			if n, ok := overrides[filepath.Clean(p)]; ok {
				return n.reparse, n.isDir, n.err
			}
			if filepath.Clean(p) == filepath.Clean(target) {
				return false, false, nil
			}
			return false, true, nil
		}
	}

	t.Run("clean chain", func(t *testing.T) {
		if err := checkNoReparseChain(target, makeProbe(nil)); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("reparse ancestor refused", func(t *testing.T) {
		err := checkNoReparseChain(target, makeProbe(map[string]node{
			filepath.Clean(filepath.Join(dir, "a")): {reparse: true, isDir: true},
		}))
		if !errors.Is(err, errReparseInChain) {
			t.Fatalf("got %v, want errReparseInChain", err)
		}
	})

	t.Run("dangling reparse ancestor refused before missing child", func(t *testing.T) {
		err := checkNoReparseChain(target, makeProbe(map[string]node{
			filepath.Clean(filepath.Join(dir, "a")): {reparse: true, isDir: true},
			filepath.Clean(parent):                  {err: os.ErrNotExist},
			filepath.Clean(target):                  {err: os.ErrNotExist},
		}))
		if !errors.Is(err, errReparseInChain) {
			t.Fatalf("got %v, want errReparseInChain", err)
		}
	})

	t.Run("reparse target refused", func(t *testing.T) {
		err := checkNoReparseChain(target, makeProbe(map[string]node{
			filepath.Clean(target): {reparse: true, isDir: false},
		}))
		if !errors.Is(err, errReparseTarget) {
			t.Fatalf("got %v, want errReparseTarget", err)
		}
	})

	t.Run("non-directory ancestor refused", func(t *testing.T) {
		err := checkNoReparseChain(target, makeProbe(map[string]node{
			filepath.Clean(parent): {reparse: false, isDir: false},
		}))
		if !errors.Is(err, errAncestorNotDir) {
			t.Fatalf("got %v, want errAncestorNotDir", err)
		}
	})

	t.Run("missing target propagated", func(t *testing.T) {
		err := checkNoReparseChain(target, makeProbe(map[string]node{
			filepath.Clean(target): {err: os.ErrNotExist},
		}))
		if !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("got %v, want os.ErrNotExist", err)
		}
	})

	t.Run("relative path refused", func(t *testing.T) {
		if err := checkNoReparseChain("relative/settings.json", makeProbe(nil)); err == nil {
			t.Fatal("expected error for relative path")
		}
	})
}

// BL-1105: readSQLInstallRecord refuses UNC folder paths and clears UNC config
// paths, and SQLInstallRecordReadable agrees with readSQLInstallRecord.
func TestReadSQLInstallRecordRejectsUNCBL1105(t *testing.T) {
	localDir := t.TempDir()
	localCfg := filepath.Join(localDir, "blackbox.json")

	cases := []struct {
		name         string
		body         string
		wantErr      bool
		wantReadable bool
		wantConfig   string
	}{
		{
			name:         "valid local record",
			body:         `{"folder":` + quoteJSON(localDir) + `,"config":` + quoteJSON(localCfg) + `}`,
			wantErr:      false,
			wantReadable: true,
			wantConfig:   localCfg,
		},
		{
			name:         "UNC backslash folder refused",
			body:         `{"folder":"\\\\server\\share\\rec","config":` + quoteJSON(localCfg) + `}`,
			wantErr:      true,
			wantReadable: false,
		},
		{
			name:         "UNC slash folder refused",
			body:         `{"folder":"//server/share/rec","config":` + quoteJSON(localCfg) + `}`,
			wantErr:      true,
			wantReadable: false,
		},
		{
			name:         "UNC backslash config cleared",
			body:         `{"folder":` + quoteJSON(localDir) + `,"config":"\\\\server\\share\\blackbox.json"}`,
			wantErr:      false,
			wantReadable: true,
			wantConfig:   "",
		},
		{
			name:         "UNC slash config cleared",
			body:         `{"folder":` + quoteJSON(localDir) + `,"config":"//server/share/blackbox.json"}`,
			wantErr:      false,
			wantReadable: true,
			wantConfig:   "",
		},
		{
			name:         "config without folder refused",
			body:         `{"config":` + quoteJSON(localCfg) + `}`,
			wantErr:      true,
			wantReadable: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			progDir := t.TempDir()
			marker := sqlInstallMarkerPath(progDir)
			if err := os.WriteFile(marker, []byte(tc.body), 0o600); err != nil {
				t.Fatal(err)
			}
			rec, err := readSQLInstallRecord(marker)
			if (err != nil) != tc.wantErr {
				t.Fatalf("readSQLInstallRecord err = %v, wantErr %v", err, tc.wantErr)
			}
			if got := SQLInstallRecordReadable(progDir); got != tc.wantReadable {
				t.Fatalf("SQLInstallRecordReadable = %v, want %v", got, tc.wantReadable)
			}
			if !tc.wantErr && rec.Config != tc.wantConfig {
				t.Fatalf("rec.Config = %q, want %q", rec.Config, tc.wantConfig)
			}
		})
	}
}

func quoteJSON(s string) string {
	b := make([]byte, 0, len(s)+2)
	b = append(b, '"')
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' || s[i] == '"' {
			b = append(b, '\\')
		}
		b = append(b, s[i])
	}
	b = append(b, '"')
	return string(b)
}
