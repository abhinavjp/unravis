package mcp

import (
	"bufio"
	"os"
	"sort"
	"strings"
	"testing"
)

// Self-documenting rule (owner, 2026-12-03): an AI reads only the tool list. Every tool needs a description, and every input property
// needs a description (or an enum, which documents itself). Gaps that existed before the rule are in testdata/describe-debt.txt;
// the list may only shrink.

func describeGaps() []string {
	var gaps []string
	for _, tool := range Catalog() {
		name, _ := tool["name"].(string)
		if d, _ := tool["description"].(string); len(strings.TrimSpace(d)) < 40 {
			gaps = append(gaps, name+" | description missing or under 40 characters")
		}
		schema, _ := tool["inputSchema"].(map[string]any)
		props, _ := schema["properties"].(map[string]any)
		for pname, p := range props {
			pm, _ := p.(map[string]any)
			d, _ := pm["description"].(string)
			_, hasEnum := pm["enum"]
			if strings.TrimSpace(d) == "" && !hasEnum {
				gaps = append(gaps, name+" | input "+pname+" has no description")
			}
		}
	}
	sort.Strings(gaps)
	return gaps
}

func TestEveryToolIsSelfDocumenting(t *testing.T) {
	debt := map[string]bool{}
	if f, err := os.Open("testdata/describe-debt.txt"); err == nil {
		defer func() { _ = f.Close() }()
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			if l := strings.TrimSpace(sc.Text()); l != "" && !strings.HasPrefix(l, "#") {
				debt[l] = true
			}
		}
	}
	seen := map[string]bool{}
	for _, g := range describeGaps() {
		seen[g] = true
		if !debt[g] {
			t.Errorf("new tool description gap: %s\nAdd the description in the tool schema. Do not add it to testdata/describe-debt.txt.", g)
		}
	}
	for g := range debt {
		if !seen[g] {
			t.Errorf("describe-debt.txt lists a gap that is fixed or gone: %s (remove the line)", g)
		}
	}
}

func TestWriteDescribeDebt(t *testing.T) {
	if os.Getenv("UNRAVIS_WRITE_HELP_DEBT") == "" {
		t.Skip("set UNRAVIS_WRITE_HELP_DEBT=1 to regenerate testdata/describe-debt.txt (it must only shrink)")
	}
	_ = os.MkdirAll("testdata", 0o750)
	body := "# Tool description gaps that existed when the self-documenting rule began. This list may only shrink.\n" + strings.Join(describeGaps(), "\n") + "\n"
	if err := os.WriteFile("testdata/describe-debt.txt", []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}
