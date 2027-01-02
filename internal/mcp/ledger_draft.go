package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"unicode/utf8"
)

// GAP-58 (BL-1071): ledger_draft is the draft-only twin of the command line's ledger and checklist writes. It writes nothing and reads
// nothing: it answers with the draft and the command a person would run to keep it. Evidence, state and facts are never drafted.

const ledgerDraftText = "TEXT"

func (b *Bridge) ledgerDraft(_ context.Context, raw json.RawMessage) (any, error) {
	var args struct {
		Kind string `json:"kind"`
		Text string `json:"text"`
		ID   string `json:"id"`
		List string `json:"list"`
	}
	if err := b.csArgs(raw, &args); err != nil {
		return nil, err
	}
	text := strings.TrimSpace(args.Text)
	if args.ID != "" && !csIDPattern.MatchString(args.ID) {
		return nil, badCaseID()
	}
	limit := 2000
	if args.Kind == "checklist" {
		limit = 500
	}
	if n := utf8.RuneCountInString(text); n < 1 || n > limit {
		return nil, coded(CodeInvalidArguments, "text is 1 to 2000 characters, 500 for a checklist line")
	}
	quoted, note := text, ""
	if !plainTitle(text) {
		quoted, note = ledgerDraftText, "Put the draft text in place of TEXT: it holds characters a shell could read as something else. "
	}
	var command string
	switch args.Kind {
	case "theory":
		if args.List != "" {
			return nil, coded(CodeInvalidArguments, "list goes with checklist only")
		}
		command = "unravis ledger add \"" + quoted + "\""
		if args.ID != "" {
			command += " --case " + args.ID
		}
	case "checklist":
		list := args.List
		if list == "" {
			list = "todo"
		}
		if args.ID == "" || (list != "todo" && list != "doing" && list != "learned" && list != "ruled_out") {
			return nil, coded(CodeInvalidArguments, "a checklist line takes id and list: todo, doing, learned or ruled_out")
		}
		command = "unravis cases checklist add " + args.ID + " \"" + quoted + "\" --list " + list
	default:
		return nil, coded(CodeInvalidArguments, "kind must be theory or checklist")
	}
	return map[string]any{"kind": args.Kind, "applied": false, "command": command + " --yes",
		"note": note + "Nothing was saved: this tool only drafts. The person decides and runs the command, or adds it in the app."}, nil
}

func ledgerDraftTool() map[string]any {
	return map[string]any{"name": "ledger_draft",
		"description": "Cached, no query. DRAFT ONLY: nothing is saved. Drafts a theory for the shared findings ledger (kind theory; with id, for that case) or a line for a case's checklist (kind checklist, with id and list) and gives the command line that would keep it. " +
			"Answer: kind, applied (always false), command, note. Read ledger_list and cases_show (sections checklist and theories) first so you do not draft what is already there. " +
			"Example: {\"kind\":\"theory\",\"text\":\"Pool exhaustion after the release\"}. Works only for an AI tool run by the person on this PC, never for an AI host with a limited grant.",
		"inputSchema": object(map[string]any{
			"kind": map[string]any{"type": "string", "enum": []string{"theory", "checklist"}, "description": "What to draft"},
			"text": map[string]any{"type": "string", "minLength": 1, "maxLength": 2000, "description": "The drafted text (500 characters at most for a checklist line)"},
			"id":   map[string]any{"type": "string", "pattern": "^[a-z2-7]{26}$", "description": "Case id from cases_list; needed for checklist, optional for theory"},
			"list": map[string]any{"type": "string", "enum": []string{"todo", "doing", "learned", "ruled_out"}, "description": "The checklist list, for checklist (default todo)"},
		}, "kind", "text"),
		"annotations": map[string]any{"readOnlyHint": true, "destructiveHint": false, "idempotentHint": true, "openWorldHint": false}}
}
