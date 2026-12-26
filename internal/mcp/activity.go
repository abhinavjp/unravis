package mcp

import (
	"api-audit-explorer/internal/audit"
	"context"
	"encoding/json"
)

func (b *Bridge) activity(ctx context.Context, raw json.RawMessage) (any, error) {
	var input audit.ActivityInput
	if err := strictArgs(raw, &input); err != nil {
		return nil, err
	}
	if err := b.planSources(ctx, input.SourceIDs, "answer"); err != nil {
		return nil, err
	}
	if len(input.SourceIDs) > 0 { // before validation, as in audit_compare
		if err := b.checkScope(input); err != nil {
			return nil, err
		}
	}
	input.Limit = defaultLimit(raw, input.Limit, 20)
	if input.UserID != nil && !b.identifiersAllowed() {
		// The user filter is an identifier filter like the ones of audit_compare: with identifiers hidden, repeated filtered pages would
		// reveal which user ids exist. (The input type accepts it although the published schema does not list it.)
		return nil, codedWire(CodeInvalidArguments, WirePermissionRequired, "The userId filter is not available: "+b.noIdentifiers()+" User ids are hidden, and filtering on them would reveal them")
	}
	if input.Operation != "" && b.suppressing() {
		// A host that hides small counts must not be able to ask for one API at a time: the filter would show the calls of a group that is hidden.
		return nil, codedWire(CodeInvalidArguments, WirePermissionRequired, "The operation filter is not available to a host that hides small counts: it would show the calls of one API at a time.")
	}
	if _, err := audit.ActivityQuery(input); err != nil {
		return nil, err
	}
	// What the cursor pages through is the window and sources, not the page size or the cursor itself.
	paging := input
	paging.Cursor, paging.Limit = "", 0
	fp := fingerprint("audit_get_activity", paging)
	pos, err := b.openCursor("audit_get_activity", fp, input.Cursor)
	if err != nil {
		return nil, err
	}
	input.Cursor = pos
	var page audit.Page
	if err := b.request(ctx, "/api/activity", input, &page); err != nil {
		return nil, err
	}
	if page.NextCursor, err = b.sealCursor("audit_get_activity", fp, page.NextCursor); err != nil {
		return nil, err
	}
	rows := make([]map[string]any, 0, len(page.Rows))
	for _, r := range page.Rows {
		rows = append(rows, map[string]any{"sourceId": r.SourceID, "controller": r.Controller, "action": r.Action, "kind": r.Kind, "outcome": r.Outcome, "initiatedAt": r.InitiatedAt, "completedAt": r.CompletedAt, "durationMs": r.DurationMs, "apiTimeMs": r.ApiTimeMs, "auditCreateTimeMs": r.AuditCreateTimeMs, "payloadRecordTimeMs": r.PayloadRecordTimeMs})
	}
	return map[string]any{"start": input.Start, "end": input.End, "sourceIds": input.SourceIDs, "rows": rows, "sources": page.Sources, "nextCursor": page.NextCursor, "truncated": page.Truncated, "note": "Recorded activity overlapping this absolute window, newest-first and paginated. Includes earlier starts with known recorded completion after the window begins. Earlier records with no completion are excluded because they cannot establish continued activity. All request types/outcomes in the selected sources are included; no baseline query is performed. Incomplete pages/source failures are not full incident coverage. Overlap does not prove causation, parent-child relations, database waits, CPU or queue state; cross-server clock differences may affect apparent order."}, nil
}
