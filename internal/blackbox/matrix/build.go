package matrix

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/blackbox"
)

// generatedByCommand is the exact command that regenerates docs/blackbox/collection-matrix.json.
const generatedByCommand = "go test ./internal/blackbox/matrix -run TestMatrixFile -update"

// doorOrder is the fixed order gaps lists doors in, and the order door checks are reported in prose.
var doorOrder = []string{"chart", "mcp", "codemode", "cli", "opsReader", "coverage", "salt"}

// Build computes the collection matrix from the registries src names, or the real ones for any field left nil.
func Build(src Sources) (Matrix, error) {
	src = src.withDefaults()

	saltList, err := src.SaltList()
	if err != nil {
		return Matrix{}, fmt.Errorf("salt group list: %w", err)
	}
	legacyDoc, _ := src.LegacyDoc() // best effort: a missing or unreadable doc just means no legacy ids

	doors := doorLists{
		chart: toSet(src.ChartList()),
		mcp:   toSet(src.MCPList()),
		ops:   toSet(src.OpsList()),
		salt:  toSet(saltList),
	}

	catalogue := src.Catalogue()

	var rows []Row
	for _, g := range src.Groups() {
		rows = append(rows, buildGroupRow(g, catalogue, src.DefaultOn, doors, src.CoverageHasGroup, legacyDoc))
	}
	registered := map[string]bool{}
	for _, g := range src.Groups() {
		registered[g.Name] = true
	}
	for _, c := range catalogue {
		if c.Group != "" && registered[c.Group] {
			continue // covered by its group's row; a catalogue entry that names a group nobody registered gets a row of its own
		}
		rows = append(rows, buildCatalogueRow(c, src.DefaultOn, doors, src.CoverageHasGroup, legacyDoc))
	}
	for name := range src.SQLServed() {
		rows = append(rows, buildSQLKindRow(name, true, "", doors, src.CoverageHasGroup, legacyDoc))
	}
	for name, reason := range src.SQLWithheld() {
		rows = append(rows, buildSQLKindRow(name, false, reason, doors, src.CoverageHasGroup, legacyDoc))
	}
	for _, sel := range src.SQLSelectors() {
		rows = append(rows, buildSQLSelectorRow(sel, doors, src.CoverageHasGroup))
	}
	for _, p := range src.Planned() {
		rows = append(rows, buildPlannedRow(p))
	}

	for i := range rows {
		rows[i].Collection = rows[i].ID
		if rows[i].Kind == "group" || rows[i].Kind == "sqlselector" {
			rows[i].Group = strings.TrimPrefix(strings.TrimPrefix(rows[i].ID, "group:"), "sqlselector:")
		}
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].ID < rows[j].ID })

	return Matrix{GeneratedBy: generatedByCommand, Rows: rows}, nil
}

// doorLists are the four door membership lists that come from Go code or a parsed file; coverage is checked
// through CoverageHasGroup instead, since it answers a different question (mapped vs. defaulted) than membership.
type doorLists struct {
	chart, mcp, ops, salt map[string]bool
}

func toSet(names []string) map[string]bool {
	out := make(map[string]bool, len(names))
	for _, n := range names {
		out[n] = true
	}
	return out
}

