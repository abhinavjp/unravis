package mcp

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"api-audit-explorer/internal/version"
)

// BL-893: the initialize reply names the build's version and carries the contract version and the tool names, and the names are the ones
// tools/list returns (they come from the same catalog).
func TestBL893InitializeReportsVersionContractAndToolNames(t *testing.T) {
	old := version.Version
	t.Cleanup(func() { version.Version = old })
	version.Version = "1.2.3-test"
	w := dial(t, sdkImpl, mustBridge(t))
	res := resultOf(t, w.handshake())
	if info, _ := res["serverInfo"].(map[string]any); info["version"] != "1.2.3-test" {
		t.Fatalf("serverInfo %v", info)
	}
	caps, _ := res["capabilities"].(map[string]any)
	extra, _ := caps["experimental"].(map[string]any)
	got, _ := extra["unravis"].(map[string]any)
	if len(got) != 2 || got["contractVersion"] != float64(ContractVersion) {
		t.Fatalf("experimental.unravis %v: want only contractVersion %d and tools", got, ContractVersion)
	}
	var announced []string
	for _, n := range got["tools"].([]any) {
		announced = append(announced, n.(string))
	}
	var listed []string
	for _, item := range resultOf(t, w.request("tools/list", ""))["tools"].([]any) {
		listed = append(listed, item.(map[string]any)["name"].(string))
	}
	if len(listed) != len(ToolNames(false)) || !reflect.DeepEqual(announced, listed) {
		t.Fatalf("initialize tools %v differ from tools/list %v", announced, listed)
	}
}

func TestToolNamesAreNamesOnly(t *testing.T) {
	plain, code := ToolNames(false), ToolNames(true)
	n := len(plain)
	if n == 0 || len(code) != n+2 || !reflect.DeepEqual(code[:n], plain) || code[n] != ToolTypes || code[n+1] != ToolExecute {
		t.Fatalf("plain %v, code %v", plain, code)
	}
	name := regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	for _, n := range code {
		if !name.MatchString(n) {
			t.Errorf("%q is not a plain tool name", n)
		}
	}
}

// BL-893: a tool added, removed or renamed without a new section in docs/mcp/CHANGELOG.md and a ContractVersion bump fails here.
func TestBL893ChangelogMatchesContract(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "docs", "mcp", "CHANGELOG.md"))
	if err != nil {
		t.Fatal(err)
	}
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	heading := regexp.MustCompile(`(?m)^## Contract (\d+)\s*$`)
	marks := heading.FindAllStringSubmatchIndex(text, -1)
	if len(marks) == 0 {
		t.Fatal("docs/mcp/CHANGELOG.md has no '## Contract N' section")
	}
	// Newest first, and every number from ContractVersion down to 1 appears once.
	for i, m := range marks {
		n, _ := strconv.Atoi(text[m[2]:m[3]])
		if want := ContractVersion - i; n != want {
			t.Fatalf("section %d of docs/mcp/CHANGELOG.md is Contract %d, want Contract %d (newest first, no gaps; ContractVersion is %d)", i+1, n, want, ContractVersion)
		}
	}
	if len(marks) != ContractVersion {
		t.Fatalf("docs/mcp/CHANGELOG.md has %d sections, ContractVersion is %d", len(marks), ContractVersion)
	}
	section := text[marks[0][1]:]
	if len(marks) > 1 {
		section = text[marks[0][1]:marks[1][0]]
	}
	namesOf := func(prefix string) []string {
		for _, line := range strings.Split(section, "\n") {
			if rest, ok := strings.CutPrefix(line, prefix); ok {
				var out []string
				for _, m := range regexp.MustCompile("`([^`]+)`").FindAllStringSubmatch(rest, -1) {
					out = append(out, m[1])
				}
				return out
			}
		}
		t.Fatalf("the newest section of docs/mcp/CHANGELOG.md has no %q line", prefix)
		return nil
	}
	const hint = "A tool changed: add a '## Contract N' section to docs/mcp/CHANGELOG.md (newest first) and raise ContractVersion in internal/mcp/contract.go."
	all := ToolNames(true)
	n := len(ToolNames(false)) // the tools without code mode; the code-mode tools follow them
	if got := namesOf("Tools:"); !reflect.DeepEqual(got, all[:n]) {
		t.Errorf("changelog Tools: %v\nserver tools:    %v\n%s", got, all[:n], hint)
	}
	if got := namesOf("Code mode adds:"); !reflect.DeepEqual(got, all[n:]) {
		t.Errorf("changelog Code mode adds: %v\nserver tools:            %v\n%s", got, all[n:], hint)
	}
}

// BL-893: the code-mode server announces the same names in initialize as it lists in tools/list, in the same order.
func TestCodeModeInitializeAnnouncesToolList(t *testing.T) {
	on := dialCaller(t, &fakeCaller{}, true)
	init := on.handshake()
	caps, _ := resultOf(t, init)["capabilities"].(map[string]any)
	extra, _ := caps["experimental"].(map[string]any)
	u, _ := extra["unravis"].(map[string]any)
	raw, _ := u["tools"].([]any)
	var announced []string
	for _, n := range raw {
		announced = append(announced, n.(string))
	}
	if listed := listedNames(t, on); len(announced) == 0 || !reflect.DeepEqual(announced, listed) || !reflect.DeepEqual(announced, ToolNames(true)) {
		t.Fatalf("initialize announces %v, tools/list has %v, catalog %v", announced, listed, ToolNames(true))
	}
}
