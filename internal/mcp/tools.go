package mcp

import (
	"api-audit-explorer/internal/audit"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
)

type groupArgs struct {
	ResultID string `json:"resultId"`
	Offset   int    `json:"offset"`
	Limit    int    `json:"limit"`
	Search   string `json:"search"`
	State    string `json:"state"`
	Sort     string `json:"sort"`
}

// defaultLimit gives the page size when the caller named none. Zero is only "none" when the key is absent
// (or null) in the raw arguments: an explicit "limit": 0 is passed on unchanged so the range check refuses it.
func defaultLimit(raw json.RawMessage, limit, def int) int {
	var keys map[string]json.RawMessage
	if json.Unmarshal(raw, &keys) != nil {
		return limit
	}
	v, ok := keys["limit"]
	if !ok || string(bytes.TrimSpace(v)) == "null" {
		return def
	}
	return limit
}

const sortImpact = "impact"

// DefaultSort ranks comparison groups by the screen's Extra waiting (audit.Comparison.ImpactMs).
const DefaultSort = sortImpact

// groupStateMatches is the screen's scope of the group table: a comparison state, or slower (the p95 is above the reference's) or
// unavailable (the group cannot be compared).
func groupStateMatches(row audit.Comparison, state string) bool {
	switch state {
	case "":
		return true
	case "slower":
		return row.P95Ratio != nil && *row.P95Ratio > 1
	case "unavailable":
		return row.State != "compared"
	}
	return row.State == state
}

var groupSorts = []string{sortImpact, "p95_delta_ms", "p95_ratio", "current_count"}

