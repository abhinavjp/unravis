package bbsql

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

// extras_health_test.go covers bb:health (BL-790), which is disabled by default
// (healthEnabled): the sampler is built directly, nothing is registered. Rows are keyed by the SQL column
// names the statement SELECTs, with a fake row source: nothing connects to SQL Server.

var healthNow = time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)

func hRow(event string, t time.Time, ms int64) Row {
	return Row{"health_event": event, "health_time": t.UTC().Format("2006-01-02T15:04:05.000Z"), "health_ms": ms}
}

func hSampler(t *testing.T, now time.Time) *healthSampler {
	t.Helper()
	s := &healthSampler{}
	s.Observe(Observation{Time: now, Epoch: 1})
	return s
}

func hDecode(t *testing.T, s *healthSampler, rows ...Row) ([]HealthEvent, bool) {
	t.Helper()
	got, trunc, err := s.Decode(rows)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if got == nil {
		return nil, trunc
	}
	return got.([]HealthEvent), trunc
}

// bb:health is OFF the recording path (healthEnabled, extras_health.go): it must not
// be in the send policy, a profile or the sampler registry. The decode side stays.
func TestHealthIsNotRegistered(t *testing.T) {
	if healthEnabled {
		t.Skip("healthEnabled is true: collection is on, nothing to pin here")
	}
	for _, p := range []string{ProfileEverything, ProfileDeep, ProfileStandard} {
		if slices.Contains(ExtrasForProfile(p), "health") {
			t.Errorf("health is in the %s profile while disabled", p)
		}
	}
	if slices.Contains(ExtraKinds(), "health") {
		t.Error("health is a selectable extra kind while disabled")
	}
	if got := Extras([]string{"health"}); len(got) != 0 {
		t.Errorf("Extras built %d samplers for health while disabled", len(got))
	}
	if _, ok := Statement("bb:health"); ok {
		t.Error("bb:health is in the allowlist while disabled")
	}
	if IsAllowed(stmtHealth) {
		t.Error("the bb:health text is in the send policy while disabled")
	}
	// The decode side is kept for old dumps and for a later cheaper read.
	if kind := (healthSampler{}).Kind(); kind != "health" || (healthSampler{}).ID() != "bb:health" || (healthSampler{}).Interval() != 5*time.Minute {
		t.Errorf("sampler identity changed: %s %s %v", kind, (healthSampler{}).ID(), (healthSampler{}).Interval())
	}
	if CapHealth != 64 {
		t.Errorf("CapHealth = %d", CapHealth)
	}
}

// approveHealthSource lets the lint tests below run the reviewed statement without
// registering it: registration adds this one FROM source to the approved set.
func approveHealthSource(t *testing.T) {
	t.Helper()
	had := lintApprovedFrom[healthSource]
	lintApprovedFrom[healthSource] = true
	t.Cleanup(func() {
		if !had {
			delete(lintApprovedFrom, healthSource)
		}
	})
}

func TestHealthDecodeKindsAndTimes(t *testing.T) {
	s := hSampler(t, healthNow)
	d1 := healthNow.Add(-10 * time.Minute)
	w1 := healthNow.Add(-20 * time.Minute)
	got, trunc := hDecode(t, s, hRow("xml_deadlock_report", d1, 0), hRow("wait_info", w1, 31000))
	if trunc || len(got) != 2 {
		t.Fatalf("got %v trunc %v", got, trunc)
	}
	// Oldest first.
	if got[0].Kind != HealthLongWait || got[0].Ms != 31000 || !got[0].T.Equal(w1) {
		t.Errorf("first = %+v", got[0])
	}
	if got[1].Kind != HealthDeadlock || got[1].Ms != 0 || !got[1].T.Equal(d1) {
		t.Errorf("second = %+v", got[1])
	}
}

func TestHealthFirstReadKeepsOnlyTheLastHour(t *testing.T) {
	s := hSampler(t, healthNow)
	got, _ := hDecode(t, s,
		hRow("xml_deadlock_report", healthNow.Add(-30*time.Minute), 0),
		hRow("xml_deadlock_report", healthNow.Add(-61*time.Minute), 0),
		hRow("xml_deadlock_report", healthNow.Add(-3*time.Hour), 0))
	if len(got) != 1 || !got[0].T.Equal(healthNow.Add(-30*time.Minute)) {
		t.Fatalf("first read kept %v", got)
	}
}

