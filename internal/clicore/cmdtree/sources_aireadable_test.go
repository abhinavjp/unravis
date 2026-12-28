package cmdtree

import (
	"context"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"api-audit-explorer/internal/history"
	"api-audit-explorer/internal/keeper"
	"api-audit-explorer/internal/mcp"
)

// fakeMarkKeeper is a REAL keeper.Server (framing, error frames) over the in-memory listener, with handlers for ops.mark, ops.unmark, ops.marks
// and mongo.list that decode the real argument structs of the keeper. Like the real keeper, the two writes refuse a caller that is not elevated.
type fakeMarkKeeper struct {
	mu       sync.Mutex
	elevated bool
	notRun   bool
	wireErr  *keeper.WireError // every operation answers this
	marked   []keeper.OpsMarkArgs
	unmarked []string
	marks    keeper.OpsMarksReply
	links    []history.Recent
	calls    int
}

func (f *fakeMarkKeeper) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

func useFakeMarkKeeper(t *testing.T, f *fakeMarkKeeper) {
	t.Helper()
	l := keeper.NewMemoryListener()
	s := keeper.NewServer(keeper.ServerOptions{Log: keeper.NewAuditWriter(io.Discard), Limiter: keeper.NewRateLimiter(nil, 0)})
	enter := func(c *keeper.Call, write bool) error {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.calls++
		if f.wireErr != nil {
			return f.wireErr
		}
		if write && !c.Caller.Elevated {
			return &keeper.WireError{Code: keeper.CodeRefused, Message: aiReadableSentinel}
		}
		return nil
	}
	s.Handle(keeper.OpOpsMark, "write", time.Minute, func(_ context.Context, c *keeper.Call) (any, error) {
		var a keeper.OpsMarkArgs
		if err := c.Decode(&a); err != nil {
			return nil, err
		}
		if err := enter(c, true); err != nil {
			return nil, err
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		f.marked = append(f.marked, a)
		return keeper.OpsMarkReply{Generation: uint64(len(f.marked)) + 6}, nil
	})
	s.Handle(keeper.OpOpsUnmark, "write", time.Minute, func(_ context.Context, c *keeper.Call) (any, error) {
		var a keeper.IDArgs
		if err := c.Decode(&a); err != nil {
			return nil, err
		}
		if err := enter(c, true); err != nil {
			return nil, err
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		f.unmarked = append(f.unmarked, a.ID)
		return keeper.OpsMarkReply{Generation: 9}, nil
	})
	s.Handle(keeper.OpOpsMarks, "read", time.Minute, func(_ context.Context, c *keeper.Call) (any, error) {
		if err := enter(c, false); err != nil {
			return nil, err
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		return f.marks, nil
	})
	s.Handle(keeper.OpMongoList, "read", time.Minute, func(_ context.Context, c *keeper.Call) (any, error) {
		if err := enter(c, false); err != nil {
			return nil, err
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.links == nil {
			return []history.Recent{}, nil
		}
		return f.links, nil
	})
	ctx, cancel := context.WithCancel(context.Background())
	go func() { _ = s.Serve(ctx, l) }()
	if f.notRun {
		_ = l.Close()
	}
	cl := keeper.NewClient(l.Dialer(keeper.Caller{SID: "S-1-5-21-1-2-3-1001", Name: `PC\admin`, PID: 4242, Session: 1, Elevated: f.elevated}))
	old := aiReadableCall
	aiReadableCall = func(ctx context.Context, op string, args, out any) error { return cl.Call(ctx, op, args, out) }
	t.Cleanup(func() { aiReadableCall = old; cancel(); _ = l.Close() })
}

const aiReadableSentinel = "KEEPER-SENTINEL-do-not-print"

func TestAIReadableMarkSendsTheTypedArgsAndAnswersTheGeneration(t *testing.T) {
	f := &fakeMarkKeeper{elevated: true}
	useFakeMarkKeeper(t, f)
	r := run(t, nil, "sources", "ai-readable", "mark", "--source", "0a1b2c3d", "--database", "payroll", "--collection", "audit", "--ops", "slowest,analyze", "--ops", "stats", "-o", "json")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if len(f.marked) != 1 {
		t.Fatalf("marked = %+v", f.marked)
	}
	m := f.marked[0]
	if m.ID != "0a1b2c3d" || m.Database != "payroll" || m.Collection != "audit" || strings.Join(m.Ops, ",") != "slowest,analyze,stats" {
		t.Errorf("sent = %+v", m)
	}
	env := decode(t, r.out)
	if env["operation"] != "sources.aireadable.mark" {
		t.Errorf("operation = %v", env["operation"])
	}
	d := env["data"].(map[string]any)
	if d["marked"] != true || d["generation"] != float64(7) || d["source"] != "0a1b2c3d" || d["database"] != "payroll" || d["collection"] != "audit" {
		t.Errorf("data = %v", d)
	}
	if tb := run(t, nil, "sources", "ai-readable", "mark", "--source", "0a1b2c3d", "--database", "payroll", "--collection", "audit", "--ops", "stats"); tb.code != 0 || !strings.Contains(tb.out, "AI-readable") {
		t.Errorf("table: %+v", tb)
	}
}

func TestAIReadableUnmarkSendsTheIDAndAnUnknownLinkIsNotAnError(t *testing.T) {
	f := &fakeMarkKeeper{elevated: true}
	useFakeMarkKeeper(t, f)
	r := run(t, nil, "sources", "ai-readable", "unmark", "--source", "0a1b2c3d", "-o", "json")
	if r.code != 0 || len(f.unmarked) != 1 || f.unmarked[0] != "0a1b2c3d" {
		t.Fatalf("%+v unmarked=%v", r, f.unmarked)
	}
	d := decode(t, r.out)["data"].(map[string]any)
	if d["marked"] != false || d["generation"] != float64(9) {
		t.Errorf("data = %v", d)
	}
}

func TestAIReadableHostileFlagsAreRefusedBeforeAnyKeeperCall(t *testing.T) {
	base := func(over map[string]string) []string {
		m := map[string]string{"--source": "0a1b2c3d", "--database": "payroll", "--collection": "audit", "--ops": "stats"}
		for k, v := range over {
			m[k] = v
		}
		out := []string{"sources", "ai-readable", "mark"}
		for _, k := range []string{"--source", "--database", "--collection", "--ops"} {
			if v, ok := m[k]; ok && v != "\x00omit" {
				out = append(out, k, v)
			}
		}
		return append(out, "-o", "json")
	}
	const secret = "hunter2-password"
	cases := map[string][]string{
		"no source":             base(map[string]string{"--source": "\x00omit"}),
		"source with path":      base(map[string]string{"--source": "../../" + secret}),
		"source two dots":       base(map[string]string{"--source": "a..b"}),
		"source too long":       base(map[string]string{"--source": strings.Repeat("a", 65)}),
		"source with space":     base(map[string]string{"--source": "a b"}),
		"no database":           base(map[string]string{"--database": "\x00omit"}),
		"database dotted":       base(map[string]string{"--database": "a.b"}),
		"database with space":   base(map[string]string{"--database": "my db"}),
		"database address":      base(map[string]string{"--database": "mongodb://user:" + secret + "@host"}),
		"database at":           base(map[string]string{"--database": "user@" + secret}),
		"database too long":     base(map[string]string{"--database": strings.Repeat("d", 121)}),
		"database control":      base(map[string]string{"--database": "pay\nroll"}),
		"no collection":         base(map[string]string{"--collection": "\x00omit"}),
		"collection slash":      base(map[string]string{"--collection": "a/b"}),
		"collection backslash":  base(map[string]string{"--collection": `a\b`}),
		"collection too long":   base(map[string]string{"--collection": strings.Repeat("c", 121)}),
		"collection operator":   base(map[string]string{"--collection": "$cmd"}),
		"collection system":     base(map[string]string{"--collection": "System.Users"}),
		"collection leading sp": base(map[string]string{"--collection": " audit"}),
		"collection c1":         base(map[string]string{"--collection": "au" + "\u0085" + "dit"}),
		"collection bidi":       base(map[string]string{"--collection": "au" + "\u202e" + "dit"}),
		"no ops":                base(map[string]string{"--ops": "\x00omit"}),
		"unknown op":            base(map[string]string{"--ops": "find"}),
		"raw op":                base(map[string]string{"--ops": "stats," + secret}),
		"duplicate op":          base(map[string]string{"--ops": "stats,stats"}),
		"empty op":              base(map[string]string{"--ops": "stats,"}),
		"upper case op":         base(map[string]string{"--ops": "Stats"}),
		"request file":          append(base(nil), "--request", "x.json"),
		"output file":           append(base(nil), "--output-file", "x.json"),
	}
	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			f := &fakeMarkKeeper{elevated: true}
			useFakeMarkKeeper(t, f)
			r := run(t, nil, args...)
			if r.code != 2 {
				t.Fatalf("exit %d, want 2: %+v", r.code, r)
			}
			if r.out != "" || strings.Contains(r.err, secret) || strings.Contains(r.err, "payroll") {
				t.Errorf("the value was echoed or something was printed: %+v", r)
			}
			if f.callCount() != 0 {
				t.Errorf("the keeper was asked %d times", f.callCount())
			}
		})
	}
	// unmark
	for name, args := range map[string][]string{
		"unmark no source":    {"sources", "ai-readable", "unmark"},
		"unmark bad source":   {"sources", "ai-readable", "unmark", "--source", "x y"},
		"unmark long source":  {"sources", "ai-readable", "unmark", "--source", strings.Repeat("z", 65)},
		"unmark extra word":   {"sources", "ai-readable", "unmark", "--source", "ok1", "extra"},
		"list extra word":     {"sources", "ai-readable", "list", "extra"},
		"list request file":   {"sources", "ai-readable", "list", "--request", "x.json"},
		"unmark request file": {"sources", "ai-readable", "unmark", "--source", "ok1", "--request", "x.json"},
	} {
		t.Run(name, func(t *testing.T) {
			f := &fakeMarkKeeper{elevated: true}
			useFakeMarkKeeper(t, f)
			if r := run(t, nil, append(args, "-o", "json")...); r.code != 2 || f.callCount() != 0 {
				t.Errorf("exit %d, keeper calls %d: %+v", r.code, f.callCount(), r)
			}
		})
	}
}

func TestAIReadableKeeperRefusalsAreFixedWordsAndNeverTheKeepersText(t *testing.T) {
	markArgs := []string{"sources", "ai-readable", "mark", "--source", "0a1b2c3d", "--database", "payroll", "--collection", "audit", "--ops", "stats", "-o", "json"}
	cases := []struct {
		name     string
		args     []string
		f        *fakeMarkKeeper
		code     int
		errCode  string
		contains string
		retry    bool
	}{
		{name: "not elevated", args: markArgs, f: &fakeMarkKeeper{elevated: false}, code: 4, errCode: "PERMISSION_DENIED", contains: "administrator"},
		{name: "unmark not elevated", args: []string{"sources", "ai-readable", "unmark", "--source", "0a1b2c3d", "-o", "json"}, f: &fakeMarkKeeper{elevated: false}, code: 4, errCode: "PERMISSION_DENIED", contains: "administrator"},
		{name: "list refused", args: []string{"sources", "ai-readable", "list", "-o", "json"}, f: &fakeMarkKeeper{elevated: true, wireErr: &keeper.WireError{Code: keeper.CodeRefused, Message: aiReadableSentinel}}, code: 4, errCode: "PERMISSION_DENIED", contains: "does not serve"},
		{name: "not found", args: markArgs, f: &fakeMarkKeeper{elevated: true, wireErr: &keeper.WireError{Code: keeper.CodeNotFound, Message: aiReadableSentinel}}, code: 5, errCode: "NOT_FOUND", contains: "No saved MongoDB link"},
		{name: "full", args: markArgs, f: &fakeMarkKeeper{elevated: true, wireErr: &keeper.WireError{Code: keeper.CodeFull, Message: aiReadableSentinel}}, code: 2, errCode: "INVALID_ARGUMENT", contains: "At most 64"},
		{name: "invalid", args: markArgs, f: &fakeMarkKeeper{elevated: true, wireErr: &keeper.WireError{Code: keeper.CodeInvalid, Message: aiReadableSentinel}}, code: 2, errCode: "INVALID_ARGUMENT"},
		{name: "unavailable", args: markArgs, f: &fakeMarkKeeper{elevated: true, wireErr: &keeper.WireError{Code: keeper.CodeUnavailable, Message: aiReadableSentinel}}, code: 3, errCode: "UPSTREAM_UNAVAILABLE", retry: true, contains: "Nothing was changed"},
		{name: "corrupt", args: markArgs, f: &fakeMarkKeeper{elevated: true, wireErr: &keeper.WireError{Code: keeper.CodeCorrupt, Message: aiReadableSentinel}}, code: 3, errCode: "UPSTREAM_UNAVAILABLE", retry: true},
		{name: "unknown code with detail", args: markArgs, f: &fakeMarkKeeper{elevated: true, wireErr: &keeper.WireError{Code: keeper.CodeAudit, Message: aiReadableSentinel, Detail: []byte(`{"kinds":["x"]}`)}}, code: 1, errCode: "INTERNAL"},
		{name: "not running", args: markArgs, f: &fakeMarkKeeper{elevated: true, notRun: true}, code: 3, errCode: "UPSTREAM_UNAVAILABLE", retry: true, contains: "not running"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			useFakeMarkKeeper(t, c.f)
			r := run(t, nil, c.args...)
			if r.code != c.code {
				t.Fatalf("exit %d, want %d: %+v", r.code, c.code, r)
			}
			if r.out != "" || strings.Contains(r.err, aiReadableSentinel) || strings.Contains(r.err, "kinds") {
				t.Fatalf("the keeper's text was printed or something went to stdout: %+v", r)
			}
			ed := decode(t, r.err)["error"].(map[string]any)
			if ed["code"] != c.errCode || (ed["retryable"] == true) != c.retry {
				t.Errorf("error = %v", ed)
			}
			if c.contains != "" && !strings.Contains(ed["message"].(string), c.contains) {
				t.Errorf("message = %v", ed["message"])
			}
			if len(c.f.marked)+len(c.f.unmarked) != 0 {
				t.Errorf("a refused call changed something: %+v %+v", c.f.marked, c.f.unmarked)
			}
		})
	}
}

