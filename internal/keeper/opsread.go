package keeper

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"api-audit-explorer/internal/audit"
	"api-audit-explorer/internal/history"
)

// ops.read (OPS-R4b-2): the one typed live read the AI-facing ops reader may ask of a MongoDB source. It is the audit package's own typed
// reads (never query text), run on a repository the keeper opens for this one call, on the collection of the MARK and on one database of the
// mark's exact list (the caller can only choose among them, never add one), and answered only for the marked operations. What leaves is projected: no user id, address, browser, payload or record text, and
// no query string in a URL. SYSTEM and session 0 may call this operation; they may call nothing else but ping and status.

// Caps of one ops.read.
const (
	opsReadTimeout  = 60 * time.Second
	opsReadMaxLimit = 500
	opsReadMaxTop   = 50
	opsReadSourceID = "ops-read-source"
)

// opsReadAnswerCap is the largest ops.read answer (a variable so a test can lower it).
var opsReadAnswerCap = 2 << 20

// errOpsRefused is the one refusal for a source that is not marked, a mark that is stale, an operation the mark does not allow, or a caller the
// keeper does not trust. It does not say which, so a refusal teaches nothing.
var errOpsRefused = &WireError{Code: CodeRefused, Message: "That source is not available to the AI reader."}

// OpsReadInput is the typed input of ops.read: a small fixed set of filters, not the audit package's whole query. A field an operation does
// not use is ignored.
type OpsReadInput struct {
	Start         time.Time `json:"start"`
	End           time.Time `json:"end"`
	BaselineStart time.Time `json:"baselineStart"`
	BaselineEnd   time.Time `json:"baselineEnd"`
	Kind          string    `json:"kind"`
	Outcome       string    `json:"outcome"`
	Controller    string    `json:"controller"`
	Action        string    `json:"action"`
	Metric        string    `json:"metric"`
	BucketSeconds int       `json:"bucketSeconds"`
	Limit         int       `json:"limit"`
	Cursor        string    `json:"cursor"`
	Dim           string    `json:"dim"`
	Top           int       `json:"top"`
	Zone          string    `json:"zone"`
	SlowMs        float64   `json:"slowMs"`
}

// OpsReadArgs is the request of ops.read: the marked link, the operation, and its typed input.
type OpsReadArgs struct {
	ID    string       `json:"id"`
	Op    string       `json:"op"`
	Input OpsReadInput `json:"input"`
	// ReqID is the request id the reader also writes in its own log, so the two logs can be matched. Empty: the keeper makes one.
	ReqID string `json:"reqId,omitempty"`
	// Database picks one of the marked databases. It may be left empty only when the mark has exactly one.
	Database string `json:"database,omitempty"`
}

// opsBreakdownDims are the breakdowns the reader may ask for. A breakdown by user, address, browser or UI version would list people.
var opsBreakdownDims = map[string]bool{
	audit.BreakdownStatusCode: true, audit.BreakdownPollingType: true, audit.BreakdownHourOfDay: true, audit.BreakdownRequestSizeBucket: true,
}

// registerOpsRead adds ops.read when the backend can host a repository and holds a policy.
func (b *Backend) registerOpsRead(s *Server) {
	if b.Policy == nil || b.Audit == nil {
		return
	}
	s.Handle(OpOpsRead, classOpsRead, opsReadTimeout+opsReadWait, b.opsRead)
	s.AllowSystem(OpOpsRead)
}

