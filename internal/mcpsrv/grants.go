package mcpsrv

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"log"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	"api-audit-explorer/internal/mcpaudit"
)

// Profile is one host installation (spec 03 section 3.4).
type Profile = mcpaudit.Profile

// Defaults and bounds (spec 03 D11, D25, section 3.4). The numbers are the spec's; BL-355 may change them.
const (
	MaxProfiles        = 64
	MaxPending         = 16 // SWP-1125-3: hosts that enrolled and wait for the person; junk enrolls cannot use up all MaxProfiles places
	DefaultIdleTTL     = 8 * time.Hour
	MinIdleTTL         = 5 * time.Minute // more than touchEvery, so steady use always slides the expiry before it can fire
	MaxIdleTTL         = 30 * 24 * time.Hour
	AbsoluteCap        = 30 * 24 * time.Hour // from approval (or the last renew), whatever the idle time
	DefaultIdentifiers = time.Hour
	MaxIdentifiers     = 7 * 24 * time.Hour
	ClaimTTL           = 10 * time.Minute
	PendingTTL         = 24 * time.Hour // BL-650: a host that announced itself and was never approved is dropped after this long; the person can still add it again
	maxContested       = 100            // the contested counter stops here: a flood of enrolls makes no more writes
	touchEvery         = time.Minute    // LastCallAt and the sliding expiry are written at most this often

	maxHostName, maxHostVersion, maxExe = 64, 32, 520
	maxSources, maxSourceID             = 256, 128
	nonceLen                            = 22 // 16 random bytes, base64url, no padding
	secretLen                           = 43 // 32 random bytes, base64url, no padding

	credScheme = "Unravis-Grant " //nolint:gosec // G101: the name of the Authorization scheme, not a credential
	macGrant   = "grant"
	macClaim   = "claim"
	metaStop   = "stopped"
)

// DefaultProfileID is the profile of a legacy `--mcp` with no `--mcp-profile` (D11).
const DefaultProfileID = "default"

var (
	idRe    = regexp.MustCompile(`^[a-z0-9-]{1,32}$`)
	b64urRe = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
)

// ErrAccessEnded is the cancel cause of a call whose profile was revoked, stopped, reissued or locked while it ran.
var ErrAccessEnded = errors.New("mcpsrv: access ended while the call ran")

// Approval is what the person chose on the approval card.
type Approval struct {
	Tier           string        // TierAggregate or TierEvidence
	Tools          []string      // subset of the tier's tools; empty means all of the tier
	Sources        []string      // explicit source ids (the UI expands "all connected now"); at least one
	Identifiers    bool          // the identifiers grant; never taken from the host's request
	Code           bool          // code mode as its own permission (unravis_execute, unravis_types); false unless the person ticked it, never taken from the host
	IdentifiersFor time.Duration // zero means DefaultIdentifiers; at most MaxIdentifiers
	IdleTTL        time.Duration // zero means DefaultIdleTTL
	// ExpectRev, when not zero, is the revision of the profile the person was looking at: if the profile changed since (reissued in
	// another window, a different host enrolled), the approval is refused with ErrStaleApproval.
	ExpectRev int
	// AcceptContested must be true to approve a profile that another process tried to enroll (Profile.Contested > 0). The card shows
	// the warning and a separate box; the one-click "Approve with defaults" never sets it.
	AcceptContested bool
}

// DefaultApproval is the one-click "Approve with defaults" of D11: tier aggregate, the given sources, 8 h idle expiry, no identifiers.
func DefaultApproval(sources []string) Approval {
	return Approval{Tier: TierAggregate, Sources: sources, IdleTTL: DefaultIdleTTL}
}

// Principal is an authenticated profile at a policy revision. A result is delivered only while Recheck still passes for it.
type Principal struct {
	ProfileID string
	Rev       int
}

// EnrollReq is the body of POST /mcp/v1/enroll. Everything but the profile id and the nonce is advisory text the host or the bridge
// reports about itself; the card shows it as "reported by the host".
type EnrollReq struct {
	Profile            string `json:"profile"`
	HostName           string `json:"hostName"`
	HostVersion        string `json:"hostVersion"`
	Exe                string `json:"exe"`
	PPID               int    `json:"ppid"`
	ClaimNonce         string `json:"claimNonce"`
	RequestIdentifiers bool   `json:"requestIdentifiers"`
}

// EnrollResp is the answer of enroll.
type EnrollResp struct {
	State string `json:"state"`
	Rev   int    `json:"profileRev"`
}

type pendingSecret struct {
	secret string
	until  time.Time
}

// Grants is the profile and credential store with its rules. One value serves the backend; every method is safe for concurrent use.
type Grants struct {
	db  *mcpaudit.DB
	now func() time.Time

	mu       sync.Mutex // serialises every change and guards the three fields below
	secrets  map[string]pendingSecret
	running  map[string]map[uint64]context.CancelCauseFunc
	nextRun  uint64
	onRevoke []func(profileID string)

	stopped atomic.Bool

	enroll *enrollLimit // BL-650: the rate of the two routes that need no credential

	pclock passClock // F5: what the last expiry pass saw of the clock; guarded by mu

	expMu    sync.Mutex           // guards expNoted
	expNoted map[string]time.Time // profile id -> the expiry a ledger row was written for (so a flood of refused calls writes one row)
}

