package blackbox

import (
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/bbsql"
)

// BBCK-3 (per-item settings sql.checks and sql.hostCounters) and the recorder half of BBCK-4 (footprint: fewer ticks, fewer statements and
// PDH paths, never more). Nothing here touches a real SQL Server or PDH; the real-data check is listed in docs/BACKLOG.md.

func ptrList(s ...string) []string { return append([]string{}, s...) } // non-nil, so "present"

// BBCK-3: the validation cases, in plain words.
func TestBBCK3PerItemValidation(t *testing.T) {
	ok := map[string]SQLSettings{
		"checks":              {Checks: ptrList("locks", "waiting", "mem")},
		"empty checks":        {Checks: ptrList()},
		"host counters":       {HostCounters: ptrList("lockWaitsPerSec", "userConnections")},
		"empty host counters": {HostCounters: ptrList()},
		"both with profile":   {Profile: "deep", Checks: ptrList("qhash"), HostCounters: ptrList("deadlocksPerSec")},
		"exactly 64 checks":   {Checks: manyNames(maxSQLChecks)},
	}
	for name, s := range ok {
		if err := s.validate(); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	bad := map[string]struct {
		s    SQLSettings
		want string
	}{
		"too many checks":   {SQLSettings{Checks: manyNames(maxSQLChecks + 1)}, `"sql.checks" holds at most 64 names`},
		"too many counters": {SQLSettings{HostCounters: manyNames(maxSQLHostCounters + 1)}, `"sql.hostCounters" holds at most 32 names`},
		"bad id":            {SQLSettings{Checks: ptrList("Locks")}, `"sql.checks" names must be letters and numbers`},
		"injection":         {SQLSettings{Checks: ptrList("a;b")}, `"sql.checks" names must be letters and numbers`},
		"empty name":        {SQLSettings{Checks: ptrList("")}, `"sql.checks" names must be letters and numbers`},
		"bad counter":       {SQLSettings{HostCounters: ptrList("Lock Waits/sec")}, `"sql.hostCounters" names must be letters and numbers`},
		"duplicate":         {SQLSettings{Checks: ptrList("locks", "locks")}, `"sql.checks" lists "locks" twice`},
		"duplicate counter": {SQLSettings{HostCounters: ptrList("userConnections", "userConnections")}, `"sql.hostCounters" lists "userConnections" twice`},
		"checks and extras": {SQLSettings{Checks: ptrList("locks"), Extras: []string{"mem"}}, `"sql.checks" already replaces "sql.extras"`},
	}
	for name, c := range bad {
		err := c.s.validate()
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want it to say %q", name, err, c.want)
		}
	}
}

func manyNames(n int) []string {
	out := make([]string, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, "c"+string(rune('a'+i/26))+string(rune('a'+i%26)))
	}
	return out
}

// BBCK-3: absent keys are not written, an empty list is written (none ticked is a choice), and the file reads back the same.
func TestBBCK3ConfigRoundTrip(t *testing.T) {
	absent, _ := json.Marshal(SQLSettings{Profile: "everything"})
	if strings.Contains(string(absent), "checks") || strings.Contains(string(absent), "hostCounters") {
		t.Fatalf("absent per-item keys must not be written: %s", absent)
	}
	for name, s := range map[string]SQLSettings{
		"lists":      {Profile: "standard", Checks: ptrList("locks", "mem"), HostCounters: ptrList("lockWaitsPerSec")},
		"none":       {Checks: ptrList(), HostCounters: ptrList()},
		"only check": {Checks: ptrList("waiting")},
	} {
		cfg := testConfig(t)
		cfg.SQL = &s
		data, err := cfg.Marshal()
		if err != nil {
			t.Fatal(err)
		}
		back, err := ParseConfig(data)
		if err != nil {
			t.Fatalf("%s: %v\n%s", name, err, data)
		}
		if !reflect.DeepEqual(*back.SQL, s) {
			t.Errorf("%s: read back %+v, want %+v\n%s", name, *back.SQL, s, data)
		}
		if (back.SQL.Checks == nil) != (s.Checks == nil) || (back.SQL.HostCounters == nil) != (s.HostCounters == nil) {
			t.Errorf("%s: empty versus absent was lost: %s", name, data)
		}
	}
	// A hand-written file with an empty list and a null are two different things.
	var s SQLSettings
	if err := json.Unmarshal([]byte(`{"checks":[],"hostCounters":null}`), &s); err != nil {
		t.Fatal(err)
	}
	if s.Checks == nil || s.HostCounters != nil {
		t.Fatalf("[] must be present and null absent: %+v", s)
	}
}

