package clisrv

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"api-audit-explorer/internal/casestore"
	"api-audit-explorer/internal/clicore"
	"api-audit-explorer/internal/evidence"
	"api-audit-explorer/internal/ledger"
	"api-audit-explorer/internal/mcp"
)

// The small parity writes: a case's sampler and environments (BL-1069, GAP-52), and the findings ledger and checklist (BL-1071, GAP-58).
//
// They follow the case writes (case_writes.go): the person's own command line only, a dry run unless "apply" is true, two lines in the
// cases audit log (ids only, never typed text), and the dashboard's own routes through InternalCase, so the checks, gates and locks are
// the screen's. AI tools and Code mode only get a plan or a draft (cases_plan, ledger_draft). Reuse and copy-shared stay in the app. No
// answer of a write repeats typed text.

var (
	entryIDRE   = regexp.MustCompile(`^[0-9a-f]{12}$`)
	parityPath  = regexp.MustCompile(`^/api/cases/` + caseIDPart + `/(sampler|environments|checklist|checklist/[0-9a-f]{32}|ledger|ledger/[0-9a-f]{12})$`)
	sharedEntry = regexp.MustCompile(`^/api/ledger/[0-9a-f]{12}$`)
)

// allowedParityCall is the part of InternalCase's allow list that belongs to these writes.
func allowedParityCall(method, path string) bool {
	if method == http.MethodGet {
		return path == "/api/ledger"
	}
	if path == "/api/ledger" {
		return method == http.MethodPost
	}
	if sharedEntry.MatchString(path) {
		return method == http.MethodPut || method == http.MethodDelete
	}
	m := parityPath.FindStringSubmatch(path)
	if m == nil {
		return false
	}
	switch m[1] {
	case "sampler":
		return method == http.MethodPost || method == http.MethodDelete
	case "environments":
		return method == http.MethodPut
	case "checklist", "ledger":
		return method == http.MethodPost
	}
	return method == http.MethodPut || method == http.MethodDelete
}

// ParityChange is the answer of every write here. Applied false is a dry run.
type ParityChange struct {
	Action  string `json:"action"`
	Applied bool   `json:"applied"`
	// Case is empty for the shared ledger.
	Case   string `json:"case,omitempty"`
	ItemID string `json:"itemId,omitempty"`
	// Fields names what a set changes, never the values.
	Fields       []string `json:"fields,omitempty"`
	Environments []string `json:"environments,omitempty"`
	IntervalSec  int      `json:"intervalSec,omitempty"`
	// Notice is what --yes confirms when recording starts.
	Notice string `json:"notice,omitempty"`
}

type parityArgs struct {
	ID           string    `json:"id"`
	Item         string    `json:"item"`
	Apply        bool      `json:"apply"`
	Interval     int       `json:"interval"`
	Environments *[]string `json:"environments"`
	List         *string   `json:"list"`
	Text         *string   `json:"text"`
	Suspect      *string   `json:"suspect"`
	State        *string   `json:"state"`
	Notes        *string   `json:"notes"`
	Settles      *string   `json:"settles"`
}

// parityFields are the fields each operation takes besides apply.
var parityFields = map[string]string{
	"cases.sampler.get": "id", "cases.sampler.set": "id interval", "cases.sampler.clear": "id",
	"cases.environments.get": "id", "cases.environments.set": "id environments",
	"cases.checklist.list": "id", "cases.checklist.add": "id list text suspect", "cases.checklist.set": "id item list text suspect", "cases.checklist.remove": "id item",
	"cases.theories.list": "id", "ledger.add": "id text", "ledger.set": "id item text state notes settles", "ledger.remove": "id item",
}

// parityRead says whether op only reads.
func parityRead(op string) bool {
	return strings.HasSuffix(op, ".get") || strings.HasSuffix(op, ".list")
}

func badParity(msg string) *clicore.Error {
	return clicore.NewError(clicore.CodeInvalidArgument, msg, "")
}

