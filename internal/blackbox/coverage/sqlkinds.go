package coverage

import (
	"fmt"
	"slices"
	"sort"

	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/blackbox/items"
	"api-audit-explorer/internal/blackbox/state"
)

// sqlkinds.go answers, for each SQL kind a server could ever record (BL-1173, packet item 8), whether it was
// observed, had no data, is disabled because this server's SQL profile does not tick it, or shares the sql
// coverage entry's own service-down state. ops coverage already says the sql data type is observed or no_data as
// a whole; this file breaks that down per kind (for example blocking, qhash), so "blocking is empty" can be told
// apart from "blocking is not ticked in this profile".

// legacySQLKinds are kinds an older recorder wrote that no profile records any more (bbsql.SampleKinds keeps them so old files still
// read). They are never listed per kind: "not ticked" would be wrong for a kind nobody can tick.
var legacySQLKinds = map[string]bool{"health": true}

// StandardSQLKinds are the kinds every configured SQL service records whatever the profile: the served kinds (bbsql.SampleKinds) that are
// not legacy and are not one of the optional extras (bbsql.ExtrasForProfile of the deepest profile lists every extra). Derived, not
// listed, so a kind added to the recorder is classified without a second list to keep in step.
func StandardSQLKinds() []string {
	extra := map[string]bool{}
	for _, k := range bbsql.ExtrasForProfile("deep") {
		extra[k] = true
	}
	var out []string
	for k := range bbsql.SampleKinds {
		if !extra[k] && !legacySQLKinds[k] {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

// SQLKindInput is the door-agnostic input for SQLKindStates.
type SQLKindInput struct {
	// Recorded is every kind this server's SQL profile records: StandardSQLKinds() plus Config.SQLEffectiveExtras()
	// (internal/blackbox/sqlchecks.go). A kind in bbsql.SampleKinds but not in Recorded is disabled.
	Recorded []string
	// Rows is the row (sample) count seen per kind in the window, keyed by kind.
	Rows map[string]int
	// Service is the closed serviceState already computed for the sql coverage entry (NormalizeServiceState's
	// output: not_installed, needs_grant, working, turned_off, stopped or unknown).
	Service string
	// Readable says whether the SQL service's own files were read in this window (the sql entry's own Readable).
	Readable bool
	// Profile is the sql.profile word (standard, everything, deep or unknown), named in a disabled kind's Say.
	Profile string
	// Known is false when the settings file that lists the recorded kinds could not be read: then nothing can be
	// said per kind (a kind cannot be told disabled from enabled), so SQLKindStates returns nil.
	Known bool
}

// SQLKindState is the per-kind entry of the sql coverage data type.
type SQLKindState struct {
	Kind        string `json:"kind"`
	State       string `json:"state"`
	StateReason string `json:"stateReason,omitempty"`
	Say         string `json:"say"`
}

// allSQLKinds is every kind the reader can ever serve (bbsql.SampleKinds), sorted. qtext and any other
// NotServedKinds entry is never a SampleKinds key, so it is never in this list and never in SQLKindStates' output.
func allSQLKinds() []string {
	out := make([]string, 0, len(bbsql.SampleKinds))
	for k := range bbsql.SampleKinds {
		if !legacySQLKinds[k] {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

// sqlKindDisabledSetting is the state.Disabled setting name for a kind this server's profile does not tick.
func sqlKindDisabledSetting(kind string) string {
	return "sql.extras:" + kind
}

// sqlKindPlainName is the plain words for a kind: the items catalog label (for example "blocking" is "Full
// blocking chain") when the kind has a catalog entry (directly or as one of a merged item's recorderIds), else
// the kind name itself.
func sqlKindPlainName(kind string) string {
	area, ok := items.ForArea(items.AreaSQL)
	if !ok {
		return kind
	}
	if it, found := area.Find(kind); found && it.Label != "" {
		return it.Label
	}
	for _, it := range area.Items {
		if it.Label != "" && slices.Contains(it.RecorderIDs, kind) {
			return it.Label
		}
	}
	return kind
}

// SQLKindStates says, for every SQL kind a server could record, whether it was observed, had no data in this
// window, is disabled by this server's SQL profile, or shares the sql coverage entry's own service-down state.
// It never recomputes the service-down logic: sqlStateFromService (the same function SQLState itself calls) is
// reused as-is, so a stopped or not-installed SQL service answers every kind exactly as it answers the sql entry.
func SQLKindStates(in SQLKindInput) []SQLKindState {
	if !in.Known {
		return nil
	}
	svc := NormalizeServiceState(in.Service)
	kinds := allSQLKinds()
	out := make([]SQLKindState, 0, len(kinds))
	for _, kind := range kinds {
		out = append(out, sqlKindState(in, svc, kind))
	}
	return out
}

func sqlKindState(in SQLKindInput, svc, kind string) SQLKindState {
	if !slices.Contains(in.Recorded, kind) {
		ans, err := state.Disabled(sqlKindDisabledSetting(kind))
		if err != nil {
			// sqlKindDisabledSetting always builds a short printable name, so this never happens; stale_or_failed
			// is the safe fallback for a state that otherwise refuses to validate, never observed.
			ans, _ = state.StaleOrFailed(-1, "error")
			return SQLKindState{Kind: kind, State: string(ans.State), StateReason: ans.Reason, Say: ans.Say}
		}
		return SQLKindState{
			Kind:  kind,
			State: string(ans.State),
			Say: fmt.Sprintf("Not recorded: this server's SQL profile (%s) does not include %s. Tick it under Record > SQL Server.",
				in.Profile, sqlKindPlainName(kind)),
		}
	}
	if rows := in.Rows[kind]; rows > 0 {
		// rows > 0 is direct evidence for this kind alone, whatever the overall service word says (SQLState gives
		// fresh rows the same priority over a stale service word). There is no per-kind timestamp to give
		// state.Observed, so the shared state word is reported without forging one.
		return SQLKindState{Kind: kind, State: string(state.StateObserved), Say: state.SayFor(state.StateObserved)}
	}
	if svc != ServiceWorking {
		ans, err := sqlStateFromService(SQLStateInput{ServiceState: in.Service}, svc, -1)
		if err != nil {
			ans, _ = state.StaleOrFailed(-1, "error")
		}
		return SQLKindState{Kind: kind, State: string(ans.State), StateReason: ans.Reason, Say: ans.Say}
	}
	if !in.Readable {
		ans, _ := state.StaleOrFailed(-1, "partial")
		return SQLKindState{Kind: kind, State: string(ans.State), StateReason: ans.Reason, Say: ans.Say}
	}
	ans, _ := state.NoData(kind)
	return SQLKindState{Kind: kind, State: string(ans.State), Say: ans.Say}
}