// BBCK-3: an older recorder reports no capability, so the helper says no and the caller must offer an update.
func TestBBCK3OlderRecorderGate(t *testing.T) {
	if SupportsPerItemChecks(nil) || SupportsPerItemChecks([]string{}) || SupportsPerItemChecks([]string{"something.else"}) {
		t.Fatal("a recorder that does not report the capability must not be written the new keys")
	}
	if !SupportsPerItemChecks(RecorderCapabilities()) {
		t.Fatal("this build reads the new keys and must say so")
	}
	// The /status document is where the capability travels.
	cfg := testConfig(t)
	doc := BuildStatusDoc(time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC), cfg, Manifest{}, RecorderStatus{State: StateRunning}, true)
	raw, _ := json.Marshal(doc)
	var asServerReadsIt struct {
		Capabilities []string `json:"capabilities"`
	}
	if err := json.Unmarshal(raw, &asServerReadsIt); err != nil || !SupportsPerItemChecks(asServerReadsIt.Capabilities) {
		t.Fatalf("/status does not carry the capability: %s (%v)", raw, err)
	}
	var older struct {
		Capabilities []string `json:"capabilities"`
	}
	_ = json.Unmarshal([]byte(`{"format":1,"name":"box","version":"old"}`), &older)
	if SupportsPerItemChecks(older.Capabilities) {
		t.Fatal("an old /status has no capabilities and must read as unsupported")
	}
	// The reason for the gate: a recorder that decodes strictly refuses the keys. This build is the "newer" one and accepts them.
	cfg.SQL = &SQLSettings{Checks: ptrList("locks")}
	data, _ := cfg.Marshal()
	if _, err := ParseConfig(data); err != nil {
		t.Fatalf("this recorder must accept sql.checks: %v", err)
	}
}

// BBCK-3 / BBCK-4(d): with the new keys absent the effective check list is exactly what it was before this change, for each profile.
// The expected lists are the profile's extras plus sql.extras, sorted, as the service built them before; the counts are recorded here.
func TestBBCK4AbsentKeysGiveTodaysSetForEachProfile(t *testing.T) {
	for _, profile := range []string{"", SQLProfileStandard, SQLProfileEverything, SQLProfileDeep} {
		for _, extras := range [][]string{nil, {"locks"}, {"qhash", "mem"}} {
			cfg := Config{SQL: &SQLSettings{Profile: profile, Extras: extras}}
			want := append(bbsql.ExtrasForProfile(cfg.SQLProfileName()), extras...)
			sort.Strings(want)
			want = slices.Compact(want)
			if got := cfg.SQLEffectiveExtras(); !slices.Equal(got, want) {
				t.Errorf("profile %q extras %v: got %v, want %v", profile, extras, got, want)
			}
		}
	}
	if got := (Config{}).SQLEffectiveExtras(); len(got) != 0 {
		t.Fatalf("no sql block is Standard and adds nothing, got %v", got)
	}
	// The sizes the owner will see: Standard adds 0, Everything 39, Deep 41 (Everything plus qhash and deadlocks); BL-793 and BL-795 added seven, the incident samplers ten, the cluster and memory samplers five.
	for profile, n := range map[string]int{SQLProfileStandard: 0, SQLProfileEverything: 39, SQLProfileDeep: 41} {
		if got := len((Config{SQL: &SQLSettings{Profile: profile}}).SQLEffectiveExtras()); got != n {
			t.Errorf("%s: %d extra checks, want %d", profile, got, n)
		}
	}
	// And the Windows counters: absent means all thirteen plus the PK-COUNTERS extras (BL-1150; was 13 before).
	all := append(counterFields(sqlHostCounters), counterFields(sqlHostExtraCounters)...)
	if got := selectSQLHostCounters(Config{}); len(got) != 13+len(sqlHostExtraCounters) || !slices.Equal(counterFields(got), all) {
		t.Fatalf("absent hostCounters must read all 13 and the extras, got %d", len(got))
	}
	if got := selectSQLHostCounters(Config{SQL: &SQLSettings{Profile: SQLProfileDeep}}); len(got) != 13+len(sqlHostExtraCounters) {
		t.Fatalf("a profile without hostCounters must read all 13 and the extras, got %d", len(got))
	}
	// The two file samplers follow the profile exactly as before.
	for profile, want := range map[string]bool{SQLProfileStandard: false, SQLProfileEverything: true, SQLProfileDeep: true} {
		if e, h := (Config{SQL: &SQLSettings{Profile: profile}}).SQLHostLogs(); e != want || h != want {
			t.Errorf("%s: logs %v %v, want %v", profile, e, h, want)
		}
	}
}

