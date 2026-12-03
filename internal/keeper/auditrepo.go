package keeper

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sort"
	"sync"
	"time"

	"api-audit-explorer/internal/audit"
	"api-audit-explorer/internal/store"
)

// AuditRouter is the audit repository Unravis uses in the shared install (P14b). Sources opened from a saved link whose password the
// key keeper holds are opened BY the keeper (AddHeldSource) and every read of them goes there over the pipe; every other source (a
// typed password, a link with no password, a password typed earlier this session) stays in this process's own repository, as in a
// per-user install. The keeper's password therefore never reaches this process: the router only ever sends the saved link's id and
// the typed filters of the audit package.
type AuditRouter struct {
	local    audit.Repository
	client   *Client
	instance string

	// named serializes the adds that choose a source name (the check of the name and the add that follows), so two requests for one
	// name cannot both succeed. Adds without a chosen name do not take it. It is taken before mu, never while holding mu.
	named sync.Mutex

	mu      sync.Mutex
	held    map[string]audit.Source // sources the keeper opened for this Unravis, as last seen
	retired map[string]string       // chosen names of removed sources (either side), by name: the source's SelectionKey
	down    bool                    // the last keeper call found it stopped (or something else on its pipe)
	seated  bool                    // the keeper has (or had) a seat for this Unravis
}

// MaxAuditAnswer bounds one audit answer read from the keeper. The audit repository's own budgets keep real answers far below it
// (16 MiB for the largest); the bound stops a broken keeper from filling this process's memory.
const MaxAuditAnswer = 64 << 20

// Errors of the router, worded by the HTTP handlers.
var (
	// ErrMixedSources is a read that names sources opened by the keeper together with sources opened in this Unravis (a timeline is the
	// one read that merges both).
	ErrMixedSources = errors.New("sources opened by the key keeper and by this Unravis cannot be read together")
	// ErrHeldSourceGone is a source the keeper no longer has open: it was restarted, or the source sat unused for a long time.
	ErrHeldSourceGone = fmt.Errorf("%w: the key keeper no longer has this audit source open", audit.ErrNotFound)
	errHeldDuplicate  = fmt.Errorf("%w: source profile already exists: %w", audit.ErrInvalidInput, audit.ErrDuplicate)
	errHeldLimit      = fmt.Errorf("%w: maximum source count reached", audit.ErrLimit)
)

// NewAuditRouter routes between local and the keeper reached through c.
func NewAuditRouter(local audit.Repository, c *Client) *AuditRouter {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		// Without randomness the instance is still unique per process start (the keeper also keys by process id).
		copy(b[:], fmt.Sprintf("%016x", time.Now().UnixNano()))
	}
	return &AuditRouter{local: local, client: c, instance: hex.EncodeToString(b[:]), held: map[string]audit.Source{}, retired: map[string]string{}}
}

// nameRetiredForOther says whether a chosen name belonged to a removed source that is not the one now being opened. The local store
// and the keeper each remember the names they removed themselves; this covers a name removed on one side and asked for on the other.
// A source without a SelectionKey cannot be shown to be the same one, so it counts as another.
func (r *AuditRouter) nameRetiredForOther(id, selectionKey string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	key, gone := r.retired[id]
	return gone && (key == "" || key != selectionKey)
}

// retire remembers a removed source's chosen name (not a generated id, which is never handed out again anyway).
func (r *AuditRouter) retire(id, selectionKey string) {
	if audit.ValidateSourceID(id) != nil {
		return
	}
	r.mu.Lock()
	r.retired[id] = selectionKey
	r.mu.Unlock()
}

// keeperUnreachable reports whether err means the keeper could not be used at all (stopped, an impostor, a dropped pipe).
func keeperUnreachable(err error) bool {
	return errors.Is(err, ErrNotRunning) || errors.Is(err, ErrImpostor) || errors.Is(err, errTransport)
}

// fromKeeper turns a keeper answer into the error the local repository would have returned.
func (r *AuditRouter) fromKeeper(err error) error {
	if err == nil {
		return nil
	}
	if keeperUnreachable(err) {
		r.mu.Lock()
		r.down = true
		r.mu.Unlock()
		return err
	}
	var we *WireError
	if errors.As(err, &we) && we.Code == CodeAudit {
		return auditNative(we)
	}
	return native(err, kindMongo)
}

func (r *AuditRouter) isHeld(id string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, ok := r.held[id]
	return ok
}

func (r *AuditRouter) forget(id string) {
	r.mu.Lock()
	delete(r.held, id)
	r.mu.Unlock()
}

