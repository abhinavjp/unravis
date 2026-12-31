package capabilities

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"api-audit-explorer/internal/capdata"
	"api-audit-explorer/internal/clicore/cmdtree"
	"api-audit-explorer/internal/codemode/bindings"
	"api-audit-explorer/internal/mcp"
)

// These tests are the guard against drift: the manifest is generated from the real code, and every committed copy of it (the embedded
// capabilities.json and llms.txt, docs/llms.txt, the MCP guide answer, the output of `unravis capabilities`) must equal what the generator
// makes now. When a tool, a command or a binding changes they fail with the one command that fixes them.

const fixHint = "run: go test ./internal/capabilities -run TestUpdateGolden -update   and   UPDATE_GOLDEN=1 go test ./internal/clicore/cmdtree -run ParityCompareAndFollowUps"

func lf(s string) string { return strings.ReplaceAll(s, "\r\n", "\n") }

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func sameSet(t *testing.T, what string, got, want []string) {
	t.Helper()
	g, w := append([]string(nil), got...), append([]string(nil), want...)
	sort.Strings(g)
	sort.Strings(w)
	if strings.Join(g, "\n") != strings.Join(w, "\n") {
		t.Errorf("%s differ.\n  manifest/table: %v\n  real code:      %v", what, g, w)
	}
}

// ---- golden -------------------------------------------------------------------------------------------------------------------

func TestManifestEqualsCommittedGolden(t *testing.T) {
	js, err := JSON(build(t))
	if err != nil {
		t.Fatal(err)
	}
	if string(js) != string(capdata.JSON()) {
		t.Fatalf("internal/capdata/capabilities.json is not what the generator makes from the real code.\n%s", fixHint)
	}
	var m Manifest
	if err := json.Unmarshal(capdata.JSON(), &m); err != nil || m.SchemaVersion != SchemaVersion {
		t.Fatalf("capabilities.json: schemaVersion %d (want %d), err %v", m.SchemaVersion, SchemaVersion, err)
	}
}

func TestLLMSFilesEqualTheGenerator(t *testing.T) {
	want := LLMS(build(t))
	if capdata.LLMS() != want {
		t.Fatalf("internal/capdata/llms.txt is not the generator output.\n%s", fixHint)
	}
	raw, err := os.ReadFile(filepath.Join(repoRoot(t), "docs", "llms.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if lf(string(raw)) != want {
		t.Fatalf("docs/llms.txt is not the generator output.\n%s", fixHint)
	}
	n := strings.Count(want, "\n")
	if n > MaxLLMSLines {
		t.Errorf("llms.txt has %d lines, the limit is %d", n, MaxLLMSLines)
	}
	if strings.Contains(want, "\r") {
		t.Error("llms.txt has a carriage return")
	}
}

// ---- coverage, both ways ------------------------------------------------------------------------------------------------------

// serveToolsList asks a real in-memory stdio MCP server (the same loop `unravis.exe --mcp` runs) for its tool list and the guide.
func serveToolsList(t *testing.T) (names []string, guide string) {
	t.Helper()
	input, clientInput := io.Pipe()
	clientOutput, output := io.Pipe()
	b, err := mcp.New(18765, mcp.WithToken("test-session-token-0123456789abcdef"))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { _ = b.Serve(ctx, input, output); _ = output.Close(); close(done) }()
	defer func() { cancel(); _ = clientInput.Close(); <-done }()
	sc := bufio.NewScanner(clientOutput)
	sc.Buffer(make([]byte, 1<<20), 8<<20)
	send := func(msg string) map[string]any {
		t.Helper()
		if _, err := io.WriteString(clientInput, msg+"\n"); err != nil {
			t.Fatal(err)
		}
		if !sc.Scan() {
			t.Fatal("no MCP response")
		}
		var resp map[string]any
		if err := json.Unmarshal(sc.Bytes(), &resp); err != nil {
			t.Fatalf("not protocol output: %v", err)
		}
		return resp
	}
	send(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"drift-test","version":"1"}}}`)
	_, _ = io.WriteString(clientInput, `{"jsonrpc":"2.0","method":"notifications/initialized"}`+"\n")
	listed := send(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)
	for _, it := range listed["result"].(map[string]any)["tools"].([]any) {
		names = append(names, it.(map[string]any)["name"].(string))
	}
	call := send(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"audit_get_guide","arguments":{}}}`)
	res := call["result"].(map[string]any)
	if sc, ok := res["structuredContent"].(map[string]any); ok {
		guide, _ = sc["guide"].(string)
	}
	return names, guide
}

