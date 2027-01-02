package clicap

import (
	"strings"
	"testing"
)

func TestEveryRowHasAllFiveColumns(t *testing.T) {
	if len(Rows()) < 20 {
		t.Fatalf("only %d rows", len(Rows()))
	}
	seen := map[string]bool{}
	for _, r := range Rows() {
		if !r.Complete() {
			t.Errorf("%q: a column is empty or unknown: %+v", r.Op, r)
		}
		if seen[r.Op] {
			t.Errorf("%q is listed twice", r.Op)
		}
		seen[r.Op] = true
	}
	if len(Surfaces()) != 5 {
		t.Errorf("surfaces: %v", Surfaces())
	}
}

func TestUnlistedOpDenied(t *testing.T) {
	for _, op := range []string{"", "nosuch", "cases.delete", "audit.compare ", "AUDIT.COMPARE", "audit.*", "code", "app"} {
		for _, s := range Surfaces() {
			if Check(op, s) != Deny || permits(op, s) {
				t.Errorf("%q on %s must be denied", op, s)
			}
		}
	}
	if Check("audit.compare", Surface("root")) != Deny || Check("audit.compare", "") != Deny {
		t.Error("an unknown surface must be denied")
	}
}

// code.run, code.types (BL-371), code.replay and code.verify (BL-370) are for the person at the command line and nobody else: not the app window (it has its own routes),
// not an automation profile, not an MCP host, not a script in the sandbox. No grant opens them either.
func TestCodeIsHumanCLIOnly(t *testing.T) {
	for _, op := range []string{"code.run", "code.types", "code.replay", "code.verify"} {
		if ok, grant := Gate(op, CLIHuman); !ok || grant {
			t.Errorf("%s for a person: %v %v", op, ok, grant)
		}
		for _, s := range []Surface{GUI, CLIAuto, MCP, Sandbox} {
			if Check(op, s) != Deny {
				t.Errorf("%s on %s: %s", op, s, Check(op, s))
			}
			if ok, _ := Gate(op, s); ok {
				t.Errorf("%s: Gate lets %s through", op, s)
			}
		}
	}
}

func TestCasesAndAdminAreHumanOnly(t *testing.T) {
	for _, op := range []string{"cases.list", "cases.show", "doctor", "app.start", "app.stop", "grant.list", "grant.approve", "grant.revoke"} {
		if !permits(op, CLIHuman) {
			t.Errorf("%s should be allowed for a person", op)
		}
		for _, s := range []Surface{CLIAuto, MCP, Sandbox} {
			if permits(op, s) {
				t.Errorf("%s must be denied for %s", op, s)
			}
		}
	}
}

func TestAutomationMayOnlyRunAuditToolsSourcesAndStatus(t *testing.T) {
	want := map[string]Access{"sources.list": Scoped, "app.status": Allow}
	for _, r := range Rows() {
		// audit.patterns (GAP-03) has no tool column: it is the person's own command line only, like sources.show. The same holds for audit.daily, audit.hourgrid, audit.endpointdaily, audit.operations and audit.stallminutes (GAP-19, GAP-20, GAP-21).
		if strings.HasPrefix(r.Op, "audit.") && r.Tool != "" {
			want[r.Op] = Scoped
		}
	}
	auditOps := 0
	for op := range want {
		if strings.HasPrefix(op, "audit.") {
			auditOps++
		}
	}
	if auditOps != 9 {
		t.Errorf("%d audit.* operations, want 9 (with sources.list that is the ten tools)", auditOps)
	}
	for _, r := range Rows() {
		got := Check(r.Op, CLIAuto)
		if w, ok := want[r.Op]; ok {
			if got != w {
				t.Errorf("%s for cli_auto: %s, want %s", r.Op, got, w)
			}
		} else if permits(r.Op, CLIAuto) {
			t.Errorf("%s must not be permitted for cli_auto", r.Op)
		}
	}
}

func TestMCPAndSandboxNeverRunAdminOps(t *testing.T) {
	for _, r := range Rows() {
		tool := r.Tool != ""
		if r.MCP == Scoped && !tool {
			t.Errorf("%s: scoped for mcp but runs no MCP tool", r.Op)
		}
		if r.Sandbox == Allow || r.Sandbox == Scoped {
			t.Errorf("%s: the sandbox gets nothing until area 04 flips its cells", r.Op)
		}
	}
}