func TestAIReadableListJoinsLinksAndMarksAndShowsNothingElseOfALink(t *testing.T) {
	const pw = "hunter2-password"
	f := &fakeMarkKeeper{
		elevated: true,
		links: []history.Recent{
			{ID: "bbbb2222", Label: "Norfolk live password=" + pw, URI: "mongodb://svc:" + pw + "@db.example:27017", Username: "svc-" + pw, AuthSource: "admin", Collection: "audit", HasCredentials: true},
			{ID: "aaaa1111", Label: "UK-01\x1b[31m red", URI: "mongodb://uk01.example"},
			{ID: "cccc3333", Label: "Rewritten"},
		},
		marks: keeper.OpsMarksReply{Generation: 12, Marks: []keeper.OpsMarkInfo{
			{ID: "aaaa1111", Label: "UK-01", Database: "payroll", Collection: "audit", Ops: []string{"analyze", "stats"}, MarkedAt: time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC), Current: true},
			{ID: "cccc3333", Label: "Rewritten", Database: "d", Collection: "c", Ops: []string{"requests"}, MarkedAt: time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC), Current: false},
			{ID: "gone0000", Database: "d", Collection: "c", Ops: []string{"rollup"}, Current: false},
		}},
	}
	useFakeMarkKeeper(t, f)
	r := run(t, nil, "sources", "ai-readable", "list", "-o", "json")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	for _, bad := range []string{pw, "db.example", "uk01.example", "svc", "admin", "\x1b"} {
		if strings.Contains(r.out, bad) {
			t.Fatalf("%q was printed: %s", bad, r.out)
		}
	}
	env := decode(t, r.out)
	if env["operation"] != "sources.aireadable.list" || env["meta"].(map[string]any)["untrustedText"] != true {
		t.Errorf("envelope = %v", env)
	}
	d := env["data"].(map[string]any)
	if d["generation"] != float64(12) {
		t.Errorf("generation = %v", d["generation"])
	}
	links := d["links"].([]any)
	if len(links) != 4 {
		t.Fatalf("links = %v", links)
	}
	byID := map[string]map[string]any{}
	order := []string{}
	for _, l := range links {
		m := l.(map[string]any)
		byID[m["id"].(string)] = m
		order = append(order, m["id"].(string))
	}
	if strings.Join(order, ",") != "aaaa1111,bbbb2222,cccc3333,gone0000" {
		t.Errorf("order = %v", order)
	}
	if a := byID["aaaa1111"]; a["marked"] != true || a["current"] != true || a["database"] != "payroll" || a["markedAt"] != "2026-12-06T09:00:00Z" {
		t.Errorf("aaaa1111 = %v", a)
	}
	if b := byID["bbbb2222"]; b["marked"] != false || b["current"] != false || b["database"] != nil {
		t.Errorf("bbbb2222 = %v", b)
	}
	if c := byID["cccc3333"]; c["marked"] != true || c["current"] != false {
		t.Errorf("cccc3333 = %v", c)
	}
	if g := byID["gone0000"]; g["marked"] != true || g["current"] != false {
		t.Errorf("gone0000 = %v", g)
	}
	tb := run(t, nil, "sources", "ai-readable", "list")
	if tb.code != 0 || !strings.Contains(tb.out, "AI-READABLE") || !strings.Contains(tb.out, "mark it again") || strings.Contains(tb.out, pw) {
		t.Errorf("table: %+v", tb)
	}
}