// NewGrants opens the rules over a store. The global stop survives a restart.
func NewGrants(ctx context.Context, db *mcpaudit.DB, now func() time.Time) (*Grants, error) {
	if now == nil {
		now = time.Now
	}
	g := &Grants{db: db, now: now, secrets: map[string]pendingSecret{}, running: map[string]map[uint64]context.CancelCauseFunc{}, enroll: newEnrollLimit(now)}
	v, ok, err := db.Meta(ctx, metaStop)
	if err != nil {
		return nil, errors.New("mcpsrv: reading the stop flag failed")
	}
	g.stopped.Store(ok && string(v) == "1")
	g.ExpirePending(ctx) // BL-650: hosts that waited more than a day while the app was closed go at the start
	return g, nil
}

// OnRevoke registers a hook called (outside the lock) after a profile's access ended: revoke, reissue, stop (once per profile) and
// CancelAll. Handles, cursors and evidence aliases (BL-349, BL-350) drop the profile's state here.
func (g *Grants) OnRevoke(fn func(profileID string)) {
	g.mu.Lock()
	g.onRevoke = append(g.onRevoke, fn)
	g.mu.Unlock()
}

// Stopped reports the global stop.
func (g *Grants) Stopped() bool { return g.stopped.Load() }

// ---- enrollment ----------------------------------------------------------------------------------------------------------------

