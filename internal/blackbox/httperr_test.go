package blackbox

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// BL-798: HTTPERR rows are counted by reason, pool and 503; no address or URL is kept, and old lines are not new.
func TestHTTPErrGroupCountsOnlyNewRows(t *testing.T) {
	dir := t.TempDir()
	old := httpErrFolder
	defer func() { httpErrFolder = old }()
	httpErrFolder = func() string { return dir }
	const head = "#Software: Microsoft HTTP API 2.0\r\n#Fields: date time c-ip c-port s-ip s-port cs-version cs-method cs-uri sc-status s-siteid s-reason s-queuename\r\n"
	row := func(status, reason, pool string) string {
		return "2026-12-23 10:00:00 203.0.113.9 5000 10.0.0.1 443 HTTP/1.1 GET /secret?token=abc " + status + " 1 " + reason + " " + pool + "\r\n"
	}
	path := filepath.Join(dir, "httperr1.log")
	write := func(p, text string) {
		f, err := os.OpenFile(p, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600) //nolint:gosec // a temporary test file
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = f.Close() }()
		if _, err := f.WriteString(text); err != nil {
			t.Fatal(err)
		}
	}
	write(path, head+row("503", "AppOffline", "OldPool"))
	g, err := newHTTPErrGroup(GroupDeps{})
	if err != nil {
		t.Fatal(err)
	}
	read := func() *HTTPErrGroup {
		v, err := g.Collect(time.Now(), 15)
		if err != nil {
			t.Fatal(err)
		}
		return v.(*HTTPErrGroup)
	}
	if a := read(); a.Lines != 0 {
		t.Fatalf("old rows counted: %+v", a)
	}
	write(path, row("503", "AppOffline", "ApiPool")+row("-", "Timer_ConnectionIdle", "-")+"2026-12-23 half a li")
	b := read()
	raw, _ := json.Marshal(b)
	if b.Lines != 2 || b.Status != 1 || b.Reasons["AppOffline"] != 1 || b.Pools["ApiPool"] != 1 || strings.Contains(string(raw), "secret") || strings.Contains(string(raw), "203.0") {
		t.Fatalf("%s", raw)
	}
	// Roll over: a newer file is read from its start, with its own header.
	next := filepath.Join(dir, "httperr2.log")
	write(next, head+row("503", "QueueFull", "ApiPool"))
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(next, later, later); err != nil {
		t.Fatal(err)
	}
	if c := read(); c.Reasons["QueueFull"] != 1 {
		t.Fatalf("rollover: %+v", c)
	}
	httpErrFolder = func() string { return filepath.Join(dir, "none") }
	if _, err := newHTTPErrGroup(GroupDeps{}); err != errNotApplicable {
		t.Fatalf("no folder: %v", err)
	}
}
