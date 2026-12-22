package mcp

import (
	"encoding/json"

	"api-audit-explorer/internal/glossary"
)

// GAP-50 (BL-1068): glossary_get, the screen's glossary as text. Static: the words are built into the program from the Help
// drawer's own deck, so no app, case or connection is needed.
func (b *Bridge) glossaryGet(raw json.RawMessage) (any, error) {
	var args struct {
		Term string `json:"term"`
	}
	if err := strictArgs(raw, &args); err != nil {
		return nil, err
	}
	terms := glossary.Find(args.Term)
	return map[string]any{"count": len(terms), "terms": terms}, nil
}

func glossaryTools() []map[string]any {
	return []map[string]any{{"name": "glossary_get",
		"description": "Cached, no query. The glossary of the Help drawer: what each word on screen and in answers means (P95, Extra waiting, ...), with what it does not mean. Read it before explaining a measurement to a person. " +
			"Give term for one word or a search; leave it out for every term. Answer: count, terms[] {id, term, hint, definition, notMeaning, aliases}. Needs no app, case or connection. Example: {\"term\":\"p95\"}.",
		"inputSchema": map[string]any{"type": "object", "additionalProperties": false, "properties": map[string]any{
			"term": map[string]any{"type": "string", "maxLength": 100, "description": "A word as shown on screen, or words to search for, for example p95 or slow requests. Empty returns every term."}}},
		"annotations": map[string]any{"readOnlyHint": true, "destructiveHint": false, "idempotentHint": true, "openWorldHint": false}}}
}