// CreatePending is the person's "Add host" (spec 03 3.6 A step 1): a profile id with no host and no secret yet. An id that exists is
// left as it is (use Reissue).
func (g *Grants) CreatePending(ctx context.Context, id string) error {
	if !idRe.MatchString(id) {
		return badRequest("profile id")
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	np := mcpaudit.Profile{ID: id}
	if err := g.insertPending(ctx, &np); err != nil {
		return err
	}
	g.note(ctx, np, mcpaudit.KindEnroll, "added")
	return nil
}

// note writes one lifecycle row to the call ledger (BL-351) in the same store as the grants. It is best effort and must be called with
// g.mu held, after the change it records is stored: a full or broken ledger never blocks a revoke or an approval, and the rows hold
// only the profile id, its revision and a short fixed fact (never a credential, digest, nonce, host text or path).
func (g *Grants) note(ctx context.Context, p Profile, kind, code string) {
	_ = g.db.Record(context.WithoutCancel(ctx), mcpaudit.Event{Time: g.now(), ProfileID: p.ID, ProfileRev: p.Rev, Kind: kind, Outcome: mcpaudit.OutcomeOK, Code: code})
}

// noteGlobal writes a row that belongs to no profile (the stop and its release). Same rules as note.
func (g *Grants) noteGlobal(ctx context.Context, kind, code string) {
	_ = g.db.Record(context.WithoutCancel(ctx), mcpaudit.Event{Time: g.now(), ProfileID: mcpaudit.GlobalProfile, Kind: kind, Outcome: mcpaudit.OutcomeOK, Code: code})
}

// noteExpired writes the expire row for the profile's current expiry, once: the calls that follow are refused and recorded as denied rows
// by the dispatcher, and a renewal moves ExpiresAt, so the next expiry gets its own row. A restart may write the row of an expiry again;
// the table of noted expiries is cut when it has grown past the most profiles there can be, and a cut can write the row of a still-refused expiry
// a second time (rare: it takes more than twice the most profiles in removed ids). A profile that expires while the app is stopped gets
// its row at the first refused call after the resume.
func (g *Grants) noteExpired(ctx context.Context, p Profile) {
	g.expMu.Lock()
	if g.expNoted == nil || len(g.expNoted) > 2*MaxProfiles {
		g.expNoted = map[string]time.Time{}
	}
	if at, ok := g.expNoted[p.ID]; ok && at.Equal(p.ExpiresAt) {
		g.expMu.Unlock()
		return
	}
	g.expNoted[p.ID] = p.ExpiresAt
	g.expMu.Unlock()
	g.note(ctx, p, mcpaudit.KindExpire, "idle-or-cap")
}

// scopeFacts says what a profile may do in words with no source ids, tool names or other free text: the tier and counts.
func scopeFacts(p Profile) string {
	return fmt.Sprintf("%s tools=%d sources=%d identifiers=%t code=%t", p.Tier, len(p.Tools), len(p.Sources), p.Identifiers, p.Code)
}

// sameScope reports whether two profile states grant the same things (the tier, tools, sources and identifiers grant). Code mode is not
// compared: a revoke or reissue switches it off, so the earlier state is not the person's last choice (the approve row says it anyway).
func sameScope(a, b Profile) bool {
	return a.Tier == b.Tier && a.Identifiers == b.Identifiers &&
		slices.Equal(slices.Sorted(slices.Values(a.Tools)), slices.Sorted(slices.Values(b.Tools))) &&
		slices.Equal(slices.Sorted(slices.Values(a.Sources)), slices.Sorted(slices.Values(b.Sources)))
}

func (g *Grants) insertPending(ctx context.Context, p *mcpaudit.Profile) error {
	n, err := g.db.Count(ctx)
	if err != nil {
		return err
	}
	if n >= MaxProfiles {
		return ErrTooManyProfiles
	}
	// A new profile starts above the revision of every profile ever removed, so a (profile id, revision) pair of an old installation
	// is never valid for a new one (cursors, handles and aliases are bound to the pair).
	floor, err := g.db.RevFloor(ctx)
	if err != nil {
		return err
	}
	p.State, p.Rev, p.CreatedAt = mcpaudit.StatePending, floor+1, g.now().UTC()
	return g.db.Insert(ctx, *p)
}

// checkPendingRoom refuses a new enroll while MaxPending hosts that enrolled themselves already wait for the person (SWP-1125-3).
// A pending profile counts when a host has announced itself with a claim nonce (ClaimDigest is set). The ones the person made by hand
// ("Add host") or reissued carry no digest until their host appears, so they never use up a place; approved, denied and removed hosts
// do not count either. Must be called with g.mu held.
func (g *Grants) checkPendingRoom(ctx context.Context) error {
	all, err := g.db.List(ctx, MaxProfiles)
	if err != nil {
		return err
	}
	n := 0
	for _, p := range all {
		if p.State == mcpaudit.StatePending && len(p.ClaimDigest) != 0 {
			n++
		}
	}
	if n >= MaxPending {
		return ErrTooManyPending
	}
	return nil
}

// Enroll is the first call of a host. A new profile id (including the default one of a legacy `--mcp`) becomes pending and is never
// approved by this call. The claim nonce is kept, as a keyed digest, on the first enroll only: a second process that learns the
// profile id cannot replace it and claim the credential the person approves. If the first bridge is gone, the person uses Reissue.
func (g *Grants) Enroll(ctx context.Context, r EnrollReq) (EnrollResp, error) {
	if !idRe.MatchString(r.Profile) {
		return EnrollResp{}, badRequest("profile id")
	}
	if !validText(r.HostName, maxHostName) || !validText(r.HostVersion, maxHostVersion) || !validText(r.Exe, maxExe) || r.PPID < 0 {
		return EnrollResp{}, badRequest("host description")
	}
	if len(r.ClaimNonce) != nonceLen || !b64urRe.MatchString(r.ClaimNonce) {
		return EnrollResp{}, badRequest("claim nonce")
	}
	digest := g.db.MAC(macClaim, []byte(r.ClaimNonce))

	g.mu.Lock()
	defer g.mu.Unlock()
	p, err := g.db.Get(ctx, r.Profile)
	switch {
	case errors.Is(err, mcpaudit.ErrNotFound):
		g.expirePendingLocked(ctx) // a stale unanswered host must not hold one of the MaxPending places
		if err := g.checkPendingRoom(ctx); err != nil {
			return EnrollResp{}, err
		}
		np := mcpaudit.Profile{ID: r.Profile, HostName: r.HostName, HostVersion: r.HostVersion, Exe: r.Exe, PPID: r.PPID,
			RequestedIdentifiers: r.RequestIdentifiers, ClaimDigest: digest}
		if err := g.insertPending(ctx, &np); err != nil {
			return EnrollResp{}, err
		}
		g.note(ctx, np, mcpaudit.KindEnroll, "new_host")
		return EnrollResp{State: mcpaudit.StatePending, Rev: np.Rev}, nil
	case err != nil:
		return EnrollResp{}, err
	}
	same := subtle.ConstantTimeCompare(p.ClaimDigest, digest) == 1
	if p.State == mcpaudit.StatePending && (len(p.ClaimDigest) == 0 || same) {
		firstSeen := len(p.ClaimDigest) == 0 // after "Add host" or a reissue: the host this profile waits for has now appeared
		if firstSeen {
			// F5: a jump of the clock is settled before the date of a host is written, or the next pass would move the new date again
			rows, lerr := g.db.List(ctx, MaxProfiles)
			if lerr != nil || !g.settleClock(ctx, rows, g.now().UTC()) {
				return EnrollResp{}, errors.New("mcpsrv: the waiting hosts could not be checked")
			}
		}
		p, err = g.db.Update(ctx, p.ID, func(p *Profile) error {
			// The revision is what an approval is tied to (ExpectRev): when the text the person is looking at changes, the card they
			// have is stale and Approve answers 409, so a host cannot swap its name or path after the card was shown (review of #273, M1).
			if p.HostName != r.HostName || p.HostVersion != r.HostVersion || p.Exe != r.Exe ||
				p.RequestedIdentifiers != r.RequestIdentifiers || subtle.ConstantTimeCompare(p.ClaimDigest, digest) != 1 {
				p.Rev++
			}
			p.HostName, p.HostVersion, p.Exe, p.PPID = r.HostName, r.HostVersion, r.Exe, r.PPID
			p.RequestedIdentifiers = r.RequestIdentifiers
			p.ClaimDigest = digest
			if firstSeen && p.ApprovedAt.IsZero() {
				p.CreatedAt = g.now().UTC() // the 24 hours of PendingTTL run from the day the host appeared, not the day the person added it
			}
			return nil
		})
		if err != nil {
			return EnrollResp{}, err
		}
		if firstSeen {
			g.note(ctx, p, mcpaudit.KindEnroll, "host_seen")
		}
	} else if len(p.ClaimDigest) != 0 && !same && p.Contested < maxContested && (p.State == mcpaudit.StatePending || p.State == mcpaudit.StateActive) {
		// Another process enrolled this id with a nonce that is not the first one's. It changes nothing (the first enroller keeps the
		// claim), but the person approving must be able to see that two processes asked: Reissue, not Approve, is the answer then.
		p, err = g.db.Update(ctx, p.ID, func(p *Profile) error { p.Contested++; p.Rev++; return nil }) // the card shows the warning, so it is stale now
		if err != nil {
			return EnrollResp{}, err
		}
		g.note(ctx, p, mcpaudit.KindEnroll, "contested")
	}
	return EnrollResp{State: p.State, Rev: p.Rev}, nil
}

// provenPendingClaim reports whether the claim names a profile that is pending with a claim digest and carries the nonce that digest was made
// from: the host that enrolled it, waiting for the person. It is a hint for the shared rate bucket only (such a claim does not draw from it,
// SWP-1125-3) and never an answer to the caller; it fails closed, so any doubt (a bad shape, a read that fails, a state that is not pending,
// no digest, another nonce) is "not proven" and the claim draws from the bucket as before. The compare is constant time.
func (g *Grants) provenPendingClaim(ctx context.Context, req claimReq) bool {
	if !idRe.MatchString(req.Profile) || len(req.ClaimNonce) != nonceLen || !b64urRe.MatchString(req.ClaimNonce) {
		return false
	}
	p, err := g.db.Get(ctx, req.Profile)
	if err != nil || p.State != mcpaudit.StatePending || len(p.ClaimDigest) == 0 {
		return false
	}
	return subtle.ConstantTimeCompare(p.ClaimDigest, g.db.MAC(macClaim, []byte(req.ClaimNonce))) == 1
}

// Claim hands the secret of an approved profile to the bridge that enrolled it: once, with the nonce only it holds.
func (g *Grants) Claim(ctx context.Context, id, nonce string) (secret string, rev int, err error) {
	if !idRe.MatchString(id) || len(nonce) != nonceLen || !b64urRe.MatchString(nonce) {
		return "", 0, badRequest("claim")
	}
	digest := g.db.MAC(macClaim, []byte(nonce))
	g.mu.Lock()
	defer g.mu.Unlock()
	p, err := g.db.Get(ctx, id)
	if errors.Is(err, mcpaudit.ErrNotFound) {
		return "", 0, ErrClaimGone
	}
	if err != nil {
		return "", 0, err
	}
	switch p.State {
	case mcpaudit.StatePending:
		if len(p.ClaimDigest) != 0 && subtle.ConstantTimeCompare(p.ClaimDigest, digest) != 1 {
			return "", 0, ErrWrongNonce
		}
		return "", 0, ErrClaimPending
	case mcpaudit.StateActive:
	default:
		return "", 0, ErrClaimGone
	}
	if p.Claimed || len(p.ClaimDigest) == 0 {
		return "", 0, ErrClaimGone
	}
	if subtle.ConstantTimeCompare(p.ClaimDigest, digest) != 1 {
		return "", 0, ErrWrongNonce
	}
	ps, ok := g.secrets[id]
	if !ok || !g.now().Before(ps.until) {
		delete(g.secrets, id)
		return "", 0, ErrClaimGone // the owner restarted or the ten minutes passed: the person uses Reissue
	}
	if _, err := g.db.Update(ctx, id, func(p *Profile) error { p.Claimed, p.ClaimDigest = true, nil; return nil }); err != nil {
		return "", 0, err // the secret stays in memory: the bridge may ask again
	}
	delete(g.secrets, id)
	return ps.secret, p.Rev, nil
}

// ---- the person's decisions (the screen of BL-347 calls these) --------------------------------------------------------------------

// Approve turns a pending profile with a connected host into an active one and makes its credential. The secret is held in memory for
// ClaimTTL for the host's Claim; the store keeps only its digest.
func (g *Grants) Approve(ctx context.Context, id string, a Approval) (Profile, error) {
	if err := validateApproval(&a); err != nil {
		return Profile{}, err
	}
	secret, digest, err := g.newSecret()
	if err != nil {
		return Profile{}, err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	now := g.now().UTC()
	var before Profile // the scope this profile held before this approval (a reissued profile keeps its old scope for the card)
	p, err := g.db.Update(ctx, id, func(p *Profile) error {
		if p.State != mcpaudit.StatePending {
			return ErrNotApprovable
		}
		if a.ExpectRev != 0 && a.ExpectRev != p.Rev {
			return ErrStaleApproval
		}
		if len(p.ClaimDigest) == 0 {
			return ErrNoHostYet
		}
		if p.Contested > 0 && !a.AcceptContested {
			return ErrContested
		}
		before = *p
		p.State, p.Rev = mcpaudit.StateActive, p.Rev+1
		p.Tier, p.Tools, p.Sources = a.Tier, a.Tools, a.Sources
		p.Code = a.Code // always what this approval says: never carried over from an earlier approval
		p.Identifiers = a.Identifiers
		p.IdentifiersUntil = time.Time{}
		if a.Identifiers {
			p.IdentifiersUntil = now.Add(a.IdentifiersFor)
		}
		p.IdleTTL, p.ApprovedAt, p.LastCallAt, p.Claimed = a.IdleTTL, now, time.Time{}, false
		p.ExpiresAt = expiry(now, p.IdleTTL, p.ApprovedAt)
		p.SecretDigest = digest
		return nil
	})
	if err != nil {
		return Profile{}, err
	}
	g.secrets[id] = pendingSecret{secret: secret, until: now.Add(ClaimTTL)}
	g.note(ctx, p, mcpaudit.KindApprove, scopeFacts(p))
	if before.Tier != "" && !sameScope(before, p) {
		g.note(ctx, p, mcpaudit.KindScopeChange, scopeFacts(p))
	}
	return p, nil
}

// Deny turns a pending profile into a denied one.
func (g *Grants) Deny(ctx context.Context, id string) (Profile, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.db.Update(ctx, id, func(p *Profile) error {
		if p.State != mcpaudit.StatePending {
			return ErrNotApprovable
		}
		p.State, p.Rev, p.ClaimDigest = mcpaudit.StateDenied, p.Rev+1, nil
		return nil
	})
}

// Revoke ends a profile's access: the credential digest is dropped (the secret can never match again), running calls are cancelled,
// and hooks clear the profile's handles and aliases. A revoked profile stays revoked across a restart until Reissue.
func (g *Grants) Revoke(ctx context.Context, id string) (Profile, error) {
	return g.end(ctx, id, mcpaudit.StateRevoked)
}

// Reissue is the person's answer to a lost claim or a copied credential: the old digest is dropped, the profile is pending again with
// its scope kept for the card, and the host must enroll with a fresh nonce and be approved again.
func (g *Grants) Reissue(ctx context.Context, id string) (Profile, error) {
	return g.end(ctx, id, mcpaudit.StatePending)
}

func (g *Grants) end(ctx context.Context, id, state string) (Profile, error) {
	g.mu.Lock()
	wasActive := false
	p, err := g.db.Update(ctx, id, func(p *Profile) error {
		wasActive = p.State == mcpaudit.StateActive
		p.State, p.Rev = state, p.Rev+1
		p.SecretDigest, p.ClaimDigest, p.Claimed, p.Contested = nil, nil, false, 0
		p.Code = false // a revoked or reissued grant has no code mode; the next approval says again
		p.ExpiresAt = time.Time{}
		return nil
	})
	if err != nil {
		g.mu.Unlock()
		return Profile{}, err
	}
	delete(g.secrets, id)
	code := "revoked"
	if state == mcpaudit.StatePending {
		code = "reissued"
	}
	cancels, hooks := g.takeRunning(id), slices.Clone(g.onRevoke)
	g.mu.Unlock()
	finish(cancels, hooks, id)
	// The row is written after the running calls are cancelled: a slow or busy ledger must never delay ending access. Only a grant that
	// was live is a revocation; ending a pending, denied or already ended profile again changes no access and leaves no row.
	if wasActive {
		g.mu.Lock()
		g.note(ctx, p, mcpaudit.KindRevoke, code)
		g.mu.Unlock()
	}
	return p, nil
}

// Renew is the one-click renewal of an expired (or soon to expire) active profile. It restarts the idle clock and the absolute cap;
// the policy revision does not change, because nothing about what the host may do changed.
func (g *Grants) Renew(ctx context.Context, id string) (Profile, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := g.now().UTC()
	return g.db.Update(ctx, id, func(p *Profile) error {
		if p.State != mcpaudit.StateActive {
			return ErrNotApprovable
		}
		p.ApprovedAt = now
		p.ExpiresAt = expiry(now, p.IdleTTL, p.ApprovedAt)
		return nil
	})
}

// Remove deletes the row of a profile that is not active (pending rows too, so junk enrolls can be cleared; the list is capped at
// MaxProfiles). The revision floor keeps a later profile of the same id from reusing an old (id, revision) pair.
func (g *Grants) Remove(ctx context.Context, id string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	p, err := g.db.Get(ctx, id)
	if err != nil {
		return err
	}
	if p.State == mcpaudit.StateActive {
		return ErrNotApprovable // revoke first: the host's credential must end through the revoke path
	}
	return g.db.Delete(ctx, id)
}

// Stop is the global stop: every call is refused with ReasonStopped, every running call is cancelled and every profile's hooks run,
// until Resume. The flag is stored, so a restart does not lift it. Profiles keep their state.
// If the flag cannot be stored (or the profile list cannot be read for the hooks) the stop is still in force in this run and Stop
// returns ErrStopNotSaved: the caller tells the person that it will not survive a restart.
func (g *Grants) Stop(ctx context.Context) error {
	// Fail closed: the stop takes effect in memory first. If the flag cannot be written, the stop still holds until the owner
	// restarts, and the error says only that.
	g.mu.Lock()
	was := g.stopped.Swap(true)
	ids, cancels, hooks := g.takeAllRunning()
	// Every profile's handles and aliases go, not only those of profiles with a call running: after Resume nothing from before is usable.
	all, listErr := g.db.List(ctx, MaxProfiles)
	for _, p := range all {
		if _, ok := cancels[p.ID]; !ok {
			ids = append(ids, p.ID)
		}
	}
	setErr := g.db.SetMeta(ctx, metaStop, []byte("1"))
	if !was {
		g.noteGlobal(ctx, mcpaudit.KindStop, "stop")
	}
	g.mu.Unlock()
	for _, id := range ids {
		finish(cancels[id], hooks, id)
	}
	if setErr != nil || listErr != nil {
		return ErrStopNotSaved
	}
	return nil
}

// Resume lifts the global stop.
func (g *Grants) Resume(ctx context.Context) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if err := g.db.SetMeta(ctx, metaStop, []byte("0")); err != nil {
		return err
	}
	if g.stopped.Swap(false) {
		g.noteGlobal(ctx, mcpaudit.KindResume, "resume")
	}
	return nil
}

// CancelAll cancels every running call and runs the revoke hooks for every profile, without changing any profile: the master-key lock and
// the owner's shutdown use it. Every profile's handles and aliases go, not only those of profiles with a call running; the grants stay,
// and a host that calls again gets new ones.
func (g *Grants) CancelAll() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	g.mu.Lock()
	ids, cancels, hooks := g.takeAllRunning()
	all, err := g.db.List(ctx, MaxProfiles)
	if err != nil {
		// Idle hosts cannot be named without the list, so their aliases stay; only the running calls end. Fixed text, no error text.
		log.Print("MCP access: the host list could not be read, so only running calls were ended")
	}
	for _, p := range all {
		if _, ok := cancels[p.ID]; !ok {
			ids = append(ids, p.ID)
		}
	}
	g.mu.Unlock()
	for _, id := range ids {
		finish(cancels[id], hooks, id)
	}
}