func TestAIReadableListWithNoLinksIsAnEmptyList(t *testing.T) {
	useFakeMarkKeeper(t, &fakeMarkKeeper{elevated: false})
	r := run(t, nil, "sources", "ai-readable", "list", "-o", "json")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if l, ok := decode(t, r.out)["data"].(map[string]any)["links"].([]any); !ok || len(l) != 0 {
		t.Errorf("links = %v", l)
	}
}

// Marking changes which saved logins an AI may use, so no AI door may reach it: no MCP tool, and every surface but the person's command line is
// denied in the matrix (the golden table of internal/clicap pins every cell).
// No Go file outside the keeper and this command package may name the policy-writing operations: a new door (an MCP tool, a Code mode binding,
// a server route) would have to change this test, and so be seen in review.
var policyWrite = regexp.MustCompile(`\bOpOps(Mark|Unmark)\b`)

func TestOnlyTheCommandAndTheKeeperNameThePolicyWrites(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	var bad []string
	scanned := 0
	for _, dir := range []string{"internal", "cmd"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !strings.HasSuffix(path, ".go") {
				return nil
			}
			slash := filepath.ToSlash(path)
			// internal/aireadable is the screen's elevated helper (BL-1007): it writes only after the Windows prompt and its own Yes box, and
			// only the program's helper argument may run it (checked below).
			if strings.Contains(slash, "/internal/keeper/") || strings.Contains(slash, "/internal/clicore/cmdtree/") || strings.Contains(slash, "/internal/aireadable/") {
				return nil
			}
			b, rerr := os.ReadFile(path) //nolint:gosec,nolintlint // a source file of this repository
			if rerr != nil {
				return rerr
			}
			scanned++
			for _, use := range helperUses(t, path, b) {
				if !helperUseAllowed(slash, use) {
					bad = append(bad, slash+" uses aireadable."+use)
				}
			}
			// OpOpsMarks (the list) is a read; the two writes are OpOpsMark and OpOpsUnmark.
			if policyWrite.MatchString(string(b)) || strings.Contains(string(b), `"ops.mark"`) || strings.Contains(string(b), `"ops.unmark"`) {
				bad = append(bad, slash)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if scanned < 200 {
		t.Fatalf("the scan looked at only %d files: the path to the repository root is wrong", scanned)
	}
	if len(bad) > 0 {
		t.Errorf("these files name the policy-writing keeper operations, which only the person's command may call: %v", bad)
	}
}

// helperUses lists what a file takes from internal/aireadable that can start or be the policy write: Apply and Flag, under any import
// name, called or only referred to, and the flag written out as text.
func helperUses(t *testing.T, path string, src []byte) []string {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), path, src, 0)
	if err != nil {
		t.Fatal(err)
	}
	name, out := "", []string{}
	for _, imp := range f.Imports {
		if imp.Path.Value != `"api-audit-explorer/internal/aireadable"` {
			continue
		}
		switch {
		case imp.Name == nil:
			name = "aireadable"
		case imp.Name.Name == ".":
			out = append(out, "Apply", "Flag") // unqualified uses cannot be told apart
		default:
			name = imp.Name.Name
		}
	}
	ast.Inspect(f, func(n ast.Node) bool {
		switch v := n.(type) {
		case *ast.SelectorExpr:
			if x, ok := v.X.(*ast.Ident); ok && name != "" && x.Name == name && (v.Sel.Name == "Apply" || v.Sel.Name == "Flag") {
				out = append(out, v.Sel.Name)
			}
		case *ast.BasicLit:
			if strings.Contains(v.Value, "--ai-readable-helper") {
				out = append(out, "Flag")
			}
		}
		return true
	})
	return out
}

