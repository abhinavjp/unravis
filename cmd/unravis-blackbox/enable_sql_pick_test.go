package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"api-audit-explorer/internal/blackbox"
)

type pickTestEnv struct {
	blackbox.Env
	dir string
	err error
}

func (e pickTestEnv) ProgramDir() (string, error) { return e.dir, e.err }
func (e pickTestEnv) IsAdmin() bool               { return true }

// SEC-15: enable-sql runs elevated from the app, so it must never read
// blackbox.json from the executable's folder; it resolves ConfigPath to the
// installed copy (progDir) only, or empty when progDir cannot be read.
func TestEnableSQLNeverReadsConfigFromExeDir(t *testing.T) {
	exeDir := t.TempDir()
	// Plant an invalid JSON sentinel in exeDir so any fallback read fails as
	// invalid-config rather than not-installed.
	if err := os.WriteFile(filepath.Join(exeDir, defaultConfigName), []byte(`{invalid-exe-copy`), 0o600); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		env  pickTestEnv
	}{
		{name: "progdir-missing-config", env: pickTestEnv{dir: t.TempDir()}},
		{name: "progdir-error-resolves-empty", env: pickTestEnv{err: errors.New("no program dir")}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			d := deps{
				mgr:    &blackbox.Manager{Env: tc.env},
				exeDir: func() string { return exeDir },
			}
			code := run([]string{"enable-sql", "--json"}, &stdout, &stderr, d)
			if code != exitFail {
				t.Fatalf("code=%d, want %d; stdout=%s stderr=%s", code, exitFail, stdout.String(), stderr.String())
			}
			var got struct {
				OK     bool   `json:"ok"`
				Reason string `json:"reason"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
				t.Fatalf("invalid json %q: %v", stdout.String(), err)
			}
			if got.OK || got.Reason != "not-installed" {
				t.Fatalf("got %+v, want ok=false reason=not-installed (must not read exeDir copy)", got)
			}
		})
	}
}
