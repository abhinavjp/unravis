package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"time"

	"api-audit-explorer/internal/audit"
)

// BL-1065: "zone" on the drill-down reads. Every instant in the answer stays the UTC string it was; beside each one, "<name>Local"
// holds the same instant in the zone. The tool itself never sees the argument, so cursors, limits and cached results are the same with
// and without it, and times the caller gives are never read in the zone. audit_compare does the same for its window block
// (ResolveWindow); daily, hourgrid and breakdown take a zone of their own that cuts days and hours.

var localTimeTools = map[string]bool{
	"audit_get_timeline": true, "audit_compare_timelines": true, "audit_get_requests": true, "audit_get_slowest": true, "audit_get_activity": true,
	"audit_get_patterns": true, "audit_get_stall_minutes": true, "audit_get_call_trace": true,
}

var localZoneSchema = map[string]any{"type": "string", "pattern": "^[A-Za-z0-9_/+-]{1,64}$",
	"description": "IANA time zone name such as Europe/Paris. Adds a <name>Local field beside every time in the answer; the UTC times stay as they are, and times you give are not read in it."}

// withLocalTimes runs one of the drill-down tools with its "zone" argument taken out, then adds the local times. A name that is not a
// real zone is refused before anything is read.
func (b *Bridge) withLocalTimes(ctx context.Context, name string, raw json.RawMessage) (any, bool, error) {
	var args map[string]json.RawMessage
	if !localTimeTools[name] {
		return nil, false, nil
	}
	_ = json.Unmarshal(raw, &args) // bad JSON leaves no "zone" here and gets the tool's own refusal
	z, ok := args["zone"]
	if !ok {
		return nil, false, nil
	}
	var zone string
	if json.Unmarshal(z, &zone) != nil {
		return nil, true, coded(CodeInvalidArguments, "zone must be an IANA time zone name such as Europe/Paris")
	}
	loc, err := audit.LoadZone(zone)
	if zone == "" || err != nil {
		return nil, true, coded(CodeInvalidArguments, "zone must be an IANA time zone name such as Europe/Paris")
	}
	delete(args, "zone")
	rest, err := json.Marshal(args)
	if err != nil {
		return nil, true, coded(CodeInternal, "the request could not be built")
	}
	result, err := b.call(ctx, name, rest)
	if err != nil {
		return nil, true, err
	}
	data, err := json.Marshal(result)
	if err != nil {
		return nil, true, coded(CodeInternal, "the answer could not be read")
	}
	var out map[string]any
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if err := dec.Decode(&out); err != nil {
		return nil, true, coded(CodeInternal, "the answer could not be read")
	}
	addLocalTimes(out, loc)
	out["zone"] = zone
	return out, true, nil
}

// addLocalTimes walks the answer and writes the local form beside every string that is an RFC 3339 instant.
func addLocalTimes(v any, loc *time.Location) {
	switch t := v.(type) {
	case []any:
		for _, e := range t {
			addLocalTimes(e, loc)
		}
	case map[string]any:
		add := map[string]string{}
		for k, e := range t {
			s, ok := e.(string)
			if !ok {
				if k == "query" {
					continue // the echo of what was asked can be sent back to audit_compare, which takes no other field
				}
				addLocalTimes(e, loc)
				continue
			}
			if at, err := time.Parse(time.RFC3339Nano, s); err == nil && !at.IsZero() && !strings.HasSuffix(k, "Local") {
				add[k+"Local"] = at.In(loc).Format(time.RFC3339Nano)
			}
		}
		for k, s := range add {
			t[k] = s
		}
	}
}
