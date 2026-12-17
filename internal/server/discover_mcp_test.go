package server

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"api-audit-explorer/internal/mcp"
)

// GAP-25 (BL-611): the MCP tool discover_scan over the real discovery routes and a fake host. The scan answer holds no path, machine name or
// secret; the scan is forgotten when the call ends; a denied folder is a gap with its plain reason.

func scanCall(t *testing.T, f *discFix) (map[string]any, string) {
	t.Helper()
	b := mcp.NewLocal(f.e.h, testToken)
	got, err := b.Call(context.Background(), "discover_scan", json.RawMessage(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(got)
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out, string(raw)
}

func TestMCPDiscoverScanReadsTheScanAndForgetsIt(t *testing.T) {
	f := newDiscFix(t, nil)
	out, raw := scanCall(t, f)
	noLeak(t, "discover_scan", raw)
	if out["supported"] != true || out["state"] != "done" || out["complete"] != true {
		t.Fatalf("answer: %s", raw)
	}
	found := false
	for _, x := range out["findings"].([]any) {
		fd := x.(map[string]any)
		if fd["files"] == float64(2) && fd["recordId"] != "" && fd["shows"] != "" {
			found = true
		}
	}
	if !found {
		t.Errorf("the IIS site with two log files is not among the findings: %s", raw)
	}
	for _, key := range []string{`"path"`, `"paths"`, `"id":`} {
		if strings.Contains(raw, key) {
			t.Errorf("the answer holds %s: %s", key, raw)
		}
	}
	h := f.e.handler()
	h.disc.mu.Lock()
	left := len(h.disc.scans)
	h.disc.mu.Unlock()
	if left != 0 {
		t.Errorf("%d scans were left in the app", left)
	}
}

func TestMCPDiscoverScanSaysWhyAFolderCouldNotBeRead(t *testing.T) {
	f := newDiscFix(t, nil)
	f.fe.FS.Deny(`D:\Logs`) // winok: the fake file system of the discovery tests, the same line as discover_test.go
	out, raw := scanCall(t, f)
	noLeak(t, "discover_scan", raw)
	var gap map[string]any
	for _, x := range out["gaps"].([]any) {
		if g := x.(map[string]any); g["reason"] == "needs-elevation" {
			gap = g
		}
	}
	if gap == nil || gap["say"] != "Run Unravis as administrator to read this." {
		t.Fatalf("no needs-elevation gap with its sentence: %s", raw)
	}
}

func TestMCPDiscoverScanOnAnUnsupportedComputerSaysSoAndScansNothing(t *testing.T) {
	e := newCaseEnv(t, envConfig{options: []Option{WithDiscover(DiscoverConfig{Unsupported: true, OS: "linux"})}})
	got, err := mcp.NewLocal(e.h, testToken).Call(context.Background(), "discover_scan", json.RawMessage(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	m := got.(map[string]any)
	if m["supported"] != false || m["state"] != "unsupported" {
		t.Errorf("answer: %v", m)
	}
}