func TestHealthCursorDropsRepeats(t *testing.T) {
	s := hSampler(t, healthNow)
	a := healthNow.Add(-20 * time.Minute)
	b := healthNow.Add(-10 * time.Minute)
	if got, _ := hDecode(t, s, hRow("xml_deadlock_report", b, 0), hRow("xml_deadlock_report", a, 0)); len(got) != 2 {
		t.Fatalf("first read = %v", got)
	}
	// Same ring buffer again, plus one new event.
	c := healthNow.Add(3 * time.Minute)
	s.Observe(Observation{Time: healthNow.Add(5 * time.Minute), Epoch: 1})
	got, _ := hDecode(t, s, hRow("xml_deadlock_report", c, 0), hRow("xml_deadlock_report", b, 0), hRow("xml_deadlock_report", a, 0))
	if len(got) != 1 || !got[0].T.Equal(c) {
		t.Fatalf("second read = %v", got)
	}
	// Nothing new: a reading, not a sample, and no error.
	s.Observe(Observation{Time: healthNow.Add(10 * time.Minute), Epoch: 1})
	if got, _ := hDecode(t, s, hRow("xml_deadlock_report", c, 0)); got != nil {
		t.Errorf("repeat read = %v, want nil", got)
	}
}

func TestHealthCursorSurvivesAnEpochChange(t *testing.T) {
	s := hSampler(t, healthNow)
	a := healthNow.Add(-5 * time.Minute)
	hDecode(t, s, hRow("xml_deadlock_report", a, 0))
	s.Observe(Observation{Time: healthNow.Add(5 * time.Minute), Epoch: 2}) // a reconnect
	if got, _ := hDecode(t, s, hRow("xml_deadlock_report", a, 0)); got != nil {
		t.Errorf("an epoch change must not repeat events: %v", got)
	}
}

func TestHealthEmptyFirstReadStillSetsTheCursor(t *testing.T) {
	s := hSampler(t, healthNow)
	if got, _ := hDecode(t, s); got != nil {
		t.Fatalf("empty read = %v", got)
	}
	if !s.cursor.Equal(healthNow.Add(-healthFirstLookback)) {
		t.Errorf("cursor = %v", s.cursor)
	}
}

func TestHealthLongWaitNeedsOver15Seconds(t *testing.T) {
	s := hSampler(t, healthNow)
	got, _ := hDecode(t, s,
		hRow("wait_info", healthNow.Add(-1*time.Minute), 15000),
		hRow("wait_info", healthNow.Add(-2*time.Minute), 15001))
	if len(got) != 1 || got[0].Ms != 15001 {
		t.Fatalf("got %v", got)
	}
}

func TestHealthDeduplicatesWithinARead(t *testing.T) {
	s := hSampler(t, healthNow)
	at := healthNow.Add(-1 * time.Minute)
	got, _ := hDecode(t, s, hRow("xml_deadlock_report", at, 0), hRow("xml_deadlock_report", at, 0))
	if len(got) != 1 {
		t.Fatalf("got %v", got)
	}
}

func TestHealthFutureEventIsDropped(t *testing.T) {
	s := hSampler(t, healthNow)
	got, _ := hDecode(t, s, hRow("xml_deadlock_report", healthNow.Add(2*time.Hour), 0))
	if got != nil {
		t.Fatalf("future event kept: %v", got)
	}
	if s.cursor.After(healthNow) {
		t.Errorf("a future event moved the cursor to %v", s.cursor)
	}
}