func (b *Backend) opsRead(ctx context.Context, c *Call) (any, error) {
	var a OpsReadArgs
	if err := c.Decode(&a); err != nil {
		return nil, err
	}
	c.Record = a.ID
	if a.ReqID == "" {
		a.ReqID = newReqID()
	}
	if !okReqID(a.ReqID) {
		return nil, errOpsInput
	}
	c.ReqID = a.ReqID
	// refuse answers a bare refusal; why goes only to the keeper's own log.
	refuse := func(reason string) (any, error) {
		c.Reason = reason
		return nil, errOpsRefused
	}
	// Who may ask. The caller check is installed by the service (R4b-3); without it nothing is served.
	if b.OpsCaller == nil {
		return refuse("no caller check is installed")
	}
	if err := b.OpsCaller(c); err != nil {
		return refuse(err.Error())
	}
	if !validOpsReadOp(a.Op) {
		return refuse("unknown operation")
	}
	rec, err := describeMongo(b.Mongo, a.ID)
	if err != nil {
		return refuse("no such saved link")
	}
	mark, gen, ok, err := b.Policy.Lookup(rec)
	if err != nil {
		c.Reason = "the policy cannot be read"
		return nil, opsPolicyWireError(err)
	}
	allowed := false
	for _, o := range mark.Ops {
		if o == a.Op {
			allowed = true
		}
	}
	if !ok {
		return refuse(fmt.Sprintf("the link is not marked, or was rewritten since (policy generation %d)", gen))
	}
	if !allowed {
		return refuse(fmt.Sprintf("operation %s is not marked (policy generation %d)", a.Op, gen))
	}
	database, ok := opsMarkedDatabase(mark, a.Database)
	if !ok {
		return refuse(fmt.Sprintf("the database is not marked, or none was named of several (policy generation %d)", gen))
	}
	in, err := b.mongoResolve(opsConnection(rec))
	if err != nil {
		return refuse("the saved link no longer resolves")
	}
	if err := keeperMongoAllowed(in); err != nil {
		return refuse("the link is not one the keeper may open")
	}
	req, err := opsReadRequest(a.Op, a.Input)
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(ctx, opsReadTimeout)
	defer cancel()
	// Fail closed: the "start" line must be on disk before anything is read.
	if c.begin == nil || c.begin(fmt.Sprintf("op %s, policy generation %d, database %s", a.Op, gen, database)) != nil {
		c.Reason = "the keeper log cannot be written"
		return nil, errOpsLogUnavailable
	}
	// The login must only read. Without a check (or when it fails to run) nothing is served.
	if b.OpsLogin == nil {
		return refuse("no login check is installed")
	}
	if err := b.OpsLogin(ctx, in); err != nil {
		return refuse("the saved login can do more than read, or cannot be checked")
	}
	repo := b.Audit.newRepo()
	defer closeRepos([]HostedRepo{repo})
	secrets := []string{in.Password}
	src, err := repo.AddSource(ctx, audit.SourceInput{
		ID: opsReadSourceID, Label: "AI reader", Database: database, Collection: mark.Collection,
		URI: in.URI, Username: in.Username, Password: in.Password, AuthSource: in.AuthSource, TLSMode: in.TLSMode, CACertificate: in.CACertificate,
	})
	if err != nil {
		return nil, opsScrubbed(err, secrets)
	}
	out, err := req(ctx, repo, src.ID)
	if err != nil {
		return nil, opsScrubbed(err, secrets)
	}
	raw, err := opsProject(out)
	if err != nil {
		return nil, &WireError{Code: CodeInternal, Message: "The key keeper could not prepare the answer."}
	}
	if len(raw) > opsReadAnswerCap {
		return nil, scrubbed(errAnswerTooLarge, secrets)
	}
	if leaks(raw, secrets) {
		return nil, errAnswerHeldSecret
	}
	c.Stream(func(_ context.Context, w io.Writer) error {
		_, err := w.Write(raw)
		return err
	})
	return struct{}{}, nil
}

// opsMarkedDatabase is the database a read runs on: the named one when it is exactly (same letters, same case) in the mark's list, or the
// only one when none is named. Everything else is no, and so are MongoDB's own databases and a name that opening would trim.
func opsMarkedDatabase(m OpsMark, asked string) (string, bool) {
	names := m.DatabaseNames()
	if asked == "" {
		if len(names) != 1 {
			return "", false
		}
		asked = names[0]
	}
	if systemDatabase(asked) || asked != strings.TrimSpace(asked) || !slices.Contains(names, asked) {
		return "", false
	}
	return asked, true
}