// side says where a read of ids runs: true for the keeper. A mix is refused.
func (r *AuditRouter) side(ids []string) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	held, local := 0, 0
	for _, id := range ids {
		if _, ok := r.held[id]; ok {
			held++
		} else {
			local++
		}
	}
	if held > 0 && local > 0 {
		return false, ErrMixedSources
	}
	return held > 0, nil
}

// read runs one audit read in the keeper and decodes its streamed answer into out.
func (r *AuditRouter) read(ctx context.Context, op string, input any, out any) error {
	args := AuditArgs[any]{Instance: r.instance, Input: input}
	if d, ok := ctx.Deadline(); ok {
		// The keeper stops the read when this Unravis would have stopped waiting for it.
		args.TimeoutMs = int(time.Until(d) / time.Millisecond)
		if args.TimeoutMs < 1 {
			args.TimeoutMs = 1
		}
	}
	rc, err := r.client.Open(ctx, op, args, nil)
	if err != nil {
		return r.goneOrNative(err)
	}
	if rc == nil {
		return &WireError{Code: CodeInternal, Message: "The key keeper's answer was not understood."}
	}
	defer rc.Close()
	limited := &io.LimitedReader{R: rc, N: MaxAuditAnswer + 1}
	if err := json.NewDecoder(limited).Decode(out); err != nil {
		var we *WireError
		if errors.As(err, &we) || keeperUnreachable(err) || ctx.Err() != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return r.goneOrNative(err)
		}
		if limited.N <= 0 {
			return fmt.Errorf("%w: the answer from the key keeper is too large", audit.ErrLimit)
		}
		return &WireError{Code: CodeInternal, Message: "The key keeper's answer was not understood."}
	}
	// Read to the end so a failure the keeper sent after the answer is not missed.
	if _, err := io.Copy(io.Discard, limited); err != nil {
		return r.goneOrNative(err)
	}
	if limited.N <= 0 {
		return fmt.Errorf("%w: the answer from the key keeper is too large", audit.ErrLimit)
	}
	return nil
}

// goneOrNative is fromKeeper, and a seat the keeper no longer has drops every source this router thought it held.
func (r *AuditRouter) goneOrNative(err error) error {
	err = r.fromKeeper(err)
	if errors.Is(err, ErrHeldSourceGone) {
		r.mu.Lock()
		r.held = map[string]audit.Source{}
		r.mu.Unlock()
	}
	return err
}

/* --------------------------------------------------------- sources */

// HeldState is how a source is opened, for the sources list: "" for this Unravis, "held" for the keeper, "stopped" for the keeper when
// it cannot be reached (the source cannot be read until it runs again).
type HeldState string

const (
	HeldByKeeper HeldState = "held"
	HeldButDown  HeldState = "stopped"
)

// AddHeldSource opens a source from a saved link in the keeper. in carries the saved link's id and the settings the person saw; a
// password in it is refused (a typed password opens the source here, with AddSource).
func (r *AuditRouter) AddHeldSource(ctx context.Context, in audit.SourceInput) (audit.Source, error) {
	if in.Password != "" || in.SavedConnectionID == "" {
		return audit.Source{}, fmt.Errorf("%w: the key keeper opens only a saved link, with the password it stores", audit.ErrInvalidInput)
	}
	if in.ID != "" {
		r.named.Lock()
		defer r.named.Unlock()
	}
	localItems, err := r.local.Sources(ctx)
	if err != nil {
		return audit.Source{}, err
	}
	r.mu.Lock()
	full := len(localItems)+len(r.held) >= audit.MaxSources
	r.mu.Unlock()
	if full {
		return audit.Source{}, errHeldLimit
	}
	if in.ID != "" {
		// The keeper cannot see the sources opened here, so a name this Unravis already holds is refused before asking it.
		if err := audit.ValidateSourceID(in.ID); err != nil {
			return audit.Source{}, err
		}
		for _, s := range localItems {
			if s.ID == in.ID {
				return audit.Source{}, audit.NewSourceIDTakenError()
			}
		}
	}
	var src audit.Source
	args := AuditAddArgs{
		ID: in.ID, Instance: r.instance, ConnectionLabel: in.ConnectionLabel, Label: in.Label, Database: in.Database, Collection: in.Collection,
		Connection: audit.ConnectionInput{URI: in.URI, Username: in.Username, AuthSource: in.AuthSource, TLSMode: in.TLSMode, CACertificate: in.CACertificate, SavedConnectionID: in.SavedConnectionID},
	}
	if err := r.client.Call(ctx, OpAuditAdd, args, &src); err != nil {
		return audit.Source{}, r.fromKeeper(err)
	}
	if src.ID == "" {
		return audit.Source{}, &WireError{Code: CodeInternal, Message: "The key keeper's answer was not understood."}
	}
	for _, s := range localItems {
		if src.SelectionKey != "" && s.SelectionKey == src.SelectionKey {
			// The same collection is already open in this Unravis (with a typed password): one copy is enough.
			r.discardHeld(ctx, src.ID)
			return audit.Source{}, errHeldDuplicate
		}
	}
	if in.ID != "" && src.ID != in.ID {
		// Asked for one name and opened under another: never leave a source open that the person cannot find under the name they chose.
		r.discardHeld(ctx, src.ID)
		return audit.Source{}, errNameNotKept
	}
	if in.ID != "" && r.nameRetiredForOther(in.ID, src.SelectionKey) {
		// The name was freed on this Unravis's side by a different source; the keeper could not know. Close what it just opened, without
		// reserving the name again: it still belongs to the source that held it.
		r.discardHeld(ctx, src.ID)
		return audit.Source{}, audit.NewSourceIDTakenError()
	}
	r.mu.Lock()
	r.held[src.ID] = src
	r.down, r.seated = false, true
	r.mu.Unlock()
	return src, nil
}

