package clisrv

import (
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/audit"
	"api-audit-explorer/internal/casestore/storetest"
	hist "api-audit-explorer/internal/history"
	dashboard "api-audit-explorer/internal/server"
	"api-audit-explorer/internal/sourcelinks"
)

// winok: temp folders and in-memory handlers only, no sleeps.

const importSecret = "S3NTINEL-pa55w0rd-value"

func importHandler(dash http.Handler, post InternalPOST) http.Handler {
	return Handler(Deps{Backend: echo(), InternalPost: post, Info: func() Info { return Info{PID: 42, Gen: "133", AppVersion: "1.2.3", Owner: "app"} }, Logf: func(string, ...any) {}})
}

// The real dashboard handler with real stores: one saved connection that holds a password, and a list that names it.
func TestSourcesImportOverTheRealDashboardHandler(t *testing.T) {
	dir := t.TempDir()
	store, err := hist.New(filepath.Join(dir, "connections.dat"), storetest.RandomProtector())
	if err != nil {
		t.Fatal(err)
	}
	links, err := sourcelinks.New(filepath.Join(dir, "sourcelinks.dat"), storetest.RandomProtector())
	if err != nil {
		t.Fatal(err)
	}
	saved, err := store.Remember("Norfolk prod", audit.ConnectionInput{URI: "mongodb://db.example:27017", Username: "reader", Password: importSecret, AuthSource: "admin", TLSMode: "system"}, "audit", true)
	if err != nil {
		t.Fatal(err)
	}
	dash := dashboard.New(audit.NewDemo(time.Now().UTC()), nil, caseToken, false, dashboard.WithHistory(store), dashboard.WithSourceLinks(links))
	h := importHandler(dash, NewInternalPOST(dash, caseToken))

	args := `{"apply":false,"entries":[{"pos":1,"name":"norfolk-live","connection":"` + saved.Label + `","database":"payroll","collection":"audit"},` +
		`{"pos":2,"name":"bad name","connection":"` + saved.Label + `","database":"payroll","collection":"other"}]}`
	dry := op(t, h, "sources.import", args)
	if !dry.OK {
		t.Fatalf("dry run: %s", dry.Raw)
	}
	rs := dry.Data["results"].([]any)
	if len(rs) != 2 || rs[0].(map[string]any)["status"] != "valid" || rs[1].(map[string]any)["status"] != "invalid" {
		t.Fatalf("results: %s", dry.Raw)
	}
	if l, _ := links.List(); len(l) != 0 {
		t.Fatalf("a dry run saved %d links", len(l))
	}

	apply := op(t, h, "sources.import", strings.Replace(args, `"apply":false`, `"apply":true`, 1))
	if !apply.OK || apply.Data["applied"] != true {
		t.Fatalf("apply: %s", apply.Raw)
	}
	l, err := links.List()
	if err != nil || len(l) != 1 || l[0].SourceID != "norfolk-live" || l[0].SavedConnectionID != saved.ID {
		t.Fatalf("links: %+v %v", l, err)
	}
	again := op(t, h, "sources.import", strings.Replace(args, `"apply":false`, `"apply":true`, 1))
	if got := again.Data["results"].([]any)[0].(map[string]any)["status"]; got != "already-saved" {
		t.Errorf("a second run: %v: %s", got, again.Raw)
	}
	for _, r := range []reply{dry, apply, again} {
		if strings.Contains(r.Raw, importSecret) {
			t.Errorf("the secret is in an answer: %s", r.Raw)
		}
	}
}