// List returns the profiles, oldest first. Digests are not serialised (json:"-").
func (g *Grants) List(ctx context.Context) ([]Profile, error) { return g.db.List(ctx, MaxProfiles) }

// ---- the host's calls (the dispatcher of BL-344 calls these) ----------------------------------------------------------------------

// Authenticate checks the Authorization header of a call: "Unravis-Grant <profile>.<secret>". A profile that is not active answers
// with its reason (the host is told to open the app); an active one must match the stored digest (constant time), then the global
// stop and the idle expiry apply. A profile that is not active answers with its state before the secret is checked (the host is told
// what to do in the app; the id and its state are not secret, and enroll answers the same). A wrong secret and an unknown id of an
// active-or-unknown profile are the same error.
func (g *Grants) Authenticate(ctx context.Context, header string) (Principal, error) {
	id, secret, ok := parseCredential(header)
	digest := g.db.MAC(macGrant, []byte(secret))
	if !ok {
		return Principal{}, ErrUnauthenticated
	}
	p, err := g.db.Get(ctx, id)
	if errors.Is(err, mcpaudit.ErrNotFound) {
		return Principal{}, ErrUnauthenticated
	}
	if err != nil {
		return Principal{}, err
	}
	if p.State != mcpaudit.StateActive {
		return Principal{}, denied(p.State)
	}
	if subtle.ConstantTimeCompare(p.SecretDigest, digest) != 1 {
		return Principal{}, ErrUnauthenticated
	}
	now := g.now().UTC()
	if g.stopped.Load() {
		return Principal{}, denied(ReasonStopped)
	}
	if expired(p, now) {
		g.noteExpired(ctx, p)
		return Principal{}, denied(ReasonExpired)
	}
	if now.Sub(p.LastCallAt) >= touchEvery {
		g.touch(ctx, p.ID, now)
	}
	return Principal{ProfileID: p.ID, Rev: p.Rev}, nil
}

