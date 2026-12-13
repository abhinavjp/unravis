package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"api-audit-explorer/internal/audit"
)

// GAP-15 (BL-1053): audit_get_requests reads the app's own POST /api/requests, as the Incomplete panel and the stale list do. Beyond the
// first version it takes
//   - state: complete, incomplete, invalid, pending, unclassified or all (the quality tiles);
//   - order: newest (the default) or oldest. Oldest first lists work that never finished, so it needs an unfinished list: state incomplete
//     or pending, or a comparison whose completion filter is already incomplete or pending. The tool then sends the comparison's query with
//     that completion filter, which is what the screen's stale list sends;
//   - no apiKey: every API of the comparison's query and sources, with the source, controller, action and kind on each row, like
//     audit_get_slowest.
//
// The page cap (100), the cursor and the fields of a row are the same as before: no payload, URL, address, agent or header.

// requestsAnswerNote is the note of one page of audit_get_requests.
const requestsAnswerNote = "A metadata page, newest first unless order is oldest; not a random sample or a complete ranking of slow requests. With order oldest it lists unfinished requests only, the ones that waited longest first. AuditCreateTime plus ApiTime make up total latency; PayloadRecordTime happens after the response and is not latency. Do not infer database, network or queue wait from them without checking their instrumentation in code."

func (b *Bridge) requests(ctx context.Context, raw json.RawMessage) (any, error) {
	var args struct {
		ResultID string `json:"resultId"`
		APIKey   string `json:"apiKey"`
		Cursor   string `json:"cursor"`
		Limit    int    `json:"limit"`
		State    string `json:"state"`
		Order    string `json:"order"`
	}
	if err := strictArgs(raw, &args); err != nil {
		return nil, err
	}
	args.Limit = defaultLimit(raw, args.Limit, 20)
	if args.Limit < 1 || args.Limit > 100 || len(args.Cursor) > 4096 {
		return nil, errors.New("limit must be 1–100 and cursor at most 4096 bytes")
	}
	if err := audit.ValidateState(args.State); err != nil {
		return nil, errors.New("state must be complete, incomplete, invalid, pending, unclassified or all")
	}
	order, err := audit.NormalizeOrder(args.Order)
	if err != nil {
		return nil, errors.New("order must be newest or oldest")
	}
	result, err := b.cached(args.ResultID)
	if err != nil {
		return nil, err
	}
	query := result.Query
	if order == audit.OrderOldest {
		if query, err = oldestFirstQuery(query, args.State); err != nil {
			return nil, err
		}
	}
	var group audit.Comparison
	if args.APIKey != "" {
		if group, err = findGroup(result, args.APIKey); err != nil {
			return nil, err
		}
		if b.hiddenGroup(result, group) {
			return nil, b.groupHidden()
		}
	} else if b.suppressing() {
		// A page of every API, filtered by state and paged to its end, would count the requests of the groups this host is not shown.
		return nil, codedWire(CodeInvalidArguments, WirePermissionRequired, fmt.Sprintf("This host reads requests one API group at a time: give the apiKey of a group (audit_get_groups lists them). A page of every API would include groups of fewer than %d events, which are hidden from the host.", b.minCohort))
	}
	// A call that asks for nothing new keeps the fingerprint (and so the cursors) it always had.
	fp := fingerprint("audit_get_requests", result.Query, args.APIKey)
	if args.State != "" || order != audit.OrderNewest || args.APIKey == "" {
		fp = fingerprint("audit_get_requests", query, args.APIKey, args.State, order)
	}
	pos, err := b.openCursor("audit_get_requests", fp, args.Cursor)
	if err != nil {
		return nil, err
	}
	in := audit.PageInput{Query: query, APIKey: args.APIKey, State: args.State, Cursor: pos, Limit: args.Limit}
	if order == audit.OrderOldest {
		in.Order = order
	}
	var page audit.Page
	if err = b.request(ctx, "/api/requests", in, &page); err != nil {
		return nil, err
	}
	rows := make([]map[string]any, 0, len(page.Rows))
	for _, record := range page.Rows {
		row := b.projectRecord(record)
		if args.APIKey == "" {
			row["sourceId"], row["controller"], row["action"], row["kind"] = record.SourceID, record.Controller, record.Action, record.Kind
		}
		rows = append(rows, row)
	}
	if err = b.evidenceRefs(ctx, page.Rows, rows, group.SourceID); err != nil {
		return nil, err
	}
	if page.NextCursor, err = b.sealCursor("audit_get_requests", fp, page.NextCursor); err != nil {
		return nil, err
	}
	out := map[string]any{"resultId": args.ResultID, "query": echoQuery(query), "order": order, "rows": rows, "nextCursor": page.NextCursor, "sources": page.Sources, "truncated": page.Truncated, "note": requestsAnswerNote}
	if args.State != "" {
		out["state"] = args.State
	}
	if args.APIKey != "" {
		out["sourceId"], out["controller"], out["action"], out["kind"], out["outcome"] = group.SourceID, group.Controller, group.Action, group.Kind, group.Outcome
	}
	b.withProvenance(out, page.Provenance)
	return out, nil
}

// oldestFirstQuery returns the query an oldest-first page is sent with. The server allows oldest first only for a list of unfinished work,
// so the completion filter has to be incomplete or pending: the comparison's own when it is, else the state asked for.
func oldestFirstQuery(q audit.Query, state string) (audit.Query, error) {
	switch audit.EffectiveCompletion(q) {
	case audit.StateIncomplete, audit.StatePending:
		return q, nil
	case "":
		if state == audit.StateIncomplete || state == audit.StatePending {
			q.Completion = state
			return q, nil
		}
	}
	return q, errors.New("order oldest lists unfinished requests: give state incomplete or pending, or compare with completion incomplete or pending")
}