// BL-952 and BL-955: the three Servers read rows and the four pull rows are open to the person's own command line, and to no host grant,
// automation profile, MCP or sandbox; they have no tool row (the ten-tool catalog does not hold them) and nothing else is named servers.*.
func TestServersReadRowsAreForThePersonOnly(t *testing.T) {
	var found int
	for _, r := range Rows() {
		if !strings.HasPrefix(r.Op, "servers.") {
			continue
		}
		found++
		if !map[string]bool{"servers.list": true, "servers.browse": true, "servers.plan": true, "servers.test": true, "servers.audit.verify": true, "servers.config.history": true,
			"servers.pull": true, "servers.pulls": true, "servers.pull.status": true, "servers.pull.discard": true}[r.Op] {
			t.Errorf("%s: only the Servers reads and the four pull operations may be open to the command line", r.Op)
		}
		if ok, grant := Gate(r.Op, CLIHuman); !ok || grant {
			t.Errorf("%s: a person at the command line must be let through with no grant: %v %v", r.Op, ok, grant)
		}
		for _, s := range []Surface{CLIAuto, MCP, Sandbox} {
			if ok, _ := Gate(r.Op, s); ok {
				t.Errorf("%s: Gate lets %s through", r.Op, s)
			}
		}
		if r.Tool != "" {
			t.Errorf("%s names the tool %s: the Servers tools are not in the ten-tool catalog", r.Op, r.Tool)
		}
	}
	if found != 10 {
		t.Errorf("%d Servers rows, want 10", found)
	}
}

// blackboxWriteOps are the write, secret and wizard routes of the web app's Blackbox pages (internal/server/blackbox.go), one row each.
var blackboxWriteOps = []string{
	"blackbox.add", "blackbox.test", "blackbox.pack", "blackbox.remove", "blackbox.key.set", "blackbox.key.reveal",
	"blackbox.thispc.install", "blackbox.thispc.start", "blackbox.thispc.stop", "blackbox.thispc.apply", "blackbox.thispc.remove", "blackbox.thispc.update",
	"blackbox.thispc.snapshot", "blackbox.sql.setup", "blackbox.sql.login.clear", "blackbox.redis.check", "blackbox.redis.credential",
	"blackbox.redis.credential.clear", "blackbox.mongo.check", "blackbox.mongo.credential", "blackbox.mongo.credential.clear", "blackbox.record.set", "blackbox.disks.set",
	// BBRS-3: saving a saved connection takes a password, so the command line refuses it and points to the window.
	"connections.save",
}

// blackboxReads are the three read-only Blackbox rows, which the person's own command line may run.
var blackboxReads = map[string]bool{"blackbox.hostreading": true, "blackbox.status": true, "blackbox.series": true, "blackbox.events": true, "blackbox.facts": true, "blackbox.suspects": true, "blackbox.iisroutes": true, "blackbox.happened": true, "blackbox.history": true, "blackbox.diagnostics": true, "blackbox.coverage": true, "blackbox.doctor": true, "blackbox.captures": true, "blackbox.items": true, "blackbox.record.get": true, "blackbox.record.plan": true, "blackbox.fixscript": true, "blackbox.check.saved": true, "connections.list": true, "connections.forget.plan": true, "connections.grantscript": true, "connections.access": true, "blackbox.disks.get": true, "blackbox.disks.plan": true, "blackbox.probe": true}

