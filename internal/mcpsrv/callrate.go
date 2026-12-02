package mcpsrv

import (
	"context"
	"net/http"

	"api-audit-explorer/internal/mcp"
	"api-audit-explorer/internal/mcpaudit"
)

// SWP-1125-1 (a): a call-rate limit for every tool class of a host, checked before the grant is read and before any ledger row is written.
// The budgets of budget.go count only what reads the repositories, and only per hour; a host that loops on the guide, the list, a cached page
// or a tool it may not use was not limited at all, and each of those calls cost the always-on app two disk syncs.
//
// The numbers are generous on purpose: 120 calls a minute with room for 40 at once. A person's investigation with a model makes a few calls
// a minute, and even a model that fires a dozen reads in parallel stays far below this. Only a loop reaches it.
//
// Calls that a code run makes from inside its script (AdmitCodeCall) are not counted here: a run is started by one counted call (and has its
// own hourly limit, CodeRate), and a script may make up to MaxCalls calls quickly by design.
var DefaultCallRate = RateLimit{PerMinute: 120, Burst: 40}

const maxRateKeys = 256 // far above the 64 hosts there can be; see bucketSet

// admitRate takes one call from the host's bucket. When there is none left it records one refusal (the ledger gate keeps it to one row a
// minute for this host) and returns the answer to send.
func (s *Dispatcher) admitRate(pr Principal) (int, Answer, bool) {
	if s.rate.allow(pr.ProfileID) {
		return 0, Answer{}, true
	}
	// The row names no tool: the client's own text is never stored, and the refusal does not depend on what was asked.
	ev := mcpaudit.Event{ProfileID: pr.ProfileID, ProfileRev: pr.Rev, Kind: mcpaudit.KindDenied, Outcome: mcpaudit.OutcomeDenied, Code: mcp.WireBudgetExceeded}
	_ = s.d.Recorder.Record(context.Background(), ev)
	st, a := refuse(http.StatusTooManyRequests, mcp.WireBudgetExceeded,
		"This host is sending calls too fast, so Unravis paused it for a moment.",
		"Wait a few seconds, then retry once. Do not loop; ask the person to check Unravis > AI access if it keeps happening.")
	return st, a, false
}
