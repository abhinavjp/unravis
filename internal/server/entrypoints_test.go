package server

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/capdata"
)

// Done means reachable (owner rule, 2026-12-02; docs/BACKLOG.md header, docs/prototypes/PIPELINE.md step 11).
//
// docs/ui/entrypoints.json says how a person reaches every registered route, MCP tool, command, code-mode binding and recorder collector:
// a click path from Home, a command, an AI client, an "internal" reason, or "backendOnly" with the open BACKLOG item that will build the way in.
// This test fails when something has no entry (a new backend feature with no way in), when an entry names something that no longer exists,
// when an entry is malformed, and when a "backendOnly" item has been ticked in the BACKLOG (the entry must then become a click path).
// It adds one line to the file to pass, and that line is the question the reviewer asks: where does the person click?

type entryBackendOnly struct {
	ID        string `json:"id"`
	Missing   string `json:"missing"`
	ClickPath string `json:"clickPath"`
}

type entryPoint struct {
	UI          string            `json:"ui,omitempty"`
	CLI         string            `json:"cli,omitempty"`
	MCP         string            `json:"mcp,omitempty"`
	Internal    string            `json:"internal,omitempty"`
	BackendOnly *entryBackendOnly `json:"backendOnly,omitempty"`
}

type entryFile struct {
	Version      int                   `json:"version"`
	Routes       map[string]entryPoint `json:"routes"`
	MCPTools     map[string]entryPoint `json:"mcpTools"`
	CLICommands  map[string]entryPoint `json:"cliCommands"`
	CodeBindings map[string]entryPoint `json:"codeBindings"`
	Collectors   map[string]entryPoint `json:"collectors"`
}

func loadEntryFile(t *testing.T) entryFile {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "docs", "ui", "entrypoints.json"))
	if err != nil {
		t.Fatalf("read docs/ui/entrypoints.json: %v", err)
	}
	var f entryFile
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatalf("docs/ui/entrypoints.json is not valid JSON for the entry schema: %v", err)
	}
	return f
}

// backlogState returns id -> true when the item is ticked [x], false when open, for every item line of docs/BACKLOG.md.
func backlogState(t *testing.T) map[string]bool {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "docs", "BACKLOG.md"))
	if err != nil {
		t.Fatalf("read docs/BACKLOG.md: %v", err)
	}
	re := regexp.MustCompile(`(?m)^\s*- \[([ xX~])\] \*{0,2}([A-Z][A-Z0-9]*(?:-[0-9A-Za-z]+)+?)\*{0,2}(?:[\s:.)]|$)`)
	out := map[string]bool{}
	for _, m := range re.FindAllStringSubmatch(strings.ReplaceAll(string(b), "\r\n", "\n"), -1) {
		out[m[2]] = m[1] == "x" || m[1] == "X" || m[1] == "~"
	}
	return out
}

type capManifest struct {
	MCP struct {
		Tools []struct {
			Name string `json:"name"`
		} `json:"tools"`
	} `json:"mcp"`
	CLI struct {
		Commands []struct {
			Path  string `json:"path"`
			Group bool   `json:"group"`
		} `json:"commands"`
	} `json:"cli"`
	CodeMode struct {
		Bindings []struct {
			Name string `json:"name"`
		} `json:"bindings"`
	} `json:"codeMode"`
}

func entryKeys(m map[string]entryPoint) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// checkSection compares the wanted names with the entries and checks each entry's shape.
func checkSection(t *testing.T, section string, want []string, have map[string]entryPoint, cliCommands map[string]bool, backlog map[string]bool) {
	t.Helper()
	wantSet := map[string]bool{}
	for _, w := range want {
		wantSet[w] = true
		if _, ok := have[w]; !ok {
			t.Errorf("%s: %q has no entry in docs/ui/entrypoints.json. Say how a person reaches it: a click path (\"Home > More > ...\"), a command, an AI client, an internal reason, or backendOnly with the open BACKLOG id that will build the way in. A feature nobody can reach is not done.", section, w)
		}
	}
	for _, k := range entryKeys(have) {
		if !wantSet[k] {
			t.Errorf("%s: entry %q no longer matches anything the code registers. Remove it from docs/ui/entrypoints.json.", section, k)
		}
		checkEntryShape(t, section, k, have[k], cliCommands, backlog)
	}
}