func TestEveryMCPToolIsInTheManifestAndBack(t *testing.T) {
	m := build(t)
	var manifestNames, registry []string
	for _, tl := range m.MCP.Tools {
		manifestNames = append(manifestNames, tl.Name)
	}
	for _, bt := range mcp.BindingTools() {
		registry = append(registry, bt.Name)
	}
	sameSet(t, "MCP tools (manifest vs registry)", manifestNames, registry)
	sameSet(t, "MCP tools (curated table vs registry)", sortedKeys(toolDocs), registry)

	served, _ := serveToolsList(t)
	sameSet(t, "MCP tools (manifest vs a real tools/list over stdio)", manifestNames, served)
}

func TestMCPGuideAnswerCarriesTheManifestText(t *testing.T) {
	_, guide := serveToolsList(t)
	if guide == "" {
		t.Skip("the guide answer has no structured copy in this build")
	}
	if !strings.Contains(guide, LLMS(build(t))) {
		t.Fatalf("audit_get_guide does not carry the generated llms text.\n%s", fixHint)
	}
}

func TestEveryCommandIsInTheManifestAndBack(t *testing.T) {
	m := build(t)
	var manifestAll, manifestLeaf, treeAll, treeLeaf []string
	for _, c := range m.CLI.Commands {
		manifestAll = append(manifestAll, c.Path)
		if !c.Group {
			manifestLeaf = append(manifestLeaf, c.Path)
		}
	}
	for _, c := range cmdtree.Commands() {
		treeAll = append(treeAll, c.Path)
		if !c.Group {
			treeLeaf = append(treeLeaf, c.Path)
		}
	}
	sameSet(t, "commands (manifest vs command tree)", manifestAll, treeAll)
	sameSet(t, "commands (curated table vs command tree)", sortedKeys(cmdDocs), treeLeaf)
	sameSet(t, "commands (manifest vs tree, without groups)", manifestLeaf, treeLeaf)

	// And against the command a person or an AI actually runs: `unravis help --json`.
	var out bytes.Buffer
	code := cmdtree.Run(context.Background(), []string{"help", "--json"}, cmdtree.IO{
		In: strings.NewReader(""), Out: &out, Err: io.Discard,
		Getenv: func(string) string { return "" },
		Exe:    func() (string, error) { return filepath.Abs(filepath.Join("x", "bin", "unravis.exe")) },
	})
	if code != 0 {
		t.Fatalf("help --json exited %d", code)
	}
	var env struct {
		Data struct {
			Commands []struct {
				Path string `json:"path"`
			} `json:"commands"`
		} `json:"data"`
	}
	if err := json.Unmarshal(out.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	var helped []string
	for _, c := range env.Data.Commands {
		helped = append(helped, c.Path)
	}
	sameSet(t, "commands (manifest vs unravis help --json)", manifestAll, helped)
}

func TestEveryCodeModeBindingIsInTheManifestAndBack(t *testing.T) {
	m := build(t)
	var inManifest, tools []string
	for _, b := range m.CodeMode.Bindings {
		inManifest = append(inManifest, b.Tool)
		if b.Name != bindings.Namespace+"."+b.Tool {
			t.Errorf("binding %q is not %s.%s", b.Name, bindings.Namespace, b.Tool)
		}
	}
	for _, bt := range mcp.BindingTools() {
		tools = append(tools, bt.Name)
	}
	res, err := bindings.Types()
	if err != nil {
		t.Fatal(err)
	}
	var declared []string
	for _, f := range dtsFunction.FindAllStringSubmatch(res.DTS, -1) {
		declared = append(declared, f[1])
	}
	sameSet(t, "code mode functions (manifest vs the declarations a script is written against)", inManifest, declared)
	sameSet(t, "code mode functions (declarations vs MCP tools)", declared, tools)
	for _, tl := range m.MCP.Tools {
		if tl.CodeMode != bindings.Namespace+"."+tl.Name {
			t.Errorf("tool %s names the code mode function %q", tl.Name, tl.CodeMode)
		}
	}
	sameSet(t, "code mode over MCP tools", m.CodeMode.MCPTools, []string{"unravis_execute", "unravis_types"})
	for _, name := range m.CodeMode.MCPTools {
		for _, tl := range m.MCP.Tools {
			if tl.Name == name {
				t.Errorf("%s is not advertised in tools/list, but the manifest lists it as a tool", name)
			}
		}
	}
}

func TestCodeModeLimitsAreTheRealConstants(t *testing.T) {
	m := build(t)
	all := strings.Join(m.CodeMode.Limits, "\n")
	for _, want := range []string{
		"at most " + itoa(bindings.MaxCalls) + " tool calls",
		itoa(bindings.MaxInFlight) + " at the same time",
		itoa(bindings.MaxResultBytes>>10) + " KiB for each call result",
		itoa(bindings.MaxLogBytes>>10) + " KiB of console output",
		itoa(bindings.RunCapSeconds) + " seconds for the whole run",
		"--timeout-ms " + itoa(mcp.ExecuteMinTimeoutMS) + " to " + itoa(mcp.ExecuteMaxTimeoutMS),
	} {
		if !strings.Contains(all, want) {
			t.Errorf("code mode limits do not say %q:\n%s", want, all)
		}
	}
	if m.MCP.AnswerLimitKiB != mcp.FrameBudget>>10 {
		t.Errorf("answer limit %d KiB, the frame budget is %d", m.MCP.AnswerLimitKiB, mcp.FrameBudget>>10)
	}
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}

// ---- the table is in lockstep with the code ----------------------------------------------------------------------------------

func TestToolExamplesFitTheInputSchemas(t *testing.T) {
	m := build(t)
	schemas := map[string]*jsonschema.Schema{}
	for _, bt := range mcp.BindingTools() {
		raw, _ := json.Marshal(bt.Input)
		doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		c := jsonschema.NewCompiler()
		c.AssertFormat()
		if err := c.AddResource("mem:///in.json", doc); err != nil {
			t.Fatal(err)
		}
		sc, err := c.Compile("mem:///in.json")
		if err != nil {
			t.Fatalf("%s: input schema does not compile: %v", bt.Name, err)
		}
		schemas[bt.Name] = sc
	}
	for _, tl := range m.MCP.Tools {
		doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(tl.Example))
		if err != nil {
			t.Errorf("%s: example is not JSON: %v", tl.Name, err)
			continue
		}
		if err := schemas[tl.Name].Validate(doc); err != nil {
			t.Errorf("%s: the example does not fit the tool's input schema: %v", tl.Name, err)
		}
		// Every required argument of the schema appears in the example.
		var ex map[string]any
		_ = json.Unmarshal(tl.Example, &ex)
		for _, a := range tl.Args {
			if a.Required && !strings.Contains(a.Name, ".") {
				if _, ok := ex[a.Name]; !ok {
					t.Errorf("%s: the example leaves out the required argument %s", tl.Name, a.Name)
				}
			}
		}
	}
}

