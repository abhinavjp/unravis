//go:build windows

package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/audit"
	"api-audit-explorer/internal/casestore"
	"api-audit-explorer/internal/casestore/sqlite"
	"api-audit-explorer/internal/casestore/storetest"
	"api-audit-explorer/internal/codemode"
	"api-audit-explorer/internal/codemode/winsandbox"
	"api-audit-explorer/internal/server"
)

// The whole way of a script, nothing faked but the logs it reads (the demo repository): the app's own route, the broker main builds, the
// Windows sandbox, the JavaScript worker, a host call through the dashboard, the answer, and the record in a sealed case.
func TestCodeModeRunsAScriptInTheSandbox(t *testing.T) {
	if os.Getenv("UNRAVIS_SANDBOX_TESTS") != "1" {
		t.Skip("set UNRAVIS_SANDBOX_TESTS=1 to start real sandboxed processes")
	}
	dir := t.TempDir()
	if err := winsandbox.GrantWorkerAccess(dir); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(dir, winsandbox.WorkerExeName)
	if out, err := exec.Command("go", "build", "-trimpath", "-ldflags", "-s -w -H=windowsgui", "-o", exe, "../unravis-sandbox").CombinedOutput(); err != nil { //nolint:gosec // G204: fixed go build arguments
		t.Fatalf("build: %v\n%s", err, out)
	}
	b, err := os.ReadFile(exe) //nolint:gosec // G304: a file this test built
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(b)
	old := codeSpawner
	t.Cleanup(func() { codeSpawner = old })
	codeSpawner = func() codemode.Spawner {
		sp := winsandbox.New(exe, hex.EncodeToString(sum[:]))
		sp.AllowSession0 = true
		return sp
	}

	const token = "tok-0123456789abcdef0123456789abcdef"
	conf := t.TempDir()
	getenv := func(k string) string {
		if k == "AUDIT_CONFIG_DIR" {
			return conf
		}
		return ""
	}
	store, err := sqlite.New(sqlite.Options{Root: filepath.Join(t.TempDir(), "cases"), Protector: storetest.RandomProtector(), MinFreeBytes: -1})
	if err != nil {
		t.Fatal(err)
	}
	info, err := store.Create(context.Background(), "Sandbox case")
	if err != nil {
		t.Fatal(err)
	}
	mount := server.NewCodeMount()
	dash := server.New(audit.NewDemo(time.Now()), nil, token, false, server.WithCases(store, nil, nil), server.WithCodeMount(mount))
	call := func(method, path string, body any) *httptest.ResponseRecorder {
		b, _ := json.Marshal(body)
		r := httptest.NewRequest(method, path, strings.NewReader(string(b)))
		r.Host = "127.0.0.1:8765"
		r.Header.Set("X-Audit-Token", token)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		dash.ServeHTTP(w, r)
		return w
	}
	mountCodeMode(getenv, dash, token, mount)
	if w := call(http.MethodPut, "/api/code/settings", map[string]any{"enabled": true}); w.Code != http.StatusOK {
		t.Fatalf("switch on: %d %s", w.Code, w.Body.String())
	}
	run := func(code string) (status string, body string) {
		w := call(http.MethodPost, "/api/code/run", map[string]any{"code": code, "caseId": string(info.ID)})
		var res struct {
			Status string `json:"status"`
		}
		_ = json.Unmarshal(w.Body.Bytes(), &res)
		t.Logf("%d %.600s", w.Code, w.Body.String())
		return res.Status, w.Body.String()
	}
	if st, body := run(`const s: unknown = await unravis.audit_list_sources({}); console.log("read"); return {n: 6*7, got: typeof s};`); st != casestore.RunOK ||
		!strings.Contains(body, `"n":42`) || !strings.Contains(body, `"got":"object"`) {
		t.Errorf("a script with a call: %s %s", st, body)
	}
	if st, body := run(`while(true){}`); st == casestore.RunOK || !strings.Contains(body, "ticks") {
		t.Errorf("an endless loop: %s %s", st, body)
	}
	if st, body := run(`const a=[]; while(true) a.push(new ArrayBuffer(1<<20));`); st == casestore.RunOK || !strings.Contains(body, "oom") {
		t.Errorf("a memory bomb: %s %s", st, body)
	}
	if st, body := run(`let a=[]; for(let i=0;i<100000;i++) a=[a]; return JSON.stringify(a).length;`); st == casestore.RunOK || !strings.Contains(body, `"stack"`) {
		t.Errorf("a deep recursion: %s %s", st, body)
	}

	c, err := store.Open(context.Background(), info.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close() //nolint:errcheck // test
	runs := c.(casestore.CodeRunStore)
	list, err := runs.ListRuns(context.Background(), casestore.RunQuery{Limit: 10})
	if err != nil || len(list) != 4 {
		t.Fatalf("%d runs in the case: %v", len(list), err)
	}
	for _, r := range list {
		if r.SandboxMode != codemode.ModeLPAC {
			t.Errorf("run %s recorded sandbox %q", r.RunID, r.SandboxMode)
		}
	}
	if rep, err := runs.VerifyCodeChain(context.Background(), nil); err != nil || !rep.OK {
		t.Errorf("the record does not verify: %+v %v", rep, err)
	}
}