// opsScrubbed is scrubbed, and a connection error loses the collection names the server listed (they may belong to collections that are
// not marked).
func opsScrubbed(err error, secrets []string) error {
	err = scrubbed(err, secrets)
	var ce *audit.ConnectionError
	if errors.As(err, &ce) {
		return &audit.ConnectionError{Stage: ce.Stage, Code: ce.Code, Message: ce.Message}
	}
	return err
}

// errOpsLogUnavailable is the answer when the keeper cannot write its own log: it does not read what it cannot record.
var errOpsLogUnavailable = &WireError{Code: CodeUnavailable, Message: "The key keeper cannot write its log, so it does not read."}

var reqIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{7,63}$`)

func okReqID(s string) bool { return reqIDPattern.MatchString(s) }

func newReqID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "keeper-" + strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	return "keeper-" + hex.EncodeToString(b[:])
}

// opsConnection is the saved link's own settings, as Resolve expects them (it fills in the stored password).
func opsConnection(rec history.Recent) audit.ConnectionInput {
	return audit.ConnectionInput{SavedConnectionID: rec.ID, URI: rec.URI, Username: rec.Username, AuthSource: rec.AuthSource, TLSMode: rec.TLSMode, CACertificate: rec.CACertificate}
}

var errOpsInput = &WireError{Code: CodeInvalid, Message: "The request to the key keeper was not understood."}

// opsReadRequest builds the typed read for one operation from the input. The source id is filled in by the caller, so an input cannot name
// another source.
func opsReadRequest(op string, in OpsReadInput) (func(context.Context, HostedRepo, string) (any, error), error) {
	if in.Limit < 0 || in.Top < 0 || in.Limit > opsReadMaxLimit || in.Top > opsReadMaxTop {
		return nil, errOpsInput
	}
	query := func(id string) audit.Query {
		return audit.Query{
			SourceIDs: []string{id}, Start: in.Start, End: in.End, BaselineStart: in.BaselineStart, BaselineEnd: in.BaselineEnd,
			Kind: in.Kind, Outcome: in.Outcome, Metric: in.Metric, BucketSeconds: in.BucketSeconds, Controller: in.Controller, Action: in.Action,
		}
	}
	switch op {
	case "analyze":
		return func(ctx context.Context, r HostedRepo, id string) (any, error) { return r.Analyze(ctx, query(id)) }, nil
	case "requests":
		return func(ctx context.Context, r HostedRepo, id string) (any, error) {
			return r.Requests(ctx, audit.PageInput{Query: query(id), Cursor: in.Cursor, Limit: in.Limit})
		}, nil
	case "slowest":
		return func(ctx context.Context, r HostedRepo, id string) (any, error) {
			reader, ok := r.(audit.SlowestReader)
			if !ok {
				return nil, errAuditUnavailable
			}
			return reader.Slowest(ctx, audit.PageInput{Query: query(id), Cursor: in.Cursor, Limit: in.Limit})
		}, nil
	case "activity":
		return func(ctx context.Context, r HostedRepo, id string) (any, error) {
			reader, ok := r.(audit.ActivityReader)
			if !ok {
				return nil, errAuditUnavailable
			}
			return reader.Activity(ctx, audit.ActivityInput{SourceIDs: []string{id}, Start: in.Start, End: in.End, Cursor: in.Cursor, Limit: in.Limit, Operation: opsOperation(in)})
		}, nil
	case "breakdown":
		if !opsBreakdownDims[in.Dim] {
			return nil, errOpsInput
		}
		return func(ctx context.Context, r HostedRepo, id string) (any, error) {
			reader, ok := r.(audit.BreakdownReader)
			if !ok {
				return nil, errAuditUnavailable
			}
			return reader.Breakdown(ctx, audit.BreakdownInput{Query: query(id), Dim: in.Dim, Top: in.Top, TimeZone: in.Zone})
		}, nil
	case "coverage":
		return func(ctx context.Context, r HostedRepo, id string) (any, error) {
			reader, ok := r.(audit.CoverageProber)
			if !ok {
				return nil, errAuditUnavailable
			}
			return reader.Coverage(ctx, audit.CoverageInput{SourceID: id, Start: in.Start, End: in.End})
		}, nil
	case "stats":
		return func(ctx context.Context, r HostedRepo, id string) (any, error) {
			reader, ok := r.(audit.SourceStatter)
			if !ok {
				return nil, errAuditUnavailable
			}
			return reader.Stats(ctx, audit.StatsInput{SourceID: id})
		}, nil
	case "rollup":
		return func(ctx context.Context, r HostedRepo, id string) (any, error) {
			reader, ok := r.(audit.RollupReader)
			if !ok {
				return nil, errAuditUnavailable
			}
			plan, err := audit.PlanRollup(audit.RollupInput{SourceIDs: []string{id}, From: in.Start, To: in.End, TimeZone: in.Zone, SlowMs: in.SlowMs})
			if err != nil {
				return nil, err
			}
			slots, err := reader.Rollup(ctx, plan)
			if err != nil {
				return nil, err
			}
			res := AuditRollupResult{Sources: slots.Sources, Provenance: slots.Provenance}
			if slots.Builder != nil {
				res.Rollup = slots.Builder.Wire()
			} else {
				res.Rollup = audit.NewRollupBuilder(plan.Width).Wire()
			}
			return res, nil
		}, nil
	}
	return nil, errOpsInput
}

func opsOperation(in OpsReadInput) string {
	if in.Controller == "" {
		return ""
	}
	return in.Controller + "." + in.Action
}

// opsDropKeys are the keys that never leave: people, addresses, browsers, payloads and free text from the source or its server.
var opsDropKeys = map[string]bool{
	"userid": true, "userids": true, "userip": true, "userips": true, "ip": true, "useragent": true, "uiversion": true, "uiversions": true,
	"email": true, "payload": true, "record": true, "error": true, "indexwarning": true, "version": true, "warnings": true,
	"createdon": true, "updatedon": true, "pollingtyperaw": true, "message": true, "auditid": true, "url": true, "id": true, "collections": true,
}

// opsRowKeys are the only fields of a request row that leave: names of the API, the outcome and the numbers, never an id, a URL, a person or
// an address. A field added to the row type later does not leave until it is listed here.
var opsRowKeys = map[string]bool{
	"sourceid": true, "controller": true, "action": true, "kind": true, "outcome": true, "state": true, "status": true, "initiatedat": true,
	"completedat": true, "durationms": true, "apitimems": true, "auditcreatetimems": true, "payloadrecordtimems": true, "requestkb": true,
	"responsekb": true,
}

// opsRows keeps only the allowed fields of each row of a page.
func opsRows(list []any) []any {
	out := make([]any, 0, len(list))
	for _, x := range list {
		m, ok := x.(map[string]any)
		if !ok {
			continue
		}
		row := map[string]any{}
		for k, v := range m {
			if opsRowKeys[strings.ToLower(k)] {
				row[k] = opsScrub(v, false)
			}
		}
		out = append(out, row)
	}
	return out
}

// opsProject marshals an answer and removes what the reader may not see: the dropped keys at any depth, and, in a page of request rows, every field that is not on opsRowKeys.
func opsProject(v any) ([]byte, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var g any
	if err := json.Unmarshal(raw, &g); err != nil {
		return nil, err
	}
	// Only a page of request rows is cut down to opsRowKeys; the rows of a breakdown or a coverage answer have their own, fixed shape (a
	// dimension value and counts, a day and counts), so they pass the key filter only.
	_, isPage := v.(audit.Page)
	return json.Marshal(opsScrub(g, isPage))
}

func opsScrub(v any, pageRows bool) any {
	switch t := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, x := range t {
			lk := strings.ToLower(k)
			if opsDropKeys[lk] {
				continue
			}
			if lk == "rows" && pageRows {
				if list, ok := x.([]any); ok {
					out[k] = opsRows(list)
					continue
				}
			}
			out[k] = opsScrub(x, pageRows)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, x := range t {
			out[i] = opsScrub(x, pageRows)
		}
		return out
	}
	return v
}