func (g *Grants) touch(ctx context.Context, id string, now time.Time) {
	g.mu.Lock()
	defer g.mu.Unlock()
	// A failed write only means the idle clock is not extended this time; the call itself is allowed.
	_, _ = g.db.Update(ctx, id, func(p *Profile) error {
		if p.State != mcpaudit.StateActive {
			return ErrNotApprovable
		}
		p.LastCallAt = now
		p.ExpiresAt = expiry(now, p.IdleTTL, p.ApprovedAt)
		return nil
	})
}

// Recheck is the revoke gate: a result is emitted only if the profile is still active at the same revision, not stopped, not expired.
func (g *Grants) Recheck(ctx context.Context, pr Principal) error {
	_, err := g.Scope(ctx, pr)
	return err
}

// RecheckIdentifiers is Recheck for a call that may have returned identifiers: ranWithIdentifiers says the call ran while the identifiers
// grant was in force. The grant is timed (IdentifiersUntil, up to seven days, usually an hour) and a call can run five minutes, so a call
// that started inside the grant must not answer after the grant ended: it is refused like a changed grant, and the host retries without
// identifiers. A call that ran without them is not affected by the clock here.
func (g *Grants) RecheckIdentifiers(ctx context.Context, pr Principal, ranWithIdentifiers bool) error {
	p, err := g.Scope(ctx, pr)
	if err != nil {
		return err
	}
	if ranWithIdentifiers && !IdentifiersAllowed(p, g.now().UTC()) {
		return denied(ReasonRevision)
	}
	return nil
}