// BBM-1: no Blackbox write is open to the command line, an automation profile, an MCP host or the sandbox; the Blackbox reads are open to
// the person's own command line only (the unscoped stdio bridge that also serves them is not a column of this matrix, and neither a host
// grant nor an automation profile ever reaches them).
func TestBlackboxRowsOpenNothingButTheAppWindow(t *testing.T) {
	var found int
	for _, r := range Rows() {
		if (!strings.HasPrefix(r.Op, "blackbox.") && !strings.HasPrefix(r.Op, "connections.")) || r.Op == "blackbox.inspect" {
			continue
		}
		found++
		surfaces := []Surface{CLIHuman, CLIAuto, MCP, Sandbox}
		if blackboxReads[r.Op] {
			// The four reads are open to the person's own command line too (parity rows 33 to 35 and BL-963), and to nothing else.
			surfaces = []Surface{CLIAuto, MCP, Sandbox}
			if ok, grant := Gate(r.Op, CLIHuman); !ok || grant {
				t.Errorf("%s: a person at the command line must be let through with no grant: %v %v", r.Op, ok, grant)
			}
		}
		for _, s := range surfaces {
			if c := r.Cell(s); c == Allow || c == Scoped {
				t.Errorf("%s on %s is %s", r.Op, s, c)
			}
			if ok, _ := Gate(r.Op, s); ok {
				t.Errorf("%s: Gate lets %s through", r.Op, s)
			}
		}
		if r.Tool != "" {
			t.Errorf("%s names the tool %s: the Blackbox tools are not in the ten-tool catalog", r.Op, r.Tool)
		}
	}
	if want := len(blackboxReads) + len(blackboxWriteOps); found != want {
		t.Errorf("%d Blackbox rows, want %d", found, want)
	}
	for op := range blackboxReads {
		if _, ok := Lookup(op); !ok {
			t.Errorf("no row for %s", op)
		}
	}
	for _, op := range blackboxWriteOps {
		if _, ok := Lookup(op); !ok {
			t.Errorf("no row for %s", op)
		}
	}
}

func TestToolNamesAreTheTenOfTheMCPCatalog(t *testing.T) {
	want := map[string]bool{}
	for _, n := range []string{"audit_compare", "audit_compare_timelines", "audit_get_activity", "audit_get_breakdown", "audit_get_groups", "audit_get_guide", "audit_get_requests", "audit_get_slowest", "audit_get_timeline", "audit_list_sources"} {
		want[n] = true
	}
	for _, r := range Rows() {
		if r.Tool == "" {
			continue
		}
		if !want[r.Tool] {
			t.Errorf("%s runs unknown tool %s", r.Op, r.Tool)
		}
		delete(want, r.Tool)
	}
	for n := range want {
		t.Errorf("tool %s has no row", n)
	}
}

func TestOfflineOpsAreNotGatedForAutomation(t *testing.T) {
	for _, op := range []string{"version", "schema", "capabilities", "blackbox.inspect"} {
		if Check(op, CLIAuto) != NA || permits(op, CLIAuto) {
			t.Errorf("%s: n/a for cli_auto, and a call that reaches the owner for it is refused", op)
		}
		if !permits(op, CLIHuman) {
			t.Errorf("%s: a person may run it", op)
		}
	}
}

func TestRegister(t *testing.T) {
	Register("audit.compare") // no panic
	defer func() {
		if recover() == nil {
			t.Error("an operation without a row must not register")
		}
	}()
	Register("cases.delete")
}

func TestRowsIsACopy(t *testing.T) {
	rs := Rows()
	rs[0].Human = Deny
	if Check("version", CLIHuman) != Allow {
		t.Error("changing the copy changed the matrix")
	}
	if (Row{Op: "x", Gui: Allow, Human: Allow, Auto: Allow, MCP: Allow}).Complete() {
		t.Error("a row with an empty column is not complete")
	}
}

func permits(op string, s Surface) bool { ok, _ := Gate(op, s); return ok }

func TestGateTellsWhenAGrantIsNeeded(t *testing.T) {
	if ok, grant := Gate("audit.compare", MCP); !ok || !grant {
		t.Errorf("a scoped call needs a grant: %v %v", ok, grant)
	}
	if ok, grant := Gate("audit.compare", CLIHuman); !ok || grant {
		t.Errorf("a person needs no grant: %v %v", ok, grant)
	}
	if ok, grant := Gate("cases.list", CLIAuto); ok || grant {
		t.Errorf("denied: %v %v", ok, grant)
	}
	if ok, _ := Gate("nosuch", GUI); ok {
		t.Error("unlisted")
	}
}