func TestToolFlagsMatchTheRegistry(t *testing.T) {
	m := build(t)
	byName := map[string]mcp.BindingTool{}
	for _, bt := range mcp.BindingTools() {
		byName[bt.Name] = bt
	}
	for _, tl := range m.MCP.Tools {
		bt := byName[tl.Name]
		if tl.ReadOnly != bt.ReadOnly || !tl.ReadOnly {
			t.Errorf("%s: readOnly %v in the manifest, %v in the registry (every tool must be read-only)", tl.Name, tl.ReadOnly, bt.ReadOnly)
		}
		wantData := "cached"
		if strings.HasPrefix(bt.Description, "Live query.") {
			wantData = "live"
		}
		if tl.Data != wantData {
			t.Errorf("%s: data %q, the description says %q", tl.Name, tl.Data, wantData)
		}
		hasApp := false
		for _, n := range tl.Needs {
			hasApp = hasApp || n == "app"
		}
		// A live tool, or one that lists the sources, asks the running app.
		// The logs and diag tools (BL-1022) read the log files themselves and work when the app is down: that is what they are for.
		if tl.Data == "live" && !hasApp && !strings.HasPrefix(tl.Name, "logs_") && !strings.HasPrefix(tl.Name, "diag_") &&
			// The connection probes run in the tool's own process on the recorder's server, with no app.
			tl.Name != "blackbox_probe_connections" {
			t.Errorf("%s reads live data but does not say it needs the app", tl.Name)
		}
		if tl.Summary == "" || strings.ContainsAny(tl.Summary, "\n") {
			t.Errorf("%s: the summary must be one line", tl.Name)
		}
	}
}

