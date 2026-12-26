package mcp

import (
	"context"
	"fmt"

	"api-audit-explorer/internal/audit"
	"api-audit-explorer/internal/evidence"
)

// BL-1009 D-5: plan, do not run. A tool that takes sourceIds reads at most audit.MaxSources of them. A call that names more is refused before
// any query, and the refusal carries the groups to call one after another. Every such tool goes through planSources, so the command line,
// the MCP tools and Code mode give the same plan.

const sourcePlanAction = "Repeat the same request once for each group of the plan, one at a time, with only that group's sources."

// sourcePlanTools are the tools whose refusal can carry a plan (their error schema says so).
var sourcePlanTools = map[string]bool{
	"audit_compare": true, "audit_get_activity": true, "audit_get_patterns": true, "audit_get_daily": true, "audit_get_hourgrid": true,
	"audit_get_endpoint_daily": true, "audit_get_stall_minutes": true,
}

// planSources returns nil for a call that one read can serve (or that names no source: the tool's own validation says so) and otherwise the
// refusal with the plan. It reads the list of connected sources, never a source; the app connects at most audit.MaxSources at a time, so until
// it can open saved sources on demand (BL-1006) a longer list names some that are not connected, and the sentence says so. what names the tool's answer in the sentence.
func (b *Bridge) planSources(ctx context.Context, ids []string, what string) error {
	if len(ids) <= audit.MaxSources {
		return nil
	}
	if len(ids) > audit.MaxPlanSources {
		_, err := audit.PlanBatches(ids, nil)
		return coded(CodeInvalidArguments, err.Error())
	}
	sources, err := b.sourceList(ctx) // on a host's bridge only the sources of its grant: any other id or label is an unknown name
	if err != nil {
		return err
	}
	plan, err := audit.PlanBatches(ids, sources)
	if err != nil {
		return coded(CodeInvalidArguments, err.Error())
	}
	for i := range plan.Issues {
		plan.Issues[i].Name = patClean(evidence.ScrubSecrets(plan.Issues[i].Name), patMaxName) // the caller's own text, bounded and without secrets or control characters
	}
	msg := fmt.Sprintf("%d audit sources were named and one call takes at most %d, so nothing was read.", len(ids), audit.MaxSources)
	action := sourcePlanAction
	if len(plan.Batches) == 0 {
		msg += fmt.Sprintf(" None of the names is one connected source; at most %d can be connected at a time.", audit.MaxSources)
		action = "List the connected sources and name them by id."
	} else {
		msg += fmt.Sprintf(" Run one call for each group of the plan, one at a time. Each group is its own %s: rates and ratios are not added across groups.", what)
		if n := len(plan.Issues); n > 0 {
			msg += fmt.Sprintf(" Names left out (not connected now, or a label two sources share): %d; at most %d sources can be connected at a time.", n, audit.MaxSources)
		}
	}
	return &CodedError{Code: CodeInvalidArguments, Msg: msg, Action: action, Plan: &plan}
}

// sourceList is the list of connected sources the caller may see: a host sees only the sources of its grant, never the others' ids or labels.
func (b *Bridge) sourceList(ctx context.Context) ([]audit.Source, error) {
	var sources []audit.Source
	if err := b.request(ctx, "/api/sources", nil, &sources); err != nil {
		return nil, err
	}
	kept := make([]audit.Source, 0, len(sources))
	for _, s := range sources {
		if _, ok := b.sources[s.ID]; ok || !b.scoped {
			kept = append(kept, s)
		}
	}
	return kept, nil
}

// sourceIDsSchema is the input schema of sourceIds on every tool that plans.
func sourceIDsSchema(extra string) map[string]any {
	return map[string]any{"type": "array", "items": textSchema("Connected source ID"), "minItems": 1, "maxItems": audit.MaxPlanSources, "uniqueItems": true,
		"description": fmt.Sprintf("Connected source IDs from audit_list_sources, 1 to %d%s. With %d to %d nothing is read: the call is refused and error.plan.groups holds the ids in groups of at most %d, each ready to send as the sourceIds of one call (a label is accepted there too), and error.plan.issues the names it could not place.",
			audit.MaxSources, extra, audit.MaxSources+1, audit.MaxPlanSources, audit.MaxSources)}
}

// sourcePlanSchema describes error.plan.
func sourcePlanSchema() map[string]any {
	text := map[string]any{"type": "string"}
	return map[string]any{
		"type": "object", "required": []any{"groups", "issues"},
		"description": "Present only when the call named more sources than one read takes. Nothing was read.",
		"properties": map[string]any{
			"groups": map[string]any{"type": "array", "items": map[string]any{"type": "array", "items": text}, "description": "Source ids in the order given, at most 8 a group. Send each group as the sourceIds of its own call, one at a time; do not add rates or ratios across groups."},
			"issues": map[string]any{"type": "array", "description": "Names in no group.", "items": map[string]any{"type": "object", "required": []any{"position", "name", "code"},
				"properties": map[string]any{"position": map[string]any{"type": "integer", "description": "Place in the list given, from 0."}, "name": text, "code": map[string]any{"type": "string", "enum": []any{audit.BatchUnknownName, audit.BatchAmbiguousName}}}}},
		},
	}
}