// AddSource opens a source in this Unravis (a typed password, or a link with none).
func (r *AuditRouter) AddSource(ctx context.Context, in audit.SourceInput) (audit.Source, error) {
	if in.ID != "" {
		r.named.Lock()
		defer r.named.Unlock()
	}
	localItems, err := r.local.Sources(ctx)
	if err != nil {
		return audit.Source{}, err
	}
	r.mu.Lock()
	full := len(localItems)+len(r.held) >= audit.MaxSources
	r.mu.Unlock()
	if full {
		return audit.Source{}, errHeldLimit
	}
	if in.ID != "" {
		// The local store cannot see the sources the keeper holds, so a name one of them has is refused here.
		r.mu.Lock()
		_, heldName := r.held[in.ID]
		r.mu.Unlock()
		if heldName {
			return audit.Source{}, audit.NewSourceIDTakenError()
		}
	}
	src, err := r.local.AddSource(ctx, in)
	if err != nil {
		return audit.Source{}, err
	}
	if in.ID != "" && src.ID != in.ID {
		r.discardLocal(ctx, src.ID)
		return audit.Source{}, errNameNotKept
	}
	if in.ID != "" && r.nameRetiredForOther(in.ID, src.SelectionKey) {
		// The name was freed on the keeper's side by a different source; the local store could not know. Close what it just opened,
		// without reserving the name again: it still belongs to the source that held it.
		r.discardLocal(ctx, src.ID)
		return audit.Source{}, audit.NewSourceIDTakenError()
	}
	r.mu.Lock()
	dup := false
	for _, h := range r.held {
		if src.SelectionKey != "" && h.SelectionKey == src.SelectionKey {
			dup = true
		}
	}
	r.mu.Unlock()
	if dup {
		r.discardLocal(ctx, src.ID)
		return audit.Source{}, errHeldDuplicate
	}
	return src, nil
}

// Sources lists both sides.
func (r *AuditRouter) Sources(ctx context.Context) ([]audit.Source, error) {
	items, _, err := r.SourcesWithKeeper(ctx)
	return items, err
}

// SourcesWithKeeper lists both sides and says, per keeper source, whether the keeper can read it now. When the keeper cannot be
// reached its sources are still listed, as stopped, so the person sees why they cannot be read.
func (r *AuditRouter) SourcesWithKeeper(ctx context.Context) ([]audit.Source, map[string]HeldState, error) {
	items, err := r.local.Sources(ctx)
	if err != nil {
		return nil, nil, err
	}
	r.mu.Lock()
	ask := len(r.held) > 0
	r.mu.Unlock()
	states := map[string]HeldState{}
	if ask {
		var theirs []audit.Source
		err := r.client.Call(ctx, OpAuditSources, AuditSeat{Instance: r.instance}, &theirs)
		r.mu.Lock()
		switch {
		case err == nil:
			now := map[string]bool{}
			for _, s := range theirs {
				now[s.ID] = true
			}
			for id := range r.held {
				if !now[id] {
					delete(r.held, id) // the keeper restarted, or closed an idle seat
				}
			}
			r.down = false
		case keeperUnreachable(err):
			r.down = true
		}
		state := HeldByKeeper
		if r.down {
			state = HeldButDown
		}
		for id, s := range r.held {
			items = append(items, s)
			states[id] = state
		}
		r.mu.Unlock()
	}
	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	return items, states, nil
}