// BBCK-4(c): a Custom set holding every extra is the Everything set, in the statements it sends and in the two file samplers.
func TestBBCK4CustomWithEveryExtraEqualsEverything(t *testing.T) {
	everything := Config{SQL: &SQLSettings{Profile: SQLProfileEverything}}
	all := append(slices.Clone(bbsql.ExtrasForProfile(SQLProfileEverything)), SQLLogItemErrlog, SQLLogItemSysHealth)
	custom := Config{SQL: &SQLSettings{Checks: all}}
	got := custom.SQLEffectiveExtras()
	want := everything.SQLEffectiveExtras()
	// bbsql ignores the two ids that are file samplers; compare what it would build.
	if !slices.Equal(kindsBbsqlBuilds(got), kindsBbsqlBuilds(want)) {
		t.Fatalf("custom builds %v, Everything builds %v", kindsBbsqlBuilds(got), kindsBbsqlBuilds(want))
	}
	ce, ch := custom.SQLHostLogs()
	ee, eh := everything.SQLHostLogs()
	if ce != ee || ch != eh || !ce || !ch {
		t.Fatalf("file samplers: custom %v %v, Everything %v %v", ce, ch, ee, eh)
	}
	// And with all thirteen counters named it reads the same paths as no list at all.
	var fields []string
	for _, c := range sqlHostCounters {
		fields = append(fields, c.field)
	}
	if got := counterFields(selectSQLHostCounters(Config{SQL: &SQLSettings{HostCounters: fields}})); !slices.Equal(got, fields) {
		t.Fatalf("all 13 named differs from absent: %v", got)
	}
	t.Logf("effective counts: Everything %d extra checks + 2 file samplers; Custom with every extra %d extra checks + 2 file samplers; 13 counters",
		len(kindsBbsqlBuilds(want)), len(kindsBbsqlBuilds(got)))
}

func counterFields(cs []sqlHostCounter) []string {
	var out []string
	for _, c := range cs {
		out = append(out, c.field)
	}
	return out
}

func kindsBbsqlBuilds(kinds []string) []string {
	var out []string
	for _, s := range bbsql.Extras(kinds) {
		out = append(out, s.Kind())
	}
	return out
}

// BBCK-3: an explicit list replaces the profile's extras: nothing else runs, an empty list is Standard only, and a typo adds nothing.
func TestBBCK3ChecksReplaceTheProfile(t *testing.T) {
	cfg := Config{SQL: &SQLSettings{Profile: SQLProfileDeep, Checks: ptrList("waiting", "locks", "nosuch")}}
	if got, want := cfg.SQLEffectiveExtras(), []string{"locks", "nosuch", "waiting"}; !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if got := kindsBbsqlBuilds(cfg.SQLEffectiveExtras()); !slices.Equal(got, []string{"locks", "waiting"}) {
		t.Fatalf("bbsql builds %v; an unknown id must add nothing", got)
	}
	if got := (Config{SQL: &SQLSettings{Profile: SQLProfileEverything, Checks: ptrList()}}).SQLEffectiveExtras(); len(got) != 0 {
		t.Fatalf("an empty list on the Everything profile must run only the Standard checks, got %v", got)
	}
	// The two file samplers are ticked like any other check.
	if e, h := (Config{SQL: &SQLSettings{Profile: SQLProfileEverything, Checks: ptrList(SQLLogItemErrlog)}}).SQLHostLogs(); !e || h {
		t.Fatalf("only errlog ticked: got %v %v", e, h)
	}
	if e, h := (Config{SQL: &SQLSettings{Profile: SQLProfileDeep, Checks: ptrList()}}).SQLHostLogs(); e || h {
		t.Fatalf("nothing ticked on Deep: got %v %v", e, h)
	}
}