// TestMatrixIsTheSpecTable pins every cell to the table of spec 05-cli section 3.6 (written out again here, on purpose: a changed cell
// must be changed in two places). Columns: gui, cli_human, cli_auto, mcp, sandbox.
func TestMatrixIsTheSpecTable(t *testing.T) {
	const (
		a, s, d, n = Allow, Scoped, Deny, NA
	)
	golden := map[string][5]Access{
		"version":                   {n, a, n, n, n},
		"schema":                    {n, a, n, n, n},
		"capabilities":              {n, a, n, n, n},
		"sources.list":              {a, a, s, s, d},
		"audit.guide":               {a, a, s, s, d},
		"glossary":                  {n, a, n, n, n},
		"audit.compare":             {a, a, s, s, d},
		"audit.groups":              {a, a, s, s, d},
		"audit.timeline":            {a, a, s, s, d},
		"audit.timelines.compare":   {a, a, s, s, d},
		"audit.requests":            {a, a, s, s, d},
		"audit.slowest":             {a, a, s, s, d},
		"audit.breakdown":           {a, a, s, s, d},
		"audit.activity":            {a, a, s, s, d},
		"sources.import":            {d, a, d, d, d},
		"cases.create":              {d, a, d, d, d},
		"cases.close":               {d, a, d, d, d},
		"cases.reopen":              {d, a, d, d, d},
		"cases.sampler.get":         {a, a, d, d, d},
		"cases.environments.get":    {a, a, d, d, d},
		"cases.checklist.list":      {a, a, d, d, d},
		"cases.theories.list":       {a, a, d, d, d},
		"cases.sampler.set":         {d, a, d, d, d},
		"cases.sampler.clear":       {d, a, d, d, d},
		"cases.environments.set":    {d, a, d, d, d},
		"cases.checklist.add":       {d, a, d, d, d},
		"cases.checklist.set":       {d, a, d, d, d},
		"cases.checklist.remove":    {d, a, d, d, d},
		"ledger.add":                {d, a, d, d, d},
		"ledger.set":                {d, a, d, d, d},
		"ledger.remove":             {d, a, d, d, d},
		"import.check":              {d, a, d, d, d},
		"import.run":                {d, a, d, d, d},
		"sources.aireadable.mark":   {d, a, d, d, d},
		"sources.aireadable.unmark": {d, a, d, d, d},
		"sources.aireadable.turnon": {d, a, d, d, d},
		"sources.aireadable.list":   {d, a, d, d, d},
		"cases.list":                {a, a, d, d, d},
		"cases.show":                {a, a, d, d, d},
		"doctor":                    {n, a, d, d, d},
		"app.status":                {n, a, a, d, d},
		"app.start":                 {n, a, d, d, d},
		"app.stop":                  {n, a, d, d, d},
		"grant.list":                {a, a, d, d, d},
		"grant.approve":             {a, a, d, d, d},
		"grant.revoke":              {a, a, d, d, d},
		"blackbox.inspect":          {n, a, n, n, n},
		"ops.version":               {n, a, n, n, n},
		"ops.blackbox":              {n, a, n, n, n},
		"ops.coverage":              {n, a, n, n, n},
		"ops.history":               {n, a, n, n, n},
		"ops.suspects":              {n, a, n, n, n},
		"ops.case.list":             {n, a, n, n, n},
		"ops.case.show":             {n, a, n, n, n},
		"ops.case.series":           {n, a, n, n, n},
		"ops.case.events":           {n, a, n, n, n},
		"ops.audit":                 {n, a, n, n, n},
		"ops.live":                  {n, a, n, n, n},
		"ops.logs.list":             {n, a, n, n, n},
		"ops.logs.tail":             {n, a, n, n, n},
		"ops.logs.search":           {n, a, n, n, n},
		"ops.diag.status":           {n, a, n, n, n},
		"ops.diag.bundle":           {n, a, n, n, n},
		"ops.doctor":                {n, a, n, n, n},
		"logs.list":                 {n, a, d, d, d},
		"logs.tail":                 {n, a, d, d, d},
		"logs.search":               {n, a, d, d, d},
		"diag.status":               {n, a, d, d, d},
		"diag.bundle":               {n, a, d, d, d},
		"code.run":                  {d, a, d, d, d},
		"code.types":                {d, a, d, d, d},
		"code.replay":               {d, a, d, d, d},
		"code.verify":               {d, a, d, d, d},
	}
	// BBM-1: the Blackbox rows. The four reads are for the app window and the person's own command line (parity rows 33 to 35 and BL-963); every
	// write, secret and wizard route is closed to everything but the app window.
	for _, op := range []string{"blackbox.hostreading", "blackbox.status", "blackbox.series", "blackbox.events", "blackbox.facts", "blackbox.suspects", "blackbox.iisroutes", "blackbox.happened", "blackbox.history", "blackbox.diagnostics", "blackbox.coverage", "blackbox.doctor", "blackbox.captures", "blackbox.items", "blackbox.record.get", "blackbox.record.plan", "blackbox.fixscript", "blackbox.check.saved", "connections.list", "connections.forget.plan", "connections.grantscript", "connections.access", "servers.list", "servers.browse", "servers.plan", "servers.test", "servers.audit.verify", "update.status", "update.check", "update.history", "blackbox.disks.get", "blackbox.disks.plan", "sources.show", "sources.coverage", "audit.patterns", "audit.daily", "audit.hourgrid", "audit.endpointdaily", "audit.operations", "audit.stallminutes", "cases.lanes", "call.trace", "cases.tracing", "cases.suspects", "cases.timeline", "cases.health", "cases.verify", "cases.resource", "hosts.list", "sources.scan", "ledger.list"} {
		golden[op] = [5]Access{a, a, d, d, d}
	}
	for _, op := range blackboxWriteOps {
		golden[op] = [5]Access{a, d, d, d, d}
	}
	golden["blackbox.probe"] = [5]Access{n, a, d, d, d} // it runs where the recorder is, not through the app window
	// BL-AUD-061: the MongoDB version memory list is a read for the app window and the person's command line; its accept is the person's
	// command line only (BL-1028: a prompt only, never a silent switch, so no AI tool and no Code mode).
	golden["sources.mongoversions"] = [5]Access{a, a, d, d, d}
	golden["sources.mongoversions.accept"] = [5]Access{d, a, d, d, d}
	golden["servers.config.history"] = [5]Access{a, a, d, d, d} // BL-1073: the settings history read
	// BL-955: the four Servers pull operations are the person's command line only (a pull copies files onto this PC).
	for _, op := range []string{"servers.pull", "servers.pulls", "servers.pull.status", "servers.pull.discard"} {
		golden[op] = [5]Access{d, a, d, d, d}
	}
	if len(Rows()) != len(golden) {
		t.Errorf("%d rows, %d in the spec table", len(Rows()), len(golden))
	}
	for op, want := range golden {
		for i, sf := range Surfaces() {
			if got := Check(op, sf); got != want[i] {
				t.Errorf("%s on %s: %s, want %s", op, sf, got, want[i])
			}
		}
	}
}