// DeleteSource removes a source on its side. A keeper that is not running has closed its sources already, so the source is only
// forgotten here.
func (r *AuditRouter) DeleteSource(ctx context.Context, id string) error {
	// Taken like the named adds are, so a name cannot be freed and handed to another source before this router has written down who
	// it belonged to.
	r.named.Lock()
	defer r.named.Unlock()
	r.mu.Lock()
	held, isHeld := r.held[id]
	r.mu.Unlock()
	if !isHeld {
		key := r.localSelectionKey(ctx, id)
		if err := r.local.DeleteSource(ctx, id); err != nil {
			return err
		}
		r.retire(id, key)
		return nil
	}
	err := r.client.Call(ctx, OpAuditDelete, AuditIDArgs{Instance: r.instance, ID: id}, nil)
	if err == nil || keeperUnreachable(err) {
		r.retire(id, held.SelectionKey)
		r.forget(id)
		return nil
	}
	err = r.fromKeeper(err)
	if errors.Is(err, audit.ErrNotFound) {
		r.retire(id, held.SelectionKey)
		r.forget(id)
		return nil
	}
	return err
}

// rollbackTimeout bounds closing a source that was refused straight after it opened. It runs on a fresh context: the request that was
// refused may itself be out of time, and a source left open under a name that was refused would be found by nobody.
const rollbackTimeout = 10 * time.Second

// errNameNotKept is an add that asked for a name and came back opened under another id. It is not a refusal the person can fix, so it
// is a plain internal error, not one of the name errors.
var errNameNotKept = errors.New("the source opened under a different name than the one asked for, so it was closed again")

// discardLocal closes a source this router's own repository opened and the router then refused, without reserving its name (the
// repository's own tombstone would also refuse the source the name does belong to). A failure is logged: the source is still open
// and listed, and the person can remove it.
func (r *AuditRouter) discardLocal(ctx context.Context, id string) {
	rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), rollbackTimeout)
	defer cancel()
	var err error
	if d, ok := r.local.(audit.SourceDiscarder); ok {
		err = d.DiscardSource(rctx, id)
	} else {
		err = r.local.DeleteSource(rctx, id)
	}
	if err != nil {
		slog.Warn("a refused audit source could not be closed again; remove it from the sources list", "source", id, "error", err)
	}
}

// discardHeld is discardLocal for a source the key keeper opened. A keeper that does not know the discard flag refuses the call; the
// source is then removed the plain way, which only costs the name a reservation (it fails closed).
func (r *AuditRouter) discardHeld(ctx context.Context, id string) {
	rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), rollbackTimeout)
	defer cancel()
	err := r.client.Call(rctx, OpAuditDelete, AuditIDArgs{Instance: r.instance, ID: id, Discard: true}, nil)
	var we *WireError
	if errors.As(err, &we) && we.Code == CodeInvalid {
		err = r.client.Call(rctx, OpAuditDelete, AuditIDArgs{Instance: r.instance, ID: id}, nil)
	}
	if err != nil {
		slog.Warn("a refused audit source could not be closed in the key keeper; it closes when the keeper restarts", "source", id, "error", err)
	}
}

// localSelectionKey is the SelectionKey of a source opened in this Unravis, or "" when it is not listed.
func (r *AuditRouter) localSelectionKey(ctx context.Context, id string) string {
	items, err := r.local.Sources(ctx)
	if err != nil {
		return ""
	}
	for _, s := range items {
		if s.ID == id {
			return s.SelectionKey
		}
	}
	return ""
}

/* ------------------------------------------------------------ reads */

func (r *AuditRouter) Analyze(ctx context.Context, q audit.Query) (audit.Analysis, error) {
	keeper, err := r.side(q.SourceIDs)
	if err != nil {
		return audit.Analysis{}, err
	}
	if !keeper {
		return r.local.Analyze(ctx, q)
	}
	var out audit.Analysis
	return out, r.read(ctx, OpAuditAnalyze, q, &out)
}

func (r *AuditRouter) Requests(ctx context.Context, in audit.PageInput) (audit.Page, error) {
	keeper, err := r.side(in.Query.SourceIDs)
	if err != nil {
		return audit.Page{}, err
	}
	if !keeper {
		return r.local.Requests(ctx, in)
	}
	var out audit.Page
	return out, r.read(ctx, OpAuditRequests, in, &out)
}

