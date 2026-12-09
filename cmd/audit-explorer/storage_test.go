package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/audit"
	"api-audit-explorer/internal/server"
)

func TestStorageFollowsTheLayout(t *testing.T) {
	user := t.TempDir()
	st := storageFor(envOf(map[string]string{"AUDIT_CONFIG_DIR": user}))
	if st.layout.Shared() {
		t.Fatal("AUDIT_CONFIG_DIR alone keeps the per-user layout")
	}
	if b, _ := st.base(envOf(map[string]string{"AUDIT_CONFIG_DIR": user})); b != user {
		t.Fatalf("per-user base = %q", b)
	}
	data := t.TempDir()
	env := envOf(map[string]string{"AUDIT_CONFIG_DIR": user, "UNRAVIS_DATA_DIR": data})
	st = storageFor(env)
	if !st.layout.Shared() {
		t.Fatal("UNRAVIS_DATA_DIR picks the shared layout")
	}
	b, _ := st.base(env)
	c, _ := st.casesRoot(env)
	if b != data || c != filepath.Join(data, "cases") {
		t.Fatalf("shared base %q cases %q", b, c)
	}
	if userStorage().layout.Shared() {
		t.Fatal("the demo's capture store is always per user")
	}
}

// TestSharedLayoutKeepsCasesInTheDataFolder opens the real case store in the shared layout: the case folders, the host map and the
// erased lines go to the data folder, and the person's own folder gets none of them.
func TestSharedLayoutKeepsCasesInTheDataFolder(t *testing.T) {
	user, data := t.TempDir(), t.TempDir()
	env := envOf(map[string]string{"AUDIT_CONFIG_DIR": user, "UNRAVIS_DATA_DIR": data})
	wiring, err := openCases(env, nil)
	if err != nil {
		t.Skipf("encrypted storage is unavailable here: %v", err)
	}
	defer wiring.close()
	const token = "storage-test-token-0123456789abcdef"
	h := server.New(audit.NewDemo(time.Now()), nil, token, false, wiring.options...)
	req := httptest.NewRequest(http.MethodPost, "/api/cases", strings.NewReader(`{"title":"shared"}`))
	req.Host = "127.0.0.1:8765"
	req.Header.Set("X-Audit-Token", token)
	req.Header.Set("Content-Type", "application/json")
	res := httptest.NewRecorder()
	h.ServeHTTP(res, req)
	if res.Code != http.StatusCreated {
		t.Fatalf("create case = %d %s", res.Code, res.Body)
	}
	if entries, _ := os.ReadDir(filepath.Join(data, "cases")); len(entries) == 0 {
		t.Fatal("the case is not in the data folder")
	}
	if entries, _ := os.ReadDir(user); len(entries) != 0 {
		t.Fatalf("the per-user folder got files in the shared layout: %v", entries)
	}
}

// TestSharedLayoutAsksTheKeeper wires the saved stores in the shared layout with no keeper running: the routes say the keeper is
// stopped, and nothing is read from or written to the person's old saved files.
func TestSharedLayoutAsksTheKeeper(t *testing.T) {
	user, data := t.TempDir(), t.TempDir()
	env := envOf(map[string]string{
		"AUDIT_CONFIG_DIR":    user,
		"UNRAVIS_DATA_DIR":    data,
		"UNRAVIS_KEEPER_PIPE": fmt.Sprintf(`\\.\pipe\UnravisKeeperTest-%d`, time.Now().UnixNano()),
	})
	saved := wireSaved(env, storageFor(env))
	if saved.bb == nil || len(saved.options) != 4 {
		t.Fatalf("shared wiring: %d options, blackbox %v", len(saved.options), saved.bb)
	}
	const token = "storage-test-token-0123456789abcdef"
	bbOpts, _ := wireBlackbox(false, demoSettings{}, env, saved.bb)
	opts := append(saved.options, bbOpts...)
	h := server.New(audit.NewDemo(time.Now()), nil, token, false, opts...)
	do := func(method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Host = "127.0.0.1:8765"
		req.Header.Set("X-Audit-Token", token)
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		res := httptest.NewRecorder()
		h.ServeHTTP(res, req)
		return res
	}
	res := do(http.MethodGet, "/api/keeper/status", "")
	var st struct {
		Mode    string `json:"mode"`
		Running bool   `json:"running"`
		Problem string `json:"problem"`
	}
	if res.Code != http.StatusOK || json.Unmarshal(res.Body.Bytes(), &st) != nil || st.Mode != "shared" || st.Running || st.Problem != "stopped" {
		t.Fatalf("status = %d %s", res.Code, res.Body)
	}
	if res := do(http.MethodGet, "/api/sql-connections", ""); res.Code != http.StatusServiceUnavailable || !strings.Contains(res.Body.String(), "keeper") {
		t.Fatalf("saved SQL list = %d %s", res.Code, res.Body)
	}
	if res := do(http.MethodGet, "/api/redis-connections", ""); res.Code != http.StatusServiceUnavailable || !strings.Contains(res.Body.String(), "keeper") {
		t.Fatalf("saved Redis list = %d %s", res.Code, res.Body)
	}
	if entries, _ := os.ReadDir(user); len(entries) != 0 {
		t.Fatalf("the old per-user folder was written: %v", entries)
	}
}