// A password-like field, or any field this side does not know, is refused before the dashboard is called, and the value is not echoed.
func TestSourcesImportRefusesUnknownFieldsAndNeverEchoes(t *testing.T) {
	called := 0
	post := func(context.Context, string, []byte) (int, []byte, error) { called++; return 200, []byte(`{}`), nil }
	h := importHandler(http.NotFoundHandler(), post)
	for _, args := range []string{
		`{"apply":true,"entries":[{"pos":1,"name":"norfolk-live","connection":"a","database":"d","collection":"c","password":"` + importSecret + `"}]}`,
		`{"apply":true,"password":"` + importSecret + `","entries":[]}`,
		`{"apply":true,"entries":[{"pos":1,"name":"norfolk-live","name":"x","connection":"a","database":"d","collection":"c"}]}`,
		`{"apply":true,"entries":[{"pos":1,"NAME":"x","name":"norfolk-live"}]}`,
		`{"apply":true,"entries":[]}`,
	} {
		r := op(t, h, "sources.import", args)
		if r.OK || r.Error.Code != "INVALID_ARGUMENT" {
			t.Errorf("%s: %s", args, r.Raw)
		}
		if strings.Contains(r.Raw, importSecret) {
			t.Errorf("the secret is echoed: %s", r.Raw)
		}
	}
	if called != 0 {
		t.Errorf("the dashboard was called %d times", called)
	}
}

// An address in the connection field is an entry problem, not a request that is forwarded as it is.
func TestSourcesImportKeepsAddressesOutOfTheDashboard(t *testing.T) {
	var sent string
	post := func(_ context.Context, _ string, b []byte) (int, []byte, error) {
		sent = string(b)
		return 200, []byte(`{"applied":false,"results":[],"links":0,"maxLinks":64,"maxOpen":8}`), nil
	}
	h := importHandler(http.NotFoundHandler(), post)
	r := op(t, h, "sources.import", `{"apply":false,"entries":[{"pos":1,"name":"norfolk-live","connection":"mongodb://u:`+importSecret+`@h:1/x","database":"d","collection":"c"}]}`)
	if !r.OK {
		t.Fatalf("%s", r.Raw)
	}
	if strings.Contains(sent, importSecret) || strings.Contains(sent, "mongodb://") {
		t.Errorf("an address was forwarded: %s", sent)
	}
	if strings.Contains(r.Raw, importSecret) {
		t.Errorf("an address came back: %s", r.Raw)
	}
}

func TestSourcesImportFixedErrors(t *testing.T) {
	for status, code := range map[int]string{503: "ENDPOINT_UNAVAILABLE", 429: "OWNER_BUSY", 400: "INVALID_ARGUMENT", 500: "INTERNAL"} {
		post := func(context.Context, string, []byte) (int, []byte, error) {
			return status, []byte(`{"error":"` + importSecret + `"}`), nil
		}
		r := op(t, importHandler(http.NotFoundHandler(), post), "sources.import", `{"entries":[{"pos":1,"name":"norfolk-live","connection":"a","database":"d","collection":"c"}]}`)
		if r.OK || r.Error.Code != code {
			t.Errorf("status %d: %s", status, r.Raw)
		}
		if strings.Contains(r.Raw, importSecret) {
			t.Errorf("status %d: the body of the answer was copied: %s", status, r.Raw)
		}
	}
	h := Handler(Deps{Backend: echo(), Info: func() Info { return Info{} }, Logf: func(string, ...any) {}})
	if r := op(t, h, "sources.import", `{"entries":[{"pos":1,"name":"norfolk-live","connection":"a","database":"d","collection":"c"}]}`); r.OK || r.Error.Code != "ENDPOINT_UNAVAILABLE" {
		t.Errorf("no write path: %s", r.Raw)
	}
}