var cliFlag = regexp.MustCompile(`^--?[A-Za-z][A-Za-z-]*$`)

func TestCommandExamplesUseRealCommandsAndOptions(t *testing.T) {
	m := build(t)
	global := map[string]bool{"-o": true}
	for _, f := range cmdtree.GlobalFlags() {
		global["--"+f.Name] = true
	}
	for _, c := range m.CLI.Commands {
		if c.Group {
			continue
		}
		words := strings.Fields(c.Example)
		path := strings.Fields(c.Path)
		if len(words) < 1+len(path) || words[0] != "unravis" || strings.Join(words[1:1+len(path)], " ") != c.Path {
			t.Errorf("%s: the example %q does not start with unravis %s", c.Path, c.Example, c.Path)
			continue
		}
		own := map[string]Arg{}
		for _, a := range c.Args {
			own[a.Name] = a
		}
		used := map[string]bool{}
		for _, w := range words[1+len(path):] {
			if !cliFlag.MatchString(w) {
				continue
			}
			used[w] = true
			if _, ok := own[w]; !ok && !global[w] {
				t.Errorf("%s: the example uses %s, which is not an option of this command", c.Path, w)
			}
		}
		for _, a := range c.Args {
			if a.Required && !used[a.Name] {
				t.Errorf("%s: the example leaves out the required option %s", c.Path, a.Name)
			}
		}
		if c.Tool != "" {
			if !strings.HasPrefix(c.Tool, "audit_") && !strings.HasPrefix(c.Tool, "blackbox_") {
				t.Errorf("%s: odd tool name %q", c.Path, c.Tool)
			}
		}
		hasApp := false
		for _, n := range c.Needs {
			hasApp = hasApp || n == "app"
		}
		info := infoOf(c.Path)
		noApp := cmdDocs[c.Path].NoApp
		switch {
		case info.Online && !noApp && !hasApp:
			t.Errorf("%s talks to the running app but the manifest does not say it needs the app", c.Path)
		case !info.Online && hasApp:
			t.Errorf("%s does not talk to the app but the manifest says it needs it", c.Path)
		}
		if (c.Changes == "") != c.ReadOnly {
			t.Errorf("%s: readOnly %v but changes %q", c.Path, c.ReadOnly, c.Changes)
		}
	}
	var changing []string
	for _, c := range m.CLI.Commands {
		if !c.Group && !c.ReadOnly {
			changing = append(changing, c.Path)
		}
	}
	sameSet(t, "commands that change something", changing, []string{"app start", "app stop", "cases checklist add", "cases checklist remove", "cases checklist set", "cases close", "cases create", "cases environments set", "cases reopen", "cases sampler clear", "cases sampler set", "code run", "import run", "ledger add", "ledger remove", "ledger set", "servers pull", "servers pull-discard", "sources ai-readable mark", "sources ai-readable turn-on", "sources ai-readable unmark", "sources import-list", "sources mongo-versions accept"})
}

func infoOf(path string) cmdtree.CommandInfo {
	for _, c := range cmdtree.Commands() {
		if c.Path == path {
			return c
		}
	}
	return cmdtree.CommandInfo{}
}

func TestEveryNeedIdIsDefined(t *testing.T) {
	m := build(t)
	defined := map[string]bool{}
	for _, n := range m.Needs {
		if defined[n.ID] {
			t.Errorf("need %q is defined twice", n.ID)
		}
		defined[n.ID] = true
	}
	check := func(who string, needs []string) {
		for _, n := range needs {
			if !defined[n] {
				t.Errorf("%s needs %q, which is not defined", who, n)
			}
		}
	}
	for _, tl := range m.MCP.Tools {
		check(tl.Name, tl.Needs)
	}
	for _, c := range m.CLI.Commands {
		check(c.Path, c.Needs)
	}
	check("code mode", m.CodeMode.Needs)
}

// ---- nothing secret, nothing of this PC ---------------------------------------------------------------------------------------

type finding struct{ path, why, text string }