// Scope returns the profile as it is now, for the dispatcher to read what the person granted (tools, identifiers). It answers only for
// the revision the caller authenticated at: a profile that changed since (revoked, reissued, approved again) is refused with the same
// denials as Recheck, so a call never runs on a newer or older grant than the one it was admitted under.
func (g *Grants) Scope(ctx context.Context, pr Principal) (Profile, error) {
	p, err := g.db.Get(ctx, pr.ProfileID)
	if errors.Is(err, mcpaudit.ErrNotFound) {
		return Profile{}, denied(ReasonRevoked)
	}
	if err != nil {
		return Profile{}, err
	}
	switch {
	case p.State != mcpaudit.StateActive:
		return Profile{}, denied(p.State)
	case g.stopped.Load():
		return Profile{}, denied(ReasonStopped)
	case p.Rev != pr.Rev:
		return Profile{}, denied(ReasonRevision)
	case expired(p, g.now().UTC()):
		g.noteExpired(ctx, p)
		return Profile{}, denied(ReasonExpired)
	}
	return p, nil
}

// BeginCall registers a running call of the profile: the returned context ends (cause ErrAccessEnded) when the profile is revoked,
// reissued or stopped, or on CancelAll, and the caller must call done when the call ends. The profile is rechecked after the call is
// registered, so a revoke cannot fall between the check and the registration.
func (g *Grants) BeginCall(ctx context.Context, pr Principal) (context.Context, func(), error) {
	cctx, cancel := context.WithCancelCause(ctx)
	g.mu.Lock()
	g.nextRun++
	n := g.nextRun
	if g.running[pr.ProfileID] == nil {
		g.running[pr.ProfileID] = map[uint64]context.CancelCauseFunc{}
	}
	g.running[pr.ProfileID][n] = cancel
	g.mu.Unlock()
	done := func() {
		g.mu.Lock()
		if m := g.running[pr.ProfileID]; m != nil {
			delete(m, n)
			if len(m) == 0 {
				delete(g.running, pr.ProfileID)
			}
		}
		g.mu.Unlock()
		cancel(nil)
	}
	if err := g.Recheck(ctx, pr); err != nil {
		done()
		return nil, nil, err
	}
	return cctx, done, nil
}

