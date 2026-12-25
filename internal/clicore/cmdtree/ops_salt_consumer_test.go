package cmdtree

import (
	"encoding/json"
	"os/exec"
	"strings"
	"testing"

	"api-audit-explorer/internal/clioffline"
)

// findPython locates Python for running the Salt module helper in isolated mode (-I).
func findPython(t *testing.T) string {
	t.Helper()
	for _, name := range []string{"python", "py", "python3"} {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
	}
	t.Skip("python not found in PATH; skipping Salt consumer test")
	return ""
}

const saltArgvHelper = `
import importlib.util, json, sys
spec = importlib.util.spec_from_file_location("unravis", sys.argv[1])
mod = importlib.util.module_from_spec(spec)
spec.loader.exec_module(mod)
mod.__opts__ = {"unravis": {"allow_non_windows": True}}
limits = mod._limits(mod._config())
name = sys.argv[2]
values = json.loads(sys.argv[3])
try:
    argv, _, _ = mod._command(name, values, limits)
    print(json.dumps({"ok": True, "argv": argv}))
except mod._Refusal as exc:
    print(json.dumps({"ok": False, "code": exc.args[0]}))
`

func saltCommandArgv(t *testing.T, py, modPath, name string, values map[string]any) (ok bool, argv []string, code string) {
	t.Helper()
	payload, err := json.Marshal(values)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(py, "-I", "-c", saltArgvHelper, modPath, name, string(payload)) //nolint:gosec // test: fixed helper script, paths from the repo
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("python helper failed for %s (%v): %s", name, err, string(out))
	}
	var res struct {
		OK   bool     `json:"ok"`
		Argv []string `json:"argv"`
		Code string   `json:"code"`
	}
	if err := json.Unmarshal(out, &res); err != nil {
		t.Fatalf("invalid helper JSON for %s: %v: %s", name, err, string(out))
	}
	return res.OK, res.Argv, res.Code
}

func assertSaltReaderOK(t *testing.T, argv []string) map[string]any {
	t.Helper()
	r := run(t, nil, argv...)
	if r.code != 0 || r.err != "" {
		t.Fatalf("reader failed for argv %v: code=%d err=%q out=%q", argv, r.code, r.err, r.out)
	}
	m := decode(t, r.out)
	// The reader's envelope has no "ok" key: success is exit 0, a schemaVersion, an operation and a data object.
	if _, has := m["data"].(map[string]any); !has || m["schemaVersion"] == nil || m["operation"] == nil {
		t.Fatalf("expected a data envelope for argv %v, got: %v", argv, m)
	}
	return m
}

