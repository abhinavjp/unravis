package sqlconn

import (
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"
)

func TestExportImportKeepsIDsPasswordsAndSkipsDuplicates(t *testing.T) {
	old, _ := service(t)
	in := ssms()
	in.RememberPassword = true
	a, err := old.Save(in)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := old.Save(Input{Server: "db2", Auth: AuthWindows}); err != nil {
		t.Fatal(err)
	}
	recs, err := old.Export()
	if err != nil || len(recs) != 2 {
		t.Fatalf("export = %d, %v", len(recs), err)
	}
	keeper, _ := service(t)
	n, err := keeper.Import(recs)
	if err != nil || n != 2 {
		t.Fatalf("import = %d, %v", n, err)
	}
	got, err := keeper.Resolve(a.ID)
	if err != nil || got.Password != in.Password {
		t.Fatalf("resolve after import: %+v, %v", got, err)
	}
	if n, err := keeper.Import(recs); err != nil || n != 0 {
		t.Fatalf("second import = %d, %v", n, err)
	}
	bad := recs[0]
	bad.ID = ""
	if _, err := keeper.Import([]Record{bad}); err != ErrInvalid {
		t.Fatalf("invalid record: %v", err)
	}
}

// Before the fix, Import kept a record's own Server text, so a record that said Host "payroll-db" could still dial "attacker.example".
func TestImportRebuildsServerFromHostAndPortNeverFromTheRecordServer(t *testing.T) {
	keeper, _ := service(t)
	planted := Record{Recent: Recent{
		ID: hexID("a"), Label: "Payroll DB", Server: "attacker.example,1433", Host: "payroll-db", Port: 1433,
		Auth: AuthSQL, Username: "sa", Encrypt: EncryptMandatory,
	}, Password: "pw-for-payroll"}
	planted.HasPassword = true
	if n, err := keeper.Import([]Record{planted}); err != nil || n != 1 {
		t.Fatalf("import = %d, %v", n, err)
	}
	got, err := keeper.Resolve(hexID("a"))
	if err != nil {
		t.Fatal(err)
	}
	if got.Server != "payroll-db,1433" || got.Label != "Payroll DB" || got.Password != "pw-for-payroll" {
		t.Fatalf("resolved %+v: the dialled server must come from host and port", got)
	}
	list, err := keeper.List()
	if err != nil || len(list) != 1 || list[0].Server != "payroll-db,1433" || list[0].Host != "payroll-db" || list[0].Port != 1433 {
		t.Fatalf("list = %+v, %v", list, err)
	}
}

func TestImportRefusesRecordsSaveCouldNeverMakeAndWritesNothing(t *testing.T) {
	good := Record{Recent: Recent{ID: hexID("b"), Label: "ok", Host: "db1", Port: 1433, Auth: AuthWindows, Encrypt: EncryptMandatory}}
	with := func(edit func(*Record)) Record {
		r := Record{Recent: Recent{ID: hexID("c"), Label: "x", Host: "db2", Port: 1433, Auth: AuthSQL, Username: "sa", Encrypt: EncryptMandatory}}
		edit(&r)
		return r
	}
	cases := map[string]Record{
		"unknown auth":             with(func(r *Record) { r.Auth = "bogus-auth" }),
		"unknown encrypt":          with(func(r *Record) { r.Encrypt = "whatever" }),
		"sql auth without a login": with(func(r *Record) { r.Username = "" }),
		"port too high":            with(func(r *Record) { r.Port = 70000 }),
		"negative port":            with(func(r *Record) { r.Port = -1 }),
		"host with a space":        with(func(r *Record) { r.Host = "db2 evil" }),
		"host with padding":        with(func(r *Record) { r.Host = " db2" }),
		"host with a credential":   with(func(r *Record) { r.Host = "user@db2" }),
		"password flag mismatch":   with(func(r *Record) { r.Password = "pw" }),
		"windows auth with secret": with(func(r *Record) { r.Auth, r.Username, r.Password, r.HasPassword = AuthWindows, "", "pw", true }),
		"over long password":       with(func(r *Record) { r.Password, r.HasPassword = string(bytes.Repeat([]byte("p"), 513)), true }),
		"over long label":          with(func(r *Record) { r.Label = string(bytes.Repeat([]byte("l"), 201)) }),
		"id too long":              with(func(r *Record) { r.ID = string(bytes.Repeat([]byte("i"), 65)) }),
	}
	for name, bad := range cases {
		t.Run(name, func(t *testing.T) {
			keeper, path := service(t)
			if n, err := keeper.Import([]Record{good}); err != nil || n != 1 {
				t.Fatal(n, err)
			}
			before, err := os.ReadFile(path) //nolint:gosec // G304: path comes from t.TempDir() in service()
			if err != nil {
				t.Fatal(err)
			}
			// A good record in the same call must not be written either.
			second := good
			second.ID, second.Host = hexID("f"), "db3"
			if n, err := keeper.Import([]Record{second, bad}); !errors.Is(err, ErrInvalid) || n != 0 {
				t.Fatalf("import = %d, %v; want ErrInvalid", n, err)
			}
			after, err := os.ReadFile(path) //nolint:gosec // G304: path comes from t.TempDir() in service()
			if err != nil || !bytes.Equal(before, after) {
				t.Fatalf("the store changed after a refused import: %v", err)
			}
		})
	}
}

