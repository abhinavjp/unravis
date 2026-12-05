// Package capdata holds the generated capability manifest of Unravis as two embedded files: capabilities.json (the versioned manifest an AI
// client reads) and llms.txt (the same facts in at most 150 lines of plain text). It is a leaf: it imports only the standard library, so the
// MCP server, the command line and the generator can all use it.
//
// Nothing here is written by hand. internal/capabilities builds both files from the real MCP tool registry, the command tree and the Code
// Mode bindings, and its tests fail when the files differ from what the generator makes now. To refresh them after a tool or command
// changes, run: go test ./internal/capabilities -run TestUpdateGolden -update
// (and, because the MCP guide answer carries llms.txt, UPDATE_GOLDEN=1 go test ./internal/clicore/cmdtree -run ParityCompareAndFollowUps).
package capdata

import (
	_ "embed"
	"strings"
)

//go:embed capabilities.json
var manifest string

//go:embed llms.txt
var llms string

// lf makes the text the same on a checkout that turns line ends into CRLF (a Windows checkout with autocrlf) as in the repository.
func lf(s string) string { return strings.ReplaceAll(s, "\r\n", "\n") }

// JSON returns the manifest as JSON text, with LF line ends (a fresh copy).
func JSON() []byte { return []byte(lf(manifest)) }

// LLMS returns the short text form of the manifest, with LF line ends.
func LLMS() string { return lf(llms) }