func (r *AuditRouter) Payload(ctx context.Context, in audit.PayloadInput) (audit.Payload, error) {
	if !r.isHeld(in.SourceID) {
		return r.local.Payload(ctx, in)
	}
	var out audit.Payload
	return out, r.read(ctx, OpAuditPayload, in, &out)
}

func (r *AuditRouter) Record(ctx context.Context, in audit.RecordInput) (audit.RecordDetail, error) {
	if !r.isHeld(in.SourceID) {
		return r.local.Record(ctx, in)
	}
	var out audit.RecordDetail
	return out, r.read(ctx, OpAuditRecord, in, &out)
}

var errLocalCannot = fmt.Errorf("%w: this repository cannot answer that read", audit.ErrPatternsUnavailable)

func (r *AuditRouter) Activity(ctx context.Context, in audit.ActivityInput) (audit.Page, error) {
	keeper, err := r.side(in.SourceIDs)
	if err != nil {
		return audit.Page{}, err
	}
	if !keeper {
		reader, ok := r.local.(audit.ActivityReader)
		if !ok {
			return audit.Page{}, errLocalCannot
		}
		return reader.Activity(ctx, in)
	}
	var out audit.Page
	return out, r.read(ctx, OpAuditActivity, in, &out)
}

func (r *AuditRouter) Breakdown(ctx context.Context, in audit.BreakdownInput) (audit.Breakdown, error) {
	keeper, err := r.side(in.Query.SourceIDs)
	if err != nil {
		return audit.Breakdown{}, err
	}
	if !keeper {
		reader, ok := r.local.(audit.BreakdownReader)
		if !ok {
			return audit.Breakdown{}, errLocalCannot
		}
		return reader.Breakdown(ctx, in)
	}
	var out audit.Breakdown
	return out, r.read(ctx, OpAuditBreakdown, in, &out)
}

func (r *AuditRouter) Coverage(ctx context.Context, in audit.CoverageInput) (audit.CoverageReport, error) {
	if !r.isHeld(in.SourceID) {
		prober, ok := r.local.(audit.CoverageProber)
		if !ok {
			return audit.CoverageReport{}, errLocalCannot
		}
		return prober.Coverage(ctx, in)
	}
	var out audit.CoverageReport
	return out, r.read(ctx, OpAuditCoverage, in, &out)
}

func (r *AuditRouter) Stats(ctx context.Context, in audit.StatsInput) (audit.SourceStats, error) {
	if !r.isHeld(in.SourceID) {
		reader, ok := r.local.(audit.SourceStatter)
		if !ok {
			return audit.SourceStats{}, errLocalCannot
		}
		return reader.Stats(ctx, in)
	}
	var out audit.SourceStats
	return out, r.read(ctx, OpAuditStats, in, &out)
}

func (r *AuditRouter) Slowest(ctx context.Context, in audit.PageInput) (audit.Page, error) {
	keeper, err := r.side(in.Query.SourceIDs)
	if err != nil {
		return audit.Page{}, err
	}
	if !keeper {
		reader, ok := r.local.(audit.SlowestReader)
		if !ok {
			return audit.Page{}, errLocalCannot
		}
		return reader.Slowest(ctx, in)
	}
	var out audit.Page
	return out, r.read(ctx, OpAuditSlowest, in, &out)
}

func (r *AuditRouter) SampleSchema(ctx context.Context, sourceID string, n int) (audit.SchemaCensus, error) {
	if !r.isHeld(sourceID) {
		sampler, ok := r.local.(audit.SchemaSampler)
		if !ok {
			return audit.SchemaCensus{}, errLocalCannot
		}
		return sampler.SampleSchema(ctx, sourceID, n)
	}
	var out audit.SchemaCensus
	return out, r.read(ctx, OpAuditSchema, AuditSchemaInput{SourceID: sourceID, N: n}, &out)
}

// SampleFieldPaths lists the field paths of a source's newest documents (names and types only).
func (r *AuditRouter) SampleFieldPaths(ctx context.Context, sourceID string) (audit.FieldPaths, error) {
	if !r.isHeld(sourceID) {
		sampler, ok := r.local.(audit.FieldPathSampler)
		if !ok {
			return audit.FieldPaths{}, errLocalCannot
		}
		return sampler.SampleFieldPaths(ctx, sourceID)
	}
	var out audit.FieldPaths
	return out, r.read(ctx, OpAuditFields, AuditSchemaInput{SourceID: sourceID}, &out)
}

