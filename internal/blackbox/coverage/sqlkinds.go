package coverage

import (
	"fmt"
	"slices"
	"sort"
	"time"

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
// not legacy and are not one of the optional extras (bbsql.ExtrasForProfile of the deepest profile lists every extra) or the kinds
// with a setting of their own (bbsql.FlagKinds). Derived, not
// listed, so a kind added to the recorder is classified without a second list to keep in step.
func StandardSQLKinds() []string {
	extra := map[string]bool{}
	for _, k := range bbsql.ExtrasForProfile("deep") {
		extra[k] = true
	}
	for k := range bbsql.FlagKinds {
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
	// Recorded is every kind this server's SQL profile records: StandardSQLKinds() plus Config.SQLRecordedOptionalKinds()
	// (internal/blackbox/sqlchecks.go). A kind in bbsql.SampleKinds but not in Recorded is disabled.
	Recorded []string
	// Rows is the row (sample) count seen per kind in the window, keyed by kind. Nil means the door could not count them, and then no kind
	// is called observed or no_data; a map without a kind means none of it was seen.
	Rows map[string]int
	// Service is the closed serviceState already computed for the sql coverage entry (NormalizeServiceState's
	// output: not_installed, needs_grant, working, turned_off, stopped or unknown).
	Service string
	// MissingGrant is SQLStateInput.MissingGrant: the fixed word for the right a needs_grant service lacks.
	MissingGrant string
	// Locked is SQLStateInput.Locked: the sample files may not be opened by this account.
	Locked bool
	// Profile is the sql.profile word (standard, everything, deep or unknown), named in a disabled kind's Say.
	Profile string
	// Known is false when the recorder's settings cannot be seen: every kind is still listed, but an optional kind with no rows is then
	// never called disabled, and its Say tells that it may be switched off.
	Known bool
	// Cut says the SQL read was cut short: a kind with no rows may then be hidden by the cut, so it is never no_data.
	Cut bool
	// ChecksExplicit is true when the settings carry an explicit sql.checks list: then the recorded kinds are exactly that list, a kind
	// left out is disabled by sql.checks (not by the profile) and the Say must not blame the profile.
	ChecksExplicit bool
	// WindowEnd and Now say whether the window read is live: rows seen in the window are evidence for their kind, but a service that is down
	// NOW only overrides them for a live window (the same rule SQLState applies to the sql entry). Zero values count as live.
	WindowEnd, Now time.Time
}

// SQLKindState is the per-kind entry of the sql coverage data type.
type SQLKindState struct {
	Kind        string `json:"kind"`
	State       string `json:"state"`
	StateReason string `json:"stateReason,omitempty"`
	Say         string `json:"say"`
	// Rows is how many readings of the kind the window holds; left out when the door could not count them.
	Rows *int `json:"rows,omitempty"`
	// Setting is what is off (disabled) and Missing the right that is missing (insufficient_permissions): fixed words, never a secret.
	Setting string `json:"setting,omitempty"`
	Missing string `json:"missing,omitempty"`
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
func sqlKindDisabledSetting(kind string, checksExplicit bool) string {
	if setting, ok := bbsql.FlagKinds[kind]; ok {
		return setting
	}
	if checksExplicit {
		return "sql.checks:" + kind
	}
	return "sql.extras:" + kind
}

// sqlKindPlainName is the plain words for a kind: the items catalog label (for example "blocking" is "Full
// blocking chain") when the kind has a catalog entry (directly or as one of a merged item's recorderIds), else
// the kind name itself.
func sqlKindPlainName(kind string) string {
	if kind == "querystore" { // has a setting, not a catalog entry
		return "the Query Store reader"
	}
	if kind == bbsql.KindQObject {
		return "the procedure and function names of the heaviest statements"
	}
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
	svc := NormalizeServiceState(in.Service)
	kinds := allSQLKinds()
	out := make([]SQLKindState, 0, len(kinds))
	for _, kind := range kinds {
		k := sqlKindState(in, svc, kind)
		if in.Rows != nil {
			n := in.Rows[kind]
			k.Rows = &n
		}
		out = append(out, k)
	}
	return out
}

// kindAnswer is the entry of a kind from a shared answer, with say in place of the answer's own sentence when given.
func kindAnswer(kind string, ans state.Answer, err error, say string) SQLKindState {
	if err != nil {
		// A state that refuses its evidence falls back to stale_or_failed, never to observed.
		ans, _ = state.StaleOrFailed(-1, "error")
		say = ""
	}
	if say == "" {
		say = sqlSay(ans)
	}
	return SQLKindState{Kind: kind, State: string(ans.State), StateReason: ans.Reason, Say: say, Setting: settingOf(ans), Missing: ans.Missing}
}

func sqlKindState(in SQLKindInput, svc, kind string) SQLKindState {
	recorded := slices.Contains(in.Recorded, kind)
	if !recorded && in.Known {
		setting := sqlKindDisabledSetting(kind, in.ChecksExplicit)
		say := fmt.Sprintf("Not recorded: this server's SQL profile (%s) does not include %s. Tick it under Record > SQL Server.",
			in.Profile, sqlKindPlainName(kind))
		if in.ChecksExplicit {
			say = fmt.Sprintf("Not recorded: %s is not in this server's chosen list of SQL checks. Tick it under Record > SQL Server.", sqlKindPlainName(kind))
		}
		if flag, ok := bbsql.FlagKinds[kind]; ok { // neither the profile nor the Record screen turns it on
			say = fmt.Sprintf("Not recorded: %s is off on this server. Turn it on there with: unravis-blackbox config set %s on.", sqlKindPlainName(kind), flag)
		}
		ans, err := state.Disabled(setting)
		return kindAnswer(kind, ans, err, say)
	}
	live := in.WindowEnd.IsZero() || in.Now.IsZero() || in.Now.Sub(in.WindowEnd) <= liveWindowSlack
	// Rows are evidence for their kind, but for a live window a service that is down (a refused login, not installed, stopped) is the
	// answer, as for the sql entry itself (SQLState): rows that may be old do not stand against it.
	if rows := in.Rows[kind]; rows > 0 && (svc == ServiceWorking || svc == ServiceUnknown || !live) {
		// rows > 0 is direct evidence for this kind alone, whatever the overall service word says (SQLState gives
		// fresh rows the same priority over a stale service word). There is no per-kind timestamp to give
		// state.Observed, so the shared state word is reported without forging one.
		return SQLKindState{Kind: kind, State: string(state.StateObserved), Say: state.SayFor(state.StateObserved)}
	}
	if lockedOut(in.Locked, in.Rows[kind], svc) {
		ans, err := state.InsufficientPermissions(sqlSampleFiles)
		return kindAnswer(kind, ans, err, "")
	}
	if svc != ServiceWorking {
		ans, err := sqlStateFromService(SQLStateInput{ServiceState: in.Service, MissingGrant: in.MissingGrant}, svc, -1)
		return kindAnswer(kind, ans, err, "")
	}
	if in.Cut || in.Rows == nil {
		ans, err := state.StaleOrFailed(-1, "partial")
		return kindAnswer(kind, ans, err, "")
	}
	ans, err := state.NoData(kind)
	say := ""
	if !recorded {
		say = fmt.Sprintf("No reading of %s in this window. The server's SQL settings could not be read here, so this check may be switched off there: see Record > SQL Server in Unravis on that server.", sqlKindPlainName(kind))
	}
	return kindAnswer(kind, ans, err, say)
}
