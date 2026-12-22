package bbhistory

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"api-audit-explorer/internal/bbtextgate"
	"api-audit-explorer/internal/blackbox"
)

// While a door is off no statement text file is opened, not only no text returned. With the doors on the same request opens it, so the
// count is not empty by accident.
func TestBL1211NoStatementFileIsOpenedWhileADoorIsOff(t *testing.T) {
	rec := twoHours(t)
	rec.sqlHour(at(16, 0, 0), sqlLine(at(16, 1, 0), "tempdb"))
	line := `{"v":1,"t":"2026-12-11T16:00:10Z","kind":"qtext","rows":[{"qhash":"0x00000000000000ab","text":"SELECT a FROM T"}]}` + "\n"
	if err := os.WriteFile(filepath.Join(rec.dir, blackbox.SQLDataSubdir, "bb-sqlq-20261211-16.ndjson"), []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	srv := rec.server()
	folder, ok := srv.Source.(*blackbox.FolderSource)
	if !ok {
		t.Fatalf("source %T", srv.Source)
	}
	access, ok := folder.Access.(blackbox.DirAccess)
	if !ok {
		t.Fatalf("access %T", folder.Access)
	}
	opened := 0
	access.OpenFile = func(path string) (*os.File, error) {
		if strings.HasPrefix(filepath.Base(path), "bb-sqlq-") {
			opened++
		}
		return os.Open(path) //nolint:gosec // G304: a file of the test folder.
	}
	folder.Access = access
	o := opts()
	o.TextDoors = []bbtextgate.Door{bbtextgate.App, bbtextgate.MCP}
	o.TextAudit = func(context.Context, TextAudit) error { return nil }
	ask := func() {
		run(t, srv, req(at(16, 0, 0), at(17, 0, 0), qtextCollector), o)
	}
	ask()
	bbtextgate.EnableForTest(t, bbtextgate.App)
	ask()
	if opened != 0 {
		t.Fatalf("a statement file was opened %d times with a door off", opened)
	}
	bbtextgate.EnableForTest(t, bbtextgate.MCP)
	ask()
	if opened == 0 {
		t.Fatal("with both doors on the statement file must be opened")
	}
}