func checkEntryShape(t *testing.T, section, key string, e entryPoint, cliCommands map[string]bool, backlog map[string]bool) {
	t.Helper()
	kinds := 0
	where := section + " " + key
	if e.UI != "" {
		kinds++
		if !regexp.MustCompile(`^Home\s*>\s*\S`).MatchString(e.UI) {
			t.Errorf("%s: ui %q must be a click path that starts \"Home > \"", where, e.UI)
		}
	}
	if e.CLI != "" {
		kinds++
		if !cliCommands[e.CLI] {
			t.Errorf("%s: cli %q is not a command in the unravis command tree (internal/capdata/capabilities.json)", where, e.CLI)
		}
	}
	if e.MCP != "" {
		kinds++
		if !regexp.MustCompile(`^Home\s*>\s*\S`).MatchString(e.MCP) {
			t.Errorf("%s: mcp %q must be the click path that connects an AI client, starting \"Home > \"", where, e.MCP)
		}
	}
	if e.Internal != "" {
		kinds++
		if len(strings.TrimSpace(e.Internal)) < 15 {
			t.Errorf("%s: internal needs a real reason (at least a short sentence), got %q", where, e.Internal)
		}
	}
	if b := e.BackendOnly; b != nil {
		kinds++
		if e.UI != "" || e.CLI != "" || e.MCP != "" || e.Internal != "" {
			t.Errorf("%s: backendOnly stands alone; it cannot also name a way in", where)
		}
		if b.ID == "" || b.Missing == "" || !regexp.MustCompile(`^Home\s*>\s*\S`).MatchString(b.ClickPath) {
			t.Errorf("%s: backendOnly needs id, missing (what is not built) and clickPath (starting \"Home > \", where it will be)", where)
		}
		ticked, known := backlog[b.ID]
		switch {
		case !known:
			t.Errorf("%s: backendOnly names %s, which is not an item in docs/BACKLOG.md", where, b.ID)
		case ticked:
			t.Errorf("%s: backendOnly names %s, which is ticked or dropped. Replace the entry with its ui click path (or open a new item for what is still missing)", where, b.ID)
		}
	}
	if kinds == 0 {
		t.Errorf("%s: the entry names no way in. Give it one of ui, cli, mcp, internal or backendOnly", where)
	}
}

func TestEntrypointsCoverEverything(t *testing.T) {
	f := loadEntryFile(t)
	if f.Version != 1 {
		t.Fatalf("docs/ui/entrypoints.json version = %d, want 1", f.Version)
	}
	backlog := backlogState(t)

	var cap capManifest
	if err := json.Unmarshal(capdata.JSON(), &cap); err != nil {
		t.Fatalf("capability manifest: %v", err)
	}
	cliCommands := map[string]bool{}
	var cliLeaves []string
	for _, c := range cap.CLI.Commands {
		cliCommands[c.Path] = true
		if !c.Group {
			cliLeaves = append(cliLeaves, c.Path)
		}
	}

	var routeKeys []string
	seen := map[string]bool{}
	for _, r := range routes {
		for m := range r.methods {
			k := m + " " + r.pattern
			if !seen[k] {
				seen[k] = true
				routeKeys = append(routeKeys, k)
			}
		}
	}
	sort.Strings(routeKeys)
	if len(routeKeys) < 150 {
		t.Fatalf("only %d routes found; the route table did not load as expected", len(routeKeys))
	}

	var tools, bindings, collectors []string
	for _, tl := range cap.MCP.Tools {
		tools = append(tools, tl.Name)
	}
	for _, b := range cap.CodeMode.Bindings {
		bindings = append(bindings, b.Name)
	}
	for _, c := range blackbox.Catalogue() {
		collectors = append(collectors, c.ID)
	}

	checkSection(t, "routes", routeKeys, f.Routes, cliCommands, backlog)
	checkSection(t, "mcpTools", tools, f.MCPTools, cliCommands, backlog)
	checkSection(t, "cliCommands", cliLeaves, f.CLICommands, cliCommands, backlog)
	checkSection(t, "codeBindings", bindings, f.CodeBindings, cliCommands, backlog)
	checkSection(t, "collectors", collectors, f.Collectors, cliCommands, backlog)
}

// The check-connection endpoint shipped in rc.78 without its button. It is the standing example of a backendOnly entry: while BBCHK-3 is
// open it must stay listed as backend only, so nobody reads the endpoint as a feature.
func TestEntrypointsKeepCheckConnectionHonest(t *testing.T) {
	f := loadEntryFile(t)
	e, ok := f.Routes["POST /api/blackbox/check-connection"]
	if !ok {
		t.Fatal("POST /api/blackbox/check-connection has no entry")
	}
	state := backlogState(t)
	ticked, known := state["BBCHK-3"]
	if !known {
		t.Fatal("BBCHK-3 is not in docs/BACKLOG.md")
	}
	if !ticked && (e.BackendOnly == nil || e.BackendOnly.ID != "BBCHK-3") {
		t.Errorf("BBCHK-3 (the Check connection button) is open, so the route must be backendOnly with id BBCHK-3, got %+v", e)
	}
	if ticked && e.UI == "" {
		t.Errorf("BBCHK-3 is ticked, so the route needs a ui click path, got %+v", e)
	}
}

// Every backendOnly entry must also be written down in docs/ui/BACKEND-ONLY.md, so the list a person reads is the list the test checks.
func TestBackendOnlyDocListsEveryGap(t *testing.T) {
	f := loadEntryFile(t)
	b, err := os.ReadFile(filepath.Join("..", "..", "docs", "ui", "BACKEND-ONLY.md"))
	if err != nil {
		t.Fatalf("read docs/ui/BACKEND-ONLY.md: %v", err)
	}
	doc := strings.ReplaceAll(string(b), "\r\n", "\n")
	for _, sec := range []map[string]entryPoint{f.Routes, f.MCPTools, f.CLICommands, f.CodeBindings, f.Collectors} {
		for _, k := range entryKeys(sec) {
			if bo := sec[k].BackendOnly; bo != nil && !strings.Contains(doc, bo.ID) {
				t.Errorf("%s is backendOnly (%s) but docs/ui/BACKEND-ONLY.md does not mention %s", k, k, bo.ID)
			}
		}
	}
}