// Rollup is the one read that merges both sides: the timeline of every open source. A keeper that cannot be reached leaves its
// sources out, each marked with why, and the local part is still answered.
func (r *AuditRouter) Rollup(ctx context.Context, plan audit.RollupPlan) (audit.RollupSlots, error) {
	var mine, theirs []string
	for _, id := range plan.SourceIDs {
		if r.isHeld(id) {
			theirs = append(theirs, id)
		} else {
			mine = append(mine, id)
		}
	}
	reader, canLocal := r.local.(audit.RollupReader)
	if len(theirs) == 0 {
		if !canLocal {
			return audit.RollupSlots{}, errLocalCannot
		}
		return reader.Rollup(ctx, plan)
	}
	var res AuditRollupResult
	err := r.read(ctx, OpAuditRollup, AuditRollupInput{SourceIDs: theirs, From: plan.From, To: plan.To, Zone: plan.Zone, SlowMs: plan.SlowMs}, &res)
	var held *audit.RollupBuilder
	switch {
	case err == nil:
		if held, err = audit.RollupBuilderFromWire(res.Rollup, plan.Width); err != nil {
			return audit.RollupSlots{}, err
		}
	case keeperUnreachable(err) && len(mine) > 0:
		held = audit.NewRollupBuilder(plan.Width)
		res = AuditRollupResult{}
		for _, id := range theirs {
			res.Sources = append(res.Sources, audit.SourceResult{SourceID: id, ErrorCode: "keeper_stopped", Error: "The Unravis Key Keeper service is not running, so this source cannot be read until it runs again."})
		}
	default:
		return audit.RollupSlots{}, err
	}
	if len(mine) == 0 {
		return audit.RollupSlots{Builder: held, Sources: res.Sources, Provenance: res.Provenance}, nil
	}
	if !canLocal {
		return audit.RollupSlots{}, errLocalCannot
	}
	localPlan := plan
	localPlan.SourceIDs = mine
	ls, err := reader.Rollup(ctx, localPlan)
	if err != nil {
		return audit.RollupSlots{}, err
	}
	merged := audit.NewRollupBuilder(plan.Width)
	if ls.Builder != nil {
		merged.Merge(ls.Builder)
	}
	merged.Merge(held)
	out := audit.RollupSlots{Builder: merged, Sources: append(ls.Sources, res.Sources...), Provenance: append(ls.Provenance, res.Provenance...)}
	order := map[string]int{}
	for i, id := range plan.SourceIDs {
		order[id] = i
	}
	sort.SliceStable(out.Sources, func(i, j int) bool { return order[out.Sources[i].SourceID] < order[out.Sources[j].SourceID] })
	return out, nil
}

/* ------------------------------------------------- local-only callers */

// TestConnection, ValidateConnectionSettings and OpenCommandClient work on settings the person typed, so they run here.
func (r *AuditRouter) TestConnection(ctx context.Context, in audit.ConnectionInput) (audit.ConnectionResult, error) {
	tester, ok := r.local.(audit.ConnectionTester)
	if !ok {
		return audit.ConnectionResult{}, errLocalCannot
	}
	return tester.TestConnection(ctx, in)
}

func (r *AuditRouter) ValidateConnectionSettings(in audit.ConnectionInput) error {
	validator, ok := r.local.(audit.ConnectionValidator)
	if !ok {
		return nil
	}
	return validator.ValidateConnectionSettings(in)
}

type commandOpener interface {
	OpenCommandClient(ctx context.Context, input audit.ConnectionInput) (store.MongoCommandFunc, func(), error)
}

func (r *AuditRouter) OpenCommandClient(ctx context.Context, in audit.ConnectionInput) (store.MongoCommandFunc, func(), error) {
	opener, ok := r.local.(commandOpener)
	if !ok {
		return nil, nil, errLocalCannot
	}
	return opener.OpenCommandClient(ctx, in)
}

// Close closes the keeper's seat for this Unravis, then the local repository.
func (r *AuditRouter) Close(ctx context.Context) error {
	r.mu.Lock()
	ask := r.seated
	r.held, r.seated = map[string]audit.Source{}, false
	r.mu.Unlock()
	if ask {
		cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		_ = r.client.Call(cctx, OpAuditClose, AuditSeat{Instance: r.instance}, nil)
		cancel()
	}
	return r.local.Close(ctx)
}