func orEmptyStrings(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func stateWordsPlaceholder() StateWords {
	return StateWords{Words: []string{}, Reason: "state vocabulary not wired yet"}
}

// doorState answers the plain yes/no doors (chart, mcp, cli/opsReader, salt): yes only if list names this
// collection, nothing more.
func doorState(name string, list map[string]bool) DoorState {
	if list[name] {
		return DoorState{State: "yes"}
	}
	return DoorState{State: "no"}
}

// codeModeState mirrors the MCP door: Code Mode's generated tool bindings reuse the MCP series tool schema
// directly (internal/codemode/bindings), so it has no list of its own to check.
func codeModeState(mcpState DoorState) DoorState {
	if mcpState.State == "yes" {
		return DoorState{State: "yes", Reason: "via mcp: code mode's generated bindings reuse blackbox_get_series's tool schema"}
	}
	return DoorState{State: "no", Reason: "via mcp: code mode has no series list of its own; blackbox_get_series's schema (the mcp door) does not name it either"}
}

// coverageState answers the coverage door. It only makes sense for a group (the coverage type map keys on group
// names); for anything else the question does not apply, since coverage reports by whole group ("sqlDmv",
// "sqlHost"), never by one SQL kind or selector inside it.
func coverageState(kind, name string, hasGroup func(string) bool) DoorState {
	if kind != "group" {
		return DoorState{State: "not_applicable", Reason: "coverage reports by host sample group, not by this kind of collection"}
	}
	if hasGroup(name) {
		return DoorState{State: "yes"}
	}
	return DoorState{State: "no", Reason: "defaults to host_metrics"}
}

// computeDoors fills every door for a non-withheld collection named name of the given kind.
func computeDoors(kind, name string, doors doorLists, hasGroup func(string) bool) Doors {
	chart := doorState(name, doors.chart)
	mcpState := doorState(name, doors.mcp)
	ops := doorState(name, doors.ops)
	return Doors{
		Chart:     chart,
		MCP:       mcpState,
		CodeMode:  codeModeState(mcpState),
		CLI:       ops,
		OpsReader: ops,
		Coverage:  coverageState(kind, name, hasGroup),
		Salt:      doorState(name, doors.salt),
	}
}

// withheldDoors answers every door the same way: a SQL kind the reader refuses to ever serve is withheld
// everywhere, not just missing from one door's list.
func withheldDoors(reason string) Doors {
	d := DoorState{State: "withheld", Reason: reason}
	return Doors{Chart: d, MCP: d, CodeMode: d, CLI: d, OpsReader: d, Coverage: d, Salt: d}
}

// gapsOf lists, in doorOrder, every door whose state is exactly "no" (never withheld or not_applicable: those are
// not a gap, they are a different fact). Only called for a recorder group or a served SQL kind — the two kinds of
// row that are actually recorded, so a "no" here is a real recorded_not_exposed gap.
func gapsOf(d Doors) []string {
	states := map[string]DoorState{
		"chart": d.Chart, "mcp": d.MCP, "codemode": d.CodeMode, "cli": d.CLI,
		"opsReader": d.OpsReader, "coverage": d.Coverage, "salt": d.Salt,
	}
	var out []string
	for _, name := range doorOrder {
		if states[name].State == "no" {
			out = append(out, name)
		}
	}
	return out
}

// hasBacktickID reports whether doc contains id wrapped in backticks, the form the old status doc uses for a
// catalogue id ("`redis.info`").
func hasBacktickID(doc, id string) bool {
	return doc != "" && strings.Contains(doc, "`"+id+"`")
}

// hasBBParen reports whether doc contains "(bb:<name>)", the form the old status doc uses for a SQL kind
// ("(bb:requests)").
func hasBBParen(doc, name string) bool {
	return doc != "" && strings.Contains(doc, "(bb:"+name+")")
}

func lookupCollectorOfGroup(catalogue []blackbox.CollectorInfo, group string) (blackbox.CollectorInfo, bool) {
	for _, c := range catalogue {
		if c.Group == group {
			return c, true
		}
	}
	return blackbox.CollectorInfo{}, false
}

// groupDoorOverrides are the cells a door list cannot show because the door reads the group through another route than the list.
// They are asserted by hand, each with the code that does the reading, so a reader can check them; everything else is computed.
var groupDoorOverrides = map[string]map[string]DoorState{
	"sqlLog": {"chart": {State: "yes", Reason: "hand-asserted: the series route adds the SQL log lines itself (addSQLLogSeries in internal/server/blackbox_series.go)"}},
}

// factsScreenDoors are the chart doors of the groups the facts read serves, in the order of blackbox.FactsReadGroups (the server
// facts, then the watched paths): the Server details screen shows both from one route answer. They are keyed by that list, not by
// name, so the group names stay in one place.
var factsScreenDoors = []DoorState{
	{State: "yes", Reason: "hand-asserted: shown by the Server details screen (web/src/components/ServerDetails.svelte, BL-1325), which reads POST /api/blackbox/{id}/facts (bbFacts in internal/server/blackbox_facts.go), not the series group list"},
	{State: "yes", Reason: "hand-asserted: listed by the Server details screen under \"Logs and settings files\" (web/src/components/ServerDetails.svelte, BL-1178), which reads POST /api/blackbox/{id}/facts (bbFactsAnswer.Paths in internal/server/blackbox_facts.go), not the series group list"},
}

// The groups the facts read serves are listed once, beside that read (blackbox.FactsReadGroups).
func init() {
	for i, g := range blackbox.FactsReadGroups() {
		if groupDoorOverrides[g] == nil {
			groupDoorOverrides[g] = map[string]DoorState{}
		}
		groupDoorOverrides[g]["mcp"] = DoorState{State: "yes", Reason: "hand-asserted: read through the blackbox_get_facts tool (internal/mcp/blackbox.go), not the series tool"}
		if i < len(factsScreenDoors) {
			groupDoorOverrides[g]["chart"] = factsScreenDoors[i]
		}
	}
}

func buildGroupRow(g GroupInfo, catalogue []blackbox.CollectorInfo, defaultOn func(string) bool, doors doorLists, hasGroup func(string) bool, legacyDoc string) Row {
	d := computeDoors("group", g.Name, doors, hasGroup)
	if o, ok := groupDoorOverrides[g.Name]; ok {
		if c, ok := o["chart"]; ok {
			d.Chart = c
		}
		if m, ok := o["mcp"]; ok {
			d.MCP = m
			d.CodeMode = codeModeState(m)
		}
	}
	row := Row{
		ID:          "group:" + g.Name,
		Kind:        "group",
		Implemented: true,
		Registry:    "blackbox.RegisterGroup",
		Persisted:   strPtr("host-sample"),
		LegacyIds:   []string{},
		Doors:       d,
		StateWords:  stateWordsPlaceholder(),
		Gaps:        orEmptyStrings(gapsOf(d)),
	}
	if info, ok := lookupCollectorOfGroup(catalogue, g.Name); ok {
		row.Title = info.Title
		id := info.ID
		row.EnabledBy = &id
		on := defaultOn(info.ID)
		row.DefaultOn = &on
		if hasBacktickID(legacyDoc, info.ID) {
			row.LegacyIds = []string{info.ID}
		}
	}
	return row
}

// catalogueCarriedBy names the recorder group whose sample block holds a catalogue entry's figures, for an entry
// with no group of its own: mongo.slow is MongoOpsGroup.SlowCount and SlowMaxMs (internal/blackbox/mongo_settings.go), and
// host.tcpports is TCPGroup.DynamicPorts (internal/blackbox/dynports.go).
var catalogueCarriedBy = map[string]string{"mongo.slow": "mongoOps", "host.tcpports": "tcp"}

// catalogueOwnDoors answers the doors of a catalogue entry whose figures sit in another group's block but are not read by every door that
// reads that group. Hand-asserted, each with the code that does the reading.
var catalogueOwnDoors = map[string]Doors{blackbox.IISRoutesCollector: {
	Chart:     DoorState{State: "no", Reason: "no approved prototype yet (BL-800)"},
	MCP:       DoorState{State: "yes", Reason: "hand-asserted: the blackbox_get_iis_routes tool (internal/mcp/blackbox_iisroutes.go)"},
	CodeMode:  DoorState{State: "yes", Reason: "via mcp: unravis.blackbox_get_iis_routes, generated from the tool"},
	CLI:       DoorState{State: "yes", Reason: "hand-asserted: unravis blackbox iis-routes (internal/clicore/cmdtree/blackbox_iisroutes.go)"},
	OpsReader: DoorState{State: "yes", Reason: "hand-asserted: unravis ops blackbox --iis-routes (internal/clicore/cmdtree/ops_blackbox_iisroutes.go)"},
	Coverage:  DoorState{State: "not_applicable", Reason: "coverage reports the IIS request log as a whole; the routes answer itself says recorded or not"},
	Salt:      DoorState{State: "yes", Reason: "hand-asserted: unravis.blackbox iis_routes=True, which runs the ops reader (tools/salt/_modules/unravis.py)"},
}}

// buildCatalogueRow is for a catalogue entry that names no recorder group of its own (today: mongo.slow, merged
// into the mongoOps group's output), so it gets its own row instead of a group's.
func buildCatalogueRow(c blackbox.CollectorInfo, defaultOn func(string) bool, doors doorLists, hasGroup func(string) bool, legacyDoc string) Row {
	d := computeDoors("catalogue", c.ID, doors, hasGroup)
	// Its figures are fields of another group's sample block, so every door that reads that group reads them.
	if g, ok := catalogueCarriedBy[c.ID]; ok {
		d = computeDoors("group", g, doors, hasGroup)
	}
	if own, ok := catalogueOwnDoors[c.ID]; ok {
		d = own
	}
	on := defaultOn(c.ID)
	id := c.ID
	legacyIds := []string{}
	if hasBacktickID(legacyDoc, c.ID) {
		legacyIds = []string{c.ID}
	}
	return Row{
		ID:          "catalogue:" + c.ID,
		Kind:        "catalogue",
		Title:       c.Title,
		Implemented: true,
		Registry:    "blackbox.Catalogue",
		EnabledBy:   &id,
		DefaultOn:   &on,
		Persisted:   strPtr("host-sample"),
		LegacyIds:   legacyIds,
		Doors:       d,
		StateWords:  stateWordsPlaceholder(),
		Gaps:        []string{}, // a catalogue-only entry is not itself "recorded"; its group row carries the gap
	}
}

func buildSQLKindRow(name string, served bool, withheldReason string, doors doorLists, hasGroup func(string) bool, legacyDoc string) Row {
	var d Doors
	var registry, persisted string
	var gaps []string
	if served {
		d = computeSQLKindDoors(name, doors, hasGroup)
		registry, persisted = "bbsql.SampleKinds", "sql-sample"
		gaps = orEmptyStrings(gapsOf(d))
	} else {
		d = withheldDoors(withheldReason)
		registry = "bbsql.NotServedKinds"
		// The one kind withheld today (qtext) is scrubbed statement text kept in its own file, not the numeric
		// sql-sample files.
		persisted = "other"
		gaps = []string{}
	}
	legacyIds := []string{}
	if hasBBParen(legacyDoc, name) {
		legacyIds = []string{"bb:" + name}
	}
	return Row{
		ID:          "sqlkind:" + name,
		Kind:        "sqlkind",
		Implemented: true,
		Registry:    registry,
		Persisted:   strPtr(persisted),
		LegacyIds:   legacyIds,
		Doors:       d,
		StateWords:  stateWordsPlaceholder(),
		Gaps:        gaps,
	}
}

func buildSQLSelectorRow(name string, doors doorLists, hasGroup func(string) bool) Row {
	registry := "blackbox.SQLExtraSelectors"
	if name == "sqlDmv.health" || name == "sqlDmv.qhash" {
		registry = "fixed selector (sqlDmv.health, sqlDmv.qhash)"
	}
	d := computeDoors("sqlselector", name, doors, hasGroup)
	// The series route takes the extras by their sub-selector (sqlGroups, checked with blackbox.IsSQLExtraSelector), not through the
	// group list the chart door lists; sqlDmv.health and sqlDmv.qhash are always part of the SQL lines of an answer, so no list names them.
	if blackbox.IsSQLExtraSelector(name) {
		d.Chart = DoorState{State: "yes", Reason: "via sqlGroups: the series route accepts this sub-selector (blackbox.IsSQLExtraSelector)"}
	} else {
		d.Chart = DoorState{State: "not_applicable", Reason: "always part of the series answer's SQL lines, not asked for by name; a journey test must prove it"}
	}
	return Row{
		ID:          "sqlselector:" + name,
		Kind:        "sqlselector",
		Implemented: true,
		Registry:    registry,
		Persisted:   strPtr("sql-sample"),
		LegacyIds:   []string{},
		Doors:       d,
		StateWords:  stateWordsPlaceholder(),
		Gaps:        []string{}, // a selector is not itself "recorded"; its underlying sqlkinds carry the gap
	}
}

// buildPlannedRow is a collection nothing records yet: not implemented, no door can read it, no gap is claimed (nothing is recorded to
// be missed). It exists so the matrix lists every collection the status table plans.
func buildPlannedRow(p PlannedInfo) Row {
	na := DoorState{State: "not_applicable", Reason: "not built: nothing records this yet, so no door has anything to read"}
	return Row{
		ID:          "planned:" + strconv.Itoa(p.Row),
		Kind:        "planned",
		Title:       p.Title,
		Implemented: false,
		Registry:    "docs/blackbox/COLLECTIONS-STATUS.md row " + strconv.Itoa(p.Row) + " (not built)",
		LegacyIds:   []string{},
		Doors:       Doors{Chart: na, MCP: na, CodeMode: na, CLI: na, OpsReader: na, Coverage: na, Salt: na},
		StateWords:  stateWordsPlaceholder(),
		Gaps:        []string{},
	}
}

func strPtr(s string) *string { return &s }

// sqlKindGroups names the SQL groups a reader asks for to get this sample kind back, the same split the reader's row
// builder (clioffline.SQLRowBuilder.Add) makes: health and deadlocks are sqlDmv.health, qhash is sqlDmv.qhash, the kinds
// of the SQL extras come back through the sub-selectors that ask for them, and every other kind is a plain sqlDmv row.
func sqlKindGroups(kind string) []string {
	switch kind {
	case "health", "deadlocks":
		return []string{"sqlDmv.health"}
	case "qhash", "qobject": // qobject is the objects of the top statements, which come with this group
		return []string{"sqlDmv.qhash"}
	}
	var out []string
	for _, sel := range blackbox.SQLExtraSelectors() {
		for _, k := range blackbox.SQLExtraKindsOf(sel) {
			if k == kind {
				out = append(out, sel)
				break
			}
		}
	}
	switch kind {
	case "mem", "memclerks", "grants", "workers", "conns", "trans", "pendingio", "latches", "rg", "agdetail", "perfctr", "facts", "factsdb", "factscfg",
		"cpusplit", "backups", "checkdb", "suspect", "jobfails", "jobsrunning", "traceflags", "querystore",
		"logreuse", "connerrors", "exceptions", "vlf", "memnodes", "versionstore", "replica", "spinlocks", "plancache", "mirroring",
		"quorum", "clusternodes", "pvs", "membrokers", "clockhands":
		return out // extras only: the base sqlDmv group does not carry them
	}
	return append([]string{"sqlDmv"}, out...)
}

// computeSQLKindDoors answers the doors for a served SQL sample kind. A kind is no door's literal name: it is reachable when
// the door lists a group that carries it (sqlKindGroups), so the question is asked of those groups, not of the kind's name.
func computeSQLKindDoors(kind string, doors doorLists, hasGroup func(string) bool) Doors {
	via := func(list map[string]bool) DoorState {
		groups := sqlKindGroups(kind)
		for _, g := range groups {
			if list[g] {
				return DoorState{State: "yes", Reason: "via group " + g}
			}
		}
		return DoorState{State: "no", Reason: "no group that carries this kind is listed (" + strings.Join(groups, ", ") + ")"}
	}
	mcpState, ops := via(doors.mcp), via(doors.ops)
	// The kinds of the SQL Server cards (BL-1330) reach the charts screen whatever counters are picked.
	chart := DoorState{State: "not_applicable", Reason: "the series route draws SQL lines from its own SQL read (internal/server/blackbox_sqlseries.go), not from the group list, so the list cannot say; a journey test must prove it"}
	if slices.Contains(blackbox.SQLCardKinds(), kind) {
		chart = DoorState{State: "yes", Reason: "via the SQL Server cards of the charts screen (blackbox.SQLCardKinds, sqlChecks on the series route)"}
	}
	opsReader, salt := ops, via(doors.salt)
	if kind == bbsql.KindQObject { // the group is listed there, but its rows are figures: the names come only with the series answer's topStatements (BL-1175)
		opsReader = DoorState{State: "not_applicable", Reason: "the rows of this door are numbers and carry no object name; unravis blackbox series does"}
		salt = opsReader
		chart = DoorState{State: "not_applicable", Reason: "names, not figures; the Top statements column waits for the Blackbox screen fidelity gate"}
	}
	return Doors{
		Chart:     chart,
		MCP:       mcpState,
		CodeMode:  codeModeState(mcpState),
		CLI:       ops,
		OpsReader: opsReader,
		Coverage:  coverageState("sqlkind", kind, hasGroup),
		Salt:      salt,
	}
}
