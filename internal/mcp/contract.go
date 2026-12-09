package mcp

// ContractVersion numbers the MCP tool contract: the set of tool names the server advertises. It is reported in the initialize reply
// (capabilities.experimental.unravis.contractVersion) so a client, or an AI tool, can tell a server that changed from one that did not,
// without comparing the whole tool list.
//
// Bump rule: add 1 whenever a tool is added, removed or renamed, or when a tool's input or output changes in a way an existing caller
// could trip over (a new required argument, a removed or retyped field). A new optional argument or a clearer description does not need
// a bump. Every bump needs a new "## Contract N" section in docs/mcp/CHANGELOG.md listing the tool names after the change; the test
// TestBL893ChangelogMatchesContract fails when the tool list changes without that, or when the section for this number is missing. The test
// sees names only, so a change to a schema with the same names is the author's to bump (reviewers: check this).
const ContractVersion = 10

// serverCatalog is the one list the stdio server registers its tools from and reports its tool names from: the thirty-eight tools, then the
// two code-mode tools (in this order) when withCode.
func serverCatalog(withCode bool) []map[string]any {
	catalog := allTools()
	if withCode {
		catalog = append(catalog, codeTools()...)
	}
	return catalog
}

// ToolNames lists the names of the tools the server advertises, in the order tools/list returns them: the thirty-eight audit, Blackbox, Connections, Servers, Cases and ops reader
// tools, then the two code-mode tools when withCode. It reads the same catalog the server registers its tools from, so it cannot drift
// from tools/list. Names only: no descriptions, arguments, identifiers, paths or user data.
func ToolNames(withCode bool) []string {
	catalog := serverCatalog(withCode)
	names := make([]string, 0, len(catalog))
	for _, def := range catalog {
		if name, _ := def["name"].(string); name != "" {
			names = append(names, name)
		}
	}
	return names
}

// unravisExperimental is the value of capabilities.experimental.unravis in the initialize reply. The MCP specification reserves
// capabilities.experimental for non-standard capabilities, so a strict client accepts it; serverInfo has fixed fields and is left alone.
func unravisExperimental(withCode bool) map[string]any {
	return map[string]any{"contractVersion": ContractVersion, "tools": ToolNames(withCode)}
}