// parityDecode reads the arguments and refuses a field the operation does not take.
func parityDecode(op string, args json.RawMessage) (parityArgs, *clicore.Error) {
	var in parityArgs
	if e := decodeStrict(args, &in); e != nil {
		return in, e
	}
	var named map[string]json.RawMessage
	if json.Unmarshal(args, &named) != nil {
		return in, badParity("The request is not valid JSON of the expected shape.")
	}
	takes := " " + parityFields[op] + " "
	for k := range named {
		if k == "apply" && !parityRead(op) {
			continue
		}
		if !strings.Contains(takes, " "+strings.ToLower(k)+" ") {
			return in, badParity("That operation does not take " + strings.ToLower(k) + ".")
		}
	}
	if in.ID == "" && !strings.HasPrefix(op, "ledger.") {
		return in, badParity("id is not a case id (26 characters).")
	}
	if in.ID != "" {
		if _, err := casestore.ParseID(in.ID); err != nil {
			return in, badParity("id is not a case id (26 characters).")
		}
	}
	return in, nil
}

// parity runs one of the operations of parityFields.
func (s *server) parity(ctx context.Context, op string, args json.RawMessage) (any, *clicore.Error) {
	in, e := parityDecode(op, args)
	if e != nil {
		return nil, e
	}
	switch op {
	case "cases.sampler.get":
		return s.readSection(ctx, in.ID, "sampler", "sampler")
	case "cases.environments.get":
		return s.readSection(ctx, in.ID, "environments", "environments")
	case "cases.checklist.list":
		return s.listChecklist(ctx, in.ID)
	case "cases.theories.list":
		return s.listTheories(ctx, in.ID)
	}
	out := ParityChange{Action: op, Case: in.ID, ItemID: in.Item}
	method, path, body, e := s.planParity(ctx, op, in, &out)
	if e != nil {
		return nil, e
	}
	if !in.Apply {
		return out, nil
	}
	out.Notice = ""
	return finishWrite(ctx, "read it again before you try again.", func(run context.Context) (any, *clicore.Error) {
		return s.applyParity(run, op, method, path, body, out)
	})
}

// planParity checks the request against what is there and builds the dashboard call. It changes nothing.
func (s *server) planParity(ctx context.Context, op string, in parityArgs, out *ParityChange) (method, path string, body []byte, e *clicore.Error) {
	if in.ID != "" {
		if _, e = s.caseForWrite(ctx, in.ID, "open"); e != nil {
			return
		}
	}
	base := "/api/cases/" + in.ID
	encode := func(v any) {
		b, err := json.Marshal(v)
		if err != nil {
			e = clicore.NewError(clicore.CodeInternal, "The request could not be encoded.", "")
		}
		body = b
	}
	switch op {
	case "cases.sampler.set":
		if in.Interval != 5 && in.Interval != 15 && in.Interval != 30 && in.Interval != 60 {
			e = badParity("The interval must be 5, 15, 30 or 60 seconds.")
			return
		}
		out.IntervalSec, out.Notice = in.Interval, evidence.GatingBanner()
		method, path = http.MethodPost, base+"/sampler"
		encode(map[string]any{"intervalSec": in.Interval, "ackGating": true, "ackText": evidence.GatingBanner()})
	case "cases.sampler.clear":
		method, path = http.MethodDelete, base+"/sampler"
	case "cases.environments.set":
		if in.Environments == nil {
			e = badParity("environments is required (an empty list clears them).")
			return
		}
		out.Environments = []string{}
		for _, n := range *in.Environments {
			if n = strings.TrimSpace(n); n == "" || !goodName(n, 200) {
				e = badParity("An environment name is empty, too long or holds control characters.")
				return
			}
			out.Environments = append(out.Environments, n)
		}
		method, path = http.MethodPut, base+"/environments"
		encode(map[string]any{"environments": out.Environments})
	case "cases.checklist.add", "cases.checklist.set", "cases.checklist.remove":
		method, path, body, e = s.planChecklist(ctx, op, in, out)
	default:
		method, path, body, e = s.planTheory(ctx, op, in, out)
	}
	return
}

