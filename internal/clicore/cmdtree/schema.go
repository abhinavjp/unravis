package cmdtree

import (
	"encoding/json"
	"io"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"api-audit-explorer/internal/clicap"
	"api-audit-explorer/internal/clicore"
	"api-audit-explorer/internal/mcp"
)

// auditErrors are the codes an operation that runs an MCP tool can end with.
var auditErrors = []string{"INVALID_ARGUMENT", "PERMISSION_DENIED", "APPROVAL_REQUIRED", "RESULT_EXPIRED", "BUDGET_EXCEEDED", "UPSTREAM_UNAVAILABLE",
	"APP_NOT_RUNNING", "OWNER_BUSY", "UPDATE_IN_PROGRESS", "ENDPOINT_UNTRUSTED", "VERSION_INCOMPATIBLE", "RESULT_TOO_LARGE", "CANCELED", "TIMEOUT"}

type opInfo struct {
	Operation   string `json:"operation"`
	Description string `json:"description"`
}

// describe builds the description of one operation, or false when there is none.
func describe(op string) (map[string]any, bool) {
	if m, ok := clicore.NativeSchema(op); ok {
		return m, true
	}
	row, ok := clicap.Lookup(op)
	if !ok {
		return nil, false
	}
	tool := toolOf(row)
	if tool == "" {
		return nil, false
	}
	for _, t := range mcp.BindingTools() {
		if t.Name != tool {
			continue
		}
		in := t.Input
		if in != nil {
			in["$schema"] = "https://json-schema.org/draft/2020-12/schema"
		}
		return map[string]any{
			"operation":   op,
			"description": t.Description,
			"input":       in,
			"output":      map[string]any{"type": "object", "description": "The structured result of the tool, without schemaVersion and tool (they are in the envelope)."},
			"errors":      auditErrors,
			"examples":    []any{},
		}, true
	}
	return nil, false
}

// ownerReadTools names the tool of a read command that has no tool column in the matrix: it is outside the ten tools a host grant reaches, so
// only the person's own command line runs it (audit.patterns, GAP-03).
var ownerReadTools = map[string]string{"servers.config.history": "servers_config_history", "audit.patterns": "audit_get_patterns", "audit.daily": "audit_get_daily", "audit.hourgrid": "audit_get_hourgrid", "audit.endpointdaily": "audit_get_endpoint_daily", "audit.operations": "audit_get_operations", "audit.stallminutes": "audit_get_stall_minutes", "cases.lanes": "cases_lanes", "call.trace": "audit_get_call_trace", "cases.tracing": "cases_timeline", "cases.suspects": "cases_timeline", "cases.timeline": "cases_timeline", "cases.health": "cases_health", "cases.verify": "cases_health", "cases.resource": "cases_resource", "hosts.list": "hosts_list", "sources.scan": "discover_scan", "ledger.list": "ledger_list"}

// toolOf is the MCP tool an operation runs, from the matrix or from ownerReadTools.
func toolOf(r clicap.Row) string {
	if r.Tool != "" {
		return r.Tool
	}
	return ownerReadTools[r.Op]
}

// operations lists every operation that can be described, sorted.
func operations() []opInfo {
	seen := map[string]bool{}
	var out []opInfo
	add := func(op string) {
		if seen[op] {
			return
		}
		seen[op] = true
		if m, ok := describe(op); ok {
			desc, _ := m["description"].(string)
			out = append(out, opInfo{op, firstSentence(desc)})
		}
	}
	for _, op := range clicore.NativeOps() {
		add(op)
	}
	for _, r := range clicap.Rows() {
		if toolOf(r) != "" {
			add(r.Op)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Operation < out[j].Operation })
	return out
}

func firstSentence(s string) string {
	if i := strings.Index(s, ". "); i >= 0 {
		s = s[:i+1]
	}
	if r := []rune(s); len(r) > 110 {
		s = string(r[:107]) + "..."
	}
	return s
}

func (st *state) schemaCmd() *cobra.Command {
	return &cobra.Command{
		Use:         "schema [operation]",
		Short:       "List the operations, or describe one (its input, output and errors)",
		Example:     "  unravis schema\n  unravis schema audit.compare\n  unravis schema audit.groups -o json",
		Args:        cobra.MaximumNArgs(1),
		Annotations: emitting("schema"),
		RunE: func(c *cobra.Command, args []string) error {
			meta := clicore.Meta{Coverage: "complete", Identifiers: "hidden"}
			if len(args) == 0 {
				ops := operations()
				return st.emit("schema", map[string]any{"operations": ops}, meta, func(w io.Writer) error {
					rows := make([][]string, len(ops))
					for i, o := range ops {
						rows[i] = []string{o.Operation, o.Description}
					}
					return clicore.WriteTable(w, []string{"OPERATION", "DESCRIPTION"}, rows)
				})
			}
			m, ok := describe(args[0])
			if !ok {
				return clicore.NewError(clicore.CodeUnknownOperation, "There is no operation with that id.", "Run 'unravis schema' to list the operations.")
			}
			return st.emit("schema", m, meta, func(w io.Writer) error {
				b, err := json.MarshalIndent(m, "", "  ")
				if err != nil {
					return err
				}
				for _, line := range strings.Split(string(b), "\n") {
					if _, err := io.WriteString(w, clicore.Printable(line)+"\n"); err != nil {
						return err
					}
				}
				return nil
			})
		},
	}
}