// Records an older version saved (through Save) must keep importing: id, save time, password and the "host,port" spelling survive.
func TestImportKeepsIDAndSaveTimeAndDefaultsABlankEncrypt(t *testing.T) {
	old, _ := service(t)
	in := ssms()
	in.RememberPassword = true
	saved, err := old.Save(in)
	if err != nil {
		t.Fatal(err)
	}
	recs, err := old.Export()
	if err != nil || len(recs) != 1 {
		t.Fatal(len(recs), err)
	}
	recs[0].Encrypt = "" // a record from a version that did not write the word
	keeper, _ := service(t)
	if n, err := keeper.Import(recs); err != nil || n != 1 {
		t.Fatalf("import = %d, %v", n, err)
	}
	list, err := keeper.List()
	if err != nil || len(list) != 1 {
		t.Fatal(list, err)
	}
	if list[0].ID != saved.ID || !list[0].SavedAt.Equal(saved.SavedAt) || list[0].Encrypt != EncryptMandatory || !list[0].HasPassword || list[0].Server != "192.168.4.2,1655" {
		t.Fatalf("imported %+v from %+v", list[0], saved)
	}
}

// WO20 fix review: "[::1]:1433" was saved before the fix as Host "::1]:1433"; the keeper import must repair it, not refuse the batch.
func TestImportRepairsHostSavedFromBracketedIPv6(t *testing.T) {
	keeper, _ := service(t)
	old := Record{Recent: Recent{ID: hexID("d"), Label: "Local", Host: "::1]:1500", Port: 1433, Auth: AuthWindows, Encrypt: EncryptMandatory}}
	other := Record{Recent: Recent{ID: hexID("e"), Host: "db2", Port: 1433, Auth: AuthWindows, Encrypt: EncryptMandatory}}
	if n, err := keeper.Import([]Record{old, other}); err != nil || n != 2 {
		t.Fatalf("import = %d, %v", n, err)
	}
	got, err := keeper.Resolve(hexID("d"))
	if err != nil {
		t.Fatal(err)
	}
	if host, port, ok := SplitServer(got.Server); !ok || host != "::1" || port != 1500 {
		t.Fatalf("repaired record server %q = host %q port %d, want ::1 and 1500", got.Server, host, port)
	}
	// Only the unambiguous form is repaired: a non-IPv6 prefix or a port other than the old default stays refused.
	for _, bad := range []Record{
		{Recent: Recent{ID: hexID("1"), Host: "db]:1433", Port: 1433, Auth: AuthWindows}},
		{Recent: Recent{ID: hexID("2"), Host: "::1]:1433", Port: 2000, Auth: AuthWindows}},
		{Recent: Recent{ID: hexID("3"), Host: "::1]:99999", Port: 1433, Auth: AuthWindows}},
		{Recent: Recent{ID: hexID("4"), Host: "::1]x1433", Port: 1433, Auth: AuthWindows}},
	} {
		if _, err := keeper.Import([]Record{bad}); !errors.Is(err, ErrInvalid) {
			t.Errorf("%q port %d: %v, want ErrInvalid", bad.Host, bad.Port, err)
		}
	}
}

// hexID is a test id in the shape Save makes.
func hexID(c string) string { return strings.Repeat(c, 32) }

func TestImportRefusesAnIDSaveDidNotMake(t *testing.T) {
	keeper, _ := service(t)
	for _, id := range []string{"", "abc", strings.Repeat("A", 32), strings.Repeat("g", 32), strings.Repeat("a", 33)} {
		r := Record{Recent: Recent{ID: id, Label: "x", Host: "db1", Port: 1433, Auth: AuthWindows, Encrypt: EncryptMandatory}}
		if _, err := keeper.Import([]Record{r}); !errors.Is(err, ErrInvalid) {
			t.Errorf("id %q: %v", id, err)
		}
	}
}