func helperUseAllowed(slash, use string) bool {
	allowed := map[string][]string{
		"Apply": {"/cmd/audit-explorer/aireadablehelper.go"},
		// main starts the helper; the server hands the flag to the guarded elevator. Tests stand in for both.
		"Flag": {"/cmd/audit-explorer/main.go", "/internal/server/aireadable.go", "/internal/server/aireadable_test.go"},
	}
	return slices.ContainsFunc(allowed[use], func(s string) bool { return strings.HasSuffix(slash, s) })
}

func TestTheHelperGuardSeesAliasesAndValues(t *testing.T) {
	const imp = "package x\nimport %s \"api-audit-explorer/internal/aireadable\"\n"
	for name, src := range map[string]string{
		"alias":  fmt.Sprintf(imp, "ar") + "func f() { ar.Apply(nil, ar.Request{}, nil, nil) }",
		"value":  fmt.Sprintf(imp, "") + "var g = aireadable.Apply",
		"flag":   fmt.Sprintf(imp, "ar") + "var a = []string{ar.Flag}",
		"dot":    fmt.Sprintf(imp, ".") + "var g = Apply",
		"string": "package x\nvar a = \"--ai-readable-helper\"",
	} {
		uses := helperUses(t, name+".go", []byte(src))
		if len(uses) == 0 || helperUseAllowed("/internal/mcp/x.go", uses[0]) {
			t.Errorf("%s was not caught: %v", name, uses)
		}
	}
}

func TestAIReadableIsNotAnMCPToolAndTheHelpSaysWhy(t *testing.T) {
	for _, tool := range mcp.Catalog() {
		name, _ := tool["name"].(string)
		if strings.Contains(name, "aireadable") || strings.Contains(name, "ai_readable") || strings.Contains(name, "mark") {
			t.Errorf("the MCP tool %q must not exist: marking is for a person", name)
		}
	}
	g := run(t, nil, "sources", "ai-readable", "--help")
	for _, want := range []string{"administrator", "ops live", "not an AI tool", "never takes", "list", "mark", "unmark"} {
		if !strings.Contains(g.out, want) {
			t.Errorf("group help lacks %q", want)
		}
	}
	r := run(t, nil, "sources", "ai-readable", "mark", "--help")
	for _, want := range []string{"--source", "--database", "--collection", "--ops", "analyze", "Exit codes", "Run as administrator"} {
		if !strings.Contains(r.out, want) {
			t.Errorf("mark help lacks %q", want)
		}
	}
}
