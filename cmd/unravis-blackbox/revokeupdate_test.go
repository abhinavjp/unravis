package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"api-audit-explorer/internal/blackbox"
)

func jsonOf(t *testing.T, out string) map[string]any {
	t.Helper()
	var got map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("not one JSON line: %q", out)
	}
	return got
}

func TestSQLRevokeScriptEqualsWhatRemoveSQLPrints(t *testing.T) {
	r := newRig(t)
	code, out, errs := r.do("sql-revoke-script")
	if code != 0 || errs != "" || strings.TrimRight(out, "\r\n") != revokeScript {
		t.Fatalf("code %d out %q err %q", code, out, errs)
	}
	// remove-sql builds its text from the same constant.
	if !strings.Contains(out, "DROP LOGIN [NT SERVICE\\UnravisBlackboxSql];") || !strings.HasSuffix(strings.TrimSpace(out), "END;") {
		t.Fatalf("script = %q", out)
	}
	code, out, _ = r.do("sql-revoke-script", "--json")
	got := jsonOf(t, out)
	if code != 0 || got["ok"] != true || got["revokeScript"] != revokeScript || len(got) != 2 {
		t.Fatalf("json = %v", got)
	}
	assertNoPersonal(t, out, r.dir)
}

func TestSQLRevokeScriptChangesNothing(t *testing.T) {
	r := newRig(t)
	r.do("sql-revoke-script")
	if len(r.svc.calls) != 0 {
		t.Fatalf("service touched: %v", r.svc.calls)
	}
}

// updateRig makes an installed program folder under a user-name-like path.
func updateRig(t *testing.T) (*rig, string) {
	t.Helper()
	r := newRig(t)
	prog := filepath.Join(r.dir, "Users", "hostile-person", "prog")
	if err := os.MkdirAll(filepath.Join(prog, "updates"), 0o750); err != nil {
		t.Fatal(err)
	}
	r.env.prog = prog
	return r, prog
}

func touch(t *testing.T, p string) {
	t.Helper()
	if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestUpdateStatusJSONShape(t *testing.T) {
	r, prog := updateRig(t)
	touch(t, filepath.Join(prog, blackbox.InstalledExeName))
	touch(t, filepath.Join(prog, blackbox.InstalledExeName+blackbox.OldProgramSuffix))
	touch(t, filepath.Join(prog, "updates", "pending.json"))
	touch(t, filepath.Join(prog, blackbox.ManagedMarkerName))
	code, out, errs := r.do("update-status", "--json")
	if code != 0 || errs != "" {
		t.Fatalf("code %d out %q err %q", code, out, errs)
	}
	got := jsonOf(t, out)
	want := map[string]any{"ok": true, "installed": true, "previousCopy": true, "updatePending": true, "managedByUnravis": true, "updateMode": "unknown", "version": version}
	if len(got) != len(want) {
		t.Fatalf("fields = %v", got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %v, want %v", k, got[k], v)
		}
	}
	assertNoPersonal(t, out, r.dir)
	assertNoPersonal(t, out, prog)
	if strings.Contains(out, "hostile-person") {
		t.Errorf("a path part leaked: %s", out)
	}
}

func TestUpdateStatusWithoutPreviousCopy(t *testing.T) {
	r, prog := updateRig(t)
	touch(t, filepath.Join(prog, blackbox.InstalledExeName))
	code, out, _ := r.do("update-status", "--json")
	got := jsonOf(t, out)
	if code != 0 || got["previousCopy"] != false || got["updatePending"] != false || got["managedByUnravis"] != false {
		t.Fatalf("json = %v", got)
	}
	code, out, errs := r.do("update-status")
	for _, must := range []string{"Previous program copy kept (.old): no", "does not look for new versions"} {
		if code != 0 || errs != "" || !strings.Contains(out, must) {
			t.Fatalf("text lacks %q: %q", must, out)
		}
	}
	assertNoPersonal(t, out, prog)
}

func TestUpdateStatusReadsTheModeFromTheSettings(t *testing.T) {
	r, prog := updateRig(t)
	touch(t, filepath.Join(prog, blackbox.InstalledExeName))
	cfg := blackbox.Default()
	cfg.Name = "box-1"
	cfg.Folder = filepath.Join(r.dir, "rec")
	cfg.LogPaths = []string{r.dir}
	cfg.AutoUpdate = &blackbox.AutoUpdate{Mode: blackbox.UpdateNotify}
	path := filepath.Join(r.dir, "bb.json")
	if err := blackbox.SaveConfig(path, cfg, false); err != nil {
		t.Fatal(err)
	}
	code, out, errs := r.do("update-status", "--json", "--config", path)
	got := jsonOf(t, out)
	if code != 0 || errs != "" || got["updateMode"] != blackbox.UpdateNotify {
		t.Fatalf("code %d json %v err %q", code, got, errs)
	}
	if code, out, _ := r.do("update-status", "--config", path); code != 0 || !strings.Contains(out, "settings: notify") {
		t.Fatalf("text = %q", out)
	}
}

func TestFileStateSeesPresentAndMissing(t *testing.T) {
	dir := t.TempDir()
	if ok, err := fileState(filepath.Join(dir, "missing")); ok || err != nil {
		t.Fatalf("missing: %v %v", ok, err)
	}
	touch(t, filepath.Join(dir, "here"))
	if ok, err := fileState(filepath.Join(dir, "here")); !ok || err != nil {
		t.Fatalf("present: %v %v", ok, err)
	}
}

func TestUpdateStatusNotInstalledSaysSo(t *testing.T) {
	r, prog := updateRig(t)
	code, out, _ := r.do("update-status", "--json")
	got := jsonOf(t, out)
	if code == 0 || got["ok"] != false || got["reason"] != "not-installed" || got["message"] != updateStatusNotInstalled {
		t.Fatalf("code %d json %v", code, got)
	}
	code, out, errs := r.do("update-status")
	if code == 0 || out != "" || strings.TrimSpace(errs) != updateStatusNotInstalled {
		t.Fatalf("text: code %d out %q err %q", code, out, errs)
	}
	assertNoPersonal(t, errs, prog)
}

func TestRevokeAndUpdateStatusHaveHelpWithAnExample(t *testing.T) {
	r := newRig(t)
	for _, verb := range []string{"sql-revoke-script", "update-status"} {
		code, out, errs := r.do("help", verb)
		if code != 0 || errs != "" || !strings.Contains(out, "Read-only") || !strings.Contains(out, "Example: unravis-blackbox "+verb) {
			t.Fatalf("help %s: %d %q %q", verb, code, out, errs)
		}
		if c, o, _ := r.do(verb, "--help"); c != 0 || o != verbHelp[verb]+"\n" {
			t.Fatalf("%s --help: %d %q", verb, c, o)
		}
		if !strings.Contains(usageText, verbHelp[verb]) {
			t.Errorf("%s is not in the usage text", verb)
		}
	}
}
