package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"unicode"
)

// BL-954 (GAP-26, GAP-43): cases_plan, the plan-only twin of the command line's case writes. It changes nothing and reads nothing: it
// answers with the command a person (or whoever runs the command line as them) would run. No path and no key is ever taken.

const caseTitleInCommand = "TITLE"

// plainTitle is true when the title can be quoted in a command in any shell without being read as something else.
func plainTitle(s string) bool {
	if strings.ContainsAny(s, "\"'`$\\%!^&|<>") {
		return false
	}
	for _, r := range s {
		if !unicode.IsPrint(r) {
			return false
		}
	}
	return !strings.HasPrefix(s, "-")
}

func (b *Bridge) casesPlan(_ context.Context, raw json.RawMessage) (any, error) {
	var args struct {
		Action       string    `json:"action"`
		ID           string    `json:"id"`
		Title        string    `json:"title"`
		Interval     *int      `json:"interval"`
		Environments *[]string `json:"environments"`
	}
	if err := b.csArgs(raw, &args); err != nil {
		return nil, err
	}
	var command, note string
	if args.Interval != nil && args.Action != "sampler_set" || args.Environments != nil && args.Action != "environments_set" {
		return nil, coded(CodeInvalidArguments, "interval goes with sampler_set and environments with environments_set only")
	}
	switch args.Action {
	case "create":
		title := strings.TrimSpace(args.Title)
		if n := len([]rune(title)); n < 2 || n > 80 || args.ID != "" {
			return nil, coded(CodeInvalidArguments, "create takes title (2 to 80 characters) and no id")
		}
		if !plainTitle(title) {
			title = caseTitleInCommand
			note = "Put the title in place of TITLE: it holds characters a shell could read as something else. "
		}
		command = fmt.Sprintf("unravis cases create \"%s\" --yes", title)
	case "close", "reopen", "import":
		if !csIDPattern.MatchString(args.ID) {
			return nil, badCaseID()
		}
		if args.Title != "" {
			return nil, coded(CodeInvalidArguments, "title goes with create only")
		}
		command = "unravis cases " + args.Action + " " + args.ID + " --yes"
		if args.Action == "import" {
			command = "unravis import run " + args.ID + " PATH --yes"
			note = "PATH is the file or folder on this PC. Run it without --yes first: that checks the files and imports nothing. "
		}
	case "sampler_set", "sampler_clear", "environments_set":
		if !csIDPattern.MatchString(args.ID) {
			return nil, badCaseID()
		}
		if args.Title != "" {
			return nil, coded(CodeInvalidArguments, "title goes with create only")
		}
		switch args.Action {
		case "sampler_set":
			every := 15
			if args.Interval != nil {
				every = *args.Interval
			}
			if every != 5 && every != 15 && every != 30 && every != 60 {
				return nil, coded(CodeInvalidArguments, "interval must be 5, 15, 30 or 60")
			}
			command = fmt.Sprintf("unravis cases sampler set %s --interval %d --yes", args.ID, every)
			note = "Run it without --yes first: that prints the notice --yes confirms. "
		case "sampler_clear":
			command = "unravis cases sampler clear " + args.ID + " --yes"
		default:
			if args.Environments == nil {
				return nil, coded(CodeInvalidArguments, "environments_set takes environments (an empty list clears them)")
			}
			command = "unravis cases environments set " + args.ID
			for _, n := range *args.Environments {
				if n = strings.TrimSpace(n); n == "" || !plainTitle(n) {
					n, note = "NAME", "Put the names in place of NAME: some hold characters a shell could read as something else. "
				}
				command += " \"" + n + "\""
			}
			if len(*args.Environments) == 0 {
				command += " --none"
			}
			command += " --yes"
		}
	default:
		return nil, coded(CodeInvalidArguments, "action must be create, close, reopen, import, sampler_set, sampler_clear or environments_set")
	}
	return map[string]any{"action": args.Action, "applied": false, "command": command,
		"note": note + "Nothing was changed: this tool only plans. Ask the person to run the command, or do it in the app. A case locked with its own key is changed in the app."}, nil
}

func casesPlanTool() map[string]any {
	return map[string]any{"name": "cases_plan",
		"description": "Cached, no query. PLAN ONLY: nothing is made, closed, reopened, imported, recorded or set. " +
			"Gives the command line command that would make a case (action create, with title), close or reopen one (action close or reopen, with id), import files into one (action import, with id; the person fills in the path), start or stop its sampler (sampler_set with interval, sampler_clear) or replace its environment names (environments_set with environments). Read the sampler and environments with cases_show. " +
			"Answer: action, applied (always false), command, note. No path and no key is taken. Use cases_list and cases_show first to find the case and its state. " +
			"Example: {\"action\":\"close\",\"id\":\"aaaaaaaaaaaaaaaaaaaaaaaaab\"}. Works only for an AI tool run by the person on this PC, never for an AI host with a limited grant.",
		"inputSchema": object(map[string]any{
			"action":       map[string]any{"type": "string", "enum": []string{"create", "close", "reopen", "import", "sampler_set", "sampler_clear", "environments_set"}, "description": "What to plan"},
			"id":           map[string]any{"type": "string", "pattern": "^[a-z2-7]{26}$", "description": "Case id from cases_list, for every action but create"},
			"interval":     map[string]any{"type": "integer", "enum": []int{5, 15, 30, 60}, "description": "Seconds between samples, for sampler_set (default 15)"},
			"environments": map[string]any{"type": "array", "maxItems": 20, "items": map[string]any{"type": "string", "maxLength": 80}, "description": "The whole new list of names, for environments_set"},
			"title":        map[string]any{"type": "string", "minLength": 2, "maxLength": 80, "description": "The new case's title, for create"},
		}, "action"),
		"annotations": map[string]any{"readOnlyHint": true, "destructiveHint": false, "idempotentHint": true, "openWorldHint": false}}
}