func goodName(s string, max int) bool {
	return utf8.ValidString(s) && utf8.RuneCountInString(s) <= max && strings.IndexFunc(s, func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\t' }) < 0
}

type checklistWire struct {
	Items []struct {
		ID      string `json:"id"`
		List    string `json:"list"`
		Text    string `json:"text"`
		Suspect string `json:"suspect"`
		Order   int    `json:"order"`
	} `json:"items"`
}

func (s *server) checklistOf(ctx context.Context, id string) ([]byte, checklistWire, *clicore.Error) {
	var w checklistWire
	raw, e := s.get(ctx, "/api/cases/"+id+"/checklist")
	if e != nil {
		return nil, w, e
	}
	if json.Unmarshal(raw, &w) != nil {
		return nil, w, clicore.NewErrorAfterWork(clicore.CodeInternal, "The case store gave an answer this command line does not understand.", "")
	}
	return raw, w, nil
}

func (s *server) planChecklist(ctx context.Context, op string, in parityArgs, out *ParityChange) (method, path string, body []byte, e *clicore.Error) {
	path = "/api/cases/" + in.ID + "/checklist"
	var it casestore.ChecklistItem
	it.Order = casestore.OrderAuto
	if op != "cases.checklist.add" {
		if !casestore.ValidPlanID(in.Item) {
			e = badParity("That is not a checklist item id. Run 'unravis cases checklist list " + in.ID + "'.")
			return
		}
		_, w, ge := s.checklistOf(ctx, in.ID)
		if ge != nil {
			e = ge
			return
		}
		found := false
		for _, x := range w.Items {
			if x.ID == in.Item {
				it.List, it.Text, it.Suspect, found = x.List, x.Text, x.Suspect, true
			}
		}
		if !found {
			e = clicore.NewError(clicore.CodeNotFound, "That checklist item is not in this case.", "Run 'unravis cases checklist list "+in.ID+"'.")
			return
		}
		path += "/" + in.Item
	}
	if op == "cases.checklist.remove" {
		return http.MethodDelete, path, nil, nil
	}
	for _, f := range []struct {
		name  string
		from  *string
		value *string
	}{{"list", in.List, &it.List}, {"text", in.Text, &it.Text}, {"suspect", in.Suspect, &it.Suspect}} {
		if f.from != nil {
			*f.value = *f.from
			out.Fields = append(out.Fields, f.name)
		}
	}
	if len(out.Fields) == 0 {
		e = badParity("Nothing to change: give a list, a text or a suspect.")
		return
	}
	clean, err := casestore.CleanChecklistItem(it)
	if err != nil {
		e = badParity("That checklist item is not valid. Check the list name, the length of the text and the suspect id.")
		return
	}
	b, err := json.Marshal(map[string]any{"list": clean.List, "text": clean.Text, "suspect": clean.Suspect})
	if err != nil {
		e = clicore.NewError(clicore.CodeInternal, "The request could not be encoded.", "")
		return
	}
	method = http.MethodPut
	if op == "cases.checklist.add" {
		method = http.MethodPost
	}
	return method, path, b, nil
}

// theoriesOf reads the shared ledger (id "") or a case's own, as the screen does.
func (s *server) theoriesOf(ctx context.Context, id string) ([]byte, []ledger.Hypothesis, *clicore.Error) {
	var raw []byte
	var e *clicore.Error
	if id != "" {
		raw, e = s.get(ctx, "/api/cases/"+id+"/ledger")
	} else {
		var status int
		status, raw, e = s.caseDo(ctx, http.MethodGet, "/api/ledger", "", "", nil)
		if e == nil && status != http.StatusOK {
			e = caseRefusal(status, raw)
		}
	}
	if e != nil {
		return nil, nil, e
	}
	var list []ledger.Hypothesis
	if json.Unmarshal(raw, &list) != nil {
		return nil, nil, clicore.NewErrorAfterWork(clicore.CodeInternal, "The ledger gave an answer this command line does not understand.", "")
	}
	return raw, list, nil
}

func (s *server) planTheory(ctx context.Context, op string, in parityArgs, out *ParityChange) (method, path string, body []byte, e *clicore.Error) {
	path = "/api/ledger"
	if in.ID != "" {
		path = "/api/cases/" + in.ID + "/ledger"
	}
	marshal := func(v any) {
		b, err := json.Marshal(v)
		if err != nil {
			e = clicore.NewError(clicore.CodeInternal, "The request could not be encoded.", "")
		}
		body = b
	}
	goodText := func(t string) bool {
		return strings.TrimSpace(t) != "" && utf8.RuneCountInString(t) <= ledger.MaxTextLen
	}
	if op == "ledger.add" {
		if in.Text == nil || !goodText(*in.Text) {
			e = badParity("The text of a theory is 1 to 2000 characters.")
			return
		}
		out.Fields, method = []string{"text"}, http.MethodPost
		marshal(map[string]string{"text": *in.Text})
		return
	}
	if !entryIDRE.MatchString(in.Item) {
		e = badParity("That is not a ledger entry id (12 characters). Run 'unravis ledger list'.")
		return
	}
	_, list, ge := s.theoriesOf(ctx, in.ID)
	if ge != nil {
		e = ge
		return
	}
	var cur *ledger.Hypothesis
	for i := range list {
		if list[i].ID == in.Item {
			cur = &list[i]
		}
	}
	if cur == nil {
		e = clicore.NewError(clicore.CodeNotFound, "That ledger entry was not found.", "Run 'unravis ledger list'.")
		return
	}
	path += "/" + in.Item
	if op == "ledger.remove" {
		return http.MethodDelete, path, nil, nil
	}
	input := ledger.Input{Text: cur.Text, State: cur.State, EvidenceIDs: cur.EvidenceIDs, Notes: cur.Notes, SettlingObservation: cur.SettlingObservation, Facts: cur.Facts}
	for _, f := range []struct {
		name  string
		from  *string
		value *string
	}{{"text", in.Text, &input.Text}, {"state", in.State, &input.State}, {"notes", in.Notes, &input.Notes}, {"settles", in.Settles, &input.SettlingObservation}} {
		if f.from != nil {
			*f.value = *f.from
			out.Fields = append(out.Fields, f.name)
		}
	}
	switch {
	case len(out.Fields) == 0:
		e = badParity("Nothing to change: give a text, a state, notes or what would settle it.")
	case !goodText(input.Text):
		e = badParity("The text of a theory is 1 to 2000 characters.")
	case utf8.RuneCountInString(input.SettlingObservation) > ledger.MaxSettlingLen || utf8.RuneCountInString(input.Notes) > ledger.MaxTextLen:
		e = badParity("The notes (2000 characters) or what would settle it (500 characters) are too long.")
	case input.State != ledger.StateOpen && input.State != ledger.StateSupported && input.State != ledger.StateStrong && input.State != ledger.StateContradicted && input.State != ledger.StateNotTestable:
		e = badParity("state must be open, supported_by_correlation, supported_by_strong_correlation, contradicted or not_testable.")
	default:
		method = http.MethodPut
		marshal(input)
	}
	return
}

// parityRefusal maps a refusal of one of these writes to fixed text. Nothing the route said is repeated.
func parityRefusal(status int, body []byte) *clicore.Error {
	var f struct {
		Reason string `json:"reason"`
		Code   string `json:"code"`
	}
	_ = json.Unmarshal(body, &f)
	text := map[string]string{
		"sampler-busy":     "A recording is already running. Stop it first with 'unravis cases sampler clear ID --yes'.",
		"bad-tag":          "An environment name was refused: it is not valid or looks like a password or key.",
		"tag-cap-exceeded": "The case cannot hold that many environments.",
		"plan-full":        "The case cannot hold more checklist items.",
		"ledger-full":      "The case cannot hold more theories.",
		"not-importable":   "Live samples cannot be imported on this computer.",
	}[f.Reason]
	switch {
	case f.Code == "guard_blocked":
		text = "That state is blocked: the facts recorded do not support a strong correlation yet. The app's Ledger panel lists why."
	case status == http.StatusNotImplemented:
		text = "Live recording is not available on this computer."
	}
	if text != "" {
		return clicore.NewErrorAfterWork(clicore.CodeInvalidArgument, text+" Nothing was changed.", "")
	}
	return caseRefusal(status, body)
}

// applyParity makes the call between its two audit lines. A line holds ids only.
func (s *server) applyParity(ctx context.Context, op, method, path string, body []byte, out ParityChange) (any, *clicore.Error) {
	target := out.Case
	if target == "" {
		target = "shared-ledger"
	}
	verb := strings.ReplaceAll(op, ".", "-")
	ref := ""
	if out.ItemID != "" {
		ref = "item=" + out.ItemID
	}
	if s.logCase(verb+"-start", target, "ok", ref) != nil {
		return nil, auditRefused()
	}
	contentType := ""
	if body != nil {
		contentType = "application/json"
	}
	status, resp, e := s.caseDo(ctx, method, path, "", contentType, bytes.NewReader(body))
	if e == nil && (status < 200 || status > 299) {
		e = parityRefusal(status, resp)
	}
	if e != nil {
		_ = s.logCase(verb+"-finish", target, outcomeOf(e), string(e.Code))
		return nil, e
	}
	var made struct {
		ID           string   `json:"id"`
		Environments []string `json:"environments"`
	}
	_ = json.Unmarshal(resp, &made)
	if out.ItemID == "" && (entryIDRE.MatchString(made.ID) || casestore.ValidPlanID(made.ID)) {
		out.ItemID, ref = made.ID, "item="+made.ID
	}
	if op == "cases.environments.set" && made.Environments != nil {
		out.Environments = made.Environments
	}
	if s.logCase(verb+"-finish", target, "ok", ref) != nil {
		return nil, auditLost("The change was made")
	}
	out.Applied = true
	return out, nil
}

// ---- reads ----

// readSection reads one section of a case with the same projection as cases.show.
func (s *server) readSection(ctx context.Context, id, section, key string) (any, *clicore.Error) {
	raw, e := s.get(ctx, "/api/cases/"+id+"/"+mcp.CaseSectionRoute(section))
	if e != nil {
		return nil, e
	}
	value, cut, err := mcp.ProjectCaseSection(id, section, raw)
	if err != nil {
		return nil, clicore.NewErrorAfterWork(clicore.CodeInternal, "The case store gave an answer this command line does not understand.", "")
	}
	return map[string]any{"case": id, key: value, "truncated": cut}, nil
}

// withIDs adds to each projected row the id of the raw row it came from: the projection keeps a prefix of the list, in order.
func withIDs(value any, ids []string) ([]map[string]any, *clicore.Error) {
	var rows []map[string]any
	b, err := json.Marshal(value)
	if err == nil {
		err = json.Unmarshal(b, &rows)
	}
	if err != nil || len(rows) > len(ids) {
		return nil, clicore.NewErrorAfterWork(clicore.CodeInternal, "The list could not be built.", "")
	}
	for i := range rows {
		rows[i]["itemId"] = ids[i]
	}
	return rows, nil
}

func (s *server) listChecklist(ctx context.Context, id string) (any, *clicore.Error) {
	raw, w, e := s.checklistOf(ctx, id)
	if e != nil {
		return nil, e
	}
	ids := make([]string, len(w.Items))
	for i, it := range w.Items {
		ids[i] = it.ID
	}
	return projectList(id, "checklist", raw, ids)
}

func (s *server) listTheories(ctx context.Context, id string) (any, *clicore.Error) {
	raw, list, e := s.theoriesOf(ctx, id)
	if e != nil {
		return nil, e
	}
	ids := make([]string, len(list))
	for i, h := range list {
		ids[i] = h.ID
	}
	return projectList(id, "theories", raw, ids)
}

func projectList(id, section string, raw []byte, ids []string) (any, *clicore.Error) {
	value, cut, err := mcp.ProjectCaseSection(id, section, raw)
	if err != nil {
		return nil, clicore.NewErrorAfterWork(clicore.CodeInternal, "The case store gave an answer this command line does not understand.", "")
	}
	rows, e := withIDs(value, ids)
	if e != nil {
		return nil, e
	}
	return map[string]any{"case": id, "entries": rows, "truncated": cut}, nil
}
