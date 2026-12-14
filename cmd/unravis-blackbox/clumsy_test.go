package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"api-audit-explorer/internal/blackbox"
)

// Clumsy-user cases at the command line: what a hurried admin does wrong, and
// what the Blackbox says and leaves behind.

type smallDisk struct{}

func (smallDisk) Free(string) (blackbox.DiskInfo, error) {
	return blackbox.DiskInfo{Free: 200 << 20, Total: 100 << 30}, nil
}

func jsonAnswer(t *testing.T, out string) map[string]any {
	t.Helper()
	var got map[string]any
	if err := json.Unmarshal([]byte(strings.TrimSpace(out)), &got); err != nil {
		t.Fatalf("not one line of JSON: %q (%v)", out, err)
	}
	return got
}

func TestClumsyInstallTwiceSaysSoAndKeepsTheFirstKey(t *testing.T) {
	r := newRig(t)
	writeLocalDraft(t, r.dir)
	if c, out, _ := r.do(append([]string{"install", "--json"}, r.args...)...); c != 0 {
		t.Fatal(out)
	}
	keyPath := filepath.Join(r.env.prog, defaultKeyName)
	before, err := os.ReadFile(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	c, out, _ := r.do(append([]string{"install", "--json"}, r.args...)...)
	got := jsonAnswer(t, out)
	if c != exitFail || got["ok"] != false || got["reason"] != "service-exists" {
		t.Fatalf("%d %v", c, got)
	}
	if strings.Contains(out, "ubk-") {
		t.Fatalf("a second install printed a key: %s", out)
	}
	if after, _ := os.ReadFile(keyPath); string(after) != string(before) {
		t.Fatal("a second install replaced the first read key")
	}
	if r.svc.state != blackbox.SvcRunning {
		t.Fatal("the first install was disturbed")
	}
}

func TestClumsyDefaultPortBusyNamesPort7788(t *testing.T) {
	r := newRig(t)
	writeLocalDraft(t, r.dir)
	r.env.port = errors.New("in use")
	c, out, _ := r.do(append([]string{"install", "--json"}, r.args...)...)
	got := jsonAnswer(t, out)
	if c != exitFail || got["reason"] != "port-busy" || !strings.Contains(got["message"].(string), "7788") {
		t.Fatalf("%d %v", c, got)
	}
	if _, err := os.Stat(filepath.Join(r.env.prog, defaultKeyName)); err == nil {
		t.Fatal("a key file was left behind")
	}
}

func TestClumsyInstallOnAFullDriveSaysFolderAndLeavesNothing(t *testing.T) {
	r := newRig(t)
	writeLocalDraft(t, r.dir)
	r.d.mgr.Disk = smallDisk{}
	c, out, _ := r.do(append([]string{"install", "--json"}, r.args...)...)
	got := jsonAnswer(t, out)
	if c != exitFail || got["reason"] != "folder" {
		t.Fatalf("%d %v", c, got)
	}
	if r.svc.state != blackbox.SvcNotInstalled || len(r.svc.calls) != 0 {
		t.Fatalf("the service was touched: %v", r.svc.calls)
	}
	if _, err := os.Stat(filepath.Join(r.env.prog, defaultKeyName)); err == nil {
		t.Fatal("a key file was left behind")
	}
}

func TestClumsyAntivirusRemovesTheExeAndInstallSaysAntivirus(t *testing.T) {
	r := newRig(t)
	writeLocalDraft(t, r.dir)
	if err := os.Remove(r.env.exe); err != nil {
		t.Fatal(err)
	}
	c, out, _ := r.do(append([]string{"install", "--json"}, r.args...)...)
	got := jsonAnswer(t, out)
	if c != exitFail || got["reason"] != "antivirus" {
		t.Fatalf("%d %v", c, got)
	}
	if r.svc.state != blackbox.SvcNotInstalled {
		t.Fatalf("service left behind: %v", r.svc.calls)
	}
}

func TestClumsyRemoveTwiceAndTypoedNameDeleteNothing(t *testing.T) {
	r := newRig(t)
	writeLocalDraft(t, r.dir)
	if c, out, _ := r.do(append([]string{"install", "--json", "--name", "web-b"}, r.args...)...); c != 0 {
		t.Fatal(out)
	}
	rec := filepath.Join(r.dir, "rec")
	if err := os.WriteFile(filepath.Join(rec, "bb-20261027-10.ndjson"), []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// A typo in the confirming name changes nothing, not even the service.
	c, out, _ := r.do("remove", "--json", "--delete-recordings", "--confirm-name", "web-bb", "--config", filepath.Join(r.env.prog, defaultConfigName))
	got := jsonAnswer(t, out)
	if c != exitFail || got["ok"] != false || r.svc.state != blackbox.SvcRunning {
		t.Fatalf("%d %v state %v", c, got, r.svc.state)
	}
	if _, err := os.Stat(filepath.Join(rec, "bb-20261027-10.ndjson")); err != nil {
		t.Fatal("a recording was deleted by a typo")
	}
	// Plain remove keeps the recordings; a second one says nothing is installed.
	if c, out, _ := r.do("remove", "--json"); c != 0 {
		t.Fatal(out)
	}
	c, out, _ = r.do("remove", "--json")
	got = jsonAnswer(t, out)
	if c != exitFail || got["ok"] != false {
		t.Fatalf("%d %v", c, got)
	}
	if _, err := os.Stat(filepath.Join(rec, "bb-20261027-10.ndjson")); err != nil {
		t.Fatal("recordings lost by remove")
	}
}

func TestClumsyStopWhenNotInstalledAndApplyWithAHandEditedBrokenFile(t *testing.T) {
	r := newRig(t)
	writeLocalDraft(t, r.dir)
	if c, out, _ := r.do("stop", "--json"); c != exitFail || jsonAnswer(t, out)["ok"] != false {
		t.Fatalf("%d %s", c, out)
	}
	if c, out, _ := r.do(append([]string{"install", "--json"}, r.args...)...); c != 0 {
		t.Fatal(out)
	}
	cfgPath := filepath.Join(r.env.prog, defaultConfigName)
	// Someone edits the file and leaves a comma behind.
	if err := os.WriteFile(cfgPath, []byte(`{"name":"x","keepDays":7,}`), 0o644); err != nil {
		t.Fatal(err)
	}
	c, out, _ := r.do("apply", "--json")
	if c != exitFail || jsonAnswer(t, out)["ok"] != false {
		t.Fatalf("%d %s", c, out)
	}
	if r.svc.state != blackbox.SvcRunning {
		t.Fatal("a broken file stopped the recorder")
	}
	// Housekeeping off is not a setting.
	if err := os.WriteFile(cfgPath, localJSON(t, `{"name":"x","keepDays":0}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if c, out, _ := r.do("apply", "--json"); c != exitFail || !strings.Contains(out, "housekeeping cannot be turned off") {
		t.Fatalf("%d %s", c, out)
	}
	if r.svc.state != blackbox.SvcRunning {
		t.Fatal("the recorder was stopped")
	}
}

// warnInstallEnv adds the additive program-folder method to the CLI test environment.
type warnInstallEnv struct {
	*memEnv
	warnings []blackbox.SetupWarning
}

func (e *warnInstallEnv) SecureExistingDir(string, bool) ([]blackbox.SetupWarning, error) {
	return e.warnings, nil
}

// install --json shows the warnings the program folder produced. Only a program folder
// that already exists is secured additively (and so can warn); one Install creates itself
// gets the strict lock and no warnings.
func TestInstallJSONShowsProgramFolderWarnings(t *testing.T) {
	want := blackbox.SetupWarning{Code: "permissions-left-as-is", Kind: "administrator", Account: `BG-SRV-UK-01\btlsupport1`,
		Text: `BG-SRV-UK-01\btlsupport1 is an administrator and can change this; any program that account starts without elevation can too. Nothing was changed.`}
	install := func(t *testing.T, existing bool) map[string]any {
		t.Helper()
		r := newRig(t)
		if existing {
			if err := os.MkdirAll(r.env.prog, 0o750); err != nil {
				t.Fatal(err)
			}
		}
		r.d.mgr = &blackbox.Manager{Svc: r.svc, Env: &warnInstallEnv{memEnv: r.env, warnings: []blackbox.SetupWarning{want}}, Disk: bigDisk{}}
		// The default log folder and recordings folder are Windows paths, which the settings check refuses on Linux: install from a file with a folder of this PC.
		cfg := blackbox.Default()
		cfg.Name = "box-1"
		cfg.Folder = filepath.Join(r.dir, "rec")
		cfg.LogPaths = []string{filepath.Join(r.dir, "logs")}
		src := filepath.Join(r.dir, "src.json")
		if err := blackbox.SaveConfig(src, cfg, false); err != nil {
			t.Fatal(err)
		}
		c, out, errs := r.do(append([]string{"install", "--json", "--config", src}, r.args...)...)
		if c != 0 {
			t.Fatalf("%d %s %s", c, out, errs)
		}
		return jsonAnswer(t, out)
	}

	t.Run("existing program folder", func(t *testing.T) {
		got := install(t, true)
		list, _ := got["warnings"].([]any)
		if len(list) != 1 {
			t.Fatalf("warnings = %v, want one", got["warnings"])
		}
		entry, _ := list[0].(map[string]any)
		if entry["text"] != want.Text || entry["kind"] != "administrator" {
			t.Fatalf("warning = %v", entry)
		}
	})

	t.Run("missing program folder", func(t *testing.T) {
		got := install(t, false)
		if got["ok"] != true {
			t.Fatalf("install did not succeed: %v", got)
		}
		raw, has := got["warnings"]
		list, isList := raw.([]any)
		if !has || !isList || len(list) != 0 {
			t.Fatalf("warnings = %#v, want an empty list (never null)", raw)
		}
	})
}
