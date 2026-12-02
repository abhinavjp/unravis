// Package capabilities builds the capability manifest of Unravis: one JSON document (and a short text, llms.txt) that tells an AI client what
// it can use, so it does not have to guess. The manifest has three parts: the MCP tools, the command line commands and the code mode
// functions.
//
// Where each fact comes from:
//   - names, argument names and types, which arguments are required, which tools are read-only, whether a tool reads live or cached data,
//     the command tree with its options, the code mode function names, and every limit that has a constant: read from the real code, so they
//     cannot differ from it;
//   - the one-line summary of an MCP tool, the examples, the "needs" notes and the lists of what a tool refuses or limits: a short table in
//     docs.go that people write. The tests keep that table in lockstep with the code: a tool or command with no entry, an entry with no tool
//     or command, an example that does not fit the tool's input schema, or an option an example names that does not exist, fails the build.
//
// Nothing in the manifest is a secret, a token or a path of this PC. A test scans for them.
package capabilities

import "encoding/json"

// SchemaVersion is the version of the manifest layout. It changes only for a change that is not additive.
const SchemaVersion = 1

// Manifest is the whole document.
type Manifest struct {
	SchemaVersion int        `json:"schemaVersion"`
	Name          string     `json:"name"`
	Summary       string     `json:"summary"`
	Needs         []Need     `json:"needs"`
	Safety        []string   `json:"safety"`
	MCP           MCPPart    `json:"mcp"`
	CLI           CLIPart    `json:"cli"`
	CodeMode      CodeModePt `json:"codeMode"`
}

// Need is something a capability depends on, named once and referred to by id.
type Need struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

// Arg is one argument of a tool or one option of a command.
type Arg struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Required    bool   `json:"required"`
	Default     string `json:"default,omitempty"`
	Description string `json:"description,omitempty"`
}

// MCPPart is the MCP side.
type MCPPart struct {
	Transport string   `json:"transport"`
	Command   string   `json:"command"`
	Args      []string `json:"args"`
	Note      string   `json:"note"`
	// AnswerLimitKiB is the most one tool answer may hold; a longer one loses trailing rows and says so.
	AnswerLimitKiB int    `json:"answerLimitKiB"`
	Tools          []Tool `json:"tools"`
}

// Tool is one MCP tool.
type Tool struct {
	Name    string `json:"name"`
	Summary string `json:"summary"`
	// Data says whether the tool queries the sources now ("live") or reads the latest stored comparison ("cached").
	Data     string          `json:"data"`
	ReadOnly bool            `json:"readOnly"`
	Needs    []string        `json:"needs"`
	Args     []Arg           `json:"args"`
	Example  json.RawMessage `json:"example"`
	Limits   []string        `json:"limits,omitempty"`
	Refuses  []string        `json:"refuses,omitempty"`
	// CLI is the command that runs the same tool; CodeMode is the function a script calls for it.
	CLI      string `json:"cli,omitempty"`
	CodeMode string `json:"codeMode"`
}

// CLIPart is the command line side.
type CLIPart struct {
	Program     string    `json:"program"`
	Note        string    `json:"note"`
	GlobalFlags []Arg     `json:"globalFlags"`
	Commands    []Command `json:"commands"`
}

// Command is one command of the command line.
type Command struct {
	Path string `json:"path"`
	// Usage is how the command is written, with the names of its required options: "unravis audit groups --result-id ID".
	Usage    string   `json:"usage,omitempty"`
	Summary  string   `json:"summary"`
	Group    bool     `json:"group,omitempty"`
	ReadOnly bool     `json:"readOnly"`
	Needs    []string `json:"needs,omitempty"`
	Args     []Arg    `json:"args,omitempty"`
	Example  string   `json:"example,omitempty"`
	Limits   []string `json:"limits,omitempty"`
	Refuses  []string `json:"refuses,omitempty"`
	// Changes says what a command that is not read-only changes.
	Changes string `json:"changes,omitempty"`
	// Tool is the MCP tool the command runs, when it runs one.
	Tool string `json:"tool,omitempty"`
}

// CodeModePt is the code mode side: a script written in TypeScript or JavaScript that calls the tools in a sandbox.
type CodeModePt struct {
	Summary   string    `json:"summary"`
	Namespace string    `json:"namespace"`
	Types     string    `json:"types"`
	Run       string    `json:"run"`
	Example   string    `json:"example"`
	Needs     []string  `json:"needs"`
	Limits    []string  `json:"limits"`
	Note      string    `json:"note"`
	Bindings  []Binding `json:"bindings"`
	// MCPTools names the two tools that run scripts over MCP for an AI host that holds a grant. They are not in the tool list above.
	MCPTools []string `json:"mcpTools"`
}

// Binding is one function a script can call. Each runs the MCP tool of the same name.
type Binding struct {
	Name  string `json:"name"`
	Tool  string `json:"tool"`
	Input string `json:"input"`
}
