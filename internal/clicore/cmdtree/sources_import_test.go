package cmdtree

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/audit"
	"api-audit-explorer/internal/casestore/storetest"
	"api-audit-explorer/internal/clisrv"
	hist "api-audit-explorer/internal/history"
	"api-audit-explorer/internal/mcp"
	dashboard "api-audit-explorer/internal/server"
	"api-audit-explorer/internal/sourcelinks"
)

// winok: temp folders and in-memory handlers only, no sleeps.

// The bulk source import runs the real command line, the real handler and the real dashboard handler with real (temp-folder) stores for
// saved connections and source links. Built, not live-verified: no real MongoDB and no real app were involved.

const importSecret = "S3NTINEL-pa55w0rd-value"

type importRig struct {
	o     *owner
	links *sourcelinks.Store
	label string
	dir   string
}

func newImportRig(t *testing.T) *importRig {
	t.Helper()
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
	dash := dashboard.New(audit.NewDemo(time.Now().UTC()), nil, ownerToken, false, dashboard.WithHistory(store), dashboard.WithSourceLinks(links))
	backend := clisrv.MCPBackend(mcp.NewLocal(dash, ownerToken, mcp.WithIdentifiers(true)))
	return &importRig{o: newOwner(t, backend, withPost(clisrv.NewInternalPOST(dash, ownerToken))), links: links, label: saved.Label, dir: dir}
}