// The field names in sql.hostCounters are the JSON keys of the values, so they can never drift from what the recorder writes.
func TestBBCK3HostCounterFieldsAreTheJSONKeys(t *testing.T) {
	var tags []string
	typ := reflect.TypeOf(SQLHostInstance{})
	for i := 0; i < typ.NumField(); i++ {
		if name, _, _ := strings.Cut(typ.Field(i).Tag.Get("json"), ","); name != "instance" {
			tags = append(tags, name)
		}
	}
	var fields []string
	for _, c := range append(slices.Clip(sqlHostCounters), sqlHostExtraCounters...) {
		fields = append(fields, c.field)
		if !sqlExtraRe.MatchString(c.field) {
			t.Errorf("%q would fail validation", c.field)
		}
	}
	if !slices.Equal(fields, tags) {
		t.Fatalf("counter field names %v differ from the JSON keys %v", fields, tags)
	}
}

// pathRecorder is the PDH seam: it records every path the group asks for and reads nothing.
type pathRecorder struct{ asked [][]string }

func (p *pathRecorder) source(paths []string) (CounterSource, error) {
	p.asked = append(p.asked, slices.Clone(paths))
	return &sqlHostFakeSource{}, nil
}

// BBCK-4(b): the host allow-list builds exactly the chosen PDH paths, on every discovered instance, and none when none are chosen.
func TestBBCK4HostAllowListBuildsExactlyTheChosenPaths(t *testing.T) {
	rec := &pathRecorder{}
	sqlAbsentSeams(t, func() ([]string, error) { return []string{"SQLServer:", "MSSQL$PAYROLL:"}, nil }, rec.source)

	build := func(c Config) (Group, error) { return newSQLHostGroup(GroupDeps{Config: c, Cores: 4}) }
	paths := func() []string {
		var all []string
		for _, p := range rec.asked {
			all = append(all, p...)
		}
		sort.Strings(all)
		return all
	}

	// Absent: all 13 and the 11 PK-COUNTERS extras on both instances = 48 paths.
	if _, err := build(Config{}); err != nil {
		t.Fatal(err)
	}
	if got := paths(); len(got) != 48 {
		t.Fatalf("absent hostCounters built %d paths, want 48 (24 x 2 instances)", len(got))
	}

	// Two chosen: 2 paths per instance = 4, and they are the right ones.
	rec.asked = nil
	two := Config{SQL: &SQLSettings{HostCounters: ptrList("lockWaitsPerSec", "userConnections", "notACounter")}}
	if _, err := build(two); err != nil {
		t.Fatal(err)
	}
	want := []string{
		sqlHostPath("SQLServer:", "General Statistics", "", "User Connections"),
		sqlHostPath("SQLServer:", "Locks", "_Total", "Lock Waits/sec"),
		sqlHostPath("MSSQL$PAYROLL:", "General Statistics", "", "User Connections"),
		sqlHostPath("MSSQL$PAYROLL:", "Locks", "_Total", "Lock Waits/sec"),
	}
	sort.Strings(want)
	if got := paths(); !slices.Equal(got, want) {
		t.Fatalf("built %v, want exactly %v", got, want)
	}

	// None chosen, or only names no counter has: the group is absent and no path is built.
	for name, c := range map[string]Config{
		"empty list":   {SQL: &SQLSettings{HostCounters: ptrList()}},
		"unknown only": {SQL: &SQLSettings{HostCounters: ptrList("noSuchCounter")}},
	} {
		rec.asked = nil
		if _, err := build(c); !errors.Is(err, errNoTargets) {
			t.Errorf("%s: err = %v, want errNoTargets", name, err)
		}
		if len(rec.asked) != 0 {
			t.Errorf("%s: built paths %v", name, rec.asked)
		}
	}

	// Fewer ticks never means more paths.
	prev := 27
	for n := 13; n >= 0; n-- {
		var chosen []string
		for _, c := range sqlHostCounters[:n] {
			chosen = append(chosen, c.field)
		}
		rec.asked = nil
		_, _ = build(Config{SQL: &SQLSettings{HostCounters: append(ptrList(), chosen...)}})
		got := len(paths())
		if got != 2*n || got >= prev {
			t.Errorf("%d counters ticked built %d paths (previous %d)", n, got, prev)
		}
		prev = got
	}
}

