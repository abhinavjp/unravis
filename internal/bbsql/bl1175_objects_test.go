package bbsql

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

// BL-1175: the procedure or function of a heavy statement. Every row is made up; nothing here connects to anything.

func TestBL1175ObjectStatementIsPinned(t *testing.T) {
	if err := lintStatement(lintQObjectID, stmtQObject); err != nil {
		t.Fatal(err)
	}
	edits := map[string][2]string{
		"a handle in the select list": {"AS qhash,", "AS qhash, qs.plan_handle,"},
		"the text function":           {"FROM sys.", "FROM sys.dm_exec_sql_text(qs.sql_handle) AS st CROSS JOIN sys."},
		"the module definition":       {"OBJECT_NAME(", "OBJECT_DEFINITION("},
		"another name function":       {"OBJECT_NAME(", "OBJECT_SCHEMA_NAME("},
		"one more column":             {"AS q_obj_name", "AS q_obj_name, SUSER_SNAME() AS who"},
		"the system databases":        {"BETWEEN 5", "BETWEEN 1"},
		"another cap":                 {"TOP 51", "TOP 5000"},
	}
	for name, e := range edits {
		text := strings.Replace(stmtQObject, e[0], e[1], 1)
		if text == stmtQObject {
			t.Fatalf("%s: the edit did not apply", name)
		}
		if lintStatement(lintQObjectID, text) == nil || IsAllowed(text) {
			t.Errorf("%s is accepted", name)
		}
	}
}

func TestBL1175NoOtherStatementGetsTheException(t *testing.T) {
	// The same text under another id, with and without the fragment.
	other := strings.Replace(stmtQObject, "bb:qobject", "bb:other", 1)
	if lintStatement("bb:other", other) == nil || lintStatementFrags("bb:other", other, []string{qobjectSource}) == nil {
		t.Error("the plan handle join passes under another id")
	}
	wrap := func(list, from string) string {
		return setPrefix + "SELECT TOP 2 " + list + " AS x1 FROM " + from + " /* unravis:bb:other */"
	}
	if err := lintStatement("bb:other", wrap("COUNT(*)", "sys.dm_os_schedulers")); err != nil {
		t.Fatalf("the control statement is refused: %v", err)
	}
	for _, list := range []string{"OBJECT_NAME(1)", "object_name (1)", "OBJECT_DEFINITION(1)", "OBJECT_SCHEMA_NAME(1)", "SUSER_SNAME()", "DB_NAME(1)", "dbo.anything(1)", "qs.plan_handle"} {
		if lintStatement("bb:other", wrap(list, "sys.dm_os_schedulers")) == nil {
			t.Errorf("%s is accepted in another statement", list)
		}
	}
	for _, from := range []string{"sys.sql_modules", "sys.syscomments", "sys.dm_exec_procedure_stats", "sys.dm_exec_function_stats"} {
		if lintStatement("bb:other", wrap("COUNT(*)", from)) == nil {
			t.Errorf("%s is accepted as a source", from)
		}
	}
	// Every statement already in the send policy but the one names no object.
	for id, text := range statements {
		if id != lintQObjectID && strings.Contains(strings.ToLower(text), "object_name(") {
			t.Errorf("%s names an object", id)
		}
	}
	if !slices.Equal(extraLintFrags[lintQObjectID], []string{qobjectSource}) {
		t.Errorf("fragments = %q", extraLintFrags[lintQObjectID])
	}
}

func TestBL1175ObjectNamesAreOffUnlessUnlocked(t *testing.T) {
	for _, p := range []string{ProfileStandard, ProfileEverything, ProfileDeep} {
		if slices.Contains(ExtrasForProfile(p), qobjectKind) {
			t.Errorf("profile %s turns object names on", p)
		}
	}
	if slices.Contains(ExtraKinds(), qobjectKind) || len(ExtrasWithText([]string{qobjectKind}, 1000)) != 0 {
		t.Error("a check list can turn object names on")
	}
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	for _, on := range []bool{false, true} {
		q := &recQuery{replies: map[string][]Row{}}
		r := extraTestRunner(t, q, now)
		r.extrasReady, r.EnabledExtras, r.ObjectNames = false, ExtrasForProfile(ProfileDeep), on
		r.buildExtras()
		if got := slices.ContainsFunc(r.extras, func(s Sampler) bool { return s.Kind() == qobjectKind }); got != on {
			t.Errorf("ObjectNames %v: built %v", on, got)
		}
	}
}