// The person's own cases from before the shared layout are counted by folder name only, never opened.
func TestOldCaseCounterCountsCaseFoldersOnly(t *testing.T) {
	dir := t.TempDir()
	getenv := func(k string) string {
		if k == "AUDIT_CONFIG_DIR" {
			return dir
		}
		return ""
	}
	root := filepath.Join(dir, "cases")
	for _, name := range []string{"abcdefghijklmnopqrstuvwxyz", "a2345672345672345672345672", "not-a-case", "ABCDEFGHIJKLMNOPQRSTUVWXYZ"} {
		if err := os.MkdirAll(filepath.Join(root, name), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "bcdefghijklmnopqrstuvwxyza"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	count := oldCaseCounter(getenv)
	if count == nil {
		t.Fatal("no counter")
	}
	if n := count(); n != 2 {
		t.Fatalf("count = %d, want 2", n)
	}
	if err := os.RemoveAll(root); err != nil {
		t.Fatal(err)
	}
	if n := count(); n != 0 {
		t.Fatalf("count without the folder = %d", n)
	}
}

// TestBL1015SharedLayoutShowsEarlierCasesInPlace (BL-1015) makes a case in the person's own folder (the per-person layout), then starts the shared layout over
// the same account: the earlier case is in the one list, opens, and nothing was copied into the shared folder.
func TestBL1015SharedLayoutShowsEarlierCasesInPlace(t *testing.T) {
	user, data := t.TempDir(), t.TempDir()
	const token = "storage-test-token-0123456789abcdef"
	call := func(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Host = "127.0.0.1:8765"
		req.Header.Set("X-Audit-Token", token)
		req.Header.Set("Content-Type", "application/json")
		res := httptest.NewRecorder()
		h.ServeHTTP(res, req)
		return res
	}
	earlierEnv := envOf(map[string]string{"AUDIT_CONFIG_DIR": user})
	early, err := openCasesWith(earlierEnv, nil, caseSeams{perUser: true})
	if err != nil {
		t.Skipf("encrypted storage is unavailable here: %v", err)
	}
	res := call(server.New(audit.NewDemo(time.Now()), nil, token, false, early.options...), http.MethodPost, "/api/cases", `{"title":"before the move"}`)
	if res.Code != http.StatusCreated {
		t.Fatalf("create earlier case = %d %s", res.Code, res.Body)
	}
	var made struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &made); err != nil || made.ID == "" {
		t.Fatalf("created body %s: %v", res.Body, err)
	}
	early.close()

	wiring, err := openCases(envOf(map[string]string{"AUDIT_CONFIG_DIR": user, "UNRAVIS_DATA_DIR": data}), nil)
	if err != nil {
		t.Fatalf("shared wiring: %v", err)
	}
	defer wiring.close()
	h := server.New(audit.NewDemo(time.Now()), nil, token, false, wiring.options...)
	res = call(h, http.MethodGet, "/api/cases", "")
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), "before the move") {
		t.Fatalf("the earlier case is not in the list: %d %s", res.Code, res.Body)
	}
	if strings.Contains(res.Body.String(), "oldCases") {
		t.Fatalf("the note about earlier cases is still shown although all are in the list: %s", res.Body)
	}
	if res = call(h, http.MethodGet, "/api/cases/"+made.ID+"/health", ""); res.Code >= 500 || res.Code == http.StatusNotFound {
		t.Fatalf("the earlier case does not open: %d %s", res.Code, res.Body)
	}
	if _, err := os.Stat(filepath.Join(data, "cases", made.ID)); err == nil {
		t.Fatal("an earlier case was copied into the shared folder")
	}
	if res = call(h, http.MethodPost, "/api/cases", `{"title":"after the move"}`); res.Code != http.StatusCreated {
		t.Fatalf("create new case = %d %s", res.Code, res.Body)
	}
	res = call(h, http.MethodGet, "/api/cases", "")
	if !strings.Contains(res.Body.String(), "before the move") || !strings.Contains(res.Body.String(), "after the move") {
		t.Fatalf("both cases should be listed: %s", res.Body)
	}
	entries, _ := os.ReadDir(filepath.Join(data, "cases"))
	folders := 0
	for _, e := range entries {
		if e.IsDir() && caseFolderName.MatchString(e.Name()) {
			folders++
		}
	}
	if folders != 1 {
		t.Fatalf("only the new case belongs in the shared folder: %v", entries)
	}
}