// StateDenial is the denial the bridge shows for a profile state the enroll answer reported.
func StateDenial(state string) *Denied { return denied(state) }

// IdentifiersAllowed says whether the identifiers grant of the profile is in force now (BL-348 reads it on every call).
func IdentifiersAllowed(p Profile, now time.Time) bool {
	return p.Identifiers && now.Before(p.IdentifiersUntil)
}

// ---- helpers ---------------------------------------------------------------------------------------------------------------------

func (g *Grants) newSecret() (secret string, digest []byte, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", nil, errors.New("mcpsrv: no random source")
	}
	secret = base64.RawURLEncoding.EncodeToString(b)
	for i := range b {
		b[i] = 0
	}
	return secret, g.db.MAC(macGrant, []byte(secret)), nil
}

func (g *Grants) takeRunning(id string) []context.CancelCauseFunc {
	m := g.running[id]
	delete(g.running, id)
	out := make([]context.CancelCauseFunc, 0, len(m))
	for _, c := range m {
		out = append(out, c)
	}
	return out
}

func (g *Grants) takeAllRunning() (ids []string, cancels map[string][]context.CancelCauseFunc, hooks []func(string)) {
	cancels = map[string][]context.CancelCauseFunc{}
	for id := range g.running {
		ids = append(ids, id)
		cancels[id] = g.takeRunning(id)
	}
	return ids, cancels, slices.Clone(g.onRevoke)
}