func TestOpsSaltConsumerMatchesRealReader(t *testing.T) {
	py := findPython(t)
	modPath := saltModulePath(t)
	fx := opsRecordWithSQL(t)

	// Note on other _READERS entries:
	// - audit, live: require Keeper/MongoDB source configuration and policy state not present in a Blackbox recording fixture.
	// - case (list, show, series, events): requires an imported case store on disk outside the Blackbox recording fixture.
	// - logs_list, logs_tail, logs_search, diag_status, diag_bundle: require an installed Unravis log/diagnostics directory.

	t.Run("version", func(t *testing.T) {
		_ = newOpsEnv(t)
		ok, argv, code := saltCommandArgv(t, py, modPath, "version", map[string]any{})
		if !ok {
			t.Fatalf("salt refused version: %s", code)
		}
		m := assertSaltReaderOK(t, argv)
		if m["operation"] != "ops.version" {
			t.Errorf("operation = %v, want ops.version", m["operation"])
		}
	})

	t.Run("doctor", func(t *testing.T) {
		_ = newOpsEnv(t)
		stubOpsDoctor(t)
		ok, argv, code := saltCommandArgv(t, py, modPath, "doctor", map[string]any{})
		if !ok {
			t.Fatalf("salt refused doctor: %s", code)
		}
		if m := assertSaltReaderOK(t, argv); m["operation"] != "ops.doctor" {
			t.Errorf("operation = %v, want ops.doctor", m["operation"])
		}
	})

	t.Run("coverage", func(t *testing.T) {
		e := newOpsEnv(t)
		e.useRecording(fx.dir)
		ok, argv, code := saltCommandArgv(t, py, modPath, "coverage", map[string]any{
			"from_utc": bbFrom,
			"to_utc":   bbTo,
		})
		if !ok {
			t.Fatalf("salt refused coverage: %s", code)
		}
		m := assertSaltReaderOK(t, argv)
		data := m["data"].(map[string]any)
		types, _ := data["dataTypes"].([]any)
		if len(types) == 0 {
			t.Fatalf("coverage returned empty dataTypes: %v", data)
		}
		var sawHost, sawSQL bool
		for _, item := range types {
			entry := item.(map[string]any)
			if entry["type"] == "host_metrics" && entry["recorded"] == true {
				sawHost = true
			}
			if entry["type"] == "sql" && entry["recorded"] == true {
				sawSQL = true
			}
		}
		if !sawHost || !sawSQL {
			t.Errorf("expected recorded host_metrics and sql in coverage dataTypes, got %v", types)
		}
	})

	t.Run("blackbox_all_groups", func(t *testing.T) {
		for _, g := range clioffline.OpsGroupNames() {
			g := g
			t.Run(g, func(t *testing.T) {
				e := newOpsEnv(t)
				e.useRecording(fx.dir)
				ok, argv, code := saltCommandArgv(t, py, modPath, "blackbox", map[string]any{
					"from_utc": bbFrom,
					"to_utc":   bbTo,
					"group":    g,
				})
				if !ok {
					t.Fatalf("salt refused valid group %q: %s", g, code)
				}
				m := assertSaltReaderOK(t, argv)
				if g == "sqlDmv" {
					data := m["data"].(map[string]any)
					rows := sqlRowsOf(t, data, "sqlDmv")
					if len(rows) == 0 {
						t.Fatalf("expected non-empty sqlDmv rows, got %v", data)
					}
					figs := figuresOf(rows[0], "sqlDmv")
					if figs["requests.tasks"] != float64(8) || figs["schedulers.currentTasks"] != float64(12) {
						t.Errorf("unexpected sqlDmv figures: %v", figs)
					}
				}
			})
		}
	})

	// The other shapes of the module's blackbox call: events, summary, and several groups in one call.
	t.Run("blackbox_shapes", func(t *testing.T) {
		shapes := map[string]map[string]any{
			"events":      {"from_utc": bbFrom, "to_utc": bbTo, "events": true},
			"summary":     {"from_utc": bbFrom, "to_utc": bbTo, "group": "sqlDmv", "summary": true},
			"four_groups": {"from_utc": bbFrom, "to_utc": bbTo, "group": []string{"cpu", "memory", "sqlDmv", "sqlDmv.health"}},
		}
		for name, values := range shapes {
			values := values
			t.Run(name, func(t *testing.T) {
				e := newOpsEnv(t)
				e.useRecording(fx.dir)
				ok, argv, code := saltCommandArgv(t, py, modPath, "blackbox", values)
				if !ok {
					t.Fatalf("salt refused %s: %s", name, code)
				}
				assertSaltReaderOK(t, argv)
			})
		}
	})

	t.Run("refusals", func(t *testing.T) {
		ok, argv, code := saltCommandArgv(t, py, modPath, "blackbox", map[string]any{
			"from_utc": bbFrom,
			"to_utc":   bbTo,
			"group":    "counters",
		})
		if ok || code != "bad_value" {
			t.Fatalf("expected salt module to refuse dropped group 'counters' with bad_value, got ok=%v code=%q argv=%v", ok, code, argv)
		}

		e := newOpsEnv(t)
		e.useRecording(fx.dir)
		r := run(t, nil, "ops", "blackbox", "--json", "--from", bbFrom, "--to", bbTo, "--group", "notARealGroup")
		if r.code == 0 {
			t.Fatalf("expected reader to refuse made-up group, got exit 0: %s", r.out)
		}
		errEnv := decode(t, r.err)
		if _, hasErr := errEnv["error"].(map[string]any); !hasErr || !strings.Contains(r.err, "Valid groups:") {
			t.Errorf("expected an error object with the valid groups hint from the reader, got: %s", r.err)
		}
	})
}
