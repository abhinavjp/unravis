package main

import (
	"encoding/json"
	"strings"
	"testing"

	"api-audit-explorer/internal/blackbox"
)

// warnCLIEnv is the CLI test's SQL environment plus the settings inspection the
// real Windows environment has: it returns the owner's incident (an extra
// administrator, and an extra non-administrator, on the program folder) as
// warnings, and holds a password, a token and a role name that must never
// reach any output.
type warnCLIEnv struct {
	*fakeSQLDirEnv
	warnings []blackbox.SetupWarning
	err      error

	secretPassword string
	secretToken    string
	secretRole     string
}

func (e *warnCLIEnv) VerifySQLSettings(string) ([]blackbox.SetupWarning, error) {
	return e.warnings, e.err
}

func cliBtlsupportWarnings() []blackbox.SetupWarning {
	folder := `C:\Program Files\Unravis Blackbox`
	return []blackbox.SetupWarning{
		{Code: "sql-settings-access", Kind: "administrator", Path: folder, Account: `BG-SRV-UK-01\btlsupport1`,
			Text: `BG-SRV-UK-01\btlsupport1 is an administrator and can change this; any program that account starts without elevation can too. Nothing was changed.`},
		{Code: "sql-settings-access", Kind: "warning", Path: folder, Account: `BUILTIN\Users`,
			Text: `BUILTIN\Users can replace the program that the recorder runs as SYSTEM. Nothing was changed.`},
		{Code: "permissions-left-as-is", Kind: "notice", Path: folder, Account: `BG-SRV-UK-01\btlsupport1`,
			Text: `Existing permissions for BG-SRV-UK-01\btlsupport1 were left as they were. (` + folder + `)`},
	}
}

var cliForbiddenWords = []string{"icacls", "remove", "revoke", "delete", "reset", "/grant", "/deny"}

func newWarnCLIRig(t *testing.T) (*sqlRig, *warnCLIEnv) {
	t.Helper()
	g := newSQLRig(t)
	env := &warnCLIEnv{
		fakeSQLDirEnv:  g.env,
		warnings:       cliBtlsupportWarnings(),
		secretPassword: "Sentinel-Pw-7f3a91",
		secretToken:    "Sentinel-Token-c04d22",
		secretRole:     "Sentinel_Role_Admin",
	}
	g.d.sqlMgr = &blackbox.SQLManager{Svc: g.svc, Env: env}
	return g, env
}

// requireCleanOutput fails when text carries a secret fixture, a role name, or
// advice to strip a permission. The printed grant script is taken out first: it
// is the owner-run SQL the product has always printed, and its comments name
// SQL rights, not Windows permissions.
func requireCleanOutput(t *testing.T, what, text string, env *warnCLIEnv) {
	t.Helper()
	text = strings.ReplaceAll(text, grantScript, "")
	// A path (a temp folder name can hold any word) is not advice; take each warning's path out before the scan.
	for _, w := range env.warnings {
		if w.Path != "" {
			text = strings.ReplaceAll(text, w.Path, "")
		}
	}
	lower := strings.ToLower(text)
	banned := append([]string{
		env.secretPassword, env.secretToken, env.secretRole,
		"password", "token", "sysadmin", "db_owner", "securityadmin", "serveradmin", "clusteradmin",
	}, cliForbiddenWords...)
	for _, word := range banned {
		if strings.Contains(lower, strings.ToLower(word)) {
			t.Fatalf("%s contains %q:\n%s", what, word, text)
		}
	}
}

func TestInstallSQLTextOutputListsEachWarning(t *testing.T) {
	g, env := newWarnCLIRig(t)
	code, out, errs := g.do("install-sql")
	if code != 0 {
		t.Fatalf("install-sql with warnings exited %d: %s %s", code, out, errs)
	}
	if errs != "" {
		t.Fatalf("install-sql wrote to stderr on a warning-only install: %q", errs)
	}
	lines := strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n")
	if !containsLine(lines, "Warning:") {
		t.Fatalf("no Warning: heading in the output:\n%s", out)
	}
	for _, w := range env.warnings {
		count := 0
		for _, line := range lines {
			if line == w.Text {
				count++
			}
		}
		if count != 1 {
			t.Fatalf("warning %q appears on %d lines of its own, want 1:\n%s", w.Text, count, out)
		}
	}
	// The install itself still happened.
	if g.svc.spec.Name != blackbox.SQLServiceName {
		t.Fatalf("the SQL service was not created: %+v", g.svc.spec)
	}
	requireCleanOutput(t, "stdout", out, env)
	requireCleanOutput(t, "stderr", errs, env)
}

func TestInstallSQLJSONOutputCarriesTheWarnings(t *testing.T) {
	g, env := newWarnCLIRig(t)
	code, out, errs := g.do("install-sql", "--json")
	if code != 0 {
		t.Fatalf("install-sql --json with warnings exited %d: %s %s", code, out, errs)
	}
	got := jsonAnswer(t, out)
	if got["ok"] != true {
		t.Fatalf("answer is not ok: %v", got)
	}
	list, ok := got["warnings"].([]any)
	if !ok || len(list) != len(env.warnings) {
		t.Fatalf("warnings = %#v, want an array of %d", got["warnings"], len(env.warnings))
	}
	for i, item := range list {
		obj, ok := item.(map[string]any)
		if !ok {
			t.Fatalf("warning %d is not an object: %#v", i, item)
		}
		want := env.warnings[i]
		for key, wantValue := range map[string]string{"code": want.Code, "text": want.Text, "kind": want.Kind} {
			value, ok := obj[key].(string)
			if !ok || value == "" {
				t.Fatalf("warning %d lacks %q: %#v", i, key, obj)
			}
			if value != wantValue {
				t.Fatalf("warning %d %s = %q, want %q", i, key, value, wantValue)
			}
		}
	}
	// Everything but the grant script (checked by its own tests) is clean.
	rest := map[string]any{}
	for k, v := range got {
		if k != "grantScript" {
			rest[k] = v
		}
	}
	encoded, err := json.Marshal(rest)
	if err != nil {
		t.Fatal(err)
	}
	requireCleanOutput(t, "JSON answer", string(encoded), env)
	requireCleanOutput(t, "stderr", errs, env)
}

// A settings error is still a refusal with its own stage, in both output modes,
// and no warning list is printed beside it.
func TestInstallSQLStillRefusesARealSettingsError(t *testing.T) {
	g, env := newWarnCLIRig(t)
	env.warnings = nil
	env.err = errTestSettingsNoACL
	code, out, errs := g.do("install-sql", "--json")
	if code == 0 {
		t.Fatalf("a real settings error exited 0: %s", out)
	}
	got := jsonAnswer(t, out)
	if got["ok"] != false || got["stage"] != "config-lock" {
		t.Fatalf("answer = %v, want ok=false at stage config-lock", got)
	}
	if _, has := got["warnings"]; has {
		t.Fatalf("a refusal carried a warnings field: %v", got)
	}
	requireCleanOutput(t, "stdout", out, env)
	requireCleanOutput(t, "stderr", errs, env)
}

type testError string

func (e testError) Error() string { return string(e) }

const errTestSettingsNoACL = testError("blackbox: the settings object has no access list")

func containsLine(lines []string, want string) bool {
	for _, line := range lines {
		if line == want {
			return true
		}
	}
	return false
}