var secretPatterns = []struct {
	why string
	re  *regexp.Regexp
}{
	{"a Windows drive path", regexp.MustCompile(`\b[A-Za-z]:[\\/]`)},
	{"a user folder", regexp.MustCompile(`(?i)[\\/](users|home)[\\/]|/mnt/|/tmp/|[\\/]appdata[\\/]`)},
	{"a bearer token", regexp.MustCompile(`(?i)\bbearer\s+\S{6,}`)},
	{"a token, key or password with a value", regexp.MustCompile(`(?i)\b(token|secret|password|passwd|api[_-]?key|authorization)["']?\s*[=:]\s*["']?[^\s<"',]{6,}`)},
	{"a record id (24 hex digits)", regexp.MustCompile(`\b[0-9a-f]{24}\b`)},
	{"an evidence reference", regexp.MustCompile(`\bev1_[A-Za-z0-9_-]+`)},
	{"a JSON web token", regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{10,}`)},
	{"a long opaque string", regexp.MustCompile(`[A-Za-z0-9+/_=-]{40,}`)},
	{"a cloud or API key", regexp.MustCompile(`\b(AKIA[0-9A-Z]{12,}|sk-[A-Za-z0-9]{16,}|ghp_[A-Za-z0-9]{20,})`)},
	{"a hash", regexp.MustCompile(`\b[0-9a-f]{40,64}\b`)},
	{"a local network address", regexp.MustCompile(`\b(127\.0\.0\.1|localhost|192\.168\.\d+\.\d+|10\.\d+\.\d+\.\d+)(:\d+)?`)},
}

// placeholder says whether a match is one character repeated (000000000000000000000000): a plainly fake id, used in the examples so nobody
// takes it for a real one. A real id never looks like that.
func placeholder(s string) bool {
	return len(s) >= 8 && strings.Trim(s, string(s[0])) == ""
}

// scan finds every string in any JSON value that looks like a secret, a token or a path of this PC.
func scan(path string, v any, out *[]finding) {
	switch x := v.(type) {
	case map[string]any:
		for k, e := range x {
			scan(path+"."+k, e, out)
		}
	case []any:
		for i, e := range x {
			scan(path+"["+itoa(i)+"]", e, out)
		}
	case string:
		for _, p := range secretPatterns {
			for _, loc := range p.re.FindAllString(x, -1) {
				if placeholder(loc) {
					continue
				}
				*out = append(*out, finding{path, p.why, loc})
			}
		}
	}
}

func TestManifestHoldsNoSecretTokenOrPersonalPath(t *testing.T) {
	var doc any
	if err := json.Unmarshal(capdata.JSON(), &doc); err != nil {
		t.Fatal(err)
	}
	var found []finding
	scan("manifest", doc, &found)
	// The text form is scanned too, line by line.
	for i, l := range strings.Split(capdata.LLMS(), "\n") {
		scan("llms.txt:"+itoa(i+1), l, &found)
	}
	for _, f := range found {
		t.Errorf("%s looks like %s: %q", f.path, f.why, f.text)
	}
}

func TestSecretScannerCatchesWhatItShould(t *testing.T) {
	bad := []string{
		`C:\Users\someone\AppData\Roaming\x`, `/home/someone/x`, `D:/Projects/x`, `Authorization: Bearer abcdef123456`,
		`token=abcdef123456`, `"password": "hunter2hunter2"`, `5f1d2c3b4a5f1d2c3b4a5f1d`, `ev1_abcdef`, `eyJhbGciOiJIUzI1NiIsInR5cCI6`,
		strings.Repeat("A1b2", 12), `http://127.0.0.1:8123/api`, `sk-abcdefghijklmnopqrstuv`,
	}
	for _, s := range bad {
		var f []finding
		scan("x", s, &f)
		if len(f) == 0 {
			t.Errorf("the scanner missed %q", s)
		}
	}
	good := []string{
		`%LOCALAPPDATA%\Programs\Unravis\unravis.exe`, `<install folder>\unravis.exe`, `bb-000000000000000000000000`, `<resultId>`,
		`never paste the session token into a chat`, `unravis audit groups --result-id <resultId> -o json`,
	}
	for _, s := range good {
		var f []finding
		scan("x", s, &f)
		if len(f) != 0 {
			t.Errorf("the scanner flagged %q: %+v", s, f)
		}
	}
}