// Nothing a list file carries reaches a log line: the handler's own log, the standard logger the dashboard writes to, or an error.
func TestSourcesImportNeverLogsASecret(t *testing.T) {
	var logged strings.Builder
	logf := func(format string, args ...any) { logged.WriteString(fmt.Sprintf(format, args...) + "\n") }
	var std strings.Builder
	prevWriter, prevFlags := log.Writer(), log.Flags()
	log.SetOutput(&std)
	t.Cleanup(func() { log.SetOutput(prevWriter); log.SetFlags(prevFlags) })

	dir := t.TempDir()
	store, err := hist.New(filepath.Join(dir, "connections.dat"), storetest.RandomProtector())
	if err != nil {
		t.Fatal(err)
	}
	links, err := sourcelinks.New(filepath.Join(dir, "sourcelinks.dat"), storetest.RandomProtector())
	if err != nil {
		t.Fatal(err)
	}
	saved, err := store.Remember("Norfolk prod", audit.ConnectionInput{URI: "mongodb://db.example:27017", Username: "reader", Password: importSecret, AuthSource: "admin", TLSMode: "system"}, "audit", true)
	if err != nil {
		t.Fatal(err)
	}
	dash := dashboard.New(audit.NewDemo(time.Now().UTC()), nil, caseToken, false, dashboard.WithHistory(store), dashboard.WithSourceLinks(links))
	h := Handler(Deps{Backend: echo(), InternalPost: NewInternalPOST(dash, caseToken), Info: func() Info { return Info{PID: 42, Gen: "133", AppVersion: "1.2.3", Owner: "app"} }, Logf: logf})
	failing := Handler(Deps{Backend: echo(), InternalPost: func(context.Context, string, []byte) (int, []byte, error) {
		return 500, []byte(`{"error":"` + importSecret + `"}`), fmt.Errorf("%s", importSecret)
	}, Info: func() Info { return Info{} }, Logf: logf})

	entry := func(conn, extra string) string {
		return `{"apply":true,"entries":[{"pos":1,"name":"norfolk-live","connection":"` + conn + `","database":"payroll","collection":"audit"` + extra + `}]}`
	}
	for _, c := range []struct {
		h    http.Handler
		args string
	}{
		{h, entry(saved.Label, "")},
		{h, entry(saved.Label, "")}, // already saved
		{h, entry("mongodb://u:"+importSecret+"@h:1/x", "")},
		{h, entry(saved.Label, `,"password":"`+importSecret+`"`)},
		{h, `{"apply":true,"password":"` + importSecret + `","entries":[]}`},
		{h, entry("no such connection "+importSecret, "")},
		{failing, entry("a", "")},
	} {
		r := op(t, c.h, "sources.import", c.args)
		if strings.Contains(r.Raw, importSecret) {
			t.Errorf("the secret is in an answer: %s", r.Raw)
		}
	}
	if logged.Len() == 0 {
		t.Log("the handler logged nothing")
	}
	if strings.Contains(logged.String(), importSecret) {
		t.Errorf("the secret is in the handler log: %s", logged.String())
	}
	if strings.Contains(std.String(), importSecret) {
		t.Errorf("the secret is in the standard log: %s", std.String())
	}
}

func TestInternalPOSTAllowlist(t *testing.T) {
	var seen []string
	dash := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		seen = append(seen, r.Method+" "+r.URL.RequestURI()+" "+r.Header.Get("Content-Type")+" "+string(b))
		_, _ = io.WriteString(w, `{}`)
	})
	post := NewInternalPOST(dash, caseToken)
	if st, _, err := post(context.Background(), "/api/sources/import-list", []byte(`{"a":1}`)); err != nil || st != 200 {
		t.Errorf("%d %v", st, err)
	}
	for _, p := range []string{"/api/sources/import-list/", "/api/sources/import-list?x=1", "/api/sources", "/api/sources/x", "/api/connections/remember", "/api/cases",
		"//api/sources/import-list", "http://x/api/sources/import-list", ""} {
		if _, _, err := post(context.Background(), p, nil); err == nil {
			t.Errorf("%q was allowed", p)
		}
	}
	if len(seen) != 1 || seen[0] != `POST /api/sources/import-list application/json {"a":1}` {
		t.Errorf("the handler saw %v", seen)
	}
	boom := NewInternalPOST(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("x") }), caseToken)
	if _, _, err := boom(context.Background(), importPath, nil); err == nil {
		t.Error("a panic was not turned into an error")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := post(ctx, importPath, nil); err == nil {
		t.Error("a cancelled call ran")
	}
}