func groupPage(rows []audit.Comparison, args groupArgs) (map[string]any, error) {
	if args.Offset < 0 || args.Limit < 1 || args.Limit > 100 || len(args.Search) > 200 {
		return nil, errors.New("offset must be non-negative, limit 1–100, search at most 200 bytes")
	}
	switch args.State {
	case "", "compared", "missing_current", "missing_reference", "insufficient_data", "undefined_baseline", "slower", "unavailable":
	default:
		return nil, errors.New("unknown comparison state")
	}
	if args.Sort == "" {
		args.Sort = DefaultSort
	}
	if !slices.Contains(groupSorts, args.Sort) {
		return nil, errors.New("sort must be impact, p95_delta_ms, p95_ratio or current_count")
	}
	filtered := make([]audit.Comparison, 0, len(rows))
	for _, row := range rows {
		if !groupStateMatches(row, args.State) {
			continue
		}
		if !strings.Contains(strings.ToLower(row.Controller+"."+row.Action+" "+row.SourceID+" "+row.Kind+" "+row.Outcome), strings.ToLower(args.Search)) {
			continue
		}
		filtered = append(filtered, row)
	}
	value := func(row audit.Comparison) *float64 {
		if args.Sort == sortImpact {
			return row.ImpactMs
		}
		if args.Sort == "p95_ratio" {
			return row.P95Ratio
		}
		if args.Sort == "current_count" {
			v := float64(row.Current.Count)
			return &v
		}
		return row.P95DeltaMs
	}
	sort.SliceStable(filtered, func(i, j int) bool {
		left, right := filtered[i], filtered[j]
		a, b := value(left), value(right)
		if a == nil {
			return args.Sort == sortImpact && b == nil && left.Key < right.Key
		}
		if b == nil {
			return true
		}
		if args.Sort == sortImpact && *a == *b {
			if left.Current.Count != right.Current.Count {
				return left.Current.Count > right.Current.Count
			}
			return left.Key < right.Key
		}
		return *a > *b
	})
	start := min(args.Offset, len(filtered))
	end := min(start+args.Limit, len(filtered))
	var next any
	if end < len(filtered) {
		next = end
	}
	return map[string]any{"groups": filtered[start:end], "matchedGroups": len(filtered), "totalGroups": len(rows), "offset": start, "nextOffset": next, "sort": args.Sort}, nil
}
func (b *Bridge) cached(id string) (*audit.Analysis, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if id == "" || b.result == nil || id != b.resultID || b.now().Sub(b.created) > resultTTL {
		return nil, coded(CodeResultExpired, "result expired or was replaced; run audit_compare again. Results last ten minutes and only the latest successful comparison is retained")
	}
	b.used = b.now()
	return b.result, nil
}
func findGroup(result *audit.Analysis, key string) (audit.Comparison, error) {
	for _, row := range result.APIs {
		if row.Key == key {
			return row, nil
		}
	}
	return audit.Comparison{}, coded(CodeNotFound, "API group is not in this result; use audit_get_groups to select its apiKey")
}
func (b *Bridge) call(ctx context.Context, name string, raw json.RawMessage) (any, error) {
	if out, done, err := b.withLocalTimes(ctx, name, raw); done {
		return out, err
	}
	switch name {
	case "audit_get_activity":
		return b.activity(ctx, raw)
	case "audit_get_patterns":
		return b.patterns(ctx, raw)
	case "audit_get_daily":
		return b.daily(ctx, raw)
	case "audit_get_hourgrid":
		return b.hourgrid(ctx, raw)
	case "audit_get_endpoint_daily":
		return b.endpointDaily(ctx, raw)
	case "audit_get_operations":
		return b.operations(ctx, raw)
	case "audit_get_stall_minutes":
		return b.stallMinutes(ctx, raw)
	case "audit_get_guide":
		if err := strictArgs(raw, &struct{}{}); err != nil {
			return nil, err
		}
		return map[string]any{"guide": guideAnswer()}, nil
	case "audit_list_sources":
		if err := strictArgs(raw, &struct{}{}); err != nil {
			return nil, err
		}
		sources, err := b.sourceList(ctx)
		if err != nil {
			return nil, err
		}
		return map[string]any{"sources": sources, "note": "Only currently connected sources are available. Use the dashboard to connect sources; this tool cannot change connections."}, nil
	case "audit_compare":
		var args struct {
			Query audit.Query `json:"query"`
			Limit int         `json:"limit"`
			Sort  string      `json:"sort"`
			Last  string      `json:"last"`
			Zone  string      `json:"zone"`
		}
		if err := strictArgs(raw, &args); err != nil {
			return nil, err
		}
		if err := b.planSources(ctx, args.Query.SourceIDs, "comparison"); err != nil {
			return nil, err
		}
		window, werr := ResolveWindow(&args.Query, args.Last, args.Zone, b.now())
		if werr != nil {
			return nil, werr
		}
		if len(args.Query.SourceIDs) > 0 { // none named: validation says so, and request() still refuses it on a scoped bridge
			if err := b.checkScope(args.Query); err != nil { // before validation: every id outside the grant, a blank one included, is refused alike
				return nil, err
			}
		}
		if err := audit.ValidateQuery(args.Query); err != nil {
			return nil, err
		}
		if err := b.checkIdentifierFilters(args.Query); err != nil {
			return nil, err
		}
		pageArgs := groupArgs{Limit: defaultLimit(raw, args.Limit, 20), Sort: args.Sort}
		if _, err := groupPage(nil, pageArgs); err != nil {
			return nil, err
		}
		b.mu.Lock()
		if b.comparing {
			b.mu.Unlock()
			return nil, coded(CodeBusy, "a comparison is already running in this MCP session; wait or cancel it before starting another")
		}
		b.comparing = true
		b.mu.Unlock()
		defer func() { b.mu.Lock(); b.comparing = false; b.mu.Unlock() }()
		var result audit.Analysis
		if err := b.request(ctx, "/api/analyze", args.Query, &result); err != nil {
			return nil, err
		}
		var random [16]byte
		if _, err := rand.Read(random[:]); err != nil {
			return nil, coded(CodeInternal, "could not create result handle")
		}
		id := hex.EncodeToString(random[:])
		size := 0
		if b.resultCap > 0 {
			// A host's bridge keeps a result only up to its cap (the backend bounds what all hosts hold together).
			raw, merr := json.Marshal(&result)
			if merr != nil || len(raw) > b.resultCap {
				return nil, coded(CodeBudgetExceeded, "the comparison is too large to keep for paging; narrow the sources, filters or window and run it again")
			}
			size = len(raw)
		}
		b.mu.Lock()
		b.result = &result
		b.resultID = id
		b.created = b.now()
		b.used, b.resultSize = b.created, size
		b.mu.Unlock()
		page, _ := groupPage(result.APIs, pageArgs)
		comparable, limited := 0, 0
		for _, row := range result.APIs {
			if row.State == "compared" {
				comparable++
			} else {
				limited++
			}
		}
		b.pageGroups(&result, page)
		page["resultId"] = id
		if window != nil {
			page["window"] = window
		}
		page["query"] = result.Query
		page["sources"] = result.Sources
		page["quality"] = result.Quality
		page["comparableGroups"] = comparable
		page["groupsWithoutReliableRatio"] = limited
		page["recordedEvents"] = b.recorded(&result, args.Query)
		page["approximate"] = result.Approximate
		b.withProvenance(page, result.Provenance)
		b.answerFieldsOf(&result).addTo(page)
		page["expiresInSeconds"] = int(resultTTL.Seconds())
		page["interpretation"] = fmt.Sprintf("Statistics are approximate; groups with fewer than %d usable timings in either period have no reliable slowdown ratio. Source failures mean incomplete coverage. Counts/rates reflect these filters, not all server traffic. Read audit_get_guide before drawing conclusions.", audit.MinSampleCount)
		return page, nil
	case "audit_get_groups":
		var args groupArgs
		if err := strictArgs(raw, &args); err != nil {
			return nil, err
		}
		args.Limit = defaultLimit(raw, args.Limit, 20)
		result, err := b.cached(args.ResultID)
		if err != nil {
			return nil, err
		}
		page, err := groupPage(result.APIs, args)
		if err != nil {
			return nil, err
		}
		page["resultId"] = args.ResultID
		b.pageGroups(result, page)
		return page, nil
	case "audit_get_timeline":
		var args struct {
			ResultID string `json:"resultId"`
			APIKey   string `json:"apiKey"`
		}
		if err := strictArgs(raw, &args); err != nil {
			return nil, err
		}
		result, err := b.cached(args.ResultID)
		if err != nil {
			return nil, err
		}
		row, err := findGroup(result, args.APIKey)
		if err != nil {
			return nil, err
		}
		if b.hiddenGroup(result, row) {
			return nil, b.groupHidden()
		}
		points := []audit.Point{}
		var load *float64
		for _, series := range result.Timeline {
			if series.Key == args.APIKey {
				points, load = series.Points, series.LoadCorrelation
				break
			}
		}
		shownPoints, ok := b.points(row, result.Query, points)
		if !ok {
			return nil, b.groupHidden()
		}
		if kept, isList := shownPoints.([]audit.Point); isList && len(kept) < len(points) {
			load = nil // slots were left out to protect small groups: a correlation over all of them would say more than the slots shown
		}
		return map[string]any{"resultId": args.ResultID, "query": result.Query, "group": row, "points": shownPoints, "loadCorrelation": load, "loadReading": audit.LoadReading(load), "note": "Each point summarizes a time slot, not an individual request. Absent slots are missing observations, not zero duration. Reference statistics cover the whole fixed earlier period. Slot P95 values with few samples are unstable; inspect counts and narrow the interval before claiming precise incident boundaries. loadCorrelation is the Spearman rank correlation (rho, -1 to 1) between the load other API groups put on the system in each slot (their summed request time, as concurrent requests) and this group's P95 in that slot; it is null below eight paired slots or when either side never varies (or, for a host that suppresses small counts, when slots were left out). loadReading says it in words, as the screen's load badge does: slows_under_load (rho at or above 0.6), faster_under_load (at or below -0.6), no_clear_link (weaker) or not_enough_data (null). A correlation, not proof of cause."}, nil
	case "audit_compare_timelines":
		var args struct {
			ResultID string   `json:"resultId"`
			APIKeys  []string `json:"apiKeys"`
		}
		if err := strictArgs(raw, &args); err != nil {
			return nil, err
		}
		result, err := b.cached(args.ResultID)
		if err != nil {
			return nil, err
		}
		return b.compareTimelines(result, args.ResultID, args.APIKeys)
	case "audit_get_requests":
		return b.requests(ctx, raw)
	case "audit_get_slowest":
		return b.slowest(ctx, raw)
	case "audit_get_breakdown":
		return b.breakdown(ctx, raw)
	case "blackbox_get_status":
		return b.blackboxStatus(ctx, raw)
	case "blackbox_get_series":
		return b.blackboxSeries(ctx, raw)
	case "blackbox_get_events":
		return b.blackboxEvents(ctx, raw)
	case "blackbox_get_facts":
		return b.blackboxFacts(ctx, raw)
	case "blackbox_get_happened":
		return b.blackboxHappened(ctx, raw)
	case "blackbox_get_iis_routes":
		return b.blackboxIISRoutes(ctx, raw)
	case "blackbox_get_suspects":
		return b.blackboxSuspects(ctx, raw)
	case "blackbox_get_history":
		return b.blackboxHistory(ctx, raw)
	case "blackbox_get_host_reading":
		return b.blackboxHostReading(ctx, raw)
	case "blackbox_get_diagnostics":
		return b.blackboxDiagnostics(ctx, raw)
	case "blackbox_get_coverage":
		return b.blackboxCoverage(ctx, raw)
	case "blackbox_list_items":
		return b.blackboxListItems(ctx, raw)
	case "blackbox_get_record":
		return b.blackboxGetRecord(ctx, raw)
	case "blackbox_set_record":
		return b.blackboxSetRecord(ctx, raw)
	case "blackbox_get_disks":
		return b.blackboxGetDisks(ctx, raw)
	case "blackbox_plan_disks":
		return b.blackboxPlanDisks(ctx, raw)
	case "blackbox_check_connection":
		return b.blackboxCheckConnection(ctx, raw)
	case "connections_list":
		return b.connectionsList(ctx, raw)
	case "connections_forget":
		return b.connectionsForget(ctx, raw)
	case "connections_grant_script":
		return b.connectionsGrantScript(ctx, raw)
	case "connections_check_access":
		return b.connectionsCheckAccess(ctx, raw)
	case "blackbox_get_fix_script":
		return b.blackboxGetFixScript(ctx, raw)
	case "blackbox_doctor":
		return b.blackboxDoctor(ctx, raw)
	case probeToolName:
		return b.blackboxProbe(ctx, raw)
	case "blackbox_get_captures":
		return b.blackboxGetCaptures(ctx, raw)
	case "servers_list":
		return b.serversList(ctx, raw)
	case "servers_browse":
		return b.serversBrowse(ctx, raw)
	case "servers_plan":
		return b.serversPlan(ctx, raw)
	case "servers_check":
		return b.serversCheck(ctx, raw)
	case "servers_config_history":
		return b.serversConfigHistory(ctx, raw)
	case "audit_get_source_coverage":
		return b.sourceCoverage(ctx, raw)
	case "cases_list":
		return b.casesList(ctx, raw)
	case "cases_show":
		return b.casesShow(ctx, raw)
	case "cases_lanes":
		return b.casesLanes(ctx, raw)
	case "update_status":
		return b.updateStatus(ctx, raw)
	case "audit_get_mongo_versions":
		return b.mongoVersions(ctx, raw)
	case "audit_get_call_trace":
		return b.auditGetCallTrace(ctx, raw)
	case "cases_timeline":
		return b.casesTimeline(ctx, raw)
	case "cases_plan":
		return b.casesPlan(ctx, raw)
	case "cases_resource":
		return b.casesResource(ctx, raw)
	case "glossary_get":
		return b.glossaryGet(raw)
	case "hosts_list":
		return b.hostsList(ctx, raw)
	case "discover_scan":
		return b.discoverScan(ctx, raw)
	case "ledger_draft":
		return b.ledgerDraft(ctx, raw)
	case "ledger_list":
		return b.ledgerList(ctx, raw)
	case "cases_health":
		return b.casesHealth(ctx, raw)
	case "ops_blackbox":
		return b.opsBlackbox(ctx, raw)
	case "ops_coverage":
		return b.opsCoverage(ctx, raw)
	case "ops_case":
		return b.opsCase(ctx, raw)
	case "ops_audit":
		return b.opsAudit(ctx, raw)
	case "ops_live":
		return b.opsLive(ctx, raw)
	case "logs_list":
		return b.logsList(ctx, raw)
	case "logs_tail":
		return b.logsTail(ctx, raw)
	case "logs_search":
		return b.logsSearch(ctx, raw)
	case "diag_status":
		return b.diagStatus(ctx, raw)
	case "diag_bundle":
		return b.diagBundle(ctx, raw)
	default:
		return nil, coded(CodeInternal, "unknown tool; only the advertised read-only audit tools are available")
	}
}