func (r *importRig) file(t *testing.T, text string) string {
	t.Helper()
	p := filepath.Join(r.dir, "list.json")
	if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func (r *importRig) entry(name, collection string) string {
	return `{"name":"` + name + `","connection":"` + r.label + `","database":"payroll","collection":"` + collection + `"}`
}

func (r *importRig) linkCount(t *testing.T) int {
	t.Helper()
	l, err := r.links.List()
	if err != nil {
		t.Fatal(err)
	}
	return len(l)
}

func noSecret(t *testing.T, what string, rs ...result) {
	t.Helper()
	for _, r := range rs {
		if strings.Contains(r.out, importSecret) || strings.Contains(r.err, importSecret) {
			t.Errorf("%s: the secret is in the output: %q %q", what, r.out, r.err)
		}
	}
}

func statuses(t *testing.T, r result) []string {
	t.Helper()
	var out []string
	for _, x := range decode(t, r.out)["data"].(map[string]any)["results"].([]any) {
		out = append(out, x.(map[string]any)["status"].(string))
	}
	return out
}

// A dry run saves nothing and ends with 6; --yes saves and ends with 0; the same file again says already-saved and ends with 0.
func TestSourcesImportListDryRunApplyAndRepeat(t *testing.T) {
	r := newImportRig(t)
	list := r.file(t, `[`+r.entry("norfolk-live", "audit")+`,`+r.entry("norfolk-two", "audit2")+`]`)

	dry := r.o.run("sources", "import-list", "--file", list)
	if dry.code != 6 || !strings.Contains(dry.out, "valid") || !strings.Contains(dry.out, "Dry run: nothing was saved. 2 would be saved") {
		t.Fatalf("dry run: %+v", dry)
	}
	if n := r.linkCount(t); n != 0 {
		t.Fatalf("a dry run saved %d links", n)
	}
	if ops := r.o.opsSeen(); len(ops) != 1 || ops[0]["op"] != "sources.import" {
		t.Errorf("ops: %v", ops)
	}

	apply := r.o.run("sources", "import-list", "--file", list, "--yes", "-o", "json")
	if apply.code != 0 {
		t.Fatalf("apply: %+v", apply)
	}
	if got := statuses(t, apply); len(got) != 2 || got[0] != "saved" || got[1] != "saved" {
		t.Errorf("statuses: %v", got)
	}
	if d := data(t, apply); d["applied"] != true || d["links"].(float64) != 2 || d["maxLinks"].(float64) != 64 || d["maxOpen"].(float64) != 8 {
		t.Errorf("data: %v", d)
	}
	if n := r.linkCount(t); n != 2 {
		t.Fatalf("saved links: %d", n)
	}

	again := r.o.run("sources", "import-list", "--file", list, "--yes")
	if again.code != 0 || strings.Count(again.out, "already-saved") != 2 || !strings.Contains(again.out, "Nothing was opened") {
		t.Errorf("repeat: %+v", again)
	}
	if n := r.linkCount(t); n != 2 {
		t.Errorf("a repeat changed the links: %d", n)
	}
	noSecret(t, "runs", dry, apply, again)
}

// One bad entry does not stop the others, every line of the file has a line of output, and the exit code says some were refused.
func TestSourcesImportListOneBadEntryDoesNotStopTheRest(t *testing.T) {
	r := newImportRig(t)
	list := r.file(t, `{"sources":[`+r.entry("norfolk-live", "audit")+`,`+
		`{"name":"Bad Name","connection":"`+r.label+`","database":"payroll","collection":"x"},`+
		`{"name":"ghost-source","connection":"No such connection","database":"payroll","collection":"y"},`+
		r.entry("norfolk-two", "audit2")+`]}`)

	dry := r.o.run("sources", "import-list", "--file", list, "-o", "json")
	if dry.code != 7 {
		t.Fatalf("dry run: %+v", dry)
	}
	if got := strings.Join(statuses(t, dry), ","); got != "valid,invalid,unknown-connection,valid" {
		t.Errorf("dry statuses: %s", got)
	}
	if r.linkCount(t) != 0 {
		t.Fatal("a dry run saved links")
	}
	apply := r.o.run("sources", "import-list", "--file", list, "--yes", "-o", "json")
	if apply.code != 7 {
		t.Fatalf("apply: %+v", apply)
	}
	if got := strings.Join(statuses(t, apply), ","); got != "saved,invalid,unknown-connection,saved" {
		t.Errorf("apply statuses: %s", got)
	}
	if n := r.linkCount(t); n != 2 {
		t.Errorf("the good entries were not saved: %d", n)
	}
	if m := decode(t, apply.out)["meta"].(map[string]any); m["coverage"] != "partial" {
		t.Errorf("meta: %v", m)
	}
	table := r.o.run("sources", "import-list", "--file", list)
	for _, want := range []string{"POS", "NAME", "STATUS", "DETAIL", "ghost-source", "already-saved"} {
		if !strings.Contains(table.out, want) {
			t.Errorf("table lacks %q:\n%s", want, table.out)
		}
	}
	if table.code != 7 {
		t.Errorf("table: %+v", table)
	}
	noSecret(t, "runs", dry, apply, table)
}

// A file that holds a password, or any secret-like field, is refused whole with exit 2 before anything reaches the app, and the value is
// never printed. An address in the connection field is an entry problem that is not forwarded.
func TestSourcesImportListRefusesSecretsAndNeverEchoes(t *testing.T) {
	r := newImportRig(t)
	for name, text := range map[string]string{
		"password field": `[{"name":"norfolk-live","connection":"` + r.label + `","database":"d","collection":"c","password":"` + importSecret + `"}]`,
		"nested token":   `{"sources":[{"name":"norfolk-live","connection":"x","database":"d","collection":"c","options":{"apiToken":"` + importSecret + `"}}]}`,
		"uri field":      `[{"name":"norfolk-live","uri":"mongodb://u:` + importSecret + `@h:1/x","database":"d","collection":"c"}]`,
		"spaced key":     `[{"name":"norfolk-live","connection":"x","database":"d","collection":"c","Pass Word":"` + importSecret + `"}]`,
	} {
		res := r.o.run("sources", "import-list", "--file", r.file(t, text), "--yes", "-o", "json")
		if res.code != 2 || !strings.Contains(res.err, "INVALID_ARGUMENT") {
			t.Errorf("%s: %+v", name, res)
		}
		noSecret(t, name, res)
	}
	if ops := r.o.opsSeen(); len(ops) != 0 {
		t.Errorf("a refused file reached the app: %v", ops)
	}
	if r.linkCount(t) != 0 {
		t.Error("a refused file saved a link")
	}

	addr := r.file(t, `[{"name":"norfolk-live","connection":"mongodb://u:`+importSecret+`@h:1/x","database":"d","collection":"c"}]`)
	res := r.o.run("sources", "import-list", "--file", addr, "--yes", "-o", "json")
	if res.code != 7 || strings.Join(statuses(t, res), ",") != "invalid" {
		t.Errorf("address: %+v", res)
	}
	noSecret(t, "address", res)
	if ops := r.o.opsSeen(); len(ops) != 0 {
		t.Errorf("an address was forwarded: %v", ops)
	}
}

// A name that fails the source-name rule is blanked everywhere: the table shows "-", the JSON result has an empty name, and the value is
// not printed, whether the refusal happened here or on the app's side.
func TestSourcesImportListNeverEchoesAnInvalidName(t *testing.T) {
	r := newImportRig(t)
	bad := "mongodb://reader:" + importSecret + "@h"
	list := r.file(t, `[`+r.entry("norfolk-live", "audit")+`,`+r.entry(bad, "audit2")+`,`+
		`{"name":"`+bad+`","connection":"`+r.label+`","database":"mongodb://u:x@h","collection":"z"}]`)
	for _, args := range [][]string{{"-o", "json"}, {}, {"--yes", "-o", "json"}} {
		res := r.o.run(append([]string{"sources", "import-list", "--file", list}, args...)...)
		if res.code != 7 {
			t.Errorf("%v: %+v", args, res)
		}
		noSecret(t, strings.Join(args, " "), res)
		if strings.Contains(res.out, "mongodb://") || strings.Contains(res.err, "mongodb://") {
			t.Errorf("%v: an address was printed: %q", args, res.out)
		}
	}
	res := r.o.run("sources", "import-list", "--file", list, "-o", "json")
	for _, x := range decode(t, res.out)["data"].(map[string]any)["results"].([]any) {
		line := x.(map[string]any)
		if line["status"] == "invalid" && line["name"] != "" {
			t.Errorf("an invalid entry kept its name: %v", line)
		}
	}
}

func TestSourcesImportListUsageErrors(t *testing.T) {
	r := newImportRig(t)
	list := r.file(t, `[`+r.entry("norfolk-live", "audit")+`]`)
	missing := filepath.Join(r.dir, "nope.json")
	for name, args := range map[string][]string{
		"no file":         {"sources", "import-list"},
		"missing file":    {"sources", "import-list", "--file", missing},
		"a folder":        {"sources", "import-list", "--file", r.dir},
		"request flag":    {"sources", "import-list", "--file", list, "--request", list},
		"positional":      {"sources", "import-list", "--file", list, "extra"},
		"empty file":      {"sources", "import-list", "--file", r.file(t, ``)},
		"empty list":      {"sources", "import-list", "--file", r.file(t, `[]`)},
		"not json":        {"sources", "import-list", "--file", r.file(t, `name,connection`)},
		"unknown field":   {"sources", "import-list", "--file", r.file(t, `[{"name":"norfolk-live","wat":1}]`)},
		"wrong json type": {"sources", "import-list", "--file", r.file(t, `{"sources":5}`)},
	} {
		res := r.o.run(args...)
		if res.code != 2 {
			t.Errorf("%s: %+v", name, res)
		}
		if strings.Contains(res.err, r.dir) || strings.Contains(res.out, r.dir) {
			t.Errorf("%s: the path is repeated: %q", name, res.err)
		}
	}
	if len(r.o.opsSeen()) != 0 {
		t.Error("a usage error reached the app")
	}
}

func TestSourcesImportListNeedsTheApp(t *testing.T) {
	r := newImportRig(t)
	r.o.down()
	list := r.file(t, `[`+r.entry("norfolk-live", "audit")+`]`)
	res := r.o.run("sources", "import-list", "--file", list, "--yes", "-o", "json")
	if res.code != 3 || !strings.Contains(res.err, "APP_NOT_RUNNING") {
		t.Errorf("%+v", res)
	}
}

// An owner build with no write path says so with a fixed message, and nothing is saved.
func TestSourcesImportListWithoutAWritePath(t *testing.T) {
	dash := dashboard.New(audit.NewDemo(time.Now().UTC()), nil, ownerToken, false)
	o := newOwner(t, clisrv.MCPBackend(mcp.NewLocal(dash, ownerToken)))
	p := filepath.Join(t.TempDir(), "list.json")
	if err := os.WriteFile(p, []byte(`[{"name":"norfolk-live","connection":"a","database":"d","collection":"c"}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	res := o.run("sources", "import-list", "--file", p, "--yes", "-o", "json")
	if res.code != 3 || !strings.Contains(res.err, "ENDPOINT_UNAVAILABLE") {
		t.Errorf("%+v", res)
	}
}

// TestBL962BulkSourceImport is the named proof of BL-962 for the completeness gate: dry run, apply, repeat, one bad entry, secret
// refusal, usage errors, no app and no write path, through the real command line, handler and dashboard handler.
// Built, not live-verified: no real MongoDB and no real app.
func TestBL962BulkSourceImport(t *testing.T) {
	for name, fn := range map[string]func(*testing.T){
		"dry run, apply, repeat": TestSourcesImportListDryRunApplyAndRepeat,
		"one bad entry":          TestSourcesImportListOneBadEntryDoesNotStopTheRest,
		"secrets refused":        TestSourcesImportListRefusesSecretsAndNeverEchoes,
		"usage errors":           TestSourcesImportListUsageErrors,
		"app not running":        TestSourcesImportListNeedsTheApp,
		"no write path":          TestSourcesImportListWithoutAWritePath,
		"help":                   TestSourcesImportListHelpIsTheManual,
	} {
		t.Run(name, fn)
	}
}

// --help is the whole manual: the file format, the columns, the limits, the exit codes and an example.
func TestSourcesImportListHelpIsTheManual(t *testing.T) {
	res := run(t, nil, "sources", "import-list", "--help")
	if res.code != 0 {
		t.Fatalf("%+v", res)
	}
	for _, want := range []string{"--file", "--yes", "dry run", "never holds a password", "POS", "STATUS", "already-saved", "capacity", "100 entries", "64", "40 saved connections", "8 sources", "EXIT CODES", "unravis sources import-list --file"} {
		if !strings.Contains(res.out, want) {
			t.Errorf("help lacks %q", want)
		}
	}
}