func finish(cancels []context.CancelCauseFunc, hooks []func(string), id string) {
	for _, c := range cancels {
		c(ErrAccessEnded)
	}
	for _, h := range hooks {
		h(id)
	}
}

func expiry(now time.Time, idle time.Duration, approved time.Time) time.Time {
	e, c := now.Add(idle), approved.Add(AbsoluteCap)
	if c.Before(e) {
		return c
	}
	return e
}

func expired(p Profile, now time.Time) bool { return !p.ExpiresAt.IsZero() && !now.Before(p.ExpiresAt) }

// parseCredential splits "Unravis-Grant <profile>.<secret>". On a bad form it returns ok=false and an empty secret.
func parseCredential(h string) (id, secret string, ok bool) {
	rest, found := strings.CutPrefix(h, credScheme)
	if !found || len(rest) > 80 {
		return "", "", false
	}
	id, secret, found = strings.Cut(rest, ".")
	if !found || !idRe.MatchString(id) || len(secret) != secretLen || !b64urRe.MatchString(secret) {
		return "", "", false
	}
	return id, secret, true
}

// validText accepts printable UTF-8 of at most max bytes: letters, marks, numbers, punctuation, symbols and spaces (Zs). It refuses
// control characters, line and paragraph separators, format characters (bidi overrides U+202A to U+202E and U+2066 to U+2069,
// zero-width U+200B to U+200F, U+FEFF), private-use, surrogate and unassigned code points: the text is shown on the approval card
// for the person to judge, and a spoofed exe path or host name must not be possible.
func validText(s string, max int) bool {
	if len(s) > max || !utf8.ValidString(s) {
		return false
	}
	for _, r := range s {
		if !unicode.In(r, unicode.L, unicode.M, unicode.N, unicode.P, unicode.S, unicode.Zs) {
			return false
		}
	}
	return true
}

func validateApproval(a *Approval) error {
	allowed := ToolsForTier(a.Tier)
	if allowed == nil {
		return ErrBadApproval
	}
	if len(a.Tools) == 0 {
		a.Tools = allowed
	}
	seen := map[string]bool{}
	for _, t := range a.Tools {
		if !slices.Contains(allowed, t) || seen[t] {
			return ErrBadApproval
		}
		seen[t] = true
	}
	if len(a.Sources) == 0 || len(a.Sources) > maxSources {
		return ErrBadApproval
	}
	seenS := map[string]bool{}
	for _, s := range a.Sources {
		if s == "" || !validText(s, maxSourceID) || seenS[s] {
			return ErrBadApproval
		}
		seenS[s] = true
	}
	if a.IdleTTL == 0 {
		a.IdleTTL = DefaultIdleTTL
	}
	if a.IdleTTL < MinIdleTTL || a.IdleTTL > MaxIdleTTL {
		return ErrBadApproval
	}
	if a.IdentifiersFor == 0 {
		a.IdentifiersFor = DefaultIdentifiers
	}
	if a.IdentifiersFor < 0 || a.IdentifiersFor > MaxIdentifiers {
		return ErrBadApproval
	}
	a.Tools, a.Sources = slices.Clone(a.Tools), slices.Clone(a.Sources)
	return nil
}

// ExpirePending drops the pending hosts that enrolled themselves and were not approved within PendingTTL, and returns how many (BL-650).
// Only a never-approved host that announced itself with a claim nonce can expire: a profile the person added by hand has no such host yet
// (its clock starts when the host first appears), and a reissued one keeps its ApprovedAt. Each drop is a ledger row ("expire",
// "pending-24h") and goes through Delete, so the revision floor keeps a later host of the same id from reusing an old revision.
// It is called lazily by Enroll and by NewGrants, and by the sweep of the app every minute.
func (g *Grants) ExpirePending(ctx context.Context) int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.expirePendingLocked(ctx)
}

// expirePendingLocked is ExpirePending with g.mu held. A store that cannot be read or written expires nothing (fail closed for the
// person's data: a row is only removed when it was read and is certainly stale).
func (g *Grants) expirePendingLocked(ctx context.Context) int {
	all, err := g.db.List(ctx, MaxProfiles)
	if err != nil {
		return 0
	}
	now := g.now().UTC()
	if !g.settleClock(ctx, all, now) {
		return 0 // F5: nothing expires on a clock that could not be settled; the next pass tries again
	}
	n := 0
	for _, p := range all {
		if !expirable(p) {
			continue
		}
		if now.Sub(p.CreatedAt) < -pendingBackSlack { // dated in the future: the clock was set back while the app was closed
			g.redatePending(ctx, p, now)
			continue
		}
		if now.Sub(p.CreatedAt) < PendingTTL {
			continue
		}
		if err := g.db.Delete(ctx, p.ID); err != nil {
			continue
		}
		delete(g.secrets, p.ID)
		g.note(ctx, p, mcpaudit.KindExpire, "pending-24h")
		n++
	}
	return n
}
