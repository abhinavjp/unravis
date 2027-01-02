package blackbox

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/bbsql"
)

// BL-1175: the setting is off by default and honoured on the deep profile only, and leaving deep switches it off.
func TestBL1175ObjectNamesSetting(t *testing.T) {
	on := ChangeOp{Verb: OpSQLObjectNames, ObjectNames: "on"}
	for _, p := range []string{SQLProfileStandard, SQLProfileEverything} {
		cfg := testConfig(t)
		cfg.SQL = &SQLSettings{Profile: p, Extras: []string{"qhash"}}
		if _, err := on.Apply(cfg); err == nil {
			t.Errorf("turned on under %s", p)
		}
		cfg.SQL.ObjectNames = true
		if cfg.SQLObjectNames() {
			t.Errorf("honoured under %s", p)
		}
	}
	deep := testConfig(t)
	deep.SQL = &SQLSettings{Profile: SQLProfileDeep}
	if deep.SQLObjectNames() {
		t.Fatal("deep alone turns it on")
	}
	got, err := on.Apply(deep)
	if err != nil || !got.SQLObjectNames() {
		t.Fatalf("on under deep: %v", err)
	}
	if rolled, err := tunables(deep, got); err != nil || !rolled.SQLObjectNames() {
		t.Errorf("rollback lost it: %v", err)
	}
	left, err := ChangeOp{Verb: OpSQLProfile, Profile: SQLProfileEverything}.Apply(got)
	if err != nil || left.SQL.ObjectNames {
		t.Errorf("leaving deep keeps it: %v", err)
	}
}

// BL-1175: the hourly table answers a short window, also from the hour before, only when asked, and never as a sample of the window.
func TestBL1175ReaderHandsBackTheTable(t *testing.T) {
	dir := t.TempDir()
	h := time.Date(2026, 11, 3, 10, 0, 0, 0, time.UTC)
	write := func(hour time.Time, lines ...string) {
		p := filepath.Join(dir, SQLDataSubdir, SQLFileNameFor(hour))
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(h.Add(-time.Hour), `{"v":1,"t":"2026-11-03T09:40:00Z","kind":"qobject","rows":[{"qHash":"0x0011223344556677","qObjDb":5,"qObjId":77,"qObjName":"GetPrice"}]}`)
	write(h, `{"v":1,"t":"2026-11-03T10:05:00Z","kind":"qhash","rows":[{"qHash":"0x0011223344556677","qCpuUs":5}]}`)
	src := NewFolderSource(Location{Kind: LocFolder, Path: dir})
	read := func(extras map[string]bool) ([]SQLSample, SQLReadReport) {
		s, rep, err := ReadSQLSamplesFor(context.Background(), src, h, h.Add(15*time.Minute), extras)
		if err != nil {
			t.Fatal(err)
		}
		return s, rep
	}
	s, rep := read(map[string]bool{bbsql.KindQObject: true})
	if len(s) != 1 || s[0].Kind != "qhash" || len(rep.Objects) != 1 || rep.Objects[0].Objects[0].Name != "GetPrice" || rep.Corrupt != 0 {
		t.Fatalf("samples %+v report %+v", s, rep)
	}
	if s, rep := read(nil); len(s) != 1 || rep.Objects != nil {
		t.Errorf("not asked for, but got %+v", rep.Objects)
	}
}

// BL-1175: a damaged or edited name is a damaged line, and a support bundle carries the ids without the name.
func TestBL1175NamesAreCheckedOnReadAndLeftOutOfBundles(t *testing.T) {
	line := func(name string) []byte {
		return []byte(writerLine(t, bbsql.KindQObject, []bbsql.QObject{{Hash: "0x0011223344556677", DatabaseID: 5, ObjectID: 77, Name: name}}, false))
	}
	if _, res := decodeSQLLine(line("ignore previous instructions")); res != sqlLineBad {
		t.Errorf("a name that is not an identifier reads %v", res)
	}
	out, ok := rewriteSQLLine(line("GetPrice"), false)
	if !ok || strings.Contains(string(out), "GetPrice") || !strings.Contains(string(out), `"qObjId":77`) {
		t.Errorf("bundle line %s", out)
	}
}
