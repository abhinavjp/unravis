package capabilities

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"api-audit-explorer/internal/capdata"
)

// GAP-59 (BL-1072): every user page a person opens from Help names the command line and AI tool twins of its screens, and
// every command and tool it names there exists.
func TestUserPagesNameTheDoors(t *testing.T) {
	var m struct {
		CLI struct {
			Commands []struct{ Path string }
		}
		MCP struct{ Tools []struct{ Name string } }
	}
	if err := json.Unmarshal(capdata.JSON(), &m); err != nil {
		t.Fatal(err)
	}
	commands, tools := map[string]bool{}, map[string]bool{}
	for _, c := range m.CLI.Commands {
		commands[c.Path] = true
	}
	for _, tl := range m.MCP.Tools {
		tools[tl.Name] = true
	}
	// Pages with no screen of their own, or that are about the doors as a whole.
	exempt := map[string]bool{"index": true, "connect-ai": true, "security": true}

	links, err := os.ReadFile(filepath.FromSlash("../../web/src/lib/help/links.ts"))
	if err != nil {
		t.Fatal(err)
	}
	list := regexp.MustCompile(`(?s)PAGE_ORDER[^=]*=\s*\[(.*?)\]`).FindSubmatch(links)
	if list == nil {
		t.Fatal("links.ts has no PAGE_ORDER")
	}
	pages := regexp.MustCompile(`'([a-z-]+)'`).FindAllSubmatch(list[1], -1)
	if len(pages) < 10 {
		t.Fatalf("only %d pages read from PAGE_ORDER", len(pages))
	}
	command := regexp.MustCompile("`unravis ([a-z][a-z0-9 -]*)")
	tool := regexp.MustCompile("`([a-z]+(?:_[a-z]+)+)`")
	for _, p := range pages {
		slug := string(p[1])
		if exempt[slug] {
			continue
		}
		raw, err := fs.ReadFile(os.DirFS(filepath.FromSlash("../../docs/user")), slug+".md")
		if err != nil {
			t.Errorf("%s: %v", slug, err)
			continue
		}
		_, section, ok := strings.Cut(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n## Command line and AI tools\n")
		if !ok {
			t.Errorf("%s.md has no \"## Command line and AI tools\" section: name the command and AI tool of its screen", slug)
			continue
		}
		section, _, _ = strings.Cut(section, "\n## ")
		found := command.FindAllStringSubmatch(section, -1)
		if len(found) == 0 {
			t.Errorf("%s.md names no command", slug)
		}
		for _, c := range found {
			// The longest leading words that are a command; what follows is an argument, such as a glossary term.
			words := strings.Fields(c[1])
			for len(words) > 0 && !commands[strings.Join(words, " ")] {
				words = words[:len(words)-1]
			}
			if len(words) == 0 || (words[0] != "glossary" && len(words) != len(strings.Fields(c[1]))) {
				t.Errorf("%s.md names `unravis %s`, which is not a command", slug, c[1])
			}
		}
		for _, n := range tool.FindAllStringSubmatch(section, -1) {
			if !tools[n[1]] {
				t.Errorf("%s.md names %s, which is not an AI tool", slug, n[1])
			}
		}
	}
}