// opsReadVerbs are the only operations an "ops." row may name: the one-shot reader of a server has read verbs and nothing else. The
// matrix has no write column, so this is the guard that no ops verb becomes a write: a new ops row must be added here by a person who
// has read what it does.
var opsReadVerbs = map[string]bool{"ops.version": true, "ops.blackbox": true, "ops.coverage": true, "ops.history": true, "ops.suspects": true, "ops.case.list": true, "ops.case.show": true, "ops.case.series": true, "ops.case.events": true, "ops.audit": true, "ops.live": true, "ops.logs.list": true, "ops.logs.tail": true, "ops.logs.search": true, "ops.diag.status": true, "ops.diag.bundle": true, "ops.doctor": true}

func TestOpsRowsAreReadVerbsAndClosedToOtherSurfaces(t *testing.T) {
	found := 0
	for _, r := range Rows() {
		if !strings.HasPrefix(r.Op, "ops.") {
			continue
		}
		found++
		if !opsReadVerbs[r.Op] {
			t.Errorf("%s is not in the allow-list of ops read verbs", r.Op)
		}
		// The MCP tools of OPS-R5 (spec section 10) run on the unscoped bridge of the person's own AI tool, like the Blackbox, Servers and Cases
		// tools: in no tier, so a host grant (MCP) and a code grant (Sandbox) never reach the verbs. An "allow" here would open them to a grant.
		for _, s := range []Surface{GUI, CLIAuto, MCP, Sandbox} {
			if c := r.Cell(s); c == Allow || c == Scoped {
				t.Errorf("%s on %s is %s: ops verbs are not open to a grant or an automation profile", r.Op, s, c)
			}
			if ok, _ := Gate(r.Op, s); ok {
				t.Errorf("%s: Gate lets %s through", r.Op, s)
			}
		}
	}
	if found == 0 {
		t.Error("no ops row: the guard checks nothing")
	}
	if _, ok := Lookup("ops.version"); !ok {
		t.Error("ops.version has no row")
	}
	for _, op := range []string{"ops.write", "ops.set", "ops.delete", "ops.blackbox.record.set", "ops.*", "ops"} {
		for _, s := range Surfaces() {
			if Check(op, s) != Deny {
				t.Errorf("%q on %s must be denied", op, s)
			}
		}
	}
}
