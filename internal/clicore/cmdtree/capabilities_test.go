package cmdtree

import (
	"encoding/json"
	"strings"
	"testing"

	"api-audit-explorer/internal/capdata"
)

// envelope is the part of a JSON answer these tests read.
type helpEnvelope struct {
	Operation string          `json:"operation"`
	Data      json.RawMessage `json:"data"`
}

func TestHelpJSONListsTheWholeTree(t *testing.T) {
	r := run(t, nil, "help", "--json")
	if r.code != 0 {
		t.Fatalf("help --json: %+v", r)
	}
	var env helpEnvelope
	if err := json.Unmarshal([]byte(r.out), &env); err != nil || env.Operation != "help" {
		t.Fatalf("not a help answer: %v %q", err, r.out)
	}
	var data helpData
	if err := json.Unmarshal(env.Data, &data); err != nil {
		t.Fatal(err)
	}
	want := Commands()
	if len(data.Commands) != len(want) || len(data.Commands) == 0 {
		t.Fatalf("help --json lists %d commands, the tree has %d", len(data.Commands), len(want))
	}
	seen := map[string]bool{}
	for _, c := range data.Commands {
		seen[c.Path] = true
	}
	for _, c := range want {
		if !seen[c.Path] {
			t.Errorf("command %q is missing from help --json", c.Path)
		}
	}
	if len(data.GlobalFlags) == 0 {
		t.Error("no global flags")
	}
}

func TestHelpJSONOfOneCommand(t *testing.T) {
	r := run(t, nil, "help", "audit", "groups", "--json")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	var env helpEnvelope
	_ = json.Unmarshal([]byte(r.out), &env)
	var data helpData
	if err := json.Unmarshal(env.Data, &data); err != nil || len(data.Commands) != 1 || data.Commands[0].Path != "audit groups" {
		t.Fatalf("one command expected: %v %+v", err, data.Commands)
	}
	if got := strings.Join(data.Commands[0].Required, ","); got != "result-id" {
		t.Errorf("required options of audit groups = %q", got)
	}
}

func TestCapabilitiesCommandPrintsTheGeneratedFiles(t *testing.T) {
	text := run(t, nil, "capabilities")
	if text.code != 0 || strings.ReplaceAll(text.out, "\r\n", "\n") != capdata.LLMS() {
		t.Errorf("capabilities (table) is not the llms text: code %d", text.code)
	}
	js := run(t, nil, "capabilities", "-o", "json")
	if js.code != 0 {
		t.Fatalf("%+v", js)
	}
	var env helpEnvelope
	if err := json.Unmarshal([]byte(js.out), &env); err != nil || env.Operation != "capabilities" {
		t.Fatalf("not a capabilities answer: %v", err)
	}
	var got, want any
	if json.Unmarshal(env.Data, &got) != nil || json.Unmarshal(capdata.JSON(), &want) != nil {
		t.Fatal("not JSON")
	}
	a, _ := json.Marshal(got)
	b, _ := json.Marshal(want)
	if string(a) != string(b) {
		t.Error("capabilities -o json is not capabilities.json")
	}
}

// Every option an annotation calls required is a real option of the command, and every option the usage line shows without brackets is
// listed as required, so the usage line and the machine-readable list cannot disagree.
func TestRequiredAnnotationsAreFlags(t *testing.T) {
	for _, c := range Commands() {
		flags := map[string]bool{}
		for _, f := range c.Flags {
			flags[f.Name] = true
		}
		req := map[string]bool{}
		for _, r := range c.Required {
			req[r] = true
			if !flags[r] {
				t.Errorf("%s: required option --%s does not exist", c.Path, r)
			}
		}
		use := c.Use
		if i := strings.IndexByte(use, '['); i >= 0 {
			use = use[:i]
		}
		for _, w := range strings.Fields(use) {
			if strings.HasPrefix(w, "--") && !req[strings.TrimPrefix(w, "--")] {
				t.Errorf("%s: the usage line shows %s as needed but help --json does not list it as required", c.Path, w)
			}
		}
	}
}