// The change operations that exist today must not drop or rewrite the per-item lists, and a roll-back restores them.
func TestBBCK3ChangeOpsKeepThePerItemLists(t *testing.T) {
	cfg := testConfig(t)
	cfg.SQL = &SQLSettings{Checks: ptrList("locks"), HostCounters: ptrList()}
	cfg.setSQLChangeFields("", false)
	cfg.setSQLExtras(nil)
	if cfg.SQL == nil || cfg.SQL.Checks == nil || cfg.SQL.HostCounters == nil {
		t.Fatalf("a change dropped the per-item lists: %+v", cfg.SQL)
	}
	// Adding a profile extra on top of an explicit list is refused by validation, in plain words.
	cfg.SQL.Extras = []string{"mem"}
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "already replaces") {
		t.Fatalf("got %v", err)
	}
	// The roll-back snapshot puts the lists back, and an old snapshot without them clears them.
	cur := testConfig(t)
	cur.Folder = cfg.Folder
	snap := cur
	snap.SQL = &SQLSettings{Checks: ptrList("waiting"), HostCounters: ptrList("userConnections")}
	back, err := tunables(cur, snap)
	if err != nil || !reflect.DeepEqual(back.SQL, snap.SQL) {
		t.Fatalf("restore: %v %+v", err, back.SQL)
	}
	cur.SQL = &SQLSettings{Checks: ptrList("locks")}
	old := testConfig(t)
	old.Folder = cfg.Folder
	back, err = tunables(cur, old)
	if err != nil || back.SQL != nil {
		t.Fatalf("an old snapshot must clear the lists: %v %+v", err, back.SQL)
	}
}

// FID-17: only the words this build knows are kept, in the order they were reported. A word from a newer recorder, a typo or a
// different spelling of a known word is not evidence of anything this build can do.
func TestKnownCapabilityWordsKeepsOnlyThisBuildsWords(t *testing.T) {
	reported := []string{"sql.madeUpWord", CapSQLSignInFacts, "", "another.unknown", CapSQLPerItemChecks, "SQL.SIGNINFACTS", " sql.signInFacts ", "sql.signInFacts "}
	want := []string{CapSQLSignInFacts, CapSQLPerItemChecks}
	if got := KnownCapabilityWords(reported); !slices.Equal(got, want) {
		t.Fatalf("KnownCapabilityWords = %q, want %q", got, want)
	}
	if got := KnownCapabilityWords(RecorderCapabilities()); !slices.Equal(got, RecorderCapabilities()) {
		t.Fatalf("every known word must pass: %q", got)
	}
	for name, in := range map[string][]string{
		"nil":            nil,
		"empty":          {},
		"only unknown":   {"sql.madeUpWord", "future.thing"},
		"only lookalike": {"SQL.SIGNINFACTS", " sql.signInFacts"},
	} {
		if got := KnownCapabilityWords(in); len(got) != 0 {
			t.Errorf("%s: %q", name, got)
		}
	}
	// The reported list is not changed by the filter.
	before := slices.Clone(reported)
	KnownCapabilityWords(reported)
	if !slices.Equal(reported, before) {
		t.Fatalf("the reported list was changed: %q", reported)
	}
}