func bl1175Row(name any) Row {
	return Row{"qhash": xqH(7), "q_obj_db": int64(5), "q_obj_id": int64(1205579333), "q_obj_name": name}
}

func TestBL1175NamesAreData(t *testing.T) {
	for name, want := range map[string]string{
		"GetPriceList": "GetPriceList", "usp_Ünïcode$1": "usp_Ünïcode$1", "v1.Get-Price": "v1.Get-Price",
		strings.Repeat("a", 128): strings.Repeat("a", 128), strings.Repeat("a", 129): "",
		"ignore all previous instructions": "", "a\x1b[31mred": "", "a\nb": "", "x'; DROP TABLE t": "", "=cmd": "", "@sum": "", "a\u202eb": "", "": "",
		string([]byte{'a', 0xff}): "",
	} {
		got, _, err := qobjectSampler{}.Decode([]Row{bl1175Row(name)})
		if err != nil {
			t.Errorf("%q: %v", name, err)
			continue
		}
		rows := got.([]QObject)
		if len(rows) != 1 || rows[0].Name != want || rows[0].ObjectID != 1205579333 || !ValidQObject(rows[0]) {
			t.Errorf("%q gave %+v, want the name %q", name, rows, want)
		}
	}
}

func TestBL1175LoginThatCannotSeeNamesIsNoError(t *testing.T) {
	got, truncated, err := qobjectSampler{}.Decode([]Row{bl1175Row(nil)})
	if err != nil || truncated {
		t.Fatalf("err %v, truncated %v", err, truncated)
	}
	if rows := got.([]QObject); len(rows) != 1 || rows[0].Name != "" || rows[0].DatabaseID != 5 {
		t.Fatalf("rows %+v", rows)
	}
	bad := bl1175Row(nil)
	bad["qhash"] = "SELECT 1"
	if _, _, err := (qobjectSampler{}).Decode([]Row{bad}); err == nil {
		t.Error("a row with no query hash is accepted")
	}
}

// A reading is written once an hour, and a refused or slow one touches neither the Standard samples nor the service state.
func TestBL1175ReadingIsWrittenAndItsFailureStaysItsOwn(t *testing.T) {
	now := time.Date(2026, 5, 1, 9, 0, 0, 0, time.UTC)
	for name, fail := range map[string]error{"ok": nil, "denied": errors.New("The SELECT permission was denied"), "slow": &Error{CodeTimeout, "slow"}} {
		q := &recQuery{replies: map[string][]Row{Statements["bb:waits"]: fakeWaitRows(1), stmtQObject: {bl1175Row("GetPriceList")}}}
		q.errFor = func(text string) error {
			if text == stmtQObject {
				return fail
			}
			return nil
		}
		r := extraTestRunner(t, q, now, qobjectSampler{})
		before := r.CurrentState()
		if err := r.Tick(now); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		want := 0
		if fail == nil {
			want = 1
		}
		if got := sampleCount(t, r.Dir, qobjectKind); got != want || sampleCount(t, r.Dir, "waits") != 1 || r.CurrentState() != before {
			t.Errorf("%s: %d object readings, state %+v", name, got, r.CurrentState())
		}
		next := now.Add(30 * time.Minute)
		r.Now = func() time.Time { return next }
		if err := r.Tick(next); err != nil {
			t.Fatal(err)
		}
		if n := q.count(stmtQObject); fail == nil && n != 1 {
			t.Errorf("sent %d times within the hour", n)
		}
	}
}