func TestHealthCapAndTruncation(t *testing.T) {
	s := hSampler(t, healthNow)
	var rows []Row
	for i := 0; i < CapHealth+1; i++ { // newest first, as the statement orders them
		rows = append(rows, hRow("xml_deadlock_report", healthNow.Add(-time.Duration(i+1)*30*time.Second), 0))
	}
	got, trunc := hDecode(t, s, rows...)
	if len(got) != CapHealth || !trunc {
		t.Fatalf("len %d trunc %v, want %d true", len(got), trunc, CapHealth)
	}
	// Over the cap but everything cut was already reported: not truncated.
	s2 := hSampler(t, healthNow)
	s2.cursor = healthNow.Add(-1 * time.Minute)
	rows = rows[:0]
	rows = append(rows, hRow("xml_deadlock_report", healthNow.Add(-30*time.Second), 0))
	for i := 0; i < CapHealth; i++ {
		rows = append(rows, hRow("xml_deadlock_report", healthNow.Add(-time.Duration(i+2)*time.Minute), 0))
	}
	if got, trunc := hDecode(t, s2, rows...); len(got) != 1 || trunc {
		t.Errorf("len %d trunc %v, want 1 false", len(got), trunc)
	}
}

func TestHealthBadRowsAreFixedErrors(t *testing.T) {
	at := healthNow.Add(-time.Minute)
	for name, rows := range map[string][]Row{
		"unknown event":  {hRow("sp_server_diagnostics", at, 0)},
		"bad time":       {{"health_event": "wait_info", "health_time": "yesterday", "health_ms": int64(20000)}},
		"missing time":   {{"health_event": "wait_info", "health_ms": int64(20000)}},
		"null ms":        {{"health_event": "wait_info", "health_time": "2026-11-28T11:59:00.000Z", "health_ms": nil}},
		"unknown column": {{"health_event": "wait_info", "health_time": "2026-11-28T11:59:00.000Z", "health_ms": int64(1), "sql_text": "x"}},
		"huge duration":  {hRow("wait_info", at, 1<<41)},
		"negative ms":    {hRow("wait_info", at, -5)},
	} {
		s := hSampler(t, healthNow)
		got, _, err := s.Decode(rows)
		if err == nil || got != nil {
			t.Errorf("%s: want a fixed error, got %v %v", name, got, err)
			continue
		}
		if strings.Contains(err.Error(), "yesterday") || strings.Contains(err.Error(), "sp_server") {
			t.Errorf("%s: the error leaks the value: %v", name, err)
		}
		if !s.cursor.IsZero() {
			t.Errorf("%s: a failed read moved the cursor", name)
		}
	}
}

// A permission error on the statement switches this extra off and nothing else.
func TestHealthPermissionErrorSwitchesItOff(t *testing.T) {
	now := healthNow
	r := extraTestRunner(t, &recQuery{replies: map[string][]Row{}}, now)
	s := hSampler(t, now)
	r.extras = []Sampler{s}
	run := r.extraState("health")
	err := r.extraFailed(context.Background(), s, run, now,
		errors.New("The VIEW SERVER STATE permission was denied on object 'server'."), false)
	if err != nil {
		t.Fatalf("extraFailed = %v, want nil (this extra only)", err)
	}
	if !run.off {
		t.Error("a permission error must switch bb:health off")
	}
}

// --- lint -----------------------------------------------------------------

func TestHealthStatementPassesTheLint(t *testing.T) {
	approveHealthSource(t)
	if err := lintStatement("bb:health", stmtHealth); err != nil {
		t.Fatalf("lint: %v", err)
	}
	if strings.Count(stmtHealth, "SELECT") != 2 { // the outer one and the one reviewed derived table
		t.Errorf("statement has %d SELECT words", strings.Count(stmtHealth, "SELECT"))
	}
}

func TestHealthLintStillRefusesVariants(t *testing.T) {
	approveHealthSource(t)
	mut := func(from, to string) string {
		if !strings.Contains(stmtHealth, from) {
			t.Fatalf("test setup: %q not in the statement", from)
		}
		return strings.Replace(stmtHealth, from, to, 1)
	}
	variants := map[string]string{
		"banned word in the xquery":  mut(`@timestamp', N'nvarchar(40)') AS health_time`, `sql_text', N'nvarchar(40)') AS health_time`),
		"banned word in the xpath":   mut(`data[@name="duration"]/value)[1]`, `data[@name="login"]/value)[1]`),
		"query_plan column":          mut(`ISNULL(`, `query_plan, ISNULL(`),
		"host name":                  mut(`AS health_ms`, `AS health_ms, host_name`),
		"derived table selects more": mut(`(SELECT CAST(t.target_data AS xml) AS d)`, `(SELECT CAST(t.target_data AS xml) AS d, t.target_name AS n2)`),
		"derived table other column": mut(`(SELECT CAST(t.target_data AS xml) AS d)`, `(SELECT CAST(s.name AS xml) AS d)`),
		"second derived table":       mut(`WHERE s.name`, `WHERE (SELECT 1) = 1 AND s.name`),
		"no derived table":           mut(`(SELECT CAST(t.target_data AS xml) AS d)`, `xe_ring_xml`),
		"derived table twice":        mut(`CROSS APPLY (SELECT CAST(t.target_data AS xml) AS d) AS c`, `CROSS APPLY (SELECT CAST(t.target_data AS xml) AS d) AS c CROSS APPLY (SELECT CAST(t.target_data AS xml) AS d) AS c2`),
		"other source":               mut(`sys.dm_xe_sessions AS s`, `sys.dm_exec_sessions AS s`),
		"trailing statement":         mut(`ORDER BY health_time DESC`, `ORDER BY health_time DESC; SELECT 1`),
		"exec":                       mut(`ORDER BY health_time DESC`, `ORDER BY health_time DESC EXEC sp_who`),
		"into":                       mut(`FROM sys.dm_xe_session_targets`, `INTO #x FROM sys.dm_xe_session_targets`),
		"bare quote":                 mut(`N'ring_buffer'`, `'ring_buffer'`),
		"comment inside":             mut(`WHERE s.name`, `/* x */ WHERE s.name`),
		"another tag":                strings.Replace(stmtHealth, "unravis:bb:health", "unravis:bb:other", 1),
		// Review of PR 500: edits no banned-word rule sees. The statement is pinned whole.
		"whole event node":   mut(`x.n.value(N'@name', N'nvarchar(40)') AS health_event`, `x.n.query(N'.') AS health_event`),
		"inputbuf":           mut(`N'@name'`, `N'(//inputbuf)[1]'`),
		"hostname attribute": mut(`N'@name'`, `N'(//process/@hostname)[1]'`),
		"whole xml column":   mut(`x.n.value(N'@name', N'nvarchar(40)') AS health_event`, `c.d AS health_event`),
		"raw ring buffer":    mut(`x.n.value(N'@name', N'nvarchar(40)') AS health_event`, `t.target_data AS health_event`),
		"sql column call":    mut(`N'@name'`, `N'sql:column("t.target_name")'`),
		"other session":      mut(`N'system_health'`, `N'sqlserver_xe'`),
		"other target":       mut(`N'ring_buffer'`, `N'event_file'`),
		"where removed":      mut(`WHERE s.name = N'system_health' AND t.target_name = N'ring_buffer'`, ``),
		"wider nodes path":   mut(`/RingBufferTarget/event[`, `//event[`),
	}
	for name, text := range variants {
		if err := lintStatement("bb:health", text); err == nil {
			t.Errorf("%s: the lint accepted a variant", name)
		}
	}
}

// The derived table is reviewed for bb:health only: the same text under another
// id, or in another statement, still fails the one-SELECT rule.
func TestHealthDerivedTableIsNotAvailableToOtherStatements(t *testing.T) {
	approveHealthSource(t)
	text := strings.Replace(stmtHealth, "unravis:bb:health", "unravis:bb:locks", 1)
	if err := lintStatement("bb:locks", text); err == nil {
		t.Error("the derived table was accepted under another id")
	}
	// The placeholder source is not available to another id either.
	bare := setPrefix + "SELECT 1 AS a FROM " + healthSource + " /* unravis:bb:locks */"
	if err := lintStatement("bb:locks", bare); err == nil {
		t.Error("the ring buffer source was accepted under another id")
	}
	other := setPrefix + "SELECT d FROM (SELECT CAST(t.target_data AS xml) AS d) AS c /* unravis:bb:locks */"
	if err := lintStatement("bb:locks", other); err == nil {
		t.Error("a derived table was accepted in another statement")
	}
}

func TestHealthStatementNamesNoTextColumns(t *testing.T) {
	low := strings.ToLower(stmtHealth)
	for _, w := range lintBannedColumns {
		if strings.Contains(low, w) {
			t.Errorf("statement contains %q", w)
		}
	}
}
